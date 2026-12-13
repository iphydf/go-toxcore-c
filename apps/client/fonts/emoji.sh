#!/usr/bin/env bash
# Build emoji.ttf from Noto Color Emoji, stripping keycap digits/symbols and
# matching the Go font space width. The text shaper keeps the current font
# across following digits and spaces, so an unpatched emoji font would use emoji
# digits and a 1.25 em space after emoji. Needs curl and fonttools.
set -euo pipefail
version=v2.051
sha256=72a635cb3d2f3524c51620cdde406b217204e8a6a06c6a096ff8ed4b5fd6e27b
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
url=https://raw.githubusercontent.com/googlefonts/noto-emoji/$version/fonts
curl -sSfL -o "$tmp/NotoColorEmoji.ttf" "$url/NotoColorEmoji.ttf"
# macOS has shasum, or a sha256sum that takes other options than the one of
# coreutils. Both print the checksum first.
if command -v sha256sum >/dev/null; then
  sum=$(sha256sum <"$tmp/NotoColorEmoji.ttf")
else
  sum=$(shasum -a 256 <"$tmp/NotoColorEmoji.ttf")
fi
if [ "${sum%% *}" != "$sha256" ]; then
  echo "NotoColorEmoji.ttf has the wrong checksum: ${sum%% *}" >&2
  exit 1
fi
curl -sSfL -o LICENSE "$url/LICENSE"
pyftsubset "$tmp/NotoColorEmoji.ttf" --output-file=emoji.ttf \
  --unicodes='U+0020,U+00A9,U+00AE,U+0100-10FFFF' \
  --layout-features='*' --glyph-names --notdef-outline \
  --name-IDs='*' --name-languages='*'
# Match Go Regular space width (569 of 2048 units per em).
python3 - <<'END'
from fontTools.ttLib import TTFont
f = TTFont("emoji.ttf")
assert f["head"].unitsPerEm == 2048
f["hmtx"][f.getBestCmap()[0x20]] = (569, 0)
f.save("emoji.ttf")
END
