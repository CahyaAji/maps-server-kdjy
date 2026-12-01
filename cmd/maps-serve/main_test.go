package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/protomaps/go-pmtiles/pmtiles"
)

func TestRewritePbfToMvt(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/indonesia-260917/0/0/0.pbf", "/indonesia-260917/0/0/0.mvt"},
		{"/my-map/5/10/15.pbf", "/my-map/5/10/15.mvt"},
		{"/indonesia-260917/0/0/0.mvt", "/indonesia-260917/0/0/0.mvt"},
		{"/indonesia-260917.json", "/indonesia-260917.json"},
		{"/style/openmaptiles.json", "/style/openmaptiles.json"},
		{"/fonts/Noto Sans/0-255.pbf", "/fonts/Noto Sans/0-255.pbf"}, // 3 slashes: not a tile path
	}
	for _, tt := range tests {
		if got := rewritePbfToMvt(tt.in); got != tt.want {
			t.Errorf("rewritePbfToMvt(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestIsPathPrefix(t *testing.T) {
	if !isPathPrefix("/vtiles/0/0/0.mvt", "/vtiles/") {
		t.Error("expected prefix match")
	}
	if isPathPrefix("/vtiles", "/vtiles/") {
		t.Error("unexpected prefix match")
	}
}

func TestLoggingMiddleware(t *testing.T) {
	var buf bytes.Buffer
	h := loggingMiddleware(log.New(&buf, "", 0))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 || buf.Len() == 0 {
		t.Errorf("code=%d log=%q", rec.Code, buf.String())
	}
}

// newTestServer starts the real handler against the real archive in maps-asset/.
func newTestServer(t *testing.T, assetsDir string) *httptest.Server {
	t.Helper()
	archive, _ := filepath.Abs(filepath.Join("..", "..", "maps-asset", "indonesia-260917.pmtiles"))
	if _, err := os.Stat(archive); err != nil {
		t.Skipf("archive not found: %v", err)
	}
	key := strings.TrimSuffix(filepath.Base(archive), ".pmtiles")
	logger := log.New(io.Discard, "", 0)

	pm, err := pmtiles.NewServerWithBucket(pmtiles.NewFileBucket(filepath.Dir(archive)), key, logger, 64, "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	pm.Start()

	h := buildHandler(pm, key, assetsDir, filepath.Join("..", "..", "testdata"), "*", logger)
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts
}

// A client that does NOT transparently decompress, so Content-Encoding stays visible.
var rawClient = &http.Client{Transport: &http.Transport{DisableCompression: true}}

func get(t *testing.T, url string) (*http.Response, []byte) {
	t.Helper()
	resp, err := rawClient.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, body
}

func TestTiles(t *testing.T) {
	ts := newTestServer(t, filepath.Join("..", "..", "assets"))

	// 4/13/8 is the tile over central Indonesia, so it must exist and be non-trivial.
	paths := []string{
		"/vtiles/0/0/0.mvt",            // the path the style uses
		"/vtiles/4/13/8.mvt",           // the path the style uses, real region
		"/vtiles/4/13/8.pbf",           // .pbf alias
		"/indonesia-260917/0/0/0.mvt",  // archive-name path
		"/indonesia-260917/4/13/8.pbf", // archive-name path with .pbf
	}
	for _, p := range paths {
		resp, body := get(t, ts.URL+p)
		if resp.StatusCode != 200 {
			t.Errorf("%s: status %d body %q", p, resp.StatusCode, body)
			continue
		}
		if len(body) == 0 {
			t.Errorf("%s: empty body", p)
		}
		if ce := resp.Header.Get("Content-Encoding"); ce != "gzip" {
			t.Errorf("%s: Content-Encoding = %q, want gzip (the archive stores gzip tiles)", p, ce)
		}
	}

	// Outside the archive's zoom range.
	if resp, _ := get(t, ts.URL+"/vtiles/99/0/0.mvt"); resp.StatusCode != 404 {
		t.Errorf("zoom 99: status %d, want 404", resp.StatusCode)
	}
}

func TestTileJSONAndUnknown(t *testing.T) {
	ts := newTestServer(t, filepath.Join("..", "..", "assets"))

	resp, body := get(t, ts.URL+"/indonesia-260917.json")
	if resp.StatusCode != 200 {
		t.Fatalf("tilejson status %d", resp.StatusCode)
	}
	var tj map[string]any
	if err := json.Unmarshal(body, &tj); err != nil || tj["tiles"] == nil {
		t.Errorf("bad tilejson: err=%v body=%s", err, body)
	}

	if resp, _ := get(t, ts.URL+"/nonexistent"); resp.StatusCode != 404 {
		t.Errorf("unknown path: status %d, want 404", resp.StatusCode)
	}
	if resp, _ := get(t, ts.URL+"/healthz"); resp.StatusCode != 200 {
		t.Errorf("healthz: status %d", resp.StatusCode)
	}
}

func TestStyle(t *testing.T) {
	ts := newTestServer(t, filepath.Join("..", "..", "assets"))

	resp, body := get(t, ts.URL+"/style/openmaptiles.json")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	// A cached style is what made a stale style stick in the browser.
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	if bytes.Contains(body, []byte("__BASE__")) {
		t.Error("__BASE__ placeholder was not substituted")
	}

	var style struct {
		Sprite  *string `json:"sprite"`
		Glyphs  string  `json:"glyphs"`
		Sources map[string]struct {
			Tiles []string `json:"tiles"`
		} `json:"sources"`
		Layers []struct {
			Source string `json:"source"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(body, &style); err != nil {
		t.Fatal(err)
	}
	src, ok := style.Sources["vector-osm"]
	if !ok || len(src.Tiles) != 1 {
		t.Fatalf("sources = %+v, want a vector-osm source with one tile URL", style.Sources)
	}
	if want := ts.URL + "/vtiles/{z}/{x}/{y}.mvt"; src.Tiles[0] != want {
		t.Errorf("tiles[0] = %q, want %q", src.Tiles[0], want)
	}
	if !strings.HasPrefix(style.Glyphs, ts.URL+"/fonts/") {
		t.Errorf("glyphs = %q, want absolute URL under %s/fonts/", style.Glyphs, ts.URL)
	}
	// Any non-empty sprite makes MapLibre request sprite.json/png, which would 404.
	if style.Sprite != nil && *style.Sprite != "" {
		t.Errorf("sprite = %q, want empty or absent", *style.Sprite)
	}
	// Every layer must reference a source that exists.
	for i, l := range style.Layers {
		if l.Source == "" {
			continue // background layer
		}
		if _, ok := style.Sources[l.Source]; !ok {
			t.Errorf("layer %d references unknown source %q", i, l.Source)
		}
	}

	if resp, _ := get(t, ts.URL+"/style/..%2Fsecret.json"); resp.StatusCode == 200 {
		t.Error("style path traversal was served")
	}
}

func TestStaticRoutes(t *testing.T) {
	assets := t.TempDir()
	os.MkdirAll(filepath.Join(assets, "fonts", "Open Sans Regular"), 0o755)
	os.WriteFile(filepath.Join(assets, "fonts", "Open Sans Regular", "0-255.pbf"), []byte("glyphs"), 0o644)
	os.WriteFile(filepath.Join(assets, "maplibre-gl.js"), []byte("js"), 0o644)
	ts := newTestServer(t, assets)

	// The browser percent-encodes the space in the font stack name.
	if resp, body := get(t, ts.URL+"/fonts/Open%20Sans%20Regular/0-255.pbf"); resp.StatusCode != 200 || string(body) != "glyphs" {
		t.Errorf("font: status %d body %q", resp.StatusCode, body)
	}
	if resp, _ := get(t, ts.URL+"/assets/maplibre-gl.js"); resp.StatusCode != 200 {
		t.Errorf("assets js: status %d", resp.StatusCode)
	}
	resp, body := get(t, ts.URL+"/demo/")
	if resp.StatusCode != 200 || !bytes.Contains(body, []byte("maplibre")) {
		t.Errorf("demo page: status %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("demo Cache-Control = %q, want no-cache", cc)
	}
}

func TestCORS(t *testing.T) {
	ts := newTestServer(t, filepath.Join("..", "..", "assets"))

	req, _ := http.NewRequest("GET", ts.URL+"/vtiles/0/0/0.mvt", nil)
	req.Header.Set("Origin", "http://192.168.2.50:5173")
	resp, err := rawClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
	}
}
