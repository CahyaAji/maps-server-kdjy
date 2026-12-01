#!/bin/bash
# Download MapLibre GL JS files for offline use.
# Places them in assets/ for serving by the maps-serve Go server.

set -euo pipefail
cd "$(dirname "$0")/.."

DEST="assets"
VERSION="4.7.1"  # change to latest stable as needed

echo "==> Downloading MapLibre GL JS v${VERSION}..."
mkdir -p "$DEST"

curl -sfL "https://unpkg.com/maplibre-gl@${VERSION}/dist/maplibre-gl.js" -o "$DEST/maplibre-gl.js"
curl -sfL "https://unpkg.com/maplibre-gl@${VERSION}/dist/maplibre-gl.css" -o "$DEST/maplibre-gl.css"
curl -sfL "https://unpkg.com/maplibre-gl@${VERSION}/dist/maplibre-gl.js.map" -o "$DEST/maplibre-gl.js.map"

echo "==> Done! MapLibre GL v${VERSION} files are in $DEST/"
echo "    The demo page at http://<server-ip>:8080/demo/ now loads MapLibre from here (no CDN)."
