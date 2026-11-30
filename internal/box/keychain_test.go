package box

import (
	"runtime"
	"strings"
	"testing"
)

func TestKeychainUnsupportedRemedy(t *testing.T) {
	r := KeychainRemedy("GITLAB_TOKEN", ErrKeychainUnsupported)
	if !strings.Contains(r, "export GITLAB_TOKEN") || !strings.Contains(r, "env_file") || strings.Contains(r, "security ") {
		t.Errorf("a host without a Keychain must be pointed at env/env_file, not security(1): %q", r)
	}
	if runtime.GOOS != "darwin" {
		if _, err := keychainLookup("X"); err != ErrKeychainUnsupported { //nolint:errorlint // sentinel returned as is
			t.Errorf("keychainLookup off macOS = %v, want ErrKeychainUnsupported", err)
		}
	}
}
