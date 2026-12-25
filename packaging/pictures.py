"""The installer's icon, small logo and licence page, made from the app's own logo and LICENSE."""
import sys
from PIL import Image

logo, licence, out = sys.argv[1:]
i = Image.open(logo).convert("RGBA")
i.save(f"{out}/farm-manager.ico", sizes=[(s, s) for s in (16, 24, 32, 48, 64, 128, 256)])
i.resize((64, 64), Image.LANCZOS).save(f"{out}/logo.png")
text = open(licence, encoding="utf-8").read().replace("\\", "\\\\").replace("{", "\\{").replace("}", "\\}")
paragraphs = [" ".join(p.split()) for p in text.split("\n\n")]
with open(f"{out}/license.rtf", "w", encoding="ascii") as f:
    f.write("{\\rtf1\\ansi{\\fonttbl{\\f0 Segoe UI;}}\\f0\\fs18 " + "\\par\\par ".join(paragraphs) + "}")
