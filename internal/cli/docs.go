package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/loosebox/loosebox/internal/config"
	"github.com/loosebox/loosebox/internal/policy"
)

// The feature catalog. A new user — or the AI assistant they point at
// the tool — should be able to enumerate everything Loosebox does without
// reading the README end to end, and on a machine that has only the binary.
// The catalog is *derived* from the code (command tree, config schema, trust
// table, defaults, known toolchains) plus the one-line descriptions below, so
// it cannot drift from what ships; docs/FEATURES.md is its checked-in
// rendering and a test fails when the two differ (`make docs` regenerates).

// keyDocs describes every config key. TestEveryConfigKeyDocumented enforces
// coverage when a key is added to config.File.
var keyDocs = map[string]string{ //nolint:gosec // G101: documentation strings mention "token"/"credential"; no secret here
	"default_agent":        "Agent started by the bare dashboard `enter` and used for login hints; always installed.",
	"agents":               "Agents installed in the box (`claude`, `codex`); `agents = []` in a layer drops the ones below it. In broker mode an agent's API hosts are allowed only when your own config enables it.",
	"cpus":                 "vCPUs per box; a project may set it, capped against the host.",
	"memory":               "RAM ceiling per box (e.g. `4GiB`); the guest never returns memory to the host, so this is the eventual cost. Capped against the host.",
	"disk":                 "Sparse VM disk size; only used blocks cost anything.",
	"yolo":                 "Skip the agent's own permission prompts inside the box (the VM is the boundary). `--ask` keeps them for one run.",
	"stop_on_exit":         "Stop the box when the session ends.",
	"readonly_project":     "Mount the project read-only in the box.",
	"shared_agent_state":   "Deprecated alias of `agent_state`: true = shared, false = isolated.",
	"agent_state":          "Where the agent login lives: `shared` (host dir mounted rw), `seeded` (copied in once), `isolated` (log in per box).",
	"git_identity":         "Forward git user.name / user.email (never keys) into the box.",
	"ssh_agent":            "Forward the SSH agent socket into the box.",
	"no_env_passthrough":   "Disable automatic forwarding of the agent's credential variables (`forward_env`).",
	"protect_git_metadata": "Shadow `.git/config` and `.git/hooks` in the box so in-box edits cannot reach what the host executes.",
	"name":                 "Override the box name (default: `<dir-slug>-<hash>`).",
	"network":              "`full` (internet), `broker` (only `egress` hosts through the allow-list proxy on the host, DNS closed, sudo removed), `offline` (nothing but the host, sudo removed).",
	"rosetta":              "Run amd64 binaries and `--platform linux/amd64` containers inside the arm64 box (Apple Silicon).",
	"idle_stop":            "Stop a box with no live session after this long (`30m`, `off`).",
	"golden":               "Build the box by cloning the shared golden image (toolchains + agents) instead of from scratch.",
	"source":               "`mount` (checkout mounted live at its real path) or `clone` (nothing mounted; the box clones the repo at session start).",
	"snapshot":             "`auto` takes an APFS clone of the box disk at each session start from stopped; `loosebox undo` restores it.",
	"snapshots_keep":       "How many auto snapshots to keep.",
	"profile":              "Named security floor: `default`, `offline`, `strict` (broker + isolated login + no ssh agent + no passthrough + git shadow). Keys may tighten beyond it, never loosen.",
	"forward_env":          "Host variables forwarded by name when set (over SSH SendEnv, never argv).",
	"env":                  "`KEY=value` literals set in the box; a bare `KEY` forwards the host value (trusted layers only).",
	"env_from_host":        "`GUEST_VAR=HOST_VAR` aliases; the session refuses to start if the host variable is unset.",
	"keychain_env":         "Variables whose value is read from the macOS Keychain (service = name) at launch when not exported; a missing item refuses to start. macOS only: on Linux, export the variable or use `env_file`.",
	"max_running":          "Admission: refuse to start another box when this many are running (exit 75, requeue); 0 = no limit.",
	"memory_reserve":       "Admission: RAM that must stay free for the host OS — a box is refused (exit 75) when the running boxes' measured footprint plus its `memory` would exceed host RAM minus this.",
	"timeout":              "Default for `run --timeout`: end the session after this long (SIGTERM, then SIGKILL after 10 s), exit 124.",
	"env_file":             "`KEY=value` file consulted after the exported environment and before the Keychain — the credential path for an unattended host (launchd). Must be 0600, yours, under your home; refused otherwise.",
	"packages":             "Extra Ubuntu apt packages installed in the box.",
	"toolchain_versions":   "`{ node = \"22.23.2\", go = \"1.25.14\", flutter = \"3.44.2\" }` (flutter also `\"3.44.2@<commit>\"`): pin a toolchain's release instead of the newest one; part of the golden image's identity, verified against the commit when given.",
	"toolchains":           "Preinstalled toolchains (see Toolchains below); they define the golden image. Unioned across layers; an explicit `[]` drops the default node.",
	"mounts":               "Extra host directories mounted into the box (`host:guest[:ro]`); home and credential directories are refused.",
	"provision":            "Repository scripts run at the end of provisioning as the box user (`# loosebox: system` for root in full mode); a failure fails the start.",
	"hide":                 "Project paths shown empty inside the box (`.env`, `secrets/`).",
	"box_dirs":             "Project directories kept on the box disk and bind-mounted over the mount (`node_modules`, `build`): fast installs, empty on the host.",
	"api_brokers":          "`[[api_brokers]] name, upstream, token, auth (header|bearer|basic), header/user, allow = [\"METHOD /path/**\"]`: a credential-holding proxy on the host — the box calls `$LOOSEBOX_API_<NAME>/…`, the host adds the token and forwards only allow-listed method+path calls; every call audited.",
	"egress":               "Allow-list for `network = \"broker\"`: exact hosts or `*.suffix`, `:port` to widen beyond 80/443; the API hosts of your enabled agents and the git_tokens hosts are added automatically (`loosebox egress` shows the result).",
	"git_tokens":           "`{ \"<host>\" = \"<HOST_VAR>\" }` or `{ \"<host>\" = { token = \"<HOST_VAR>\", user = \"gitlab+deploy-token-<id>\" } }`: HTTPS git credential for the box, offered only to that host; the variable may come from `keychain_env`.",
}

