"""Rebuild MyGo's font subsets from the original Clear Mint WOFF2 files.

Run from the repository root with fonttools[woff] installed and pass the
directory containing the three source WOFF2 faces as the first argument. The Go build
embeds the checked-in output and never runs Python.
"""

from pathlib import Path
import argparse

from fontTools import subset
from fontTools.ttLib import TTFont


OUTPUT = Path("internal/assets/fonts")
FACES = (
    ("inter-variable", "latin.ttf", "Dashboard Latin"),
    ("dashboard-sans-regular", "regular.otf", "Dashboard Sans"),
    ("dashboard-sans-bold", "bold.otf", "Dashboard Sans"),
)


def save_subset(root, source, dest, family, chars):
    font = TTFont(root / (source + ".woff2"), recalcTimestamp=False)
    options = subset.Options()
    options.hinting = False
    options.recalc_timestamp = False
    options.name_IDs = [0, 1, 2, 3, 4, 5, 6, 13, 14, 16, 17]
    options.name_languages = [0x409]
    glyphs = subset.Subsetter(options=options)
    glyphs.populate(unicodes=chars)
    glyphs.subset(font)
    for field in (1, 4, 6, 16):
        name = family
        if field in (4, 6) and source.endswith("bold"):
            name += " Bold"
        if field == 6:
            name = name.replace(" ", "")
        font["name"].setName(name, field, 3, 1, 0x409)
    font.flavor = None
    font.save(OUTPUT / dest)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    args = parser.parse_args()
    OUTPUT.mkdir(exist_ok=True)
    latin = set(range(0x20, 0x250)) | set(range(0x2000, 0x2070)) | {0x2212}
    # Session titles and prompts use many more characters than the UI labels.
    # Keep the original Dashboard Sans CJK coverage for both weights.
    for face in FACES:
        chars = latin
        if face[0] != "inter-variable":
            with TTFont(args.source / (face[0] + ".woff2")) as font:
                chars = {cp for cp in font.getBestCmap() if cp >= 0x2E80}
        save_subset(args.source, *face, chars)
