package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A Homebrew upgrade refreshes the taps first: Homebrew's own auto-update runs
// at most once a day, so a release pushed since then would read as
// "already installed".
func TestBrewUpgradeUpdatesFirst(t *testing.T) {
	if len(brewUpgradeSteps) != 2 {
		t.Fatalf("steps: %v", brewUpgradeSteps)
	}
	if !slices.Equal(brewUpgradeSteps[0], []string{"brew", "update"}) {
		t.Errorf("first step must be brew update, got %v", brewUpgradeSteps[0])
	}
	if !slices.Contains(brewUpgradeSteps[1], "corral-sh/tap/corral") {
		t.Errorf("upgrade must name the fully qualified formula (bare corral is a different formula): %v", brewUpgradeSteps[1])
	}
}

func TestInstallKind(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "ck")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("CORRAL_HOME", home)

	if k, _ := installKind("/opt/homebrew/Cellar/corral/0.11.0/bin/corral"); k != installBrew {
		t.Errorf("a keg is a Homebrew install: %s", k)
	}
	if k, _ := installKind("/home/u/.local/bin/corral"); k != installBinary {
		t.Errorf("no install.json: a release binary, got %s", k)
	}
	src := t.TempDir()
	data := `{"source":"` + src + `"}`
	if err := os.WriteFile(filepath.Join(home, "install.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if k, s := installKind("/usr/local/bin/corral"); k != installSource || s != src {
		t.Errorf("install.json names a checkout: %s %s", k, s)
	}
	if k, _ := installKind("/home/linuxbrew/.linuxbrew/Cellar/corral/0.11.0/bin/corral"); k != installBrew {
		t.Errorf("Homebrew on Linux has a Cellar too: %s", k)
	}
}
