#!/usr/bin/env python3
"""Subsets NotoColorEmoji.ttf for gtox and sets the space width to match Go Regular (569/2048 em)."""

from __future__ import annotations

import argparse
from pathlib import Path
import shutil
import subprocess
from fontTools.ttLib import TTFont


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--pyftsubset", type=Path, required=True)
    parser.add_argument("--noto-ttf", type=Path, required=True)
    parser.add_argument("--noto-license", type=Path, required=True)
    parser.add_argument("--out-ttf", type=Path, required=True)
    parser.add_argument("--out-license", type=Path, required=True)
    args = parser.parse_args()

    args.out_ttf.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(args.noto_license, args.out_license)
    subprocess.check_call([
        str(args.pyftsubset),
        str(args.noto_ttf),
        f"--output-file={args.out_ttf}",
        "--unicodes=U+0020,U+00A9,U+00AE,U+0100-10FFFF",
        "--layout-features=*",
        "--glyph-names",
        "--notdef-outline",
        "--name-IDs=*",
        "--name-languages=*",
    ])
    font = TTFont(str(args.out_ttf))
    assert font["head"].unitsPerEm == 2048
    font["hmtx"][font.getBestCmap()[0x20]] = (569, 0)
    font.save(str(args.out_ttf))


if __name__ == "__main__":
    main()
