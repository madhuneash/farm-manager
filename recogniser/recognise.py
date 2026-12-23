"""Names the disease a photo shows, for the animals and crops it was trained on.

Farm Manager starts it for one question and it ends with the answer:
    stdin   {"kinds": ["cattle"], "images": ["<base64>", ...]}
    stdout  [{"kind": "cattle", "name": "lumpy skin disease", "score": 0.93}, ...]
Scores are 0 to 1, and stay at 0.6 or less for a model that hasn't proved itself on photos from a new place. "healthy" and "other" (not a photo of the sort it knows) are answers too.
"""
import base64
import io
import json
import os
import sys

import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))


def classifier(kind):
    with open(os.path.join(HERE, "models", kind + ".json"), encoding="utf-8") as f:
        m = json.load(f)
    shape = (len(m["classes"]), -1)
    return m["classes"], m.get("most", 1), np.frombuffer(base64.b64decode(m["weights"]), "<f4").reshape(shape), np.array(m["bias"])


def chances(rows, weights, bias):
    z = rows @ weights.T + bias
    z = np.exp(z - z.max(1, keepdims=True))
    return z / z.sum(1, keepdims=True)


def combine(classes, p):
    """Several photos of one animal: the clearest photo of a disease counts, not the average."""
    calm = [i for i, c in enumerate(classes) if c in ("healthy", "other")]
    best = p[np.argmin(p[:, calm].sum(1))] if calm else p[np.argmax(p.max(1))]
    return sorted(zip(classes, best.tolist()), key=lambda x: -x[1])


def main():
    os.environ.update(HF_HUB_OFFLINE="1", HF_HUB_DISABLE_PROGRESS_BARS="1", TRANSFORMERS_VERBOSITY="error")
    ask = json.load(sys.stdin)
    kinds = [k for k in ask["kinds"] if k.isalnum() and os.path.exists(os.path.join(HERE, "models", k + ".json"))]
    if not kinds or not ask["images"]:
        print("[]")
        return
    from PIL import Image

    import features

    model = features.load(sys.argv[1])
    rows = features.features(model, [features.pixels(Image.open(io.BytesIO(base64.b64decode(i)))) for i in ask["images"][:3]])
    out = []
    for kind in kinds:
        classes, most, weights, bias = classifier(kind)
        for name, score in combine(classes, chances(rows, weights, bias)):
            if score >= 0.05:
                out.append({"kind": kind, "name": name, "score": round(min(score, most), 3)})
    print(json.dumps(out))


if __name__ == "__main__":
    main()
