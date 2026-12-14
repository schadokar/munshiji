package main

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/web"
)

// T-34.2 and T-34.3: the sketch theme is gone from CSS, JS and templates.
func TestNoSketchTheme(t *testing.T) {
	banned := []string{"JetBrains", "#f4ebe0", "#f9f2e8", "#efe4d5", "#fffaf3", "#1d1b18"}
	err := fs.WalkDir(web.FS, ".", func(path string, d fs.DirEntry, err error) error {
		isText := strings.HasSuffix(path, ".css") || strings.HasSuffix(path, ".html") ||
			(strings.HasSuffix(path, ".js") && !strings.Contains(path, "vendor/"))
		if err != nil || d.IsDir() || !isText {
			return err
		}
		b, err := fs.ReadFile(web.FS, path)
		for _, w := range banned {
			if strings.Contains(strings.ToLower(string(b)), strings.ToLower(w)) {
				t.Errorf("%s still contains %q", path, w)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
