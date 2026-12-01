package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMissingFonts(t *testing.T) {
	assets := t.TempDir()
	os.MkdirAll(filepath.Join(assets, "styles"), 0o755)
	os.WriteFile(filepath.Join(assets, "styles", "s.json"), []byte(`{
		"layers": [
			{"layout": {"text-font": ["Open Sans Regular"]}},
			{"layout": {"text-font": ["Open Sans Regular", "Missing Bold"]}},
			{"layout": {"text-field": "x"}}
		]}`), 0o644)

	// No fonts at all: both stacks are reported once, sorted.
	want := []string{"Missing Bold", "Open Sans Regular"}
	if got := missingFonts(assets); !reflect.DeepEqual(got, want) {
		t.Errorf("no fonts: got %v, want %v", got, want)
	}

	// Provide one of them.
	os.MkdirAll(filepath.Join(assets, "fonts", "Open Sans Regular"), 0o755)
	os.WriteFile(filepath.Join(assets, "fonts", "Open Sans Regular", "0-255.pbf"), []byte("x"), 0o644)
	want = []string{"Missing Bold"}
	if got := missingFonts(assets); !reflect.DeepEqual(got, want) {
		t.Errorf("one font: got %v, want %v", got, want)
	}
}

func TestMissingFontsBundledStyle(t *testing.T) {
	// The style shipped in this repo must name fonts that missingFonts can see,
	// otherwise the startup warning would silently never fire.
	assets := filepath.Join("..", "..", "assets")
	b, err := os.ReadFile(filepath.Join(assets, "styles", "openmaptiles.json"))
	if err != nil {
		t.Skip(err)
	}
	if !textFontRe.Match(b) {
		t.Error("bundled style has no parsable text-font")
	}
}
