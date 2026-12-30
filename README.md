<p align="center">
  <a href="https://loosebox.kasunpiyumal.com/">
    <img src="docs/assets/readme/hero.png" width="100%" alt="loosebox. Your agent, unleashed. Your machine, untouched. A sandbox for AI coding agents: one Linux VM per project, full speed, no permission prompts, and nothing else of your machine inside. Works with Claude Code (loosebox claude), Codex CLI (loosebox codex) and Antigravity CLI (loosebox agy).">
  </a>
</p>

<p align="center">
  <a href="https://github.com/loosebox/loosebox/releases/latest"><img src="https://img.shields.io/github/v/release/loosebox/loosebox?style=flat-square&labelColor=0A0D12&color=FFB224&label=release" alt="Latest release"></a>
  <a href="https://github.com/loosebox/loosebox/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/loosebox/loosebox/ci.yml?branch=main&style=flat-square&labelColor=0A0D12&label=CI" alt="CI status"></a>
  <a href="#install"><img src="https://img.shields.io/badge/macOS-13.5%2B-EEF1F5?style=flat-square&labelColor=0A0D12" alt="macOS 13.5 or newer"></a>
  <a href="#linux-experimental"><img src="https://img.shields.io/badge/Linux-KVM%20%C2%B7%20experimental-EEF1F5?style=flat-square&labelColor=0A0D12" alt="Linux with KVM, experimental"></a>
  <a href="#ci-gates-and-releases"><img src="https://img.shields.io/badge/releases-minisign%20signed-FFB224?style=flat-square&labelColor=0A0D12" alt="Releases signed with minisign"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/loosebox/loosebox?style=flat-square&labelColor=0A0D12&color=2A323E" alt="Apache-2.0 licence"></a>
</p>

<p align="center">
  <a href="https://loosebox.kasunpiyumal.com/"><b>Website</b></a> &nbsp;·&nbsp;
  <a href="#install"><b>Install</b></a> &nbsp;·&nbsp;
  <a href="#why-a-vm-per-project"><b>Why a VM</b></a> &nbsp;·&nbsp;
  <a href="docs/FEATURES.md"><b>Feature catalog</b></a> &nbsp;·&nbsp;
  <a href="docs/SECURITY.md"><b>Security model</b></a> &nbsp;·&nbsp;
  <a href="CHANGELOG.md"><b>Changelog</b></a>
</p>

<br>

Run AI coding agents (**Claude Code**, **Codex** and **Antigravity CLI**) at full speed inside a
persistent VM of their own, one per project.

