package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOrigin(t *testing.T) {
	orig, copied := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(orig, "app"), 0o755)
	os.WriteFile(filepath.Join(orig, "app", "globals.css"), nil, 0o644)
	c := Config{SourceOrigin: orig, SourceCopy: copied}
	if got := c.Origin(filepath.Join(copied, "app", "globals.css")); got != filepath.Join(orig, "app", "globals.css") {
		t.Errorf("a file of the copy: %s", got)
	}
	if got := c.Origin(filepath.Join(copied, "app")); got != filepath.Join(orig, "app") {
		t.Errorf("a directory of the copy: %s", got)
	}
	// Not in the original, or not of the copy: as it is.
	for _, p := range []string{filepath.Join(copied, "gode_prelude.ts"), "/elsewhere/x.css"} {
		if got := c.Origin(p); got != p {
			t.Errorf("%s: %s", p, got)
		}
	}
	if got := (Config{}).Origin("/a/b"); got != "/a/b" {
		t.Errorf("no copy: %s", got)
	}
}
