"""Writes the Tamil and Hindi words the web pages use, from the phone app's words and packaging/words-web.txt.

    uv run --no-project packaging/words.py          write them
    uv run --no-project packaging/words.py --check  fail when they are out of date
"""
import glob
import json
import re
import sys

LIT = r'"((?:[^"\\]|\\.)*)"'
PAIR = re.compile(LIT + r"\s+to\s+\(\s*" + LIT + r"\s+to\s+" + LIT + r"\s*\)")


def plain(s):
    s = re.sub(r"\\(.)", lambda m: {"n": "\n", "t": "\t"}.get(m[1], m[1]), s)
    n = iter(range(1, 99))
    s = re.sub(r"%(\d)\$[sd]", r"{\1}", s).replace("%%", "%")
    return re.sub(r"%[sd]|\{\}", lambda _: "{%d}" % next(n), s)


def read(path):
    return open(path, encoding="utf-8").read()


words = {}
for path in sorted(glob.glob("android/app/src/main/java/app/farmmanager/Words*.kt")):
    for en, ta, hi in PAIR.findall(read(path)):
        words[plain(en)] = (plain(ta), plain(hi))
shop, part = {}, None
for line in read("packaging/words-web.txt").splitlines():
    if line.startswith("##"):
        part = line
    if line.startswith("#") or not line.strip():
        continue
    en, ta, hi = line.split("|")
    words[plain(en)] = (plain(ta), plain(hi))
    if part == "## The shop":
        shop[plain(en)] = words[plain(en)]
# The engine's words customers see: kinds of product, order states and messages.
for path in ("WordsShop.kt", "WordsAnimals.kt", "WordsPicks.kt"):
    for en, _, _ in PAIR.findall(read("android/app/src/main/java/app/farmmanager/" + path)):
        shop.setdefault(plain(en), words[plain(en)])

old = 0
for folder, list_ in (("web/static/js", words), ("web/shop", shop)):
    for n, lang in enumerate(("ta", "hi")):
        text = json.dumps({k: v[n] for k, v in sorted(list_.items())}, ensure_ascii=False, separators=(",", ":")) + "\n"
        path = f"{folder}/words-{lang}.json"
        try:
            same = read(path) == text
        except FileNotFoundError:
            same = False
        if not same:
            old += 1
            if "--check" not in sys.argv:
                open(path, "w", encoding="utf-8", newline="\n").write(text)
if "--check" in sys.argv and old:
    sys.exit("The web pages' words are out of date: run packaging/words.py")
print(len(words), "words,", len(shop), "for the shop")