Loosebox is built on [Lima](https://lima-vm.io): Apple's Virtualization framework on macOS, QEMU/KVM on Linux. It exists
because of a real supply-chain incident involving AI tooling. Each project gets its own Linux VM. The
project directory is mounted at its real path and the agent gets `sudo` with no permission prompts.
Your home directory, SSH keys, Keychain and other repositories are simply not there. Outbound traffic
can be allow-listed on the host, and credentials can stay on the host entirely (`api_brokers`).

<p align="center">
  <img src="docs/assets/readme/demo.svg" width="720" alt="A terminal: cd ~/Code/my-app, then loosebox claude. The box is created from the golden image in 14 seconds, Claude Code starts with no permission prompts, and SSH keys, Keychain and other repositories are listed as not there.">
</p>

```bash
brew install loosebox/tap/loosebox
cd ~/Code/my-project
loosebox claude        # or: loosebox codex · loosebox agy
```

That is the whole workflow. The first box on a machine builds a **golden image** (Ubuntu, toolchains and
agents; 2–4 minutes, once per toolchain set). Every further project is a copy-on-write clone of it and
is ready in about **15 seconds**. A stopped box resumes in 10–25 seconds. `loosebox golden` lists the
images; `--no-golden` builds a box from scratch.

> [!NOTE]
> **macOS 13.5+** (Apple Silicon and Intel) and **Linux with KVM** ([experimental](#linux-experimental),
> x86_64 and arm64). Windows is on the roadmap via Lima's WSL2 driver. Comparing tools? See
> [Loosebox vs the alternatives](#loosebox-vs-the-alternatives).

## Why a VM per project

<p align="center">
  <img src="docs/assets/readme/boundary.png" width="100%" alt="Diagram of the boundary. On your machine, outside the box: SSH keys, Keychain, other repositories and the rest of your home, none of them mounted. Inside the fence, a Lima VM per project, box my-app: your agent with sudo, no prompts and toolchains; the project at /Users/you/Code/my-app with the same path and uid; and an nftables funnel that lets traffic out only through the broker routes, with DNS closed and sudo removed, and secrets arriving over SSH, never on a command line. On the host, loosebox connects to the box over SSH, mounts the checkout (virtiofs on macOS, 9p on Linux), and runs api_brokers, which keep tokens on the host, and the egress broker, an allow-list that audits denials. Both reach the internet, allowed hosts only. Shown with network = broker; the default full gives ordinary outbound internet, and offline allows nothing but the host.">
</p>

A container on a Mac runs inside Docker Desktop's single shared VM, which has `/Users` file-shared
into it. Loosebox gives every project a **dedicated VM** instead, so a mistake or a malicious package
in one project lands in an empty Ubuntu: not in your home folder and not in your other projects.
Inside, the agent can install, build, run and break things freely, because nothing of value is there.

## At a glance

<p align="center">
  <img src="docs/assets/readme/bench.png" width="100%" alt="Bar chart, Loosebox against the Yolobox/Docker setup it replaced. Overhead per agent invocation on a 40 s review task: 1.4 s against 6.4 s, 4.6 times less. Warm trivial command: 0.46 s against 5.2 s, 11 times faster. Disk footprint: about 6 GB against 38.5 GB of images, 6.4 times smaller. flutter build apk, arm64 box against Docker/amd64: 308 s against 572 s, 1.9 times faster.">
</p>

Measured by testers on real repositories during private development: same task, interleaved runs.
The container column is Yolobox/Docker, the setup Loosebox replaced.

| | **Loosebox** | Yolobox / Docker |
|---|---|---|
| Second project on the machine | **18 s, +32 MB** | image reuse |
| Isolation | **a VM per project**; an escape lands in an empty Ubuntu | a container in Docker's shared VM, which sees `/Users` |
| Outbound traffic | **allow-list decided on the host**, DNS closed, denials audited | unrestricted |

## What you get

<table>
<tr>
<td width="33%" valign="top">
<img src="docs/assets/readme/icons/boundary.svg" width="28" height="28" alt=""><br>
<b>A real boundary</b><br>
A dedicated VM per project. Inside, the agent has <code>sudo</code> and no prompts; your home, keys and Keychain are not there. <a href="docs/SECURITY.md">Security model →</a>
</td>
<td width="33%" valign="top">
<img src="docs/assets/readme/icons/egress.svg" width="28" height="28" alt=""><br>
<b>Egress control</b><br>
<code>network = "broker"</code>: only the hosts you list, decided on the host, DNS closed in the guest, every denial named. <code>offline</code> for reviews. <a href="#network-modes--where-the-box-may-connect">→</a>
</td>
<td width="33%" valign="top">
<img src="docs/assets/readme/icons/untrusted.svg" width="28" height="28" alt=""><br>
<b>Untrusted repositories</b><br>
A repo's <code>.loosebox.toml</code> can shape the guest, never widen host access. <code>source = "clone"</code> mounts nothing at all. <a href="#what-a-repository-may-set">→</a>
</td>
</tr>
<tr>
<td valign="top">
<img src="docs/assets/readme/icons/speed.svg" width="28" height="28" alt=""><br>
<b>Speed</b><br>
Golden images make a second project ready in ~15 s. <code>box_dirs</code> keeps <code>node_modules</code> on the box disk (29× faster installs). 1.4 s overhead per invocation. <a href="#box_dirs--install-heavy-directories-on-the-box-disk">→</a>
</td>
<td valign="top">
<img src="docs/assets/readme/icons/agents.svg" width="28" height="28" alt=""><br>
<b>Three agents, one interface</b><br>
Claude Code, Codex CLI and Antigravity CLI. <code>agents</code> picks what a box installs; each agent's credentials reach only its own sessions. <a href="#agents">→</a>
</td>
<td valign="top">
<img src="docs/assets/readme/icons/login.svg" width="28" height="28" alt=""><br>
<b>Your login, your rules</b><br>
<code>agent_state = shared | seeded | isolated</code>. Tokens come from the environment or the Keychain and travel over SSH, never on a command line. <a href="#agent-state--where-the-login-lives">→</a>
</td>
</tr>
<tr>
<td valign="top">
<img src="docs/assets/readme/icons/toolchains.svg" width="28" height="28" alt=""><br>
<b>Toolchains</b><br>
node · go · python · docker · java · android · flutter, checksum-verified. node, go and flutter can be pinned to a release. <a href="#toolchains">→</a>
</td>
<td valign="top">
<img src="docs/assets/readme/icons/undo.svg" width="28" height="28" alt=""><br>
<b>Undo</b><br>
A copy-on-write snapshot at every session start; <code>loosebox undo</code> rolls the box back. <a href="#snapshots-and-undo">→</a>
</td>
<td valign="top">
<img src="docs/assets/readme/icons/visibility.svg" width="28" height="28" alt=""><br>
<b>Visibility</b><br>
A dashboard with guest <i>and host</i> memory, a log pane, drift detection, <code>doctor &lt;box&gt;</code> preflight and a names-only audit log. <a href="#everyday-commands">→</a>
</td>
</tr>
<tr>
<td valign="top">
<img src="docs/assets/readme/icons/unattended.svg" width="28" height="28" alt=""><br>
<b>Unattended</b><br>
A Mac mini running a queue: admission control, <code>run --timeout</code>, distinct exit codes, <code>--result</code> JSON, and tokens that never enter the box. <a href="#unattended-host--a-mac-mini-running-a-queue">→</a>
</td>
<td valign="top">
<img src="docs/assets/readme/icons/signed.svg" width="28" height="28" alt=""><br>
<b>Verifiable releases</b><br>
<code>SHA256SUMS</code> signed with minisign on every tag; the public key is in <a href="release/minisign.pub"><code>release/minisign.pub</code></a>. <a href="#ci-gates-and-releases">→</a>
</td>
<td valign="top">
<img src="docs/assets/readme/icons/docs.svg" width="28" height="28" alt=""><br>
<b>Discoverable</b><br>
<a href="docs/FEATURES.md"><code>docs/FEATURES.md</code></a> has every command, key and control on one line each. <code>loosebox docs</code> prints it; <code>llms.txt</code> is for your AI assistant.
</td>
</tr>
</table>

---

## Install

Requirements: macOS 13.5 or newer (Apple Silicon or Intel), or Linux with KVM
([experimental](#linux-experimental)). [Homebrew](https://brew.sh) is the easiest route but not
required: there are four ways in, and each one gives you Lima too.

**Homebrew (recommended)**: one command.

```bash
brew install loosebox/tap/loosebox
```

Homebrew taps `loosebox/tap`, trusts the formula automatically, pulls Lima as a dependency and
builds `loosebox` from the tagged source: there is no opaque binary download. Upgrade with
`brew upgrade loosebox/tap/loosebox`.

If Homebrew refuses to load the formula (Homebrew 6 and newer require third-party taps to be trusted),
take the explicit route:

```bash
brew tap loosebox/tap
brew trust loosebox/tap
brew install loosebox/tap/loosebox
```

**From a checkout** (to read or hack on it first):

```bash
git clone https://github.com/loosebox/loosebox.git
loosebox/install.sh      # Lima/Go via brew if missing (no brew: Lima from its release; Go must be there)
```

**With Go** (1.26+):

```bash
go install github.com/loosebox/loosebox/cmd/loosebox@latest
loosebox setup           # offers to install Lima if it is missing
```

**Release binary** (no Homebrew, no Go): every release carries `loosebox-darwin-arm64`, `-darwin-amd64`,
`-linux-amd64` and `-linux-arm64`, with a `SHA256SUMS` signed by the release key.

```bash
os=$(uname -s | tr 'A-Z' 'a-z'); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
base=https://github.com/loosebox/loosebox/releases/latest/download
curl -fsSL -O "$base/loosebox-$os-$arch" -O "$base/SHA256SUMS" -O "$base/SHA256SUMS.minisig"
minisign -Vm SHA256SUMS -P RWTnujZJtObBa60+7XYX6GdbScEP0Dux8CugsZ3ByKmnGU1Y3Cg08vXf   # the release key
grep " loosebox-$os-$arch\$" SHA256SUMS | shasum -a 256 -c -
mkdir -p ~/.local/bin && install -m 0755 "loosebox-$os-$arch" ~/.local/bin/loosebox
loosebox setup           # offers to install Lima if it is missing
```

The signature check is the step that proves the binary is ours: the checksum alone only catches a
corrupted download. `minisign` comes from your package manager (`apt install minisign`, …); the key is
also in [`release/minisign.pub`](release/minisign.pub) and in every release's notes. Without
Homebrew, `loosebox setup` downloads the Lima release Loosebox is tested with into
`~/.loosebox/tools/lima` (checked against Lima's `SHA256SUMS`) and keeps it at that version.
**`loosebox upgrade`** keeps the binary current: it verifies each new release with the same key, built
into loosebox, before replacing itself (`loosebox upgrade --check` only looks).

### Coming from Corral

Loosebox was called Corral until version 0.12. To switch:

- **Homebrew:** `brew uninstall corral-sh/tap/corral && brew install loosebox/tap/loosebox`
- **Release binary:** `corral upgrade` once, then rename the file from `corral` to `loosebox`.

The first `loosebox` command copies your settings and agent logins from `~/.corral` to `~/.loosebox`. Boxes
are built again on the next launch. `~/.corral` is left untouched; before you delete it, check that it does not hold
another product's data, because an unrelated macOS tool called Corral uses the same folder. To free the disk space of the
old boxes, run `corral delete --all` before you uninstall Corral. A project's `.corral.toml` still works, with a warning: rename it to
`.loosebox.toml`.

### Linux (experimental)

Loosebox runs on Linux with the same commands and the same boundary. Boxes run on QEMU/KVM instead of
Apple Virtualization, and CI boots real boxes on Linux for every pull request. It is marked
experimental because it has had less time in daily use than the Mac path.

- **KVM** usable by you: `/dev/kvm` must exist (virtualization enabled in the firmware; in a cloud VM,
  an instance type with nested virtualization) and you must be in the `kvm` group
  (`sudo usermod -aG kvm $USER`, then log in again).
- **QEMU**: `sudo apt install qemu-system-x86 qemu-utils ovmf` (arm64: `qemu-system-arm qemu-utils
  qemu-efi-aarch64`), or `sudo dnf install qemu-kvm qemu-img edk2-ovmf` on Fedora.
- **Loosebox and Lima**: `brew install loosebox/tap/loosebox` with Homebrew on Linux. Or run
  `install.sh` from a checkout: without Homebrew it installs Lima from its GitHub release
  (checksum-verified) into `~/.loosebox/tools/lima`, and builds Loosebox with your Go. Or take the
  [release binary](#install) with no Homebrew and no Go: `loosebox setup` then fetches Lima.

`loosebox doctor` checks all of it and names the fix. What differs from macOS:

| | macOS | Linux |
|---|---|---|
| VM | Apple Virtualization (`vz`) | QEMU with KVM |
| Project mount | virtiofs | 9p (no `virtiofsd` needed; measured as fast as virtiofs) |
| Golden clones and snapshots | APFS clonefile | thin qcow2 overlays on a read-only base in `~/.loosebox/goldens/` |
| `keychain_env` | macOS Keychain | refused with the remedy: export the variable or use `env_file` |
| `rosetta` | Apple Silicon | refused (amd64 boxes need an amd64 host) |
| Box memory (`list`, dashboard, `memory_reserve`) | `footprint(1)` of the VM process | resident memory of the QEMU process |

Both host mounts are slow for trees with many small files, and 9p a little more so, so on Linux
`box_dirs` (for `node_modules` and the like) and `source = "clone"` matter more.

Then:

```bash
loosebox setup           # 1 minute: prerequisites + defaults (CPUs, RAM, toolchains…)
cd ~/Code/<project>
loosebox claude          # builds the box, starts Claude Code inside it
loosebox codex           # or Codex, or `loosebox agy` for Antigravity (see Agents below)
```

Log in once inside the box: `/login` in Claude, `codex login --device-auth` for Codex, `agy` for
Antigravity (it prints a URL; paste the code back). The login is stored in `~/.loosebox/agents/<agent>`
and reused by every box (`agent_state = "shared"`). Or export the agent's API key on your machine and it
is forwarded to that agent's sessions.

**Upgrading later:** `loosebox upgrade` runs `brew upgrade`, or for a checkout install pulls and
rebuilds, or for a downloaded release binary replaces itself with the latest release after
verifying its signature (`loosebox upgrade --check` only looks). A release that changes the Lima template (mounts, provisioning, resources; the changelog
says so) leaves existing boxes showing *config changed* in `loosebox list`. Run `loosebox rebuild` once
per box to pick it up.

## Agents

| | **Claude Code** | **Codex CLI** | **Antigravity CLI** (Google) |
|---|---|---|---|
| Launch | `loosebox claude` | `loosebox codex` | `loosebox agy` (or `loosebox antigravity`) |
| Installed | by default | when `agents` (or `default_agent`) names it | when `agents` names `antigravity` |
| Log in once | `/login` inside Claude | `codex login --device-auth` | `agy`, then paste the code back |
| State | `~/.loosebox/agents/claude` | `~/.loosebox/agents/codex` | `~/.loosebox/agents/antigravity` |

<details>
<summary><b>Full agent reference</b>: install source, forwarded variables, flags, broker hosts, imported config</summary>
<br>

| | **Claude Code** | **Codex CLI** | **Antigravity CLI** (Google) |
|---|---|---|---|
| From | Anthropic's installer, `claude.ai/install.sh` | the release binary from `github.com/openai/codex`, verified against the sha256 digest GitHub records for it (no npm) | Google's installer, `antigravity.google/cli/install.sh`, which checks the sha512 in Google's release manifest (no npm) |
| Log in once | `/login` inside Claude | `codex login --device-auth` (a code, no browser callback) or `printenv OPENAI_API_KEY \| codex login --with-api-key` | `agy`: open the printed URL on your machine, sign in with Google, paste the code back |
| Host variables forwarded (to its own sessions only) | `ANTHROPIC_API_KEY`, `CLAUDE_CODE_OAUTH_TOKEN` | `OPENAI_API_KEY`, `CODEX_API_KEY` | none: sign-in only (API-key auth is not verified yet) |
| Yolo (default) | `--dangerously-skip-permissions` | `--dangerously-bypass-approvals-and-sandbox` | `--dangerously-skip-permissions` |
| `--ask` | Claude's own prompts | Codex's approval prompts, with `--sandbox danger-full-access`: Codex's Linux sandbox needs user namespaces that Ubuntu 24.04's AppArmor denies in the box, so the VM is the sandbox | Antigravity's own prompts; its `--sandbox` stays opt-in |
| State (login, settings, history) | `~/.loosebox/agents/claude` (`CLAUDE_CONFIG_DIR`) | `~/.loosebox/agents/codex` (`CODEX_HOME`) | `~/.loosebox/agents/antigravity`; `~/.gemini` and `~/.config/antigravity` in the box are links into it (agy has no variable to relocate them) |
| Broker hosts it adds | `api.anthropic.com`, `*.anthropic.com`, `platform.claude.com` | `api.openai.com`, `auth.openai.com`, `chatgpt.com` | `oauth2`, `www`, `daily-cloudcode-pa`, `cloudcode-pa`, `aicode`, `businessaicode` `.googleapis.com` |
| `--import-config` copies | `~/.claude/{CLAUDE.md,settings.json,skills,agents,commands}` | `~/.codex/{config.toml,AGENTS.md,prompts,skills}` | `~/.gemini/{GEMINI.md,config/skills,config/workflows,antigravity-cli/settings.json}` |

</details>

Enable Codex for every box, or for one:

```toml
# ~/.loosebox/config.toml (every box), or ~/.loosebox/projects/<box>.toml (one box)
agents = ["codex"]                 # unioned with the default ["claude"]; then `loosebox rebuild <box>`
# agents = ["antigravity"]         # Google's Antigravity CLI (`loosebox agy`)

# a Codex-only box:  agents = []  +  default_agent = "codex"
```

A repository may put `agents` in its `.loosebox.toml` too, since it only installs a CLI in the guest.
But an agent **only the repository** enabled gets its own empty login in that box (your shared
`~/.loosebox/agents/<agent>` is not mounted for it) and, in broker mode, none of its API hosts. The
launcher says so and names the line for your own file. Launching an agent the box was not built with
names the file to edit and the `rebuild` it takes. `loosebox agents` lists both and whether a login is
stored.

Antigravity's self-update is turned off in the box (`AGY_CLI_DISABLE_AUTO_UPDATE=true`; a rebuild
updates it). In broker mode its usage logging to `play.googleapis.com`, which has no opt-out, shows
up as recurring denials in `loosebox egress`; the agent works without it. Adding an agent is a template
change for that box only: a Claude-only box renders exactly as before, so existing boxes are not
drifted.

## Everyday commands

| Command | What it does |
|---|---|
| `loosebox claude` · `loosebox codex` · `loosebox agy` `[-- args]` | Start the agent in this project's box (`--ask` keeps the agent's own prompts) |
| `loosebox` | **Dashboard**: every box, status, live CPU/RAM/disk. `enter` launches, `h` shell, `s` start/stop, `l` log pane, `x` delete |
| `loosebox shell` | Interactive shell in the box |
| `loosebox run <cmd>` | One command in the box, e.g. `loosebox run make test` |
| `loosebox list [--json]` · `info` · `logs` | Status table (read-only; `--json` adds live guest metrics per running box) · details of one box · boot/provisioning log |
| `loosebox stop [--all]` | Free the RAM; the next start takes ≈ 20 s |
| `loosebox rebuild` | Apply config changes (resources, toolchains, mounts) |
| `loosebox code` | Open the project *inside the box* in VS Code (`--editor cursor` / `jetbrains`) over SSH |
| `loosebox egress` | Network mode, allow-list, every destination the box attempted (allowed/denied, with counts) and its API-broker calls; `--log` for the raw per-box record |
| `loosebox snapshot create <tag>` | Snapshot the box disk (copy-on-write, instant); `restore` rolls back |
| `loosebox undo` | Roll back to the snapshot taken at the last session start (`snapshot = "auto"`) |
| `loosebox audit` | Who launched what, where, with which variables |
| `loosebox doctor [box]` | Check the host. **With a box**: preflight from inside it (agent, toolchains, controls active, every `git_tokens` host and `egress` entry reachable, granted variables set, provision scripts OK); `--json`; `run --preflight` gates a session on it |
| `loosebox agents import claude` (or `codex`) | Copy your `~/.claude` commands, skills, agents, settings and `CLAUDE.md` (or `~/.codex` config, `AGENTS.md`, prompts and skills) into the agent's box state, never credentials; every box sees them |
| `loosebox gc` | Stop boxes idle longer than their `idle_stop` (also runs on launch and in the dashboard, never from `list`) |
| `loosebox delete` | Remove the VM; the project and the login are kept |

The first run in a project asks before building its box (a wrong directory is a 3 GB accident):
`--yes` skips the question and `--no-create` refuses instead. Non-interactive runs (`LOOSEBOX_PLAIN=1`,
no TTY) never ask. Every command accepts `-C <dir>` to act on another project and `--box <name>` to
pick a box explicitly. Tab completion: `loosebox completion zsh`.

## Configuration

Three TOML files, resolved **flags › host per-project › project › global › defaults**. Lists
(packages, env, mounts…) are unioned, so a project adds to the global set. `loosebox config` prints the
resolved result and which files contributed. Changing anything that shapes the VM marks the box as
*drifted* until you `loosebox rebuild`.

**`~/.loosebox/config.toml`**, yours, written by `loosebox setup`:

```toml
default_agent  = "claude"
agents         = ["claude"]          # + "codex"; default_agent is always installed
cpus           = 4
memory         = "4GiB"              # measured default; "6GiB" with docker or big Go builds
disk           = "60GiB"             # sparse: only used space costs anything
toolchains     = ["node"]            # node | go | python | docker | java | android | flutter; [] = none
yolo           = true                # skip the agent's own permission prompts
stop_on_exit   = false
idle_stop      = "30m"               # stop a box with no session for 30m ("off" to keep RAM held)
snapshot       = "auto"              # clone the box disk at each session start; `loosebox undo` rolls back
snapshots_keep = 3
git_identity   = true                # forward user.name / user.email only
git_tokens     = { "git.example.com" = "MY_TOKEN" }       # HTTPS pushes from the box (user oauth2)
# narrower: a deploy token, with its own username; the variable may come from keychain_env
# git_tokens = { "git.example.com" = { token = "DEPLOY_TOKEN", user = "gitlab+deploy-token-1" } }
```

**`<project>/.loosebox.toml`**, the repository's. Commit it so the team shares one box definition
(`loosebox config init` writes a commented template):

```toml
toolchains       = ["node", "go", "docker"]
rosetta          = true                              # amd64 binaries / containers in the arm64 box
packages         = ["default-mysql-client", "protobuf-compiler"]
env              = ["APP_ENV=dev"]                   # literal values only
provision        = ["scripts/box-setup.sh"]          # runs at the end of provisioning
hide             = [".env", "secrets/"]              # shown empty inside the box
box_dirs         = ["node_modules", "build"]         # on the box disk: 29× faster installs, empty on the host
network          = "offline"                         # no egress; sudo removed
readonly_project = true                              # a project may tighten, never loosen
profile          = "strict"                          # or one named bundle instead of the keys above
```

**`~/.loosebox/projects/<box>.toml`**, yours, per project, outside the repo (`loosebox config init --host`
writes a template). This is where per-project privilege goes, now that the repo file cannot grant it:
`ssh_agent = true` for one project, an extra mount, a token for a second git host. It wins over the
repo file and is keyed by the **effective box name**: `~/.loosebox/projects/<name>.toml` for a box named
with `--box <name>` (or `name =`), otherwise the file of the name derived from the project path. So a
runner that names its own boxes gets its per-box `readonly_project`, `mounts`, `egress` and
`env_file` like everyone else. `loosebox config` shows which file applies.

### What a repository may set

**The project file is not trusted.** It is written by whoever controls the repository you are about
to sandbox, so it can only shape the guest. Keys that widen what the box reaches on your machine
(`ssh_agent`, `mounts`, `git_tokens`, `forward_env`, `env_from_host`, `keychain_env`, `name`, and bare
`"KEY"` entries in `env` that forward a host variable) are refused there and the box does not start;
put them in `~/.loosebox/config.toml`. `yolo`, `readonly_project`, `agent_state`, `no_env_passthrough`,
`protect_git_metadata` and `network` may only be made stricter by a project, and `cpus` / `memory` are
capped against the host.

### Profiles

Profiles bundle the security keys so a guarantee is written once and tested once
(`internal/policy/profile.go`, `TestStrictProfileHasNoSudoAndNoEgress`) instead of being reconstructed
from N flags. A profile is a **floor**: keys may tighten beyond it, never loosen below it, whichever
file or flag set them.

| `profile =` | Guarantees |
|---|---|
| `"default"` | outbound internet; each key stands alone |
| `"offline"` | `network = "offline"`: no egress except to the host, `sudo` removed |
| `"strict"` | `network = "broker"` + `agent_state = "isolated"`, `ssh_agent = false`, `no_env_passthrough = true`, `protect_git_metadata = true` |

A project may raise the profile, never lower it; `--profile strict` raises it for one launch;
`loosebox info` prints the effective profile.

`strict` means **no ambient environment**. `forward_env` and the agent's own credential variables
(Claude's `CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY`; Codex's `OPENAI_API_KEY`, `CODEX_API_KEY`)
are *not* forwarded even when the host has them: `loosebox config` marks `forward_env` as suppressed and
the launcher warns per dropped variable. The explicit paths still work under `strict` and are the
intended ones: `keychain_env`, `env_from_host`, `env`, `env_file`, or `api_brokers` so the token never
enters the box at all.

## Network modes — where the box may connect

| `network =` | Egress | Enforced |
|---|---|---|
| `"full"` (default) | outbound internet, like a container | — |
| `"broker"` | **only the hosts in `egress`**, through an allow-list proxy `loosebox` runs on your machine (`127.0.0.1:<port>`, loopback only); everything else, DNS included, is rejected in the guest and `sudo` is removed | decision on the host (outside the boundary); funnel in the guest (nftables) |
| `"offline"` | nothing except the host itself | guest (nftables), `sudo` removed |

A project may tighten `full → broker → offline`, never loosen. `egress` is **trusted-only**: a
repository cannot add hosts. It may ask in its README, and you copy them into
`~/.loosebox/projects/<box>.toml`:

```toml
network = "broker"
egress  = ["registry.npmjs.org", "*.golang.org", "proxy.golang.org", "git.example.com:8443"]
```

On top of `egress`, each installed agent adds its own API and login hosts: Claude's
`api.anthropic.com`, `*.anthropic.com` and `platform.claude.com` (the OAuth token refresh); Codex's
`api.openai.com`, `auth.openai.com` and `chatgpt.com`; Antigravity's six `*.googleapis.com` hosts (see
[Agents](#agents)). Hosts named in `git_tokens` are added automatically. `loosebox egress` prints the
effective list.

Entries are exact hosts or `*.suffix` (subdomains only), ports 80/443 unless `:port` is given; IP
literals never match. Every tool that honours `HTTP(S)_PROXY` works (apt, npm, pip, go, git over
https, curl, Claude Code); anything that ignores it fails, which is the control working. SSH-based git
is not carried; use `git_tokens` over https. The broker is a child process started with the box and
stopped with it (no daemon); a session refuses to start if it is not answering.

Every destination the box **attempts** through the broker, allowed or denied, is recorded by name in
`~/.loosebox/logs/egress-<box>.jsonl`, with a marker per session, so "what did that run try to reach?"
is answered after the fact. `loosebox egress` shows the destinations deduplicated with counts (denied
first) and the fix for a blocked install; `loosebox egress <box> --log` prints the record in order,
`--since 24h` narrows it, `--json` feeds a supervisor. The log outlives the box (`gc` removes it 14
days after a delete). Provisioning (toolchains, packages, project scripts) still runs online on first
boot; the lockdown follows it.

### API access without the token entering the box — `api_brokers`

A reviewer inside a box needs an API, such as a code host or an issue tracker. Handing it a personal
token is the broadest credential in the narrowest place. `api_brokers` puts the credential on the host instead:

```toml
# ~/.loosebox/config.toml: trusted layers only; a repository cannot grant a credential
[[api_brokers]]
name     = "review"
upstream = "https://api.example.com"
token    = "MY_TOKEN"            # host variable: exported, env_file, or keychain_env
header   = "X-API-Key"           # auth = "header" (default) · "bearer" · "basic" (+ user = "…")
allow    = [
  "GET  /v1/projects/42/**",                   # read the project: changes, diffs, builds
  "POST /v1/projects/42/changes/*/comments",   # comment on a change, nothing else
]

[[api_brokers]]
name     = "tickets"
upstream = "https://tickets.example.com"
token    = "TICKETS_TOKEN"
auth     = "basic"
user     = "me@example.com"
allow    = ["GET /api/issues/*"]
```

Inside the box the route is `$LOOSEBOX_API_REVIEW` (`http://192.168.5.2:<port>/review`):

```bash
curl -s "$LOOSEBOX_API_REVIEW/v1/projects/42/changes/7/diff"    # 200, via the host
curl -s -X DELETE "$LOOSEBOX_API_REVIEW/v1/projects/42"         # 403 api-denied
```

The broker on the host matches method + path against `allow` (`*` one segment, `**` the rest), drops
any credential the box sent, adds the real one and forwards over TLS. The token is never in the box's
environment, files or process list; a compromised session can make exactly the listed calls and no
other. Every call is audited (method, path, status, never a body) in the audit log and in the box's
egress log, and `loosebox egress <box>` shows the routes, counts and recent denials. Works in
`network = "full"` and `"broker"` (the route uses the same gateway port the firewall already
permits); `doctor <box>` probes each route. Not available in `offline`.

## Source modes — how the code reaches the box

| `source =` | What the box sees | Host sees agent writes | Use it for |
|---|---|---|---|
| `"mount"` (default) | your checkout, live, at its real path (virtiofs on macOS, 9p on Linux) | immediately | everyday work: edit in your editor, agent in the box |
| `"clone"` | **nothing from the host.** At session start the box clones the repository (origin + current branch of your checkout, or `--repo URL[@ref]` with no checkout at all) into the same path, using your `git_tokens` credential | only what the agent **pushes** | review/audit sessions, the unattended queue, untrusted repositories: there is nothing a hostile checkout can leave for your machine to run |

```bash
loosebox claude --repo git@git.example.com:group/project.git@feature/x   # no checkout needed
cd ~/Code/project && loosebox claude --dry-run    # with source = "clone" in config: shows what would be cloned
```

Clone mode needs `git_tokens = { "<host>" = "<HOST_VAR>" }` for the origin host in your global config
(the box has no SSH keys); the session refuses to start otherwise. A project may set
`source = "clone"` but never `"mount"`. `protect_git_metadata` and `hide` are unnecessary in clone
mode and skipped. `source = "sync"` (copy in, reviewed diff, write back once) is planned.

**Editing in clone mode:** there is no host checkout to edit, so attach an editor to the box.
`loosebox code` opens the project in VS Code's Remote-SSH (`--editor cursor` likewise;
`--editor jetbrains` prints the Gateway settings). It connects to the ssh alias `lima-<box>`. Lima
regenerates the box's `ssh.config` (and port) on every start, so Loosebox keeps `~/.loosebox/ssh/config`
with one `Include` per box and, after asking once (or with `--yes`), adds a single `Include` of that
file to `~/.ssh/config`. Nothing else in `~/.ssh` is touched, and the same alias works for
`ssh lima-<box>` and in mount mode to inspect the guest.

## Inside the box — guest controls

### `box_dirs` — install-heavy directories on the box disk

The host mount (virtiofs on macOS, 9p on Linux) is fine for source files and slow for trees with tens
of thousands of small files: a tester
measured `yarn install` at **1453 s on the mount against 50 s on the box disk** (87 435 files), and
`npm ci` at 1586 ms against 556 ms. Instead of giving up mount mode, list those directories:

```toml
box_dirs = ["node_modules", ".dart_tool", "build", ".gradle"]
```

Each one is bind-mounted from the box's own disk (`/loosebox/local/<dir>`, owned by the box user) over
the project path before every session, so installs and builds run at disk speed and the rest of the
checkout stays live on the host. The host sees the directory **empty**: run installs in the box, not on
both sides. Contents survive reboots, not `loosebox rebuild`. Entries are confined to the project
(relative, no `..`, never `.git`); a repository may set this key (it only shapes the guest). Not
applied in clone mode, where everything is on the box disk already.

### Offline mode

`network = "offline"` (or `--offline`) is for review and audit sessions. Once provisioning has
finished, nftables inside the box rejects every outbound connection except to the host
(`host.lima.internal`), and the box user's `sudo` and every root-equivalent group (`docker`, `lxd`,
`disk`) are removed so the agent cannot lift the rule. This happens before any repository `provision`
script runs, and again before every session. The box is fully provisioned first, so toolchains and
the agent still install; anything else must be added via `packages` / `provision` and a
`loosebox rebuild`. A project may set this but never unset it.

### Hidden paths

`hide` lists project paths the box must not see: an empty, box-owned file (or empty directory) is
mounted over each one inside the VM, so `.env` reads empty and anything the agent writes there stays
in the box. Paths are relative to the project, with `dir/` for directories. It is hygiene, not a
boundary: `sudo` inside the box can undo it.

### Git metadata

By default the box sees a **guest-local copy of `.git/config` and an empty `.git/hooks`** in place of
the host's (`protect_git_metadata = true`). Those two are executed by your machine at its next git command
and appear in no diff, so an agent's edits to them stay inside the box. Commits, branches and pushes
work as usual. The one visible cost is that commands rewriting the repo config
(`git config --local`, `git remote add`, `git branch -u`) fail inside the box: make those changes on
the host, or use `git config --global` for box-local ones.

### Rosetta

`rosetta = true` turns on Lima's Rosetta 2 integration (Apple Silicon Macs only; refused on Linux): amd64 ELF binaries and
`docker run --platform linux/amd64` run near-native inside the arm64 box, without an emulated x86 VM.
It needs a rebuild; `loosebox doctor` tells you if Rosetta is not installed on the Mac.

## Agent state — where the login lives

| `agent_state =` | The box sees | Trade-off |
|---|---|---|
| `"shared"` (default) | `~/.loosebox/agents/<agent>` mounted read-write | one login for every box; a compromised box can read **or overwrite** the login all the others use |
| `"seeded"` | a read-only copy of that directory, copied onto the box's own disk at first boot | the box starts logged in but later refreshes stay local, so an overwrite cannot reach other boxes; the token copy is still readable inside. **One box per seed:** Claude Code's refresh token is single-use (measured). The first copy to refresh invalidates every other copy *including the host login*, so a second seeded box fails at the first token expiry with "OAuth session expired". Not a default for that reason |
| `"isolated"` | nothing | log in once per box; nothing of your host login enters it |

Tighten-only for a project (`shared → seeded → isolated`); `shared_agent_state = true/false` is the
deprecated alias for `shared`/`isolated`. Read-only mounting of the shared directory is not an option:
Claude Code rewrites its credentials on OAuth refresh. Per-box tokens would close the read exposure;
until then `isolated` is the only mode that keeps the host login out entirely.

### Tokens from the Keychain or a file

The token does not have to live in every shell. `keychain_env = ["CLAUDE_CODE_OAUTH_TOKEN"]` in
`~/.loosebox/config.toml` reads it at launch from the macOS Keychain (a generic password whose
*service* is the variable name) and forwards it over SSH like any other variable:

```bash
security add-generic-password -a "$USER" -s CLAUDE_CODE_OAUTH_TOKEN -w '<token>' -U
```

An exported variable wins, and a missing item refuses to start. The Keychain is macOS-only: on Linux,
`keychain_env` refuses with the remedy, which is to export the variable or use `env_file` (below). Trusted layers only: a repository
cannot name a Keychain item. macOS asks once per binary whether `loosebox` may read the item. A failure
names its cause: *no item* (add one), *cannot be unlocked here* (no GUI session; see `env_file` below)
or *exists but this process may not read it* (add the item with `-A`, or `-T /path/to/loosebox`; do not
add a second item).

On a host with no login session (a Mac mini running a queue under launchd) or a Linux host, there is no unlocked
login keychain, so `keychain_env` has nothing to read. `env_file = "~/.loosebox/env"` (trusted layers only)
names a `KEY=value` file consulted after the exported environment and before the Keychain. It must be
a regular file you own, mode 0600, under your home directory, or the launch refuses. Values never
appear in logs: the audit records `NAME<-env_file`.

A forwarded `CLAUDE_CODE_OAUTH_TOKEN` / `ANTHROPIC_API_KEY` is used directly: a fresh state directory
is seeded with Claude Code's "onboarding done" flag, so the first run does not stop at *Select login
method*. An existing login is never touched.

### Team skills and commands inside the box

The box does not see `~/.claude` (that is the point), so a `/review-mr` command that lives in
`~/.claude/commands` does not exist inside it until you put it there. Two supported ways:

| | How | When |
|---|---|---|
| **Import (copy)** | `loosebox agents import claude`, or `loosebox claude --import-config` once | the usual case: `~/.claude/{CLAUDE.md,settings.json,skills,agents,commands}` are copied into the agent's box state (`~/.loosebox/agents/claude`), which every box mounts. Credentials are never copied. Re-run after you change a command. |
| **Mount (live)** | in `~/.loosebox/config.toml` or the per-project host file: `mounts = ["~/Code/team-skills/commands:/loosebox/agents/claude/commands:ro"]` | a shared team repository of skills that should update without re-importing. Read-only, trusted layers only: a repository cannot mount anything. |

A copy is what a policy of *skills over MCPs* wants: nothing inside the box self-updates, and the
audit log shows what was imported and when.

## Toolchains

| Name | Installs | From |
|---|---|---|
| `node` (default) | Node.js 22 LTS (the newest v22 release, or the one in `toolchain_versions`), npm with `min-release-age = 7` | nodejs.org tarball, SHA256 verified against that release's `SHASUMS256.txt` |
| `go` | the newest stable Go, or the release in `toolchain_versions` | go.dev tarball, SHA256 verified against go.dev/dl metadata |
| `python` | Python 3, pip, venv, pipx | Ubuntu apt |
| `docker` | Docker Engine + compose + buildx **inside the box** | Ubuntu apt |
| `java` | OpenJDK 17, `JAVA_HOME` | Ubuntu apt |
| `android` | Android SDK (`platform-tools`, `platforms;android-35`, `build-tools;35.0.0`, licences accepted) + JDK 17; on an arm64 box enables **amd64 multiarch** so `aapt2` runs under Rosetta (needs `rosetta = true`) | cmdline-tools from dl.google.com, SHA256 pinned; components via sdkmanager |
| `flutter` | Flutter stable (3.47.1, or the release in `toolchain_versions`) + Dart, Android artifacts precached; SDK owned by the box user | github.com/flutter/flutter at the release tag, **commit hash pinned and verified** (arm64 Linux has no tarball) |

`toolchains` is unioned across layers, except that an explicit `toolchains = []` means **none**: a
project that does not want Node.js does not get it; an omitted key keeps the default `["node"]`.

Unpinned, `node` and `go` install whatever release is newest **on the day the box or its golden image
is built**. The checksum comes from the same place that chose the version, so it catches a corrupt
download but pins nothing, and two goldens built weeks apart hold different versions. The
provisioning log prints the release it resolved, ready to paste into a pin. Pin them when you need
reproducible boxes or a minimum release age:

```toml
toolchains         = ["node", "go"]
toolchain_versions = { node = "22.23.2", go = "1.25.14" }        # exact releases; old ones work too
```

A team that pins Flutter (FVM, `.fvmrc`) pins the box the same way, in the repository's own file,
since it only changes what the guest installs:

```toml
toolchains         = ["flutter", "android", "java"]
toolchain_versions = { flutter = "3.44.2" }                      # or "3.44.2@<40-hex commit>" to verify the commit too
```

`toolchain_versions` is merged per toolchain, later layers winning: a pin in `~/.loosebox/config.toml`
is a default the repository's `.loosebox.toml` can override, and one in the trusted
`~/.loosebox/projects/<box>.toml` overrides the repository. It is a reproducibility control, not a
containment one: code in the box can always fetch another runtime into the user's home.

Each pinned release is its own golden image (the version is part of its identity), so two projects on
different releases never share one. Without `@commit` the tag comes over TLS from github.com and the
provisioning log prints the commit it resolved to, ready to paste in; `doctor <box>` fails the
toolchain check when the installed release is not the pinned one.

**Android/Flutter boxes:** `memory = "8GiB"` and `rosetta = true`. A tester's `flutter build apk` in
the box took 308 s against 572 s on Docker/amd64; `adb` reaches a device on the host via `192.168.5.2`.
Gradle fetches from `dl.google.com`, `maven.google.com`, `repo.maven.apache.org`,
`services.gradle.org` and `storage.googleapis.com` (Flutter); add them to `egress` in broker mode.

**Alpine / musl builds** (reproducing an Alpine CI image): the box is Ubuntu by design, since every
guest control is a systemd unit, so run the same container CI does, inside the box:

```toml
toolchains = ["docker"]
```

```bash
docker run --rm -v "$PWD":/w -w /w alpine:3.20 sh -c 'apk add build-base && make'
```

Under `network = "broker"` or `"offline"` the box user is **not** in the `docker` group and the
socket is root-only: the daemon runs containers as root with any path mounted, so the group is root
by another name, and those modes exist to take root away. Docker is still installed; the agent just
cannot drive it. Use `network = "full"` for container work.

Anything else: `packages = [...]` (apt) or a `provision` script. The agent can also
`sudo apt install` whatever it needs during a session.

## Provision scripts

`provision = ["scripts/box-setup.sh"]` runs repository scripts at the end of provisioning (they re-run
on every boot, so keep them idempotent). A script runs **as the box user**; add the line
`# loosebox: system` to run it as root. That is allowed in `network = "full"` only, because in
offline/broker mode a repository must not be able to pre-empt the in-guest controls. For the same
reason a script there runs **without `sudo` or the `docker` group**: they are dropped before project
scripts run, so install system packages with `packages = [...]` instead. Every script gets a generated
header, so these are always defined:

| Variable | Value |
|---|---|
| `LOOSEBOX_USER` / `LOOSEBOX_HOME` | the box user and their home. They carry your **uid on the host**, so `uid 1000` and `SUDO_USER` are both wrong; `chown "$LOOSEBOX_USER"` what you install |
| `LOOSEBOX_NETWORK` / `LOOSEBOX_SOURCE` | `full` \| `broker` \| `offline`, `mount` \| `clone` |

A script that exits non-zero **fails the start**: `loosebox` reports
`provision script scripts/box-setup.sh exited 1 — see loosebox logs <box>` instead of starting a session
in a half-provisioned box. Fix the script and `loosebox rebuild`.

## Snapshots and undo

`loosebox snapshot create <tag>` clones the box's VM disk (`disk` + NVRAM) copy-on-write: an APFS clone
on macOS; on Linux a copy of the box's thin qcow2 overlay (reflinked on btrfs/XFS). Either way it is
fast and costs only the blocks the box changed. `snapshot = "auto"` takes one at
every session start **when the box is stopped** (the normal case with `idle_stop`; a running box is
skipped with a note, because stopping it would cost a boot) and keeps the last `snapshots_keep`.
`loosebox undo [box]` stops the box and restores the newest (`--tag` for a manual one, `--start` to boot
afterwards).

> [!WARNING]
> With `source = "mount"` the **project directory is not in the snapshot**: it lives on your machine, so
> use git. With `source = "clone"` the repository is on the VM disk and is rolled back too.

Lima's own `limactl snapshot` is unimplemented for the vz driver, which is why these are Loosebox's (the
same on both hosts).

## Unattended host — a Mac mini running a queue

Loosebox was built for a person at a keyboard; a queue that starts one box per task (automated MR
review, `@bot` replies, an issue-driven task runner) needs *bounded, machine-readable outcomes*. What
the runner uses, in the order it matters:

```toml
# ~/.loosebox/config.toml on the runner (trusted layer; a repository can set none of these)
env_file       = "~/.loosebox/env"     # KEY=value, chmod 0600: launchd has no login keychain to read
max_running    = 2                   # admission: never start a third box
memory_reserve = "8GiB"              # …and never start one the RAM cannot carry (measured footprints)
timeout        = "45m"               # a hung agent cannot hold a 12 GiB box indefinitely
idle_stop      = "10m"               # stopping is how memory comes back (the box has no balloon)
source         = "clone"             # nothing of the runner is mounted; the box clones the repository
```

```bash
LOOSEBOX_PLAIN=1 loosebox -C "$checkout" run --preflight --result "$out/result.json" -- claude -p "$prompt"
case $? in
  0)   ;;                       # the agent finished; its output is the result
  78)  echo "config refused";;  # --preflight failed: fix the grant, do not retry
  75)  requeue ;;               # admission refused (max_running / memory); try later
  69)  requeue; alert ;;        # the box died or SSH was lost mid-session
  124) fail "timeout" ;;        # --timeout elapsed; the session and its processes were ended
  *)   fail "agent exit $?" ;;  # the agent's own non-zero status
esac
```

`result.json` carries `outcome`, `exit_code`, `reason`, `duration` and the forwarded variable *names*:
the same record the audit log gets. The full table is in
[`docs/FEATURES.md`](docs/FEATURES.md#exit-codes-and-outcomes).

- **After a host reboot** every box is stopped and nothing needs restarting. `run` boots a stopped box
  on demand (≈ 25 s); box disks, `box_dirs` and snapshots survive, and `loosebox gc` / `idle_stop` keep
  doing their job.
- **Polling:** a supervisor may poll `loosebox list --json` freely. `list` is **read-only** (it never
  stops a box; the idle sweep runs on launch, in the dashboard and via `gc`), and for every running
  box the JSON carries live `Load`, `MemUsed`/`MemTotal`, `RootUsed`/`RootSize` and `Uptime` next to
  `HostMem` (the host's real cost); a failed probe fills `MetricsErr` instead of zeros. A box booting
  for a session is never idle, however long ago its previous session ended.
- **Disk:** `loosebox upgrade` prunes golden images no box references; `doctor` warns under 20 GiB or
  10 % free and names what would free the most.
- **Credentials:** the audit log (`~/.loosebox/logs/sessions.jsonl`, `loosebox audit`) records launches,
  refusals, outcomes and variable names, never values.

Overhead under load, measured by a tester on a 12-core/32 GB Mac with three boxes busy (a Flutter
build plus two Claude reviews): 4.2–4.7 s per `loosebox run` invocation against 1.4 s idle; load
5.4–7.4, swap stable, total VM footprint 12.4 GB against 24 GiB of caps. The headline figure is the
idle one.

## How it works

<p align="center">
  <img src="docs/assets/readme/lifecycle.png" width="100%" alt="The eight steps behind loosebox claude. On your machine: 1, you type one command in any project folder; 2, resolve the config, defaults then global then the repo file (restricted) then your per-project file (trusted) then flags; 3, render the VM template, whose hash is the box's identity, so a change shows as drift until loosebox rebuild; 4, get the box: on the first run clone the golden image, ready in about 15 s, otherwise snapshot and start it in 10 to 25 s; 5, build the launch from environment, Keychain items and git tokens, with only names going to the audit log. Inside the box: 6, enter over SSH, secrets riding SendEnv, while the guest re-applies git shadow, box_dirs, hide and lockdown; 7, your agent runs at the project's real path with sudo and no permission prompts. Back on your machine: 8, the exit code comes back to you and idle_stop frees the RAM later.">
</p>

The box name is `<dir-slug>-<6 hex of sha256(path)>` and its template lives at
`~/.loosebox/boxes/<box>.lima.yaml`. Secrets ride inside the SSH channel (`SendEnv`/`AcceptEnv`), never
on a command line. Inside the box you are the same user with the same UID as on the host, at the same
path, so git, file ownership and editor paths line up. Details are in
[`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) and the threat model in
[`docs/SECURITY.md`](docs/SECURITY.md).

## Loosebox vs the alternatives

Several good tools now sandbox AI coding agents. What Loosebox combines (and, as far as we can tell, no
other public tool does all four at once) is:

1. a **persistent, dedicated VM per project**: not a container, not an ephemeral sandbox;
2. an **egress allow-list decided on the host**, with DNS closed in the guest and denials audited;
3. **credentials that never enter the sandbox**: `api_brokers` scoped by method + path, secrets over
   SSH `SendEnv` and never argv, a names-only audit;
4. **lifecycle management**: golden images, idle stop and GC, admission control, snapshots and `undo`,
   drift detection.

How the closest tools compare (surveyed 2026-08; corrections welcome):

| | **Loosebox** | [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/) | [matchlock](https://github.com/jingkaihe/matchlock) | [Bromure](https://github.com/rderaison/bromure) | [katspaugh/machine](https://github.com/katspaugh/machine) |
|---|---|---|---|---|---|
| **Isolation** | dedicated Lima VM per project | microVM per workspace | microVM (Firecracker/vz) | VM per workspace (GUI workbench) | Lima VM per project |
| **Persists per project** | ✓ | ✓ named per directory; the project is bind-mounted from the host | ephemeral by default (`--rm=false` to keep) | ✓ workspaces persist | ✓ |
| **Egress allow-list** | ✓ broker on the host, DNS closed, denials audited | ✓ proxy policies (Open / Balanced / Locked-down) | ✓ `--allow-host` | ✓ domain + method/path rules, consent TTLs, supply-chain scanning | — |
| **Credentials** | stay on the host (`api_brokers`); forwarded values only over SSH `SendEnv` | ✓ `sbx secret`, injected on the wire | ✓ placeholder injection by a host proxy | ✓ token stubbing; SSH keys stay in the Keychain | partial: SSH agent forwarded, but API keys land in guest tmpfs |
| **Lifecycle** | golden images, `idle_stop`/`gc`, admission, snapshots/`undo` | no snapshots or idle-stop documented | — | no idle-stop/GC/snapshots documented | `up`/`down`/`bake`; no idle GC or snapshots |
| **Platforms** | macOS 13.5+ (Apple Silicon & Intel), Linux with KVM (experimental); Windows planned | macOS 14+ (Apple Silicon), Windows 11, Ubuntu; Docker account required | Linux, macOS (Apple Silicon only) | macOS 14+ (Apple Silicon only) | macOS 13+ |

Each of these is good at what it aims for. Docker Sandboxes is the closest overall (its microVM +
proxy + secret-injection design validates the model), Bromure stacks the most security controls at
the boundary, matchlock is the lightest, and katspaugh/machine shares the per-project-Lima-VM
architecture. Loosebox's bet is that for **daily work on long-lived repositories** the unit that
matters is the project, so the VM, its toolchains, its egress policy and its lifecycle should all be
keyed on the project, in one open-source CLI with no account and no third-party sandbox image (the
guest is a digest-pinned Ubuntu cloud image plus checksum-verified toolchains; every script is in
this repository).

The earlier container-based generation of sandboxes (e.g. [Yolobox](https://github.com/finbarr/yolobox))
is assessed in [`docs/FEASIBILITY.md`](docs/FEASIBILITY.md): a container inside Docker Desktop's
shared VM, which has `/Users` file-shared into it, is a much weaker boundary than a dedicated VM, and
mounting the host Docker socket into a sandbox undoes it entirely.

On Linux there is a lighter option: native sandboxes built on bubblewrap, namespaces or Landlock
confine an agent process with no VM at all. They share the host kernel, though, so a kernel bug is
an escape, and an agent that wants `sudo`, Docker or a full distribution has to be given more of the
host. Loosebox's box is a separate kernel and a complete machine (root, Docker, systemd) that keeps
none of yours.

**Honest trade-off:** a VM per project costs boot time and RAM that a container does not. Loosebox
spends them to buy a real boundary.

## Roadmap

Loosebox was developed privately through 0.6; **0.7 was the first public release**. Shipped since:
golden images, `hide`, offline mode, Rosetta, configuration trust classes, `source = "clone"`, the
egress broker and `profile = "strict"`, `loosebox code`, snapshots + `undo`, `agent_state`, `box_dirs`,
java/android/flutter toolchains, `keychain_env`, `doctor <box>`, the unattended-host set (`env_file`,
admission control, `run --timeout` / `--result`, exit codes, read-only `list --json`), `api_brokers`,
the dashboard log pane, signed releases, Codex (0.9) and Antigravity CLI (0.10) agents, and Linux
hosts (0.11, experimental).

Next:

- [ ] **Windows hosts** (Lima/WSL2)
- [ ] **more agents** (OpenCode, …) via the agent interface
- [ ] `source = "sync"`: copy in, reviewed diff, write back once
- [ ] the Apple `container` driver as macOS 26 adoption grows

Work items are [GitHub issues](https://github.com/loosebox/loosebox/issues).

## Development

```bash
make build && bin/loosebox doctor
make test lint
make docs                                           # regenerate docs/FEATURES.md after a command/config change
LOOSEBOX_PLAIN=1 bin/loosebox run -- claude --version   # real VM end-to-end
make e2e                                            # scripts/e2e.sh: throwaway boxes under a temp LOOSEBOX_HOME;
                                                    # asserts mounts, hide, git shadow, broker, offline, snapshots
```

Repository layout, conventions and the release checklist are in [`CLAUDE.md`](CLAUDE.md); how to
contribute is in [`CONTRIBUTING.md`](CONTRIBUTING.md). Changes are tracked per release in
[`changelog/`](changelog/) (index: [`CHANGELOG.md`](CHANGELOG.md)); releases are annotated `vX.Y.Z`
tags on `main`. The README's banner, diagrams and chart are rendered from `tools/brand/readme/` by
`tools/brand/render.sh`.

## CI gates and releases

Every push and pull request runs the `verify` jobs in parallel on GitHub Actions
([`.github/workflows/ci.yml`](.github/workflows/ci.yml)). `main` only moves by pull request with every
check green (enforced by a ruleset), so a work item is never closed by a broken build:

| Job | Gate |
|---|---|
| `test` | `gofmt`, `go vet`, `go mod verify` (go.sum integrity), `go test -race` |
| `vulncheck` | **govulncheck** against the Go vulnerability DB (stdlib + dependencies, call-graph aware) |
| `lint` | **golangci-lint** with `gosec`, `errorlint`, `noctx`, … (`.golangci.yml`) |
| `shellcheck` | `install.sh` and every guest script |
| `gitleaks` | secrets anywhere in the full git history |
| `build` | cross-compile darwin + linux, arm64/amd64 + `SHA256SUMS` (the only check that macOS-only files compile: CI runners are Linux) |
| `e2e` | **real boxes** on a Linux runner with KVM: golden build, two clones, the guest facts the security model rests on (`scripts/e2e.sh`, ~9 min). The macOS path (vz + virtiofs) is run on a Mac before each release |

On `vX.Y.Z` tags, [`.github/workflows/release.yml`](.github/workflows/release.yml) re-runs the gates,
builds, **signs `SHA256SUMS` with minisign** and publishes a GitHub release with `changelog/X.Y.Z.md`
as the notes and the binaries attached. The signature is `SHA256SUMS.minisig`; the secret key lives
only in the `CORRAL_MINISIGN_KEY` Actions secret (named before the rename), and the public key is
[`release/minisign.pub`](release/minisign.pub), printed in every release's notes. A tag build without
the key fails rather than releasing unsigned.

**Verifying a downloaded binary:**

```bash
brew install minisign
minisign -Vm SHA256SUMS -p release/minisign.pub && shasum -a 256 -c SHA256SUMS
# or, from a checkout, without minisign:  go run ./tools/sign -verify dist/SHA256SUMS
```

> [!CAUTION]
> A signature that does not verify means the sums, and so the binaries they vouch for, are not what
> the release pipeline produced. Do not run them.

The Go toolchain is pinned to a patch release in `go.mod` (`GOTOOLCHAIN=auto`), so a stdlib CVE is
fixed by bumping that line; govulncheck fails the pipeline until it is. Run the same gates locally
with `make security` (needs `brew install golangci-lint shellcheck gitleaks` and
`go install golang.org/x/vuln/cmd/govulncheck@latest`).

## Licence

[Apache License 2.0](LICENSE).

<br>

<p align="center">
  <a href="https://loosebox.kasunpiyumal.com/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/mark-dark.svg">
      <img src="docs/assets/mark-light.svg" width="40" height="40" alt="Loosebox">
    </picture>
  </a><br>
  <sub><b>Let it run free. Safely.</b></sub>
</p>
