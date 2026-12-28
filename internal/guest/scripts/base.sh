#!/bin/bash
# Loosebox base provisioning (runs as root, once, at box creation).
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive

echo "[loosebox] base provisioning started"

# ---------------------------------------------------------------------------
# No unattended package installer inside a box: Ubuntu's apt timers try to
# download and install .debs on a schedule. The broker refuses them, but a box
# with wider egress would have its toolchain changed under a running agent.
# Masked, not merely disabled, so an `apt` package upgrade cannot switch them
# back on; the apt.conf lines make apt.systemd.daily exit early regardless.
# Runs before our own apt-get so a timer cannot race the provisioning run.
# ---------------------------------------------------------------------------
systemctl disable --now apt-daily.timer apt-daily-upgrade.timer >/dev/null 2>&1 || true
systemctl mask apt-daily.timer apt-daily-upgrade.timer apt-daily.service apt-daily-upgrade.service >/dev/null 2>&1 || true
cat >/etc/apt/apt.conf.d/20auto-upgrades <<'EOF'
APT::Periodic::Update-Package-Lists "0";
APT::Periodic::Unattended-Upgrade "0";
EOF

# ---------------------------------------------------------------------------
# Packages: everything here comes from Ubuntu's signed archive.
# ---------------------------------------------------------------------------
apt-get update
apt-get install -y --no-install-recommends \
  bash ca-certificates curl wget git git-lfs sudo openssh-client gnupg \
  build-essential make cmake pkg-config \
  jq ripgrep fd-find fzf tree htop less vim nano unzip zip xz-utils tzdata \
  locales bash-completion procps net-tools iproute2 dnsutils socat \
  libssl-dev

ln -sf /usr/bin/fdfind /usr/local/bin/fd
locale-gen en_US.UTF-8 >/dev/null 2>&1 || true

