// Package selfupdate upgrades a release-binary install of loosebox in place:
// it fetches the latest GitHub release, verifies SHA256SUMS against the
// minisign public key built into this binary, checks the binary's SHA-256
// against it and only then replaces the running executable.
//
// Homebrew and source installs never come here (internal/cli decides).
package selfupdate

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"aead.dev/minisign"
)

// publicKey is release/minisign.pub, copied here because go:embed cannot
// reach outside the package; a test keeps the two identical.
//
//go:embed minisign.pub
var publicKey []byte

// Repo is the GitHub repository releases come from.
const Repo = "loosebox/loosebox"

// maxDownload caps any single download (binaries are ~10 MB).
const maxDownload = 200 << 20

// Release is the part of the GitHub release API used here.
type Release struct {
	Tag    string            // "v0.11.0"
	Assets map[string]string // asset name → download URL
}

// Version is Tag without the leading "v".
func (r Release) Version() string { return strings.TrimPrefix(r.Tag, "v") }

// Client talks to GitHub. APIBase is overridable for tests.
type Client struct {
	HTTP      *http.Client
	APIBase   string // https://api.github.com
	UserAgent string
	PublicKey []byte // minisign public key text; nil = the embedded release key
}

// New returns a Client for the real GitHub API with the embedded key.
func New(userAgent string) *Client {
	return &Client{HTTP: &http.Client{Timeout: 5 * time.Minute}, APIBase: "https://api.github.com", UserAgent: userAgent}
}

func (c *Client) get(ctx context.Context, url string, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req) //nolint:gosec // URLs come from the GitHub API of our own repository
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDownload {
		return nil, fmt.Errorf("GET %s: larger than %d MB", url, maxDownload>>20)
	}
	return data, nil
}

// Latest returns the newest published release.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	data, err := c.get(ctx, c.APIBase+"/repos/"+Repo+"/releases/latest", "application/vnd.github+json")
	if err != nil {
		return Release{}, err
	}
	var raw struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Release{}, fmt.Errorf("release metadata: %w", err)
	}
	r := Release{Tag: raw.TagName, Assets: map[string]string{}}
	for _, a := range raw.Assets {
		r.Assets[a.Name] = a.URL
	}
	return r, nil
}

// AssetName is the release binary for a platform.
func AssetName(goos, goarch string) string { return "loosebox-" + goos + "-" + goarch }

// Download fetches the release binary for goos/goarch and returns it only
// if SHA256SUMS carries a valid signature from the release key and lists
// the binary with a matching hash.
func (c *Client) Download(ctx context.Context, r Release, goos, goarch string) ([]byte, error) {
	name := AssetName(goos, goarch)
	urls := map[string]string{}
	for _, a := range []string{name, "SHA256SUMS", "SHA256SUMS.minisig"} {
		u, ok := r.Assets[a]
		if !ok {
			return nil, fmt.Errorf("release %s has no %s", r.Tag, a)
		}
		urls[a] = u
	}
	sums, err := c.get(ctx, urls["SHA256SUMS"], "")
	if err != nil {
		return nil, err
	}
	sig, err := c.get(ctx, urls["SHA256SUMS.minisig"], "")
	if err != nil {
		return nil, err
	}
	if err := c.verifySums(sums, sig); err != nil {
		return nil, err
	}
	want, err := sumFor(sums, name)
	if err != nil {
		return nil, err
	}
	bin, err := c.get(ctx, urls[name], "")
	if err != nil {
		return nil, err
	}
	got := sha256.Sum256(bin)
	if hex.EncodeToString(got[:]) != want {
		return nil, fmt.Errorf("%s: SHA-256 does not match the signed SHA256SUMS — refusing to install", name)
	}
	return bin, nil
}

func (c *Client) verifySums(sums, sig []byte) error {
	key := c.PublicKey
	if key == nil {
		key = publicKey
	}
	var pk minisign.PublicKey
	if err := pk.UnmarshalText(key); err != nil {
		return fmt.Errorf("release public key: %w", err)
	}
	if !minisign.Verify(pk, sums, sig) {
		return fmt.Errorf("SHA256SUMS: the signature does not verify with the release key %X — refusing to install", pk.ID())
	}
	return nil
}

// sumFor finds name's hash in a SHA256SUMS file ("<hex>  <name>" lines).
func sumFor(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS does not list %s", name)
}

// CheckWritable reports, before anything is downloaded, whether exe's
// directory accepts the new binary.
func CheckWritable(exe string) error {
	dir := filepath.Dir(exe)
	f, err := os.CreateTemp(dir, ".loosebox-upgrade-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return notWritable(dir)
		}
		return err
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

func notWritable(dir string) error {
	return fmt.Errorf("cannot write to %s: re-run with permission to it (e.g. sudo loosebox upgrade), or move loosebox to a directory you own", dir)
}

// Replace installs bin over the executable at exe: written next to it,
// made executable, checked to run `version`, then renamed into place (an
// atomic swap on the same filesystem). On any failure exe is untouched.
func Replace(ctx context.Context, exe string, bin []byte) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".loosebox-upgrade-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return notWritable(dir)
		}
		return err
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }() // a no-op after the rename
	if _, err := tmp.Write(bin); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o755); err != nil { //nolint:gosec // an executable
		return err
	}
	if out, err := exec.CommandContext(ctx, name, "version").CombinedOutput(); err != nil { //nolint:gosec // the verified release binary
		return fmt.Errorf("the downloaded binary does not run (%w): %s", err, strings.TrimSpace(string(out)))
	}
	return os.Rename(name, exe)
}

// Compare orders two versions: -1 if a < b, 0 if equal, 1 if a > b. A
// `git describe` build (0.10.1-11-gabc) sorts after its tag (0.10.1);
// anything unparseable ("dev") sorts before every release.
func Compare(a, b string) int {
	pa, sa, oka := parse(a)
	pb, sb, okb := parse(b)
	switch {
	case !oka && !okb:
		return 0
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for i := range pa {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case sa == sb:
		return 0
	case sa == "":
		return -1
	case sb == "":
		return 1
	}
	return 0
}

func parse(v string) ([3]int, string, bool) {
	v = strings.TrimPrefix(v, "v")
	core, suffix, _ := strings.Cut(v, "-")
	parts := strings.Split(core, ".")
	var out [3]int
	if len(parts) != 3 {
		return out, "", false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, "", false
		}
		out[i] = n
	}
	return out, suffix, true
}