type catalogKey struct {
	Key         string `json:"key"`
	Type        string `json:"type"`
	Default     string `json:"default,omitempty"`
	Trust       string `json:"trust"`
	Description string `json:"description"`
}

type catalogCommand struct {
	Command string `json:"command"`
	Group   string `json:"group,omitempty"`
	Summary string `json:"summary"`
}

type catalogItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type catalog struct {
	Version   string           `json:"version"`
	Commands  []catalogCommand `json:"commands"`
	Config    []catalogKey     `json:"config"`
	Modes     []catalogItem    `json:"modes"`
	Controls  []catalogItem    `json:"guest_controls"`
	Toolchain []catalogItem    `json:"toolchains"`
	GuestEnv  []catalogItem    `json:"guest_env"`
	Layout    []catalogItem    `json:"host_layout"`
	ExitCodes []catalogItem    `json:"exit_codes"`
}

// exitCodeDocs is the outcome vocabulary of `loosebox run`: the agent's
// own status passes through unchanged; Loosebox's own outcomes use sysexits(3)
// values agents do not, so a queue can tell "task failed" from "requeue".
var exitCodeDocs = []catalogItem{
	{"0–255 (agent's)", "The command/agent finished; this is its own exit status (`outcome = \"exit\"`)."},
	{"78", "`EX_CONFIG` — `--preflight` refused the session: a declared grant does not work from inside the box. Fix the configuration; do not retry (`outcome = \"preflight-refused\"`)."},
	{"75", "`EX_TEMPFAIL` — admission refused: `max_running` reached or the memory budget (`memory_reserve`) would be exceeded. Requeue (`outcome = \"admission-refused\"`)."},
	{"69", "`EX_UNAVAILABLE` — the box became unreachable during the session (SSH lost, instance gone, guest OOM-kill when detectable). Requeue and alert (`outcome = \"unreachable\"`)."},
	{"124", "`--timeout` elapsed; the session was terminated (`outcome = \"timeout\"`)."},
	{"1", "Any other Loosebox error (configuration refused by policy, Lima failure); the message names the next command."},
	{"run --result <file>", "Writes one JSON object per run — `box, agent, outcome, exit_code, reason, started, ended, duration, forwarded_env` — the same record the audit log gets."},
}

