package lima

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type entry struct {
	name, body, link string
	typ              byte
	mode             int64
}

func tarball(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Linkname: e.link, Size: int64(len(e.body))}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			_, _ = tw.Write([]byte(e.body))
		}
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

var goodTree = []entry{
	{name: "./", typ: tar.TypeDir, mode: 0o755},
	{name: "./bin/", typ: tar.TypeDir, mode: 0o755},
	{name: "./bin/limactl", typ: tar.TypeReg, mode: 0o755, body: "#!/bin/sh\necho limactl version 9.9.9\n"},
	{name: "./share/lima/templates/default.yaml", typ: tar.TypeReg, body: "x"},
	{name: "./share/doc/lima/templates", typ: tar.TypeSymlink, link: "../../lima/templates"},
}

func serveRelease(t *testing.T, version, asset string, tgz []byte, sum string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v" + version + "/SHA256SUMS":
			_, _ = w.Write([]byte(sum + "  " + asset + "\n"))
		case "/v" + version + "/" + asset:
			_, _ = w.Write(tgz)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := ReleaseBaseURL
	ReleaseBaseURL = srv.URL
	t.Cleanup(func() { ReleaseBaseURL = old })
}

func TestReleaseAsset(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"darwin", "arm64"}: "lima-2.3.0-Darwin-arm64.tar.gz",
		{"darwin", "amd64"}: "lima-2.3.0-Darwin-x86_64.tar.gz",
		{"linux", "arm64"}:  "lima-2.3.0-Linux-aarch64.tar.gz",
		{"linux", "amd64"}:  "lima-2.3.0-Linux-x86_64.tar.gz",
	} {
		if got, err := ReleaseAsset("2.3.0", in[0], in[1]); err != nil || got != want {
			t.Errorf("%v: %q %v", in, got, err)
		}
	}
	if _, err := ReleaseAsset("2.3.0", "windows", "amd64"); err == nil {
		t.Error("no Windows tarball")
	}
}

func TestInstallRelease(t *testing.T) {
	tgz := tarball(t, goodTree)
	h := sha256.Sum256(tgz)
	asset, _ := ReleaseAsset("9.9.9", "linux", "amd64")
	serveRelease(t, "9.9.9", asset, tgz, hex.EncodeToString(h[:]))

	dest := filepath.Join(t.TempDir(), "tools", "lima")
	if err := os.MkdirAll(filepath.Join(dest, "bin"), 0o755); err != nil { //nolint:gosec // test tree
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dest, "bin", "stale"), []byte("old"), 0o600)
	bin, err := InstallRelease(context.Background(), nil, "9.9.9", "linux", "amd64", dest, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bin != filepath.Join(dest, "bin", "limactl") {
		t.Errorf("bin = %s", bin)
	}
	if fi, err := os.Stat(bin); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("limactl must be executable: %v %v", fi, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "bin", "stale")); err == nil {
		t.Error("the previous install must be replaced, not merged")
	}
	if got, err := os.ReadFile(filepath.Join(dest, "share", "doc", "lima", "templates", "default.yaml")); err != nil || string(got) != "x" {
		t.Errorf("the in-tree symlink must resolve: %q %v", got, err)
	}
	for _, left := range []string{dest + ".new", dest + ".old"} {
		if _, err := os.Stat(left); err == nil {
			t.Errorf("%s left behind", left)
		}
	}
}

func TestInstallReleaseRefusesBadChecksum(t *testing.T) {
	tgz := tarball(t, goodTree)
	asset, _ := ReleaseAsset("9.9.9", "linux", "amd64")
	serveRelease(t, "9.9.9", asset, tgz, strings.Repeat("0", 64))
	dest := filepath.Join(t.TempDir(), "lima")
	if _, err := InstallRelease(context.Background(), nil, "9.9.9", "linux", "amd64", dest, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("a mismatching tarball must be refused: %v", err)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("nothing may be installed")
	}
}

func TestUntarRefusesEscapes(t *testing.T) {
	for name, e := range map[string]entry{
		"dotdot path":       {name: "../evil", typ: tar.TypeReg, body: "x"},
		"absolute symlink":  {name: "bin/sh", typ: tar.TypeSymlink, link: "/bin/sh"},
		"escaping symlink":  {name: "bin/x", typ: tar.TypeSymlink, link: "../../../etc"},
		"hard link":         {name: "bin/h", typ: tar.TypeLink, link: "bin/limactl"},
		"device (char dev)": {name: "dev", typ: tar.TypeChar},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "lima")
			err := untar(tarball(t, []entry{e}), dest)
			if name == "dotdot path" {
				// Cleaned into the tree rather than written outside it.
				if _, statErr := os.Stat(filepath.Join(dir, "evil")); statErr == nil {
					t.Fatal("a ../ entry must never land outside the install directory")
				}
				return
			}
			if err == nil {
				t.Fatalf("%s must be refused", name)
			}
		})
	}
}

func TestManaged(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "lm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("LOOSEBOX_HOME", home)
	m := ManagedLimactl()
	if !strings.HasPrefix(m, home) {
		t.Fatalf("managed limactl %s must live in the Loosebox home", m)
	}
	_ = os.MkdirAll(filepath.Dir(m), 0o755) //nolint:gosec // test tree
	_ = os.WriteFile(m, []byte("x"), 0o755) //nolint:gosec // test executable
	if !(&Client{Bin: m}).Managed() {
		t.Error("the Loosebox-installed limactl is managed")
	}
	if (&Client{Bin: "/opt/homebrew/bin/limactl"}).Managed() {
		t.Error("a Homebrew limactl is never managed")
	}
}
