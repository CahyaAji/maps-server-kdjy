#!/bin/bash
# Download glyph (font) PBFs for offline use into assets/fonts/.
#
# MapLibre draws text from "glyph" files: one .pbf per 256-character range, per font stack.
# The style in assets/styles/openmaptiles.json uses "Open Sans Regular".
# They are fetched from https://fonts.openmaptiles.org (needs internet, once).
#
# Usage:
#   ./scripts/download_assets.sh                       # Open Sans Regular
#   ./scripts/download_assets.sh "Open Sans Bold" "Noto Sans Regular"
#
# If you already have the glyph folders (e.g. from another project), you can instead
# copy them to assets/fonts/<Font Name>/<start>-<end>.pbf and skip this script.

set -euo pipefail
cd "$(dirname "$0")/.."

BASE="https://fonts.openmaptiles.org"
FONTS_DIR="assets/fonts"

if [ "$#" -gt 0 ]; then
    fonts=("$@")
else
    fonts=("Open Sans Regular")
fi

for font in "${fonts[@]}"; do
    dir="$FONTS_DIR/$font"
    enc="${font// /%20}"
    mkdir -p "$dir"
    echo "==> $font (256 ranges, skipping files already present)"

    # 0-255, 256-511, ... 65280-65535, eight downloads at a time.
    seq 0 256 65280 | xargs -P 8 -I{} sh -c '
        start=$1; dir=$2; base=$3; enc=$4
        range="$start-$((start + 255))"
        out="$dir/$range.pbf"
        if [ ! -s "$out" ]; then
            curl -sSf -m 60 --retry 3 "$base/$enc/$range.pbf" -o "$out.part" && mv "$out.part" "$out"
        fi
    ' _ {} "$dir" "$BASE" "$enc"

    echo "    $(ls "$dir" | wc -l) files, $(du -sh "$dir" | cut -f1)"
done

echo "==> Done. Fonts are in $FONTS_DIR/"