var modeDocs = []catalogItem{
	{"network = full | broker | offline", "Internet · allow-list proxy on the host (DNS closed, sudo removed) · nothing but the host (sudo removed). A repository may only tighten."},
	{"source = mount | clone", "Checkout mounted live at its real path · nothing mounted, the box clones the repository at session start with `git_tokens`."},
	{"agent_state = shared | seeded | isolated", "One login for all boxes (host dir mounted) · copied in once · per box. Tighten-only."},
	{"profile = default | offline | strict", "Named floors; `strict` = broker + isolated + no ssh agent + no env passthrough + git shadow."},
	{"snapshot = off | auto", "APFS clone of the box disk at each session start; `loosebox undo` rolls back."},
	{"golden = true | false", "Clone the shared golden image (15 s) or build from scratch (2–4 min)."},
	{"api_brokers", "Credential-holding API proxy on the host for REST APIs (code hosts, issue trackers): scoped by method+path, token never in the box, works in `full` and `broker` network modes (not `offline`)."},
}

var controlDocs = []catalogItem{
	{"loosebox-broker", "nftables funnel: only the broker port on the host gateway; DNS closed; sudo removed. Re-applied before every session; a session refuses to start if it is not active."},
	{"loosebox-offline", "nftables reject-all except the host; sudo removed. Same session gate."},
	{"loosebox-git-shadow", "Guest-local `.git/config`, empty `.git/hooks` over the mount (`protect_git_metadata`)."},
	{"loosebox-hide", "Empty box-owned file/tmpfs over each `hide` path."},
	{"loosebox-boxdirs", "Box-disk directory bind-mounted over each `box_dirs` path."},
	{"provision failure record", "A repository provision script that exits non-zero is recorded in `/loosebox/runtime/provision/`; loosebox refuses to start after create/start."},
	{"egress broker (host)", "Per-box CONNECT/forward proxy on `127.0.0.1:<port>`, allow-list decided on the host; every attempted destination — allowed or denied — and every `api_brokers` call is recorded by name in the box's egress log (`loosebox egress`)."},
	{"audit log", "`~/.loosebox/logs/sessions.jsonl`: launches, variable *names*, denials, snapshots, deletes (`loosebox audit`)."},
	{"egress log", "`~/.loosebox/logs/egress-<box>.jsonl`: one line per connection the box attempted through its broker (host:port, allowed/denied), per `api_brokers` call (method, path, status) and per session start/end; kept 14 days after the box is deleted, rotated at 16 MiB (`loosebox egress --log`)."},
}

var toolchainDocs = map[string]string{
	"node":    "Node.js 22 LTS from nodejs.org, SHA-256 verified: the newest v22 release unless `toolchain_versions` pins one; npm `min-release-age = 7`.",
	"go":      "Go from go.dev, SHA-256 verified: the newest stable release unless `toolchain_versions` pins one.",
	"python":  "Python 3, pip, venv, pipx (Ubuntu apt).",
	"docker":  "Docker Engine + compose + buildx inside the box; the box user is in the docker group — except under `network = \"broker\"`/`\"offline\"`, where that group is root-equivalent and is removed.",
	"java":    "OpenJDK 17, JAVA_HOME.",
	"android": "Android SDK cmdline-tools (SHA-256 pinned), platform-tools, android-35, build-tools 35.0.0, JDK; amd64 multiarch so aapt2 runs under Rosetta.",
	"flutter": "Flutter stable (3.47.1 by default; `toolchain_versions` pins another release), release commit pinned and verified, Dart + Android artifacts precached.",
}

