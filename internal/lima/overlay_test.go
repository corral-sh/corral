package lima

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// fakeQemuImg stands in for qemu-img: info answers from images, create
// writes an overlay file and records its backing.
func fakeQemuImg(t *testing.T, images map[string]diskInfo, failCreate bool) {
	t.Helper()
	old := qemuImg
	t.Cleanup(func() { qemuImg = old })
	qemuImg = func(_ context.Context, args ...string) ([]byte, error) {
		path := args[len(args)-1]
		switch args[0] {
		case "info":
			d, ok := images[filepath.Clean(path)]
			if !ok {
				return nil, errors.New("qemu-img info: no such image " + path)
			}
			return json.Marshal(d)
		case "create":
			if failCreate {
				return nil, errors.New("qemu-img create: boom")
			}
			var base, format string
			for i, a := range args {
				switch a {
				case "-b":
					base = args[i+1]
				case "-F":
					format = args[i+1]
				}
			}
			images[filepath.Clean(path)] = diskInfo{Format: "qcow2", BackingFilename: base}
			delete(images, filepath.Clean(base))
			images[filepath.Clean(base)] = diskInfo{Format: format}
			return nil, os.WriteFile(path, []byte("overlay"), 0o600)
		}
		return nil, errors.New("unexpected qemu-img " + args[0])
	}
}

func newInstance(t *testing.T, home, name, content string) string {
	t.Helper()
	dir := filepath.Join(home, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(dir, "disk")
	if err := os.WriteFile(disk, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return disk
}

func TestFreezeDisk(t *testing.T) {
	home, bases := t.TempDir(), t.TempDir()
	c := &Client{LimaHome: home}
	disk := newInstance(t, home, "loosebox-golden-abc", "golden bytes")
	images := map[string]diskInfo{disk: {Format: "qcow2"}}
	fakeQemuImg(t, images, false)

	ok, err := c.FreezeDisk(context.Background(), "loosebox-golden-abc", bases)
	if err != nil || !ok {
		t.Fatalf("first freeze: %v %v", ok, err)
	}
	if got, _ := os.ReadFile(disk); string(got) != "overlay" {
		t.Errorf("disk must now be the overlay, got %q", got)
	}
	base := images[disk].BackingFilename
	if filepath.Dir(base) != bases || filepath.Ext(base) != ".qcow2" {
		t.Errorf("base %q must be a .qcow2 in %s", base, bases)
	}
	if got, _ := os.ReadFile(base); string(got) != "golden bytes" {
		t.Errorf("base must hold the golden's disk, got %q", got)
	}
	if fi, _ := os.Stat(base); fi.Mode().Perm()&0o222 != 0 {
		t.Errorf("base must be read-only: %v", fi.Mode())
	}
	if b, err := DiskBacking(context.Background(), disk); err != nil || b != base {
		t.Errorf("DiskBacking = %q %v", b, err)
	}

	if ok, err := c.FreezeDisk(context.Background(), "loosebox-golden-abc", bases); err != nil || ok {
		t.Errorf("an overlay must not be frozen again: %v %v", ok, err)
	}
	if ok, err := c.FreezeDisk(context.Background(), "missing", bases); err != nil || ok {
		t.Errorf("no disk is nothing to do: %v %v", ok, err)
	}
}

func TestFreezeDiskRestoresOnFailure(t *testing.T) {
	home, bases := t.TempDir(), t.TempDir()
	c := &Client{LimaHome: home}
	disk := newInstance(t, home, "g", "golden bytes")
	fakeQemuImg(t, map[string]diskInfo{disk: {Format: "raw"}}, true)
	if ok, err := c.FreezeDisk(context.Background(), "g", bases); err == nil || ok {
		t.Fatalf("a failed create must fail the freeze: %v %v", ok, err)
	}
	if got, _ := os.ReadFile(disk); string(got) != "golden bytes" {
		t.Errorf("the original disk must be back in place, got %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(bases, "*")); len(left) != 0 {
		t.Errorf("no base may be left behind: %v", left)
	}
}

func TestFreezeDiskRefusesUnknownFormat(t *testing.T) {
	home, bases := t.TempDir(), t.TempDir()
	disk := newInstance(t, home, "g", "x")
	fakeQemuImg(t, map[string]diskInfo{disk: {Format: "vmdk"}}, false)
	if _, err := (&Client{LimaHome: home}).FreezeDisk(context.Background(), "g", bases); err == nil {
		t.Error("only qcow2 and raw disks may be frozen")
	}
	if got, _ := os.ReadFile(disk); string(got) != "x" {
		t.Error("the disk must be untouched")
	}
}

func TestSweepBases(t *testing.T) {
	home, bases := t.TempDir(), t.TempDir()
	c := &Client{LimaHome: home}
	used := filepath.Join(bases, "g1-1.qcow2")
	snapOnly := filepath.Join(bases, "g2-1.qcow2")
	unused := filepath.Join(bases, "g3-1.raw")
	for _, b := range []string{used, snapOnly, unused, filepath.Join(bases, ".lock")} {
		if err := os.WriteFile(b, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	box := newInstance(t, home, "box-a", "")
	plain := newInstance(t, home, "box-b", "")
	snap := filepath.Join(home, "box-b", "loosebox-snapshots", "s1", "disk")
	_ = os.MkdirAll(filepath.Dir(snap), 0o700)
	_ = os.WriteFile(snap, nil, 0o600)
	images := map[string]diskInfo{
		box:   {Format: "qcow2", BackingFilename: used},
		plain: {Format: "qcow2"},
		snap:  {Format: "qcow2", FullBacking: snapOnly},
	}
	fakeQemuImg(t, images, false)

	removed, err := c.SweepBases(context.Background(), bases)
	if err != nil || len(removed) != 1 || removed[0] != unused {
		t.Fatalf("only the unreferenced base goes: %v %v", removed, err)
	}
	for _, keep := range []string{used, snapOnly, filepath.Join(bases, ".lock")} {
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("%s must be kept: %v", keep, err)
		}
	}

	// A disk that cannot be inspected stops the sweep: nothing is removed.
	delete(images, snap)
	_ = os.Remove(box)
	if removed, err := c.SweepBases(context.Background(), bases); err == nil || len(removed) != 0 {
		t.Errorf("an uninspectable disk must stop the sweep: %v %v", removed, err)
	}
	if _, err := os.Stat(used); err != nil {
		t.Error("nothing may be removed when the sweep stops")
	}
}

func TestLockBases(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "goldens")
	unlock, err := LockBases(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	unlockA, err := LockBases(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	unlockB, err := LockBases(dir, false)
	if err != nil {
		t.Fatal("shared locks must coexist:", err)
	}
	unlockA()
	unlockB()
}
