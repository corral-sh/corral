package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/loosebox/loosebox/internal/agent/claude"
	"github.com/loosebox/loosebox/internal/config"
	"github.com/loosebox/loosebox/internal/paths"
)

func TestHasLogin(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "lb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("LOOSEBOX_HOME", home)
	dir, err := paths.AgentStateDir("claude")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	login := filepath.Join(dir, ".credentials.json")

	for _, tc := range []struct {
		name          string
		state         string
		untrusted     bool // agent enabled only by the repository
		noPassthrough bool
		stored, env   bool
		want          bool
	}{
		{name: "nothing", state: config.AgentStateShared},
		{name: "shared, stored", state: config.AgentStateShared, stored: true, want: true},
		{name: "seeded, stored", state: config.AgentStateSeeded, stored: true, want: true},
		{name: "isolated cannot see the stored login", state: config.AgentStateIsolated, stored: true},
		{name: "repository-enabled agent is isolated", state: config.AgentStateShared, untrusted: true, stored: true},
		{name: "variable forwarded", state: config.AgentStateIsolated, env: true, want: true},
		{name: "variable suppressed", state: config.AgentStateShared, noPassthrough: true, env: true},
		{name: "variable suppressed, stored", state: config.AgentStateShared, noPassthrough: true, env: true, stored: true, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(login)
			if tc.stored {
				if err := os.WriteFile(login, []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cfg := &config.Config{AgentState: tc.state, NoEnvPassthrough: tc.noPassthrough}
			if !tc.untrusted {
				cfg.TrustedAgents = []string{"claude"}
			}
			getenv := func(k string) string {
				if tc.env && k == "ANTHROPIC_API_KEY" {
					return "x"
				}
				return ""
			}
			if got := hasLogin(cfg, claude.Claude{}, getenv); got != tc.want {
				t.Errorf("hasLogin = %v, want %v", got, tc.want)
			}
		})
	}
}
