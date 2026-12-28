package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/loosebox/loosebox/internal/paths"
)

// Without a terminal, a destructive command must fail and name --yes instead
// of defaulting to "no" and exiting 0 having done nothing.
func TestConfirmDestructiveWithoutTerminal(t *testing.T) {
	old := canPrompt
	t.Cleanup(func() { canPrompt = old })
	canPrompt = func() bool { return false }

	ok, err := confirmDestructive(false, "Delete box x?", "loosebox delete x")
	if ok || err == nil {
		t.Fatalf("no terminal: want refusal with an error, got ok=%v err=%v", ok, err)
	}
	if !strings.Contains(err.Error(), "`loosebox delete x --yes`") {
		t.Errorf("error must name the command to re-run: %v", err)
	}

	ok, err = confirmDestructive(true, "Delete box x?", "loosebox delete x")
	if !ok || err != nil {
		t.Errorf("--yes must proceed without asking: ok=%v err=%v", ok, err)
	}
}

// The delete question names the per-box settings file only when one exists:
// it survives the delete, and a recreated box picks it up again.
func TestDeleteQuestionNamesKeptSettings(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "dq")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("LOOSEBOX_HOME", home)

	if q := deleteQuestion("demo-abc123", "/src/demo"); strings.Contains(q, "settings") {
		t.Errorf("no settings file, none named: %q", q)
	}
	f, err := paths.ProjectConfigFile("demo-abc123")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("agents = []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if q := deleteQuestion("demo-abc123", "/src/demo"); !strings.Contains(q, "demo-abc123.toml") {
		t.Errorf("settings file exists and is kept, so name it: %q", q)
	}
}
