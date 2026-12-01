# maps-serve

Offline-first PMTiles vector tile server for MapLibre GL JS and ADS-B (tar1090) applications.

Serves vector tiles from a local `.pmtiles` archive along with fonts, sprites, and a ready-made MapLibre style — no internet connection needed once assets are downloaded.

## Quick Start

```bash
# 1. Fonts (needs internet, once). The style uses "Open Sans Regular"; without it the
#    map can render blank. The script fetches all 256 glyph ranges (~1.4 MB) from
#    fonts.openmaptiles.org. Or copy ready-made glyph folders into assets/fonts/ yourself.
./scripts/download_assets.sh

# 2. MapLibre JS/CSS for offline use (optional; the demo falls back to a CDN):
./scripts/download_maplibre.sh

# 3. Build and run (the PMTiles file defaults to maps-asset/indonesia-260917.pmtiles)
go build -o maps-serve ./cmd/maps-serve
./maps-serve -listen :8080

# 4. Open the demo page from any PC on the network:
#    http://<server-ip>:8080/demo/
```

The demo page is served by `maps-serve` itself, so it needs no address to edit and no
copied files. It shows a log panel (style sources, tile URL, a test tile status, map errors).

## Endpoints

| Path | Description |
|------|-------------|
| `GET /healthz` | Health check |
| `GET /demo/` | Demo page (from `-demo-dir`) |
| `GET /style/openmaptiles.json` | MapLibre style; `__BASE__` is replaced by the request's scheme+host, `Cache-Control: no-cache` |
| `GET /vtiles/{z}/{x}/{y}.mvt` | Vector tiles (MVT, gzip). `.pbf` also accepted |
| `GET /indonesia-260917/{z}/{x}/{y}.mvt` | Same tiles under the archive name |
| `GET /indonesia-260917.json` | TileJSON |
| `GET /fonts/{fontstack}/{range}.pbf` | Glyphs, from `assets/fonts/` |
| `GET /sprites/...` | Sprites, from `assets/sprites/` (the bundled style does not use sprites) |
| `GET /assets/...` | Anything under `assets/` (e.g. `maplibre-gl.js`) |

Tiles are sent with `Content-Encoding: gzip` and an ETag. Tiles with no data inside the zoom range return 204; zoom outside the archive's range returns 404.

## Configuration

All via CLI flags:

| Flag | Default | Description |
|------|---------|-------------|
| `-listen` | `:8080` | HTTP listen address |
| `-pmtiles` | `maps-asset/indonesia-260917.pmtiles` | Path to PMTiles archive |
| `-public-url` | `http://localhost:8080` | Public base URL (used in TileJSON) |
| `-cors-origin` | `*` | CORS allowed origin |
| `-cache-size` | `64` | In-memory cache size in MB |
| `-assets-dir` | `assets` | Directory with style/fonts/sprites |
| `-demo-dir` | `testdata` | Directory with the demo page, served at `/demo/` |

## MapLibre Usage

```javascript
const map = new maplibregl.Map({
  container: 'map',
  style: 'http://<server-ip>:8080/style/openmaptiles.json',
  center: [117.0, -2.5],
  zoom: 4
});
```

The server fills in absolute tile and glyph URLs using the host the client used to reach it,
so the same style works from `localhost`, a LAN IP, or behind a proxy that sets `X-Forwarded-Proto`.

## Using it from tar1090 (ADS-B map)

readsb has no web UI; the map you see is [tar1090](https://github.com/wiedehopf/tar1090), which
already bundles OpenLayers with vector-tile and `ol-mapbox-style` support. Append
[`integrations/tar1090/config-snippet.js`](integrations/tar1090/config-snippet.js) to tar1090's
`config.js` (set the address of this server in it). No tar1090 source file needs patching, and
tar1090's installer keeps `config.js` on update.

Notes: tar1090 and `maps-serve` must both be http or both https (a browser blocks http map data
on an https page). Labels in tar1090 use browser fonts, not the `.pbf` glyph files.

## Directory Structure

```
.
├── assets/
│   ├── fonts/          # glyph PBFs: fonts/<Font Name>/<start>-<end>.pbf
│   │   └── Open Sans Regular/
│   ├── sprites/        # optional; the bundled style does not use sprites
│   └── styles/
│       └── openmaptiles.json
├── cmd/
│   ├── inspect/        # PMTiles header inspector tool
│   └── maps-serve/     # Main server
├── deploy/
│   └── maps-serve.service  # systemd unit
├── maps-asset/
│   └── indonesia-260917.pmtiles
├── scripts/
│   └── download_assets.sh   # Downloads fonts and sprites
├── go.mod
└── go.sum
```

## Systemd Deployment

```bash
go build -o /opt/maps-serve/maps-serve ./cmd/maps-serve
cp -r assets maps-asset /opt/maps-serve/
cp deploy/maps-serve.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now maps-serve
```

## PMTiles File

The server expects an OpenMapTiles v3.x schema PMTiles file. The included file covers Indonesia (zoom 0–14). To generate a different region:

```bash
# Using planetiler (https://github.com/onthegomap/planetiler)
wget https://download.geofabrik.de/asia/indonesia-latest.osm.pbf
java -jar planetiler.jar --osm-path=indonesia-latest.osm.pbf --output=indonesia.pmtiles
```

## Offline Checklist

- [x] PMTiles file is local
- [x] Fonts are downloaded to `assets/fonts/`
- [x] Style JSON has no external URLs
- [x] MapLibre GL JS is self-hosted (bundle in your app)
- [x] CORS is configured for cross-origin access

## Inspecting the PMTiles archive

```bash
go run ./cmd/inspect maps-asset/indonesia-260917.pmtiles
```

## License

MIT


# Deploy maps-serve

## On the server

```sh
# 1. Build & copy binary + assets
GOOS=linux GOARCH=amd64 go build -o maps-serve ./cmd/maps-serve
scp maps-serve root@<server>:/opt/maps-serve/
scp -r assets maps-asset testdata root@<server>:/opt/maps-serve/
scp scripts/download_assets.sh scripts/download_maplibre.sh root@<server>:/opt/maps-serve/

# 2. SSH in, download fonts + MapLibre (needs internet, once)
ssh root@<server>
cd /opt/maps-serve
./download_assets.sh      # fixes font 404
./download_maplibre.sh    # fixes "local copy missing"

# 3. Start
./maps-serve -listen :3001 -public-url http://<server-ip>:3001


http://<server-ip>:3001/demo/


####
# 1. Copy the service file
sudo cp deploy/maps-serve.service /etc/systemd/system/

# 2. Fix ownership (service runs as www-data)
sudo chown -R www-data:www-data /opt/maps-serve

# 3. Enable autostart & start now
sudo systemctl daemon-reload
sudo systemctl enable --now maps-serve

# 4. Verify
sudo systemctl status maps-serve
