package lima

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Lima without Homebrew (#101): Loosebox downloads the Lima release it is
// tested with, checks the tarball against that release's SHA256SUMS and
// unpacks it into a directory it owns (paths.LimaInstallDir). New finds it
// there; LimaAutoUpdate keeps it at TestedVersion.

// ReleaseBaseURL is where Lima's release assets are downloaded from.
var ReleaseBaseURL = "https://github.com/lima-vm/lima/releases/download"

// maxLimaTarball caps the download (2.3.0 is ~50 MB).
const maxLimaTarball = 500 << 20

// ReleaseAsset names Lima's tarball for a platform.
func ReleaseAsset(version, goos, goarch string) (string, error) {
	osName := map[string]string{"darwin": "Darwin", "linux": "Linux"}[goos]
	arch := map[string]string{"amd64": "x86_64", "arm64": "arm64"}[goarch]
	if goos == "linux" && goarch == "arm64" {
		arch = "aarch64"
	}
	if osName == "" || arch == "" {
		return "", fmt.Errorf("no Lima release for %s/%s", goos, goarch)
	}
	return "lima-" + version + "-" + osName + "-" + arch + ".tar.gz", nil
}

// InstallRelease downloads Lima version for goos/goarch, verifies it and
// unpacks it to dest, replacing what was there only once the new tree is
// complete. It returns the path of the installed limactl.
func InstallRelease(ctx context.Context, hc *http.Client, version, goos, goarch, dest string, progress Progress) (string, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Minute}
	}
	asset, err := ReleaseAsset(version, goos, goarch)
	if err != nil {
		return "", err
	}
	base := ReleaseBaseURL + "/v" + version + "/"
	report(progress, "downloading "+asset)
	sums, err := download(ctx, hc, base+"SHA256SUMS", 1<<20)
	if err != nil {
		return "", err
	}
	want, err := sha256For(sums, asset)
	if err != nil {
		return "", err
	}
	tgz, err := download(ctx, hc, base+asset, maxLimaTarball)
	if err != nil {
		return "", err
	}
	got := sha256.Sum256(tgz)
	if hex.EncodeToString(got[:]) != want {
		return "", fmt.Errorf("%s: SHA-256 does not match Lima's SHA256SUMS — refusing to install", asset)
	}
	report(progress, "checksum verified; unpacking")
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return "", err
	}
	staging := dest + ".new"
	_ = os.RemoveAll(staging)
	if err := untar(tgz, staging); err != nil {
		_ = os.RemoveAll(staging)
		return "", fmt.Errorf("unpack %s: %w", asset, err)
	}
	limactl := filepath.Join(staging, "bin", "limactl")
	if fi, err := os.Stat(limactl); err != nil || !fi.Mode().IsRegular() {
		_ = os.RemoveAll(staging)
		return "", fmt.Errorf("%s has no bin/limactl", asset)
	}
	old := dest + ".old"
	_ = os.RemoveAll(old)
	if err := os.Rename(dest, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = os.RemoveAll(staging)
		return "", err
	}
	if err := os.Rename(staging, dest); err != nil {
		_ = os.Rename(old, dest)
		return "", err
	}
	_ = os.RemoveAll(old)
	return filepath.Join(dest, "bin", "limactl"), nil
}

func download(ctx context.Context, hc *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req) //nolint:gosec // Lima's own release URLs
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("GET %s: larger than %d MB", url, limit>>20)
	}
	return data, nil
}

func sha256For(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS does not list %s", name)
}

// untar unpacks a .tar.gz into dest. Only directories, regular files and
// symlinks that stay inside dest are accepted; anything else, or a path
// escaping dest, fails the whole install.
func untar(tgz []byte, dest string) error {
	zr, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	root := filepath.Clean(dest)
	inside := func(p string) bool { return p == root || strings.HasPrefix(p, root+string(filepath.Separator)) }
	if err := os.MkdirAll(root, 0o755); err != nil { //nolint:gosec // a program tree: readable
		return err
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.Clean("/"+h.Name)) //nolint:gosec // confined below
		if !inside(target) {
			return fmt.Errorf("%s escapes the install directory", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil { //nolint:gosec // a program tree
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //nolint:gosec // a program tree
				return err
			}
			mode := os.FileMode(0o644)
			if h.FileInfo().Mode()&0o111 != 0 {
				mode = 0o755
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode) //nolint:gosec // confined above
			if err != nil {
				return err
			}
			_, err = io.Copy(f, io.LimitReader(tr, maxLimaTarball)) //nolint:gosec // bounded
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			if filepath.IsAbs(h.Linkname) || !inside(filepath.Join(filepath.Dir(target), h.Linkname)) { //nolint:gosec // this is the traversal check
				return fmt.Errorf("symlink %s → %s leaves the install directory", h.Name, h.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //nolint:gosec // a program tree
				return err
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: unsupported entry type %q", h.Name, h.Typeflag)
		}
	}
}
