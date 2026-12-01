# Offline Map Server (Go + PMTiles) for tar1090 and MapLibre apps

> **Scope update:** this project only contains the Go map server. The tar1090 and MapLibre client integrations will be done in other projects. The server only needs to expose standard endpoints, which those clients can consume, and set CORS correctly.

## Verdict
Feasible. A single Go binary can serve the vector tiles from a local `.pmtiles` file and also serve everything a vector map needs while offline: style, fonts (glyphs) and sprites.

## Architecture

```mermaid
flowchart LR
    PM[map.pmtiles] --> GO[Go map server]
    ASSETS[fonts and sprites and style templates] --> GO
    GO -->|tiles z/x/y.pbf| ML[MapLibre GL web app]
    GO -->|tiles z/x/y.pbf| T1090[tar1090 OpenLayers plus ol-mapbox-style]
    RS[readsb] --> T1090
```

## Offline pitfalls
1. Tiles are not enough. A MapLibre/Protomaps style needs `glyphs` (PBF fonts) and `sprite` assets. Both must be served locally, or labels and icons will not render.
2. The style JSON must point to local URLs only. No `https://` references to CDNs.
3. tar1090 uses OpenLayers, not MapLibre. Options:
   - **A (recommended):** add a vector tile layer to tar1090 using `ol.layer.VectorTile` and `ol.mapboxStyle.applyStyle`. Nothing needs bundling: tar1090's own OpenLayers build already includes both. Add the layer from tar1090's `config.js`; see `integrations/tar1090/config-snippet.js`.
   - **B (fallback):** have the Go server provide raster tiles. This needs server-side rendering, which is heavy, or a pre-rendered raster PMTiles.
4. The MapLibre JS/CSS for the second app must also be self-hosted or bundled, with no CDN.
5. CORS and mixed ports: either enable CORS in the Go server or put it behind the same reverse proxy as tar1090 (for example `/maps/`).

## Go server design
- Use `github.com/protomaps/go-pmtiles/pmtiles` as the library for reading the archive.
- Endpoints:
  - `GET /tiles/{z}/{x}/{y}.pbf` for vector tiles. Set `Content-Encoding: gzip` when the archive is gzip-compressed.
  - `GET /tiles.json` for TileJSON metadata, built from the PMTiles header.
  - `GET /style/{name}.json` for style JSON, with a base URL templated from the request host or a config value.
  - `GET /fonts/{fontstack}/{range}.pbf` for glyphs, served from a local directory.
  - `GET /sprites/{name}[@2x].(json|png)` for sprites.
  - `GET /healthz`.
- Config: flags or env vars for the PMTiles path, assets dir, listen address, public base URL and CORS origins.
- Add caching headers and the ability to embed assets with `embed.FS`, so the result is a single binary.
- Deployment: a systemd unit, plus an optional nginx/lighttpd reverse proxy snippet next to tar1090.

## Alternative shortcut
The official `pmtiles serve` CLI already serves tiles. A custom Go app is still worthwhile because you also need the style, font and sprite serving, and want a single binary. It can start as a thin wrapper around the library.