var guestEnvDocs = []catalogItem{
	{"LOOSEBOX=1", "Set in every shell inside a box (also `/etc/loosebox-release`)."},
	{"LOOSEBOX_NAME / LOOSEBOX_PROJECT / LOOSEBOX_VERSION / LOOSEBOX_AGENT", "Session identity variables."},
	{"LOOSEBOX_NETWORK / LOOSEBOX_SOURCE", "The box's network and source mode."},
	{"LOOSEBOX_YOLO", "1 when the agent wrapper adds its skip-prompts flags; 0 with `--ask`."},
	{"LOOSEBOX_USER / LOOSEBOX_HOME", "In provision scripts: the box user (carries your uid on the host) and their home."},
	{"HTTP_PROXY / HTTPS_PROXY / NO_PROXY", "In broker mode: the allow-list proxy on the host gateway."},
	{"LOOSEBOX_API_<NAME>", "Base URL of an `api_brokers` route (`http://192.168.5.2:<port>/<name>`); the credential is added on the host, never present in the box."},
	{"CLAUDE_CONFIG_DIR", "Claude Code state relocated to `/loosebox/agents/claude`; `DISABLE_AUTOUPDATER=1`."},
	{"CODEX_HOME", "Codex CLI state (config, login, sessions) relocated to `/loosebox/agents/codex`."},
}

var layoutDocs = []catalogItem{
	{"~/.loosebox/config.toml", "Global config (`loosebox setup`)."},
	{"<project>/.loosebox.toml", "Repository config — can only shape the guest (see trust column)."},
	{"~/.loosebox/projects/<box>.toml", "Your per-project trusted layer (egress, tokens, mounts)."},
	{"~/.loosebox/lima/<box>/", "Lima instance: disks, per-box SSH key, ssh.config (LIMA_HOME)."},
	{"~/.loosebox/boxes/<box>.json", "Metadata, rendered template and its hash (drift detection)."},
	{"~/.loosebox/agents/<agent>/", "Shared agent login/state."},
	{"~/.loosebox/snapshots/<box>/", "APFS-clone snapshots."},
	{"~/.loosebox/ssh/config", "One `Include` per box for `loosebox code` / `ssh lima-<box>`."},
	{"~/.loosebox/logs/", "`sessions.jsonl` (audit), `egress-<box>.jsonl` (per-box egress log), `broker-<box>.log` (broker child output)."},
}

func buildCatalog(root *cobra.Command) catalog {
	c := catalog{Version: Version}
	groups := map[string]string{}
	for _, g := range root.Groups() {
		groups[g.ID] = strings.TrimSuffix(g.Title, ":")
	}
	var walk func(prefix string, cmd *cobra.Command)
	walk = func(prefix string, cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			if sub.Hidden || sub.Name() == "help" || sub.Name() == "completion" {
				continue
			}
			use := prefix + sub.Use
			summary := sub.Short
			if len(sub.Aliases) > 0 {
				names := make([]string, len(sub.Aliases))
				for i, al := range sub.Aliases {
					names[i] = "`" + prefix + al + "`"
				}
				summary += " (also " + strings.Join(names, ", ") + ")"
			}
			c.Commands = append(c.Commands, catalogCommand{Command: use, Group: groups[sub.GroupID], Summary: summary})
			walk(prefix+sub.Name()+" ", sub)
		}
	}
	walk("loosebox ", root)

	defaults := reflect.ValueOf(config.Defaults())
	ft := reflect.TypeOf(config.File{})
	for i := 0; i < ft.NumField(); i++ {
		f := ft.Field(i)
		key, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
		if key == "" {
			continue
		}
		trust, _ := policy.TrustOf(key)
		typ := f.Type
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		def := ""
		v := defaults.Field(i)
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			def = fmt.Sprint(v.Elem().Interface())
		} else if v.Kind() == reflect.Slice && v.Len() > 0 {
			def = fmt.Sprint(v.Interface())
		}
		c.Config = append(c.Config, catalogKey{Key: key, Type: typ.String(), Default: def, Trust: trust.String(), Description: keyDocs[key]})
	}
	c.Modes = modeDocs
	c.Controls = controlDocs
	for _, t := range config.KnownToolchains {
		c.Toolchain = append(c.Toolchain, catalogItem{t, toolchainDocs[t]})
	}
	sort.SliceStable(c.Toolchain, func(a, b int) bool { return c.Toolchain[a].Name < c.Toolchain[b].Name })
	c.GuestEnv = guestEnvDocs
	c.Layout = layoutDocs
	c.ExitCodes = exitCodeDocs
	return c
}

