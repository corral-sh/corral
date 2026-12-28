package migrate

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, p, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func home(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("LOOSEBOX_HOME", "")
	t.Setenv("CORRAL_HOME", "")
	return h
}

func TestHomeCopiesOnlyOurFiles(t *testing.T) {
	h := home(t)
	old := filepath.Join(h, ".corral")
	write(t, filepath.Join(old, "config.toml"), "cpus = 2\n", 0o600)
	write(t, filepath.Join(old, "projects", "a-123456.toml"), "network = \"broker\"\n", 0o600)
	write(t, filepath.Join(old, "agents", "claude", "sub", "login.json"), "secret", 0o600)
	if err := os.Symlink("sub/login.json", filepath.Join(old, "agents", "claude", "link")); err != nil {
		t.Fatal(err)
	}
	// Boxes, and files of the unrelated product that shares the directory.
	for _, f := range []string{"config.json", "bin/corral", "runtimes/node/x", "agents/other/x", "lima/box/disk", "boxes/box.json", "logs/x"} {
		write(t, filepath.Join(old, f), "x", 0o600)
	}
	// `loosebox version` may have run first and left empty directories.
	if err := os.MkdirAll(filepath.Join(h, ".loosebox", "lima"), 0o700); err != nil {
		t.Fatal(err)
	}
	r, err := Home([]string{"claude", "codex"})
	if err != nil || r == nil {
		t.Fatalf("%+v %v", r, err)
	}
	if want := []string{"config.toml", "projects/a-123456.toml", "agents/claude"}; !reflect.DeepEqual(r.Items, want) {
		t.Errorf("items %v", r.Items)
	}
	var got []string
	_ = filepath.WalkDir(r.To, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			rel, _ := filepath.Rel(r.To, p)
			got = append(got, rel)
		}
		return nil
	})
	if want := []string{"agents/claude/link", "agents/claude/sub/login.json", "config.toml", "projects/a-123456.toml"}; !reflect.DeepEqual(got, want) {
		t.Errorf("copied %v", got)
	}
	if fi, err := os.Stat(filepath.Join(r.To, "agents/claude/sub/login.json")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("login mode %v %v", fi, err)
	}
	if fi, _ := os.Stat(r.To); fi.Mode().Perm() != 0o700 {
		t.Errorf("home mode %v", fi.Mode())
	}
	if b, err := os.ReadFile(filepath.Join(old, "agents/claude/sub/login.json")); err != nil || string(b) != "secret" {
		t.Error("the old home must stay as it was")
	}
	if left, _ := filepath.Glob(filepath.Join(h, ".loosebox-migrating-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if r, err := Home([]string{"claude"}); r != nil || err != nil {
		t.Errorf("second run must do nothing: %+v %v", r, err)
	}
}

func TestHomeLeavesTheOtherProductAlone(t *testing.T) {
	h := home(t)
	write(t, filepath.Join(h, ".corral", "config.json"), "{}", 0o600)
	if r, err := Home([]string{"claude"}); r != nil || err != nil {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := os.Stat(filepath.Join(h, ".loosebox")); err == nil {
		t.Error("nothing to migrate must create nothing")
	}
}

func TestHomeRespectsOverrides(t *testing.T) {
	h := home(t)
	custom := filepath.Join(h, "custom")
	write(t, filepath.Join(custom, "config.toml"), "cpus = 2\n", 0o600)
	t.Setenv("CORRAL_HOME", custom)
	t.Setenv("LOOSEBOX_HOME", filepath.Join(h, "x"))
	if r, err := Home(nil); r != nil || err != nil {
		t.Errorf("LOOSEBOX_HOME set: %+v %v", r, err)
	}
	t.Setenv("LOOSEBOX_HOME", "")
	if r, err := Home(nil); err != nil || r == nil || r.From != custom {
		t.Errorf("CORRAL_HOME is the source: %+v %v", r, err)
	}
}

func TestEnv(t *testing.T) {
	t.Setenv("CORRAL_PLAIN", "1")
	t.Setenv("LOOSEBOX_PLAIN", "") // registers the restore
	_ = os.Unsetenv("LOOSEBOX_PLAIN")
	t.Setenv("CORRAL_VERBOSE", "1")
	t.Setenv("LOOSEBOX_VERBOSE", "0")
	if got := Env(); !reflect.DeepEqual(got, []string{"CORRAL_PLAIN"}) {
		t.Errorf("used %v", got)
	}
	if os.Getenv("LOOSEBOX_PLAIN") != "1" || os.Getenv("LOOSEBOX_VERBOSE") != "0" {
		t.Error("old applies only where the new name is unset")
	}
}
