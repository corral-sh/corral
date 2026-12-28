# Loosebox — feature catalog

One line per command, config key, mode and guest control. Generated from the code by `loosebox docs`
(`make docs` rewrites this file; a test fails when it is stale). `loosebox docs --json` prints the same
catalog as JSON. Narrative and examples: [GUIDE](GUIDE.md) · threat model: [SECURITY.md](SECURITY.md) ·
design: [ARCHITECTURE.md](ARCHITECTURE.md) · measurements: [FEASIBILITY.md](FEASIBILITY.md).

**What it is:** each project gets its own Linux VM (Lima + Apple Virtualization) in which an AI coding agent
runs with no permission prompts; the project is mounted at its real path, the host's home, keys and other
repositories are not there. A repository's own config can shape the guest but never widen what the box reaches.

## Commands

| Command | Group | Does |
|---|---|---|
| `loosebox agents` | Insight & setup | List supported agents and manage their persistent state |
| `loosebox agents import <agent>` |  | Copy host settings/skills (never credentials) into the agent's box state |
| `loosebox agents logout <agent>` |  | Remove the stored login for an agent from ~/.loosebox/agents |
| `loosebox antigravity [-- agent args...]` | Agents | Launch Antigravity CLI (Google, `agy`) — vendor installer, sha512-verified against Google's release manifest (also `loosebox agy`) |
| `loosebox audit` | Insight & setup | Show the session audit log (who launched what, where, with which env) |
| `loosebox claude [-- agent args...]` | Agents | Launch Claude Code (Anthropic) — installed from the official installer |
| `loosebox code` | Agents | Open the project inside the box in VS Code (or Cursor / JetBrains) over SSH |
| `loosebox codex [-- agent args...]` | Agents | Launch Codex CLI (OpenAI) — release binary from github.com/openai/codex, sha256-verified |
| `loosebox config` | Insight & setup | Show the resolved configuration for the current project |
| `loosebox config init` |  | Write a commented .loosebox.toml into the project (--host: your per-project file instead) |
| `loosebox config path` |  | Print the global config file path |
| `loosebox delete [box]` | Box lifecycle | Delete a box (VM disk); the project and agent login are kept (also `loosebox rm`) |
| `loosebox docs` | Insight & setup | Print the feature catalog (every command, config key, mode, control) — for humans and AI assistants |
| `loosebox doctor [box]` | Insight & setup | Check the host; with a box name, preflight what the project declared from inside the box |
| `loosebox egress [box]` | Insight & setup | Show a box's network mode, allowed destinations, what it reached and what was refused |
| `loosebox gc` | Box lifecycle | Stop boxes idle longer than their idle_stop (the sweep also runs on launch and in the dashboard; `list` never stops anything) and remove egress logs of boxes deleted more than 14 days ago |
| `loosebox golden` | Box lifecycle | Golden images: provisioned once per toolchain set, cloned per project |
| `loosebox golden build` |  | Build (or verify) the golden image for this project's configuration |
| `loosebox golden prune` |  | Delete golden images no existing box was cloned from (also runs after upgrade and golden build) |
| `loosebox info [box]` | Insight & setup | Show details of a box: mounts, resources, agents, forwarded env |
| `loosebox list` | Insight & setup | List boxes and their state (read-only; --json adds live guest metrics for running boxes) (also `loosebox ls`, `loosebox status`, `loosebox ps`) |
| `loosebox logs [box]` | Insight & setup | Show the box's boot/provisioning log (Lima hostagent + serial console) |
| `loosebox rebuild [box]` | Box lifecycle | Delete and re-create a box with the current configuration |
| `loosebox restart [box]` | Box lifecycle | Stop and start a box |
| `loosebox run <command> [args...]` | Agents | Run a single command inside the project's box |
| `loosebox setup` | Insight & setup | Interactive first-time setup: prerequisites, defaults, login |
| `loosebox shell` | Agents | Open an interactive shell inside the project's box |
| `loosebox snapshot` | Box lifecycle | Snapshot a box's disk so you can roll back after an agent session |
| `loosebox snapshot create [box] <tag>` |  | Create a snapshot |
| `loosebox snapshot delete [box] <tag>` |  | Delete a snapshot |
| `loosebox snapshot list [box]` |  | List snapshots |
| `loosebox snapshot restore [box] <tag>` |  | Roll the box disk back to a snapshot |
| `loosebox start [box]` | Box lifecycle | Start a stopped box without launching anything |
| `loosebox stop [box]` | Box lifecycle | Stop a box (default: the current project's box) |
| `loosebox undo [box]` | Box lifecycle | Roll the box disk back to the newest automatic snapshot (or --tag) |
| `loosebox uninstall` | Insight & setup | Delete every box and Loosebox state (agent logins included) |
| `loosebox up` | Box lifecycle | Create/start the project's box without launching anything |
| `loosebox upgrade` | Insight & setup | Upgrade loosebox (Homebrew, source checkout or release binary) and Lima |
| `loosebox version` |  | Print version information |

Every command takes `-C <dir>` (project) and `--box <name>`. Layers: defaults < `~/.loosebox/config.toml` <
`<project>/.loosebox.toml` (restricted) < `~/.loosebox/projects/<box>.toml` (trusted) < flags.

## Configuration keys

Trust: **project-ok** — a repository may set it (guest-only effect) · **project-may-tighten** — a repository may only
make it stricter · **trusted-only** — refused in the repository file (it would widen what the box reaches on the host).

| Key | Type | Default | Trust | Meaning |
|---|---|---|---|---|
| `default_agent` | string | `claude` | project-ok | Agent started by the bare dashboard `enter` and used for login hints; always installed. |
| `agents` | []string | `[claude]` | project-ok | Agents installed in the box (`claude`, `codex`); `agents = []` in a layer drops the ones below it. In broker mode an agent's API hosts are allowed only when your own config enables it. |
| `cpus` | int | `4` | project-ok | vCPUs per box; a project may set it, capped against the host. |
| `memory` | string | `4GiB` | project-ok | RAM ceiling per box (e.g. `4GiB`); the guest never returns memory to the host, so this is the eventual cost. Capped against the host. |
| `disk` | string | `60GiB` | project-ok | Sparse VM disk size; only used blocks cost anything. |
| `yolo` | bool | `true` | project-may-tighten | Skip the agent's own permission prompts inside the box (the VM is the boundary). `--ask` keeps them for one run. |
| `stop_on_exit` | bool | `false` | project-ok | Stop the box when the session ends. |
| `readonly_project` | bool | `false` | project-may-tighten | Mount the project read-only in the box. |
| `shared_agent_state` | bool | `true` | project-may-tighten | Deprecated alias of `agent_state`: true = shared, false = isolated. |
| `agent_state` | string |  | project-may-tighten | Where the agent login lives: `shared` (host dir mounted rw), `seeded` (copied in once), `isolated` (log in per box). |
| `git_identity` | bool | `true` | project-may-tighten | Forward git user.name / user.email (never keys) into the box. |
| `ssh_agent` | bool | `false` | trusted-only | Forward the SSH agent socket into the box. |
| `no_env_passthrough` | bool | `false` | project-may-tighten | Disable automatic forwarding of the agent's credential variables (`forward_env`). |
| `protect_git_metadata` | bool | `true` | project-may-tighten | Shadow `.git/config` and `.git/hooks` in the box so in-box edits cannot reach what the host executes. |
| `name` | string |  | trusted-only | Override the box name (default: `<dir-slug>-<hash>`). |
| `network` | string | `full` | project-may-tighten | `full` (internet), `broker` (only `egress` hosts through the allow-list proxy on the host, DNS closed, sudo removed), `offline` (nothing but the host, sudo removed). |
| `rosetta` | bool | `false` | project-ok | Run amd64 binaries and `--platform linux/amd64` containers inside the arm64 box (Apple Silicon). |
| `idle_stop` | string | `30m` | project-ok | Stop a box with no live session after this long (`30m`, `off`). |
| `golden` | bool | `true` | project-ok | Build the box by cloning the shared golden image (toolchains + agents) instead of from scratch. |
| `source` | string | `mount` | project-may-tighten | `mount` (checkout mounted live at its real path) or `clone` (nothing mounted; the box clones the repo at session start). |
| `snapshot` | string | `off` | project-ok | `auto` takes an APFS clone of the box disk at each session start from stopped; `loosebox undo` restores it. |
| `snapshots_keep` | int | `3` | project-ok | How many auto snapshots to keep. |
| `profile` | string | `default` | project-may-tighten | Named security floor: `default`, `offline`, `strict` (broker + isolated login + no ssh agent + no passthrough + git shadow). Keys may tighten beyond it, never loosen. |
| `forward_env` | []string | `[ANTHROPIC_API_KEY CLAUDE_CODE_OAUTH_TOKEN]` | trusted-only | Host variables forwarded by name when set (over SSH SendEnv, never argv). |
| `env` | []string |  | project-may-tighten | `KEY=value` literals set in the box; a bare `KEY` forwards the host value (trusted layers only). |
| `env_from_host` | []string |  | trusted-only | `GUEST_VAR=HOST_VAR` aliases; the session refuses to start if the host variable is unset. |
| `keychain_env` | []string |  | trusted-only | Variables whose value is read from the macOS Keychain (service = name) at launch when not exported; a missing item refuses to start. macOS only: on Linux, export the variable or use `env_file`. |
| `env_file` | string |  | trusted-only | `KEY=value` file consulted after the exported environment and before the Keychain — the credential path for an unattended host (launchd). Must be 0600, yours, under your home; refused otherwise. |
| `max_running` | int |  | trusted-only | Admission: refuse to start another box when this many are running (exit 75, requeue); 0 = no limit. |
| `memory_reserve` | string | `8GiB` | trusted-only | Admission: RAM that must stay free for the host OS — a box is refused (exit 75) when the running boxes' measured footprint plus its `memory` would exceed host RAM minus this. |
| `timeout` | string |  | trusted-only | Default for `run --timeout`: end the session after this long (SIGTERM, then SIGKILL after 10 s), exit 124. |
| `packages` | []string |  | project-ok | Extra Ubuntu apt packages installed in the box. |
| `toolchains` | []string | `[node]` | project-ok | Preinstalled toolchains (see Toolchains below); they define the golden image. Unioned across layers; an explicit `[]` drops the default node. |
| `toolchain_versions` | map[string]string |  | project-ok | `{ node = "22.23.2", go = "1.25.14", flutter = "3.44.2" }` (flutter also `"3.44.2@<commit>"`): pin a toolchain's release instead of the newest one; part of the golden image's identity, verified against the commit when given. |
| `mounts` | []string |  | trusted-only | Extra host directories mounted into the box (`host:guest[:ro]`); home and credential directories are refused. |
| `provision` | []string |  | project-ok | Repository scripts run at the end of provisioning as the box user (`# loosebox: system` for root in full mode); a failure fails the start. |
| `hide` | []string |  | project-ok | Project paths shown empty inside the box (`.env`, `secrets/`). |
| `box_dirs` | []string |  | project-ok | Project directories kept on the box disk and bind-mounted over the mount (`node_modules`, `build`): fast installs, empty on the host. |
| `egress` | []string |  | trusted-only | Allow-list for `network = "broker"`: exact hosts or `*.suffix`, `:port` to widen beyond 80/443; the API hosts of your enabled agents and the git_tokens hosts are added automatically (`loosebox egress` shows the result). |
| `git_tokens` | map[string]config.GitToken |  | trusted-only | `{ "<host>" = "<HOST_VAR>" }` or `{ "<host>" = { token = "<HOST_VAR>", user = "gitlab+deploy-token-<id>" } }`: HTTPS git credential for the box, offered only to that host; the variable may come from `keychain_env`. |
| `api_brokers` | []config.APIBroker |  | trusted-only | `[[api_brokers]] name, upstream, token, auth (header\|bearer\|basic), header/user, allow = ["METHOD /path/**"]`: a credential-holding proxy on the host — the box calls `$LOOSEBOX_API_<NAME>/…`, the host adds the token and forwards only allow-listed method+path calls; every call audited. |

## Modes

| | |
|---|---|
| `network = full | broker | offline` | Internet · allow-list proxy on the host (DNS closed, sudo removed) · nothing but the host (sudo removed). A repository may only tighten. |
| `source = mount | clone` | Checkout mounted live at its real path · nothing mounted, the box clones the repository at session start with `git_tokens`. |
| `agent_state = shared | seeded | isolated` | One login for all boxes (host dir mounted) · copied in once · per box. Tighten-only. |
| `profile = default | offline | strict` | Named floors; `strict` = broker + isolated + no ssh agent + no env passthrough + git shadow. |
| `snapshot = off | auto` | APFS clone of the box disk at each session start; `loosebox undo` rolls back. |
| `golden = true | false` | Clone the shared golden image (15 s) or build from scratch (2–4 min). |
| `api_brokers` | Credential-holding API proxy on the host for REST APIs (code hosts, issue trackers): scoped by method+path, token never in the box, works in `full` and `broker` network modes (not `offline`). |

## Guest controls

What enforces the configuration inside the box (systemd units, re-applied before every session) and on the host.

| | |
|---|---|
| `loosebox-broker` | nftables funnel: only the broker port on the host gateway; DNS closed; sudo removed. Re-applied before every session; a session refuses to start if it is not active. |
| `loosebox-offline` | nftables reject-all except the host; sudo removed. Same session gate. |
| `loosebox-git-shadow` | Guest-local `.git/config`, empty `.git/hooks` over the mount (`protect_git_metadata`). |
| `loosebox-hide` | Empty box-owned file/tmpfs over each `hide` path. |
| `loosebox-boxdirs` | Box-disk directory bind-mounted over each `box_dirs` path. |
| `provision failure record` | A repository provision script that exits non-zero is recorded in `/loosebox/runtime/provision/`; loosebox refuses to start after create/start. |
| `egress broker (host)` | Per-box CONNECT/forward proxy on `127.0.0.1:<port>`, allow-list decided on the host; every attempted destination — allowed or denied — and every `api_brokers` call is recorded by name in the box's egress log (`loosebox egress`). |
| `audit log` | `~/.loosebox/logs/sessions.jsonl`: launches, variable *names*, denials, snapshots, deletes (`loosebox audit`). |
| `egress log` | `~/.loosebox/logs/egress-<box>.jsonl`: one line per connection the box attempted through its broker (host:port, allowed/denied), per `api_brokers` call (method, path, status) and per session start/end; kept 14 days after the box is deleted, rotated at 16 MiB (`loosebox egress --log`). |

## Toolchains

`toolchains = [...]`; every download is checksum-verified (node, go and flutter pinnable with `toolchain_versions`), no `curl | bash` except the agent vendor's own installer.

| | |
|---|---|
| `android` | Android SDK cmdline-tools (SHA-256 pinned), platform-tools, android-35, build-tools 35.0.0, JDK; amd64 multiarch so aapt2 runs under Rosetta. |
| `docker` | Docker Engine + compose + buildx inside the box; the box user is in the docker group — except under `network = "broker"`/`"offline"`, where that group is root-equivalent and is removed. |
| `flutter` | Flutter stable (3.47.1 by default; `toolchain_versions` pins another release), release commit pinned and verified, Dart + Android artifacts precached. |
| `go` | Go from go.dev, SHA-256 verified: the newest stable release unless `toolchain_versions` pins one. |
| `java` | OpenJDK 17, JAVA_HOME. |
| `node` | Node.js 22 LTS from nodejs.org, SHA-256 verified: the newest v22 release unless `toolchain_versions` pins one; npm `min-release-age = 7`. |
| `python` | Python 3, pip, venv, pipx (Ubuntu apt). |

## Environment inside the box

| | |
|---|---|
| `LOOSEBOX=1` | Set in every shell inside a box (also `/etc/loosebox-release`). |
| `LOOSEBOX_NAME / LOOSEBOX_PROJECT / LOOSEBOX_VERSION / LOOSEBOX_AGENT` | Session identity variables. |
| `LOOSEBOX_NETWORK / LOOSEBOX_SOURCE` | The box's network and source mode. |
| `LOOSEBOX_YOLO` | 1 when the agent wrapper adds its skip-prompts flags; 0 with `--ask`. |
| `LOOSEBOX_USER / LOOSEBOX_HOME` | In provision scripts: the box user (carries your uid on the host) and their home. |
| `HTTP_PROXY / HTTPS_PROXY / NO_PROXY` | In broker mode: the allow-list proxy on the host gateway. |
| `LOOSEBOX_API_<NAME>` | Base URL of an `api_brokers` route (`http://192.168.5.2:<port>/<name>`); the credential is added on the host, never present in the box. |
| `CLAUDE_CONFIG_DIR` | Claude Code state relocated to `/loosebox/agents/claude`; `DISABLE_AUTOUPDATER=1`. |
| `CODEX_HOME` | Codex CLI state (config, login, sessions) relocated to `/loosebox/agents/codex`. |

## Host layout

| | |
|---|---|
| `~/.loosebox/config.toml` | Global config (`loosebox setup`). |
| `<project>/.loosebox.toml` | Repository config — can only shape the guest (see trust column). |
| `~/.loosebox/projects/<box>.toml` | Your per-project trusted layer (egress, tokens, mounts). |
| `~/.loosebox/lima/<box>/` | Lima instance: disks, per-box SSH key, ssh.config (LIMA_HOME). |
| `~/.loosebox/boxes/<box>.json` | Metadata, rendered template and its hash (drift detection). |
| `~/.loosebox/agents/<agent>/` | Shared agent login/state. |
| `~/.loosebox/snapshots/<box>/` | APFS-clone snapshots. |
| `~/.loosebox/ssh/config` | One `Include` per box for `loosebox code` / `ssh lima-<box>`. |
| `~/.loosebox/logs/` | `sessions.jsonl` (audit), `egress-<box>.jsonl` (per-box egress log), `broker-<box>.log` (broker child output). |

## Exit codes and outcomes

`loosebox run` for queues and scripts: the agent's status passes through; Loosebox's own outcomes use sysexits(3) codes agents do not.

| | |
|---|---|
| `0–255 (agent's)` | The command/agent finished; this is its own exit status (`outcome = "exit"`). |
| `78` | `EX_CONFIG` — `--preflight` refused the session: a declared grant does not work from inside the box. Fix the configuration; do not retry (`outcome = "preflight-refused"`). |
| `75` | `EX_TEMPFAIL` — admission refused: `max_running` reached or the memory budget (`memory_reserve`) would be exceeded. Requeue (`outcome = "admission-refused"`). |
| `69` | `EX_UNAVAILABLE` — the box became unreachable during the session (SSH lost, instance gone, guest OOM-kill when detectable). Requeue and alert (`outcome = "unreachable"`). |
| `124` | `--timeout` elapsed; the session was terminated (`outcome = "timeout"`). |
| `1` | Any other Loosebox error (configuration refused by policy, Lima failure); the message names the next command. |
| `run --result <file>` | Writes one JSON object per run — `box, agent, outcome, exit_code, reason, started, ended, duration, forwarded_env` — the same record the audit log gets. |