func renderCatalogMarkdown(w io.Writer, c catalog) {
	fmt.Fprintln(w, "# Loosebox — feature catalog")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "One line per command, config key, mode and guest control. Generated from the code by `loosebox docs`")
	fmt.Fprintln(w, "(`make docs` rewrites this file; a test fails when it is stale). `loosebox docs --json` prints the same")
	fmt.Fprintln(w, "catalog as JSON. Narrative and examples: [GUIDE](GUIDE.md) · threat model: [SECURITY.md](SECURITY.md) ·")
	fmt.Fprintln(w, "design: [ARCHITECTURE.md](ARCHITECTURE.md) · measurements: [FEASIBILITY.md](FEASIBILITY.md).")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "**What it is:** each project gets its own Linux VM (Lima + Apple Virtualization) in which an AI coding agent")
	fmt.Fprintln(w, "runs with no permission prompts; the project is mounted at its real path, the host's home, keys and other")
	fmt.Fprintln(w, "repositories are not there. A repository's own config can shape the guest but never widen what the box reaches.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Commands")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Command | Group | Does |")
	fmt.Fprintln(w, "|---|---|---|")
	for _, cmd := range c.Commands {
		fmt.Fprintf(w, "| `%s` | %s | %s |\n", cmd.Command, cmd.Group, cell(cmd.Summary))
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Every command takes `-C <dir>` (project) and `--box <name>`. Layers: defaults < `~/.loosebox/config.toml` <")
	fmt.Fprintln(w, "`<project>/.loosebox.toml` (restricted) < `~/.loosebox/projects/<box>.toml` (trusted) < flags.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Configuration keys")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Trust: **project-ok** — a repository may set it (guest-only effect) · **project-may-tighten** — a repository may only")
	fmt.Fprintln(w, "make it stricter · **trusted-only** — refused in the repository file (it would widen what the box reaches on the host).")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Key | Type | Default | Trust | Meaning |")
	fmt.Fprintln(w, "|---|---|---|---|---|")
	for _, k := range c.Config {
		def := k.Default
		if def != "" {
			def = "`" + def + "`"
		}
		fmt.Fprintf(w, "| `%s` | %s | %s | %s | %s |\n", k.Key, k.Type, def, k.Trust, cell(k.Description))
	}
	section := func(title, intro string, items []catalogItem) {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "## "+title)
		fmt.Fprintln(w)
		if intro != "" {
			fmt.Fprintln(w, intro)
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, "| | |")
		fmt.Fprintln(w, "|---|---|")
		for _, it := range items {
			fmt.Fprintf(w, "| `%s` | %s |\n", it.Name, cell(it.Description))
		}
	}
	section("Modes", "", c.Modes)
	section("Guest controls", "What enforces the configuration inside the box (systemd units, re-applied before every session) and on the host.", c.Controls)
	section("Toolchains", "`toolchains = [...]`; every download is checksum-verified (node, go and flutter pinnable with `toolchain_versions`), no `curl | bash` except the agent vendor's own installer.", c.Toolchain)
	section("Environment inside the box", "", c.GuestEnv)
	section("Host layout", "", c.Layout)
	section("Exit codes and outcomes", "`loosebox run` for queues and scripts: the agent's status passes through; Loosebox's own outcomes use sysexits(3) codes agents do not.", c.ExitCodes)
}

func cell(s string) string { return strings.ReplaceAll(s, "|", "\\|") }

func newDocsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "docs",
		Short: "Print the feature catalog (every command, config key, mode, control) — for humans and AI assistants",
		Long: `Prints docs/FEATURES.md as shipped in this binary: every command, configuration key (with type,
default and trust class), mode, guest control, toolchain and environment variable, one line each.
Point an AI assistant at ` + "`loosebox docs`" + ` (or ` + "`--json`" + `) to let it discover the tool without the repository.`,
		GroupID: "insight",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c := buildCatalog(cmd.Root())
			if asJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(c)
			}
			renderCatalogMarkdown(os.Stdout, c)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the catalog as JSON")
	return cmd
}
