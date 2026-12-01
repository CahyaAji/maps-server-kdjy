package main

import (
	"bytes"
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/protomaps/go-pmtiles/pmtiles"
)

func main() {
	listen := flag.String("listen", ":3001", "listen address")
	pmtilesFile := flag.String("pmtiles", "maps-asset/indonesia-260917.pmtiles", "path to PMTiles archive")
	publicURL := flag.String("public-url", "http://localhost:3001", "public base URL for TileJSON")
	corsOrigin := flag.String("cors-origin", "*", "CORS allowed origin")
	cacheSize := flag.Int("cache-size", 64, "MB of cache")
	assetsDir := flag.String("assets-dir", "assets", "directory for static assets (fonts, sprites, styles)")
	demoDir := flag.String("demo-dir", "testdata", "directory with the demo page, served at /demo/")
	flag.Parse()

	logger := log.New(os.Stderr, "", log.LstdFlags)

	for _, name := range missingFonts(*assetsDir) {
		logger.Printf("WARNING: a style uses font %q but %s does not exist; label layers will fail and the map can render blank",
			name, filepath.Join(*assetsDir, "fonts", name, "0-255.pbf"))
	}

	absPath, err := filepath.Abs(*pmtilesFile)
	if err != nil {
		logger.Fatalf("bad pmtiles path: %v", err)
	}
	// The archive key (first URL segment) is the filename without ".pmtiles".
	key := strings.TrimSuffix(filepath.Base(absPath), ".pmtiles")

	pmServer, err := pmtiles.NewServerWithBucket(pmtiles.NewFileBucket(filepath.Dir(absPath)), key, logger, *cacheSize, *publicURL)
	if err != nil {
		logger.Fatalf("new server: %v", err)
	}
	pmServer.Start()

	handler := buildHandler(pmServer, key, *assetsDir, *demoDir, *corsOrigin, logger)

	srv := &http.Server{
		Addr:         *listen,
		Handler:      handler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Printf("listening on %s (archive %q)", *listen, key)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("listen: %v", err)
		}
	}()

	<-quit
	logger.Println("shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Fatalf("shutdown: %v", err)
	}
	logger.Println("stopped")
}

// buildHandler wires every route. main() and the tests both use it, so the
// tests exercise the real routing instead of a copy.
//
// Routes:
//
//	/healthz                       health check
//	/demo/                         demo page (from demoDir)
//	/style/{name}.json             style with __BASE__ replaced by the request host
//	/fonts/..., /sprites/...       glyphs and sprites (from assetsDir)
//	/assets/...                    anything else under assetsDir (e.g. maplibre-gl.js)
//	/vtiles/{z}/{x}/{y}.(mvt|pbf)  tiles from the archive
//	/{key}/{z}/{x}/{y}.(mvt|pbf)   same tiles under the archive name
//	/{key}.json                    TileJSON
func buildHandler(pmServer *pmtiles.Server, key, assetsDir, demoDir, corsOrigin string, logger *log.Logger) http.Handler {
	mux := http.NewServeMux()

	assets := http.FileServer(http.Dir(assetsDir))
	mux.Handle("/assets/", http.StripPrefix("/assets/", assets))
	mux.Handle("/fonts/", assets)
	mux.Handle("/sprites/", assets)

	mux.Handle("/demo/", noCache(http.StripPrefix("/demo/", http.FileServer(http.Dir(demoDir)))))

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	stylesDir := filepath.Join(assetsDir, "styles")
	mux.HandleFunc("/style/", func(w http.ResponseWriter, r *http.Request) {
		scheme := "http"
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			scheme = "https"
		}
		base := scheme + "://" + r.Host

		name := strings.TrimPrefix(r.URL.Path, "/style/")
		if !strings.HasSuffix(name, ".json") || strings.Contains(name, "..") || strings.Contains(name, "/") {
			http.NotFound(w, r)
			return
		}
		content, err := os.ReadFile(filepath.Join(stylesDir, name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		content = bytes.ReplaceAll(content, []byte("__BASE__"), []byte(base))

		w.Header().Set("Content-Type", "application/json")
		// The style embeds the request host, so a browser must never reuse a stale copy.
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(content)
	})

	// Everything the mux does not know about goes to the PMTiles server.
	tiles := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// /vtiles/{z}/{x}/{y}.mvt  ->  /{key}/{z}/{x}/{y}.mvt
		if isPathPrefix(path, "/vtiles/") {
			path = "/" + key + strings.TrimPrefix(path, "/vtiles")
		}
		// MapLibre users often write .pbf; go-pmtiles only accepts .mvt for MVT archives.
		path = rewritePbfToMvt(path)

		if path != r.URL.Path {
			r2 := r.Clone(r.Context())
			r2.URL.Path = path
			r = r2
		}
		pmServer.ServeHTTP(w, r)
	})

	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		tiles.ServeHTTP(w, r)
	})

	handler = pmtiles.NewCors(corsOrigin).Handler(handler)
	handler = loggingMiddleware(logger)(handler)
	return handler
}

// rewritePbfToMvt turns /{name}/{z}/{x}/{y}.pbf into /{name}/{z}/{x}/{y}.mvt.
// Paths that are not tile paths are returned unchanged.
func rewritePbfToMvt(path string) string {
	if !strings.HasSuffix(path, ".pbf") || strings.Count(path, "/") != 4 {
		return path
	}
	return strings.TrimSuffix(path, ".pbf") + ".mvt"
}

func isPathPrefix(path, prefix string) bool {
	return strings.HasPrefix(path, prefix)
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func loggingMiddleware(logger *log.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			next.ServeHTTP(w, r)
			logger.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
		})
	}
}
