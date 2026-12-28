package selfupdate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"aead.dev/minisign"
)

// fakeGitHub serves one release whose assets are files; it signs
// SHA256SUMS with a fresh key unless sums/sig are overridden.
type fakeGitHub struct {
	files map[string][]byte
	pub   []byte
}

func newFake(t *testing.T, bin []byte) (*fakeGitHub, *httptest.Server) {
	t.Helper()
	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubText, _ := pub.MarshalText()
	name := AssetName("linux", "amd64")
	h := sha256.Sum256(bin)
	sums := []byte(hex.EncodeToString(h[:]) + "  " + name + "\n" + strings.Repeat("0", 64) + "  loosebox-darwin-arm64\n")
	f := &fakeGitHub{pub: pubText, files: map[string][]byte{
		name:                 bin,
		"SHA256SUMS":         sums,
		"SHA256SUMS.minisig": minisign.Sign(priv, sums),
	}}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+Repo+"/releases/latest" {
			var assets []string
			for n := range f.files {
				assets = append(assets, fmt.Sprintf(`{"name":%q,"browser_download_url":%q}`, n, srv.URL+"/dl/"+n))
			}
			fmt.Fprintf(w, `{"tag_name":"v9.9.9","assets":[%s]}`, strings.Join(assets, ","))
			return
		}
		data, ok := f.files[strings.TrimPrefix(r.URL.Path, "/dl/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeGitHub) client(srv *httptest.Server) *Client {
	return &Client{HTTP: srv.Client(), APIBase: srv.URL, UserAgent: "loosebox-test", PublicKey: f.pub}
}

func TestDownloadVerified(t *testing.T) {
	f, srv := newFake(t, []byte("the new loosebox"))
	c := f.client(srv)
	r, err := c.Latest(context.Background())
	if err != nil || r.Version() != "9.9.9" {
		t.Fatalf("latest: %+v %v", r, err)
	}
	bin, err := c.Download(context.Background(), r, "linux", "amd64")
	if err != nil || string(bin) != "the new loosebox" {
		t.Fatalf("download: %q %v", bin, err)
	}
}

func TestDownloadRefuses(t *testing.T) {
	for name, tamper := range map[string]func(f *fakeGitHub){
		"tampered binary":   func(f *fakeGitHub) { f.files["loosebox-linux-amd64"] = []byte("evil") },
		"tampered sums":     func(f *fakeGitHub) { f.files["SHA256SUMS"] = append(f.files["SHA256SUMS"], '\n') },
		"another key":       func(f *fakeGitHub) { p, _, _ := minisign.GenerateEdDSAKey(rand.Reader); f.pub, _ = p.MarshalText() },
		"missing signature": func(f *fakeGitHub) { delete(f.files, "SHA256SUMS.minisig") },
		"unlisted binary": func(f *fakeGitHub) {
			// a validly signed SHA256SUMS that does not list our platform
			pub, priv, _ := minisign.GenerateEdDSAKey(rand.Reader)
			f.pub, _ = pub.MarshalText()
			sums := []byte(strings.Repeat("0", 64) + "  loosebox-darwin-arm64\n")
			f.files["SHA256SUMS"], f.files["SHA256SUMS.minisig"] = sums, minisign.Sign(priv, sums)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, srv := newFake(t, []byte("the new loosebox"))
			tamper(f)
			c := f.client(srv)
			r, err := c.Latest(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if bin, err := c.Download(context.Background(), r, "linux", "amd64"); err == nil {
				t.Fatalf("must refuse, got %q", bin)
			}
		})
	}
}

func TestEmbeddedKeyIsTheReleaseKey(t *testing.T) {
	release, err := os.ReadFile("../../release/minisign.pub")
	if err != nil {
		t.Fatal(err)
	}
	if string(release) != string(publicKey) {
		t.Fatal("internal/selfupdate/minisign.pub must be identical to release/minisign.pub")
	}
	var pk minisign.PublicKey
	if err := pk.UnmarshalText(publicKey); err != nil {
		t.Fatal(err)
	}
}

// The other tests sign with throwaway keys; this one checks what users have:
// the embedded key against the files published with v0.13.0. If it fails,
// `loosebox upgrade` is broken for every existing install.
func TestPublishedReleaseVerifies(t *testing.T) {
	sums, err := os.ReadFile("testdata/v0.13.0/SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	sig, err := os.ReadFile("testdata/v0.13.0/SHA256SUMS.minisig")
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{} // nil PublicKey = the embedded release key
	if err := c.verifySums(sums, sig); err != nil {
		t.Fatal(err)
	}
	if err := c.verifySums(append(sums, '\n'), sig); err == nil {
		t.Fatal("altered SHA256SUMS must be refused")
	}
}

func TestReplace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix only")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "loosebox")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho old\n"), 0o755); err != nil { //nolint:gosec // test executable
		t.Fatal(err)
	}
	if err := Replace(context.Background(), exe, []byte("#!/bin/sh\nexit 3\n")); err == nil {
		t.Error("a binary that does not run must not be installed")
	}
	if got, _ := os.ReadFile(exe); string(got) != "#!/bin/sh\necho old\n" {
		t.Errorf("the old binary must be untouched, got %q", got)
	}
	if err := Replace(context.Background(), exe, []byte("#!/bin/sh\necho new\n")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "#!/bin/sh\necho new\n" {
		t.Errorf("not replaced: %q", got)
	}
	if err := CheckWritable(exe); err != nil {
		t.Errorf("a writable directory: %v", err)
	}
	if err := os.Chmod(dir, 0o555); err == nil { //nolint:gosec // test directory
		if err := CheckWritable(exe); err == nil || !strings.Contains(err.Error(), "cannot write") {
			t.Errorf("a read-only directory must be refused up front: %v", err)
		}
		_ = os.Chmod(dir, 0o755) //nolint:gosec // restore for cleanup
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".loosebox-upgrade-*")); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.10.1", "0.11.0", -1},
		{"0.11.0", "0.11.0", 0},
		{"v0.11.0", "0.11.0", 0},
		{"0.11.0", "0.10.9", 1},
		{"0.11.0-3-gabc1234", "0.11.0", 1},
		{"0.10.1-11-gfc8c07f-dirty", "0.11.0", -1},
		{"dev", "0.11.0", -1},
		{"0.2.0", "0.10.0", -1},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
