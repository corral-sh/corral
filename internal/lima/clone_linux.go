//go:build linux

package lima

import (
	"os"

	"golang.org/x/sys/unix"
)

// cloneFile makes a reflink (copy-on-write) copy where the filesystem
// supports FICLONE (btrfs, XFS); elsewhere, ext4 included, a full copy.
func cloneFile(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // paths inside our LIMA_HOME
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, fi.Mode().Perm()) //nolint:gosec // as above
	if err != nil {
		return err
	}
	if err := unix.IoctlFileClone(int(out.Fd()), int(in.Fd())); err == nil { //nolint:gosec // fds fit an int
		return out.Close()
	}
	_ = out.Close()
	return copyFile(src, dst)
}
