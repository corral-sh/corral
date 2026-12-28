package lima

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Copy-on-write goldens for hosts without APFS clonefile (Linux, #78).
//
// `limactl clone` copies every file of the golden; on ext4 that is a full copy
// of its disk per box. So once a golden is built and stopped, its disk is
// moved out of the instance into a read-only base file and replaced with an
// empty qcow2 overlay backed by it. A clone then copies only that overlay,
// and every box's disk is a thin overlay on the same immutable base. Lima
// hands the disk to QEMU without a format, so QEMU follows the backing chain.
//
// Bases live outside LIMA_HOME (Lima walks instance directories) and are
// removed by SweepBases once no instance disk, or snapshot of one, backs
// onto them — deleting a golden never breaks the boxes cloned from it.

// diskInfo is the part of `qemu-img info --output=json` used here.
type diskInfo struct {
	Format          string `json:"format"`
	BackingFilename string `json:"backing-filename"`
	FullBacking     string `json:"full-backing-filename"`
}

func (d diskInfo) backing() string {
	if d.FullBacking != "" {
		return d.FullBacking
	}
	return d.BackingFilename
}

var qemuImg = func(ctx context.Context, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, "qemu-img", args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("qemu-img %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// inspectDisk reads a disk image's format and backing file. -U: the disk may
// be open by a running VM.
func inspectDisk(ctx context.Context, path string) (diskInfo, error) {
	out, err := qemuImg(ctx, "info", "-U", "--output=json", path)
	if err != nil {
		return diskInfo{}, err
	}
	var d diskInfo
	if err := json.Unmarshal(out, &d); err != nil {
		return diskInfo{}, fmt.Errorf("qemu-img info %s: %w", path, err)
	}
	return d, nil
}

// DiskBacking returns the backing file of a disk image ("" when it has none).
func DiskBacking(ctx context.Context, path string) (string, error) {
	d, err := inspectDisk(ctx, path)
	return d.backing(), err
}

// LockBases takes the lock that orders FreezeDisk and SweepBases (exclusive)
// against `limactl clone` of a golden (shared). The returned func releases it.
func LockBases(dir string, exclusive bool) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // our own directory
	if err != nil {
		return nil, err
	}
	how := unix.LOCK_SH
	if exclusive {
		how = unix.LOCK_EX
	}
	if err := unix.Flock(int(f.Fd()), how); err != nil { //nolint:gosec // fd fits an int
		_ = f.Close()
		return nil, err
	}
	return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN); _ = f.Close() }, nil //nolint:gosec // fd fits an int
}

// FreezeDisk turns a stopped instance's disk into an overlay on a new
// read-only base file in dir (see the package comment above). It reports
// false, with no error, when there is nothing to do: the disk is already an
// overlay, a symlink (an instance migrated from an older Lima layout), or
// missing. The caller holds LockBases(dir, true).
func (c *Client) FreezeDisk(ctx context.Context, name, dir string) (bool, error) {
	disk := filepath.Join(c.InstanceDir(name), "disk")
	fi, err := os.Lstat(disk)
	if err != nil || !fi.Mode().IsRegular() {
		return false, nil //nolint:nilerr // nothing to freeze
	}
	d, err := inspectDisk(ctx, disk)
	if err != nil {
		return false, err
	}
	if d.backing() != "" {
		return false, nil
	}
	if d.Format != "qcow2" && d.Format != "raw" {
		return false, fmt.Errorf("disk of %s is %q, expected qcow2 or raw", name, d.Format)
	}
	base := filepath.Join(dir, name+"-"+time.Now().UTC().Format("20060102T150405")+"."+d.Format)
	if err := os.Rename(disk, base); err != nil {
		return false, err // EXDEV (bases on another filesystem) included: clones stay full copies
	}
	if _, err := qemuImg(ctx, "create", "-q", "-f", "qcow2", "-F", d.Format, "-b", base, disk); err != nil {
		_ = os.Remove(disk)
		if rerr := os.Rename(base, disk); rerr != nil {
			return false, fmt.Errorf("%w; restoring the disk also failed (it is at %s): %w", err, base, rerr)
		}
		return false, err
	}
	_ = os.Chmod(base, 0o444) //nolint:gosec // read-only on purpose: every box's overlay reads it
	return true, nil
}

// SweepBases removes the base files in dir that no instance disk or
// snapshot disk under LIMA_HOME backs onto, and returns their paths. If any
// disk cannot be inspected nothing is removed: a base still in use must
// never go. The caller holds LockBases(dir, true).
func (c *Client) SweepBases(ctx context.Context, dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var bases []string
	for _, e := range entries {
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
			bases = append(bases, filepath.Join(dir, e.Name()))
		}
	}
	if len(bases) == 0 {
		return nil, nil
	}
	var disks []string
	for _, pattern := range []string{"*/disk", "*/loosebox-snapshots/*/disk"} {
		m, err := filepath.Glob(filepath.Join(c.LimaHome, pattern))
		if err != nil {
			return nil, err
		}
		disks = append(disks, m...)
	}
	used := map[string]bool{}
	for _, disk := range disks {
		fi, err := os.Lstat(disk)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		b, err := DiskBacking(ctx, disk)
		if err != nil {
			return nil, err
		}
		if b != "" {
			used[filepath.Clean(b)] = true
		}
	}
	var removed []string
	for _, b := range bases {
		if used[filepath.Clean(b)] {
			continue
		}
		if err := os.Remove(b); err != nil {
			return removed, err
		}
		removed = append(removed, b)
	}
	return removed, nil
}
