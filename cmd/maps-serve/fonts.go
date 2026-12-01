package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

var (
	textFontRe = regexp.MustCompile(`"text-font"\s*:\s*\[([^\]]*)\]`)
	quotedRe   = regexp.MustCompile(`"([^"]+)"`)
)

// missingFonts returns the font stacks named by "text-font" in the styles under
// assetsDir/styles that have no glyph files under assetsDir/fonts.
//
// A style that needs a font the server cannot supply fails quietly: the glyph
// request returns 404 and MapLibre can leave tiles that contain labels blank.
func missingFonts(assetsDir string) []string {
	files, _ := filepath.Glob(filepath.Join(assetsDir, "styles", "*.json"))
	seen := map[string]bool{}
	var missing []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, m := range textFontRe.FindAllSubmatch(b, -1) {
			for _, q := range quotedRe.FindAllSubmatch(m[1], -1) {
				name := string(q[1])
				if seen[name] {
					continue
				}
				seen[name] = true
				if _, err := os.Stat(filepath.Join(assetsDir, "fonts", name, "0-255.pbf")); err != nil {
					missing = append(missing, name)
				}
			}
		}
	}
	sort.Strings(missing)
	return missing
}
