// Package migrate carries a user over from Corral, this project's name until
// 0.12: settings and agent logins move to the new home once, and the old
// environment variables keep working. Boxes are not moved (their guest paths
// changed, so they need a rebuild anyway).
//
// ~/.corral may belong to an unrelated product that is also called Corral.
// Only the files Loosebox's predecessor wrote are read, by name, and nothing
// in that directory is ever changed or deleted.
package migrate

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	oldDir = ".corral"
	newDir = ".loosebox"
)

// envNames are the documented host-side variables, without their prefix.
var envNames = []string{"LIMACTL", "PLAIN", "VERBOSE"}

// Env applies CORRAL_<name> as LOOSEBOX_<name> where only the old one is set,
// and returns the old names it used. CORRAL_HOME is not among them: it names
// the old directory, which Home reads and never adopts.
func Env() []string {
	var used []string
	for _, n := range envNames {
		if _, set := os.LookupEnv("LOOSEBOX_" + n); set {
			continue
		}
		if v, set := os.LookupEnv("CORRAL_" + n); set {
			if os.Setenv("LOOSEBOX_"+n, v) == nil {
				used = append(used, "CORRAL_"+n)
			}
		}
	}
	return used
}

// Result says what Home copied.
type Result struct {
	From, To string
	Items    []string // relative to both directories, e.g. "agents/claude"
}

// Home copies settings and the named agents' state from the old home to the
// new one. It does nothing (nil Result) when the new home is in use, when
// LOOSEBOX_HOME points elsewhere, or when there is nothing of ours to copy.
// The copy is built next to the new home and renamed into place, so an
// interrupted run leaves nothing half-migrated.
func Home(agents []string) (*Result, error) {
	if os.Getenv("LOOSEBOX_HOME") != "" {
		return nil, nil
	}
	uh, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user home: %w", err)
	}
	to := filepath.Join(uh, newDir)
	if used, err := inUse(to); used || err != nil {
		return nil, err
	}
	from := os.Getenv("CORRAL_HOME")
	if from == "" {
		from = filepath.Join(uh, oldDir)
	}
	items, err := ours(from, agents)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	tmp, err := os.MkdirTemp(uh, newDir+"-migrating-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for _, it := range items {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(tmp, it)), 0o700); err != nil {
			return nil, err
		}
		if err := copyTree(filepath.Join(from, it), filepath.Join(tmp, it)); err != nil {
			return nil, fmt.Errorf("copy %s: %w", filepath.Join(from, it), err)
		}
	}
	removeEmptyDirs(to)
	if err := os.Rename(tmp, to); err != nil {
		if _, serr := os.Lstat(to); serr == nil {
			return nil, nil // another loosebox process finished first
		}
		return nil, err
	}
	return &Result{From: from, To: to, Items: items}, nil
}

// inUse reports whether dir holds anything but empty directories. Commands
// that only look (version) may have created those before the first real run.
func inUse(dir string) (bool, error) {
	used := false
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			used = true
			return fs.SkipAll
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return used, err
}

// removeEmptyDirs clears what inUse called unused. os.Remove refuses a
// directory with content, so a file that appeared meanwhile is safe.
func removeEmptyDirs(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() {
			removeEmptyDirs(filepath.Join(dir, e.Name()))
		}
	}
	_ = os.Remove(dir)
}

// ours lists what exists in the old home that this tool wrote.
func ours(from string, agents []string) ([]string, error) {
	var items []string
	if fi, err := os.Lstat(filepath.Join(from, "config.toml")); err == nil && fi.Mode().IsRegular() { //nolint:gosec // the user's own old home
		items = append(items, "config.toml")
	}
	files, err := filepath.Glob(filepath.Join(from, "projects", "*.toml"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if fi, err := os.Lstat(f); err == nil && fi.Mode().IsRegular() { //nolint:gosec // the user's own old home
			items = append(items, filepath.Join("projects", filepath.Base(f)))
		}
	}
	for _, a := range agents {
		entries, err := os.ReadDir(filepath.Join(from, "agents", a))
		if errors.Is(err, fs.ErrNotExist) || (err == nil && len(entries) == 0) {
			continue
		}
		if err != nil {
			return nil, err
		}
		items = append(items, filepath.Join("agents", a))
	}
	return items, nil
}

// copyTree copies files, directories and symlinks (as links), keeping
// permissions. Sockets and other special files are skipped.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error { //nolint:gosec // the user's own old home
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		fi, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, fi.Mode().Perm()|0o700)
		case fi.Mode()&fs.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target) //nolint:gosec // target is inside the private directory Home just created
		case fi.Mode().IsRegular():
			return copyFile(p, target, fi)
		}
		return nil
	})
}

func copyFile(src, dst string, fi fs.FileInfo) error {
	in, err := os.Open(src) //nolint:gosec // a file under the user's own old home
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fi.Mode().Perm()) //nolint:gosec // inside the directory Home just created
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chtimes(dst, fi.ModTime(), fi.ModTime())
}
