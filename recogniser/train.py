"""Trains one kind's model and tests it on photos it never saw.

    python recogniser/train.py <DINOv2 folder> <photos> <kind> [--save]

Photos go in photos/<kind>/<photo set>/<disease, "healthy" or "other">/*.jpg. Keep each photo set in its own folder:
the test that matters trains on the others and asks about that one, which other people took in another place.
A name like "video3__0012.jpg" keeps every photo of "video3" together.
"""
import argparse
import base64
import collections
import json
import os

import numpy as np
from PIL import Image
from scipy.sparse.csgraph import connected_components
from sklearn.linear_model import LogisticRegression
from sklearn.model_selection import StratifiedGroupKFold
from sklearn.neighbors import NearestNeighbors

import features

HERE = os.path.dirname(os.path.abspath(__file__))
SURE = 0.7
NEEDED = 0.85  # right this often when sure, in a new place, or the app treats the model as unsure


def read(folder, model):
    rows, labels, sets, names, batch = [], [], [], [], []
    for path in sorted(os.path.join(d, f) for d, _, files in os.walk(folder) for f in files):
        photo_set, label, name = os.path.relpath(path, folder).replace("\\", "/").split("/")[-3:]
        try:
            with Image.open(path) as image:
                batch.append(features.pixels(image))
        except OSError as e:
            print("skipped", path, e)
            continue
        labels.append(label)
        sets.append(photo_set)
        names.append(photo_set + "/" + (name.split("__")[0] if "__" in name else name))
        if len(batch) == 16:
            rows.append(features.features(model, batch))
            batch = []
            print(len(labels), "photos read", end="\r", flush=True)
    if batch:
        rows.append(features.features(model, batch))
    return np.concatenate(rows), np.array(labels), np.array(sets), np.array(names)


def together(x, names):
    """Near-copies and photos of one group share a number, so they never sit on both sides of a test."""
    graph = NearestNeighbors(radius=0.05, metric="cosine").fit(x).radius_neighbors_graph(x).tolil()
    first = {}
    for i, n in enumerate(names):
        graph[i, first.setdefault(n, i)] = 1
    return connected_components(graph, directed=False)[1]


def fit(x, y):
    return LogisticRegression(C=3, class_weight="balanced", max_iter=1500).fit(x, y)


def report(title, truth, p, classes):
    said, sure = classes[p.argmax(1)], p.max(1) >= SURE
    right = said == truth
    when_sure = right[sure].mean() if sure.any() else 0.0
    print(f"{title}: right {right.mean():.0%} of {len(truth)}; sure of {sure.mean():.0%}, and right then {when_sure:.0%}")
    for c in sorted(set(truth)):
        wrong = collections.Counter(said[(truth == c) & ~right]).most_common(2)
        print(f"    {c:32s}{right[truth == c].mean():5.0%}   mistaken for {', '.join(w for w, _ in wrong) or '-'}")
    return when_sure


def main():
    a = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    a.add_argument("dinov2")
    a.add_argument("photos")
    a.add_argument("kind")
    a.add_argument("--save", action="store_true")
    a = a.parse_args()
    x, y, sets, names = read(os.path.join(a.photos, a.kind), features.load(a.dinov2))
    group = together(x, names)
    print(f"{len(y)} photos, {len(set(group))} different ones")

    classes = np.unique(y)
    p = np.zeros((len(y), len(classes)))
    for train, test in StratifiedGroupKFold(5, shuffle=True, random_state=0).split(x, y, group):
        m = fit(x[train], y[train])
        p[np.ix_(test, np.searchsorted(classes, m.classes_))] = m.predict_proba(x[test])
    report("Photos it never saw", y, p, classes)

    proved = []
    for s in sorted(set(sets)):
        train = (sets != s) & ~np.isin(group, group[sets == s])
        test = (sets == s) & np.isin(y, y[train])
        if len(set(y[train])) > 1 and test.sum() > 20:
            m = fit(x[train], y[train])
            proved.append(report(f"A new place ({s})", y[test], m.predict_proba(x[test]), m.classes_))
    strong = bool(proved) and min(proved) >= NEEDED
    print("Used as:", "a strong hint" if strong else "unsure (never more than 60%)")

    if a.save:
        m = fit(x, y)
        if len(m.classes_) < 3:
            raise SystemExit("A model needs at least three kinds of photo, such as a disease, healthy and other.")
        with open(os.path.join(HERE, "models", a.kind + ".json"), "w", encoding="utf-8") as f:
            json.dump({"classes": [str(c) for c in m.classes_], "most": 1 if strong else 0.6,
                       "weights": base64.b64encode(m.coef_.astype("<f4").tobytes()).decode(),
                       "bias": [round(float(b), 5) for b in m.intercept_]}, f)


if __name__ == "__main__":
    main()
