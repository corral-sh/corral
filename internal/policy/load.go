package policy

import (
	"path/filepath"

	"github.com/loosebox/loosebox/internal/config"
)

// Load reads the layers, enforces the trust rules on the project layer, and
// merges over the defaults. Any path may be "" or absent.
//
// Precedence (highest wins): host per-project file (~/.loosebox/projects/
// <box>.toml, trusted) > project .loosebox.toml (restricted) > global
// ~/.loosebox/config.toml (trusted) > defaults. CLI flags are applied by the
// caller. The host file is where per-project privilege belongs: it is owned
// by the user, not by the repository.
func Load(globalPath, hostProjectPath, projectDir string) (*config.Config, error) {
	merged := config.Defaults()
	// trusted is every layer but the repository's: what the user enabled.
	trusted := merged
	var sources []string

	if globalPath != "" {
		f, ok, err := config.ReadFile(globalPath)
		if err != nil {
			return nil, err
		}
		if ok {
			merged = config.Merge(merged, f)
			trusted = config.Merge(trusted, f)
			sources = append(sources, globalPath)
		}
	}
	if projectDir != "" {
		p := filepath.Join(projectDir, config.ProjectFileName)
		if err := refuseSymlink(p); err != nil {
			return nil, err
		}
		f, ok, err := config.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if ok {
			if err := checkProjectFile(p, merged, f); err != nil {
				return nil, err
			}
			merged = config.Merge(merged, f)
			sources = append(sources, p)
		}
	}
	if hostProjectPath != "" {
		f, ok, err := config.ReadFile(hostProjectPath)
		if err != nil {
			return nil, err
		}
		if ok {
			merged = config.Merge(merged, f)
			trusted = config.Merge(trusted, f)
			sources = append(sources, hostProjectPath)
		}
	}
	cfg, err := config.Resolve(merged)
	if err != nil {
		return nil, err
	}
	cfg.TrustedAgents = trustedAgents(cfg.Agents, trusted)
	ApplyProfile(cfg)
	cfg.Sources = sources
	return cfg, nil
}

// trustedAgents keeps the agents a trusted layer enabled. A repository may
// install any agent (agents and default_agent are project-ok), but an agent's
// API hosts join the broker allow-list only when the user enabled it too —
// like egress, a repo may ask for a destination, never grant it.
func trustedAgents(agents []string, trusted config.File) []string {
	ok := map[string]bool{deref(trusted.DefaultAgent): true}
	for _, a := range trusted.Agents {
		ok[a] = true
	}
	var out []string
	for _, a := range agents {
		if ok[a] {
			out = append(out, a)
		}
	}
	return out
}