# ---------------------------------------------------------------------------
# Loosebox runtime directory
# ---------------------------------------------------------------------------
install -d -m 0755 /opt/loosebox /opt/loosebox/bin /loosebox /loosebox/agents /loosebox/runtime
# Repository provision scripts record a non-zero exit here (world-writable: they
# may run as the box user); base.sh is the first script of every boot, so the
# record is per boot. loosebox reads it after start and refuses to continue.
install -d -m 1777 /loosebox/runtime/provision
rm -f /loosebox/runtime/provision/*.failed

# Launcher: receives forwarded env as LOOSEBOX_FWD_<NAME> over SSH (see sshd
# AcceptEnv below), exports it under its real name, cds into the project and
# execs the requested command through a login shell so /etc/profile.d applies.
cat >/opt/loosebox/bin/loosebox-launch <<'EOF'
#!/bin/bash
# usage: loosebox-launch <workdir> <cmd> [args...]
wd="$1"; shift
for v in $(compgen -e LOOSEBOX_FWD_ || true); do
  export "${v#LOOSEBOX_FWD_}=${!v}"
  unset "$v"
done
# Guest-side shadows (protect_git_metadata → git-shadow, hide → hide, box_dirs → boxdirs) must be
# in place before the agent runs. Re-applied per session (new submodules, a
# .env created since); if one cannot be, the session does not start — a
# silently missing control is what a hostile checkout would hope for.
for unit in git-shadow boxdirs hide offline broker; do
  [ -f "/etc/loosebox/$unit.conf" ] || continue
  if ! sudo -n /usr/bin/systemctl restart "loosebox-$unit.service" 2>/dev/null \
     || ! systemctl is-active --quiet "loosebox-$unit.service"; then
    echo "loosebox: could not apply loosebox-$unit inside the box; refusing to start." >&2
    echo "  inspect: loosebox shell, then 'journalctl -u loosebox-$unit'; opt out in config, then loosebox rebuild" >&2
    exit 1
  fi
done
# source = "clone": nothing is mounted; clone the repository here, now, with
# the credential the session carries (LOOSEBOX_GIT_TOKEN_* via the helper). Refuse
# to start without it rather than drop the agent into an empty directory.
if [ "${LOOSEBOX_SOURCE:-mount}" = "clone" ] && [ ! -d "$wd/.git" ]; then
  : "${LOOSEBOX_CLONE_URL:?clone mode without LOOSEBOX_CLONE_URL}"
  echo "loosebox: cloning ${LOOSEBOX_CLONE_URL}${LOOSEBOX_CLONE_REF:+@$LOOSEBOX_CLONE_REF} into the box" >&2
  mkdir -p "$wd"
  if ! { [ -z "${LOOSEBOX_CLONE_REF:-}" ] && git clone --quiet "$LOOSEBOX_CLONE_URL" "$wd"; } \
     && ! git clone --quiet --branch "$LOOSEBOX_CLONE_REF" "$LOOSEBOX_CLONE_URL" "$wd" 2>/dev/null \
     && ! { git clone --quiet "$LOOSEBOX_CLONE_URL" "$wd" && git -C "$wd" checkout --quiet "$LOOSEBOX_CLONE_REF"; }; then
    echo "loosebox: clone failed — check git_tokens for this host and that ref '${LOOSEBOX_CLONE_REF:-}' exists; refusing to start." >&2
    exit 1
  fi
fi
if [ -d "$wd" ]; then cd "$wd"; else cd "$HOME"; fi
exec bash -lc 'exec "$@"' -- "$@"
EOF
chmod 0755 /opt/loosebox/bin/loosebox-launch

# Git credential helper: tokens arrive as LOOSEBOX_GIT_TOKEN_<host with . and - as _>
# and are only ever offered for that exact host over https. The username is
# LOOSEBOX_GIT_USER_<host> when the config set one (GitLab deploy tokens need
# gitlab+deploy-token-<id>), otherwise oauth2 — right for personal access tokens.
cat >/opt/loosebox/bin/git-credential-loosebox <<'EOF'
#!/bin/bash
[ "${1:-}" = "get" ] || exit 0
protocol=""; host=""
while IFS= read -r line; do
  [ -z "$line" ] && break
  case "$line" in
    protocol=*) protocol=${line#protocol=} ;;
    host=*) host=${line#host=} ;;
  esac
done
[ "$protocol" = "https" ] || exit 0
hkey="$(printf '%s' "$host" | tr '.:-' '___' | tr '[:lower:]' '[:upper:]')"
key="LOOSEBOX_GIT_TOKEN_$hkey"
token="${!key:-}"
[ -n "$token" ] || exit 0
ukey="LOOSEBOX_GIT_USER_$hkey"
user="${!ukey:-oauth2}"
printf 'username=%s\n' "$user"
printf 'password=%s\n' "$token"
EOF
chmod 0755 /opt/loosebox/bin/git-credential-loosebox
git config --system credential.helper /opt/loosebox/bin/git-credential-loosebox

# ---------------------------------------------------------------------------
# sshd: accept Loosebox forwarded environment (values travel inside the
# encrypted SSH channel, never on a command line).
# ---------------------------------------------------------------------------
install -d -m 0755 /etc/ssh/sshd_config.d
cat >/etc/ssh/sshd_config.d/20-loosebox.conf <<'EOF'
AcceptEnv LOOSEBOX_FWD_* LOOSEBOX_GIT_TOKEN_* LOOSEBOX_GIT_USER_* TERM COLORTERM LANG LC_*
EOF
systemctl reload ssh 2>/dev/null || systemctl reload sshd 2>/dev/null || true

# ---------------------------------------------------------------------------
# Identity file so tools (and agents) can tell they are inside a box.
# ---------------------------------------------------------------------------
cat >/etc/loosebox-release <<EOF
LOOSEBOX=1
LOOSEBOX_GUEST_OS=$(. /etc/os-release && echo "$PRETTY_NAME")
LOOSEBOX_PROVISIONED_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ)
EOF

# MOTD
cat >/etc/update-motd.d/01-loosebox <<'EOF'
#!/bin/sh
printf '\n  \033[1;33m✦ Loosebox\033[0m  — you are inside an isolated VM. Your Mac home directory is not here.\n'
printf '  Project: %s\n' "${LOOSEBOX_PROJECT:-see /loosebox/runtime/context.json}"
if [ -f /etc/loosebox/broker.conf ]; then
  printf '  \033[1;33mNetwork: broker\033[0m — egress only to the allow-list on your Mac (HTTP(S)_PROXY set), sudo removed. Blocked? `loosebox egress` on the Mac.\n'
fi
if [ -f /etc/loosebox/offline.conf ]; then
  printf '  \033[1;31mNetwork: offline\033[0m — no internet from this box, sudo removed. Installs need `loosebox rebuild`.\n'
fi
printf '\n'
EOF
chmod 0755 /etc/update-motd.d/01-loosebox
chmod -x /etc/update-motd.d/10-help-text /etc/update-motd.d/50-motd-news 2>/dev/null || true

echo "[loosebox] base provisioning done"
