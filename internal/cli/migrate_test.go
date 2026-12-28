package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCalledCorral(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "corral")
	if err := os.WriteFile(old, []byte("#!/bin/sh\n"), 0o755); err != nil { //nolint:gosec // must be executable for LookPath
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if p, ok := calledCorral("corral"); !ok || p != old {
		t.Errorf("from PATH: %q %v", p, ok)
	}
	if p, ok := calledCorral(old); !ok || p != old {
		t.Errorf("by path: %q %v", p, ok)
	}
	for _, a := range []string{"loosebox", "/x/loosebox", "/x/corral/loosebox"} {
		if _, ok := calledCorral(a); ok {
			t.Errorf("%s is not the old name", a)
		}
	}
}
