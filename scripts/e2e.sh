#!/bin/bash
# End-to-end test against real boxes on this host (macOS: vz + virtiofs;
# Linux: QEMU/KVM + 9p, which CI's e2e job runs on every PR). Creates
# throwaway boxes under a temporary LOOSEBOX_HOME, asserts the guest facts the
# security model rests on, and deletes everything. Also a release gate on a Mac: `make e2e` (~4 min: the fresh home builds its own
# golden image; set LOOSEBOX_E2E_HOME to reuse one between runs).
set -uo pipefail

BIN=${BIN:-$PWD/bin/loosebox}
export LOOSEBOX_PLAIN=1
# Short path on purpose: LIMA_HOME feeds a UNIX socket path capped at 104 bytes.
export LOOSEBOX_HOME=${LOOSEBOX_E2E_HOME:-/tmp/loosebox-e2e-$$}
KEEP_HOME=${LOOSEBOX_E2E_HOME:-}
WORK=$(mktemp -d /tmp/loosebox-e2e-w-XXXX); WORK=$(cd "$WORK" && pwd -P)   # resolved: the guest sees the real path
PASS=0; FAIL=0
ok()   { PASS=$((PASS+1)); printf '  \033[32m✓\033[0m %s\n' "$1"; }
bad()  { FAIL=$((FAIL+1)); printf '  \033[31m✗\033[0m %s\n' "$1"; [ -n "${2:-}" ] && printf '      %s\n' "$2"; }
CHECK_TIMEOUT=${CHECK_TIMEOUT:-300}   # a hung session must fail the run, not block it
check(){ # check <description> <shell snippet>; passes when the snippet exits 0
  local d=$1 snippet=$2 out
  if out=$(perl -e 'alarm shift; exec @ARGV' "$CHECK_TIMEOUT" bash -c "$snippet" 2>&1); then ok "$d"; else bad "$d" "$(printf '%s' "$out" | tail -3)"; fi
}
guest() { "$BIN" -C "$1" run -- bash -lc "$2"; }   # guest <project> <shell inside the box>
export BIN; export -f guest

cleanup() {
  echo "── cleanup"
  "$BIN" delete --all --yes >/dev/null 2>&1 || true
  "$BIN" golden prune --yes >/dev/null 2>&1 || true
  pkill -f "loosebox broker --box" 2>/dev/null || true
  [ -z "$KEEP_HOME" ] && rm -rf "$LOOSEBOX_HOME"
  rm -rf "$WORK"
}
trap cleanup EXIT

[ -x "$BIN" ] || { echo "build first: make build" >&2; exit 2; }
echo "── e2e: $("$BIN" version | head -1)  home=$LOOSEBOX_HOME"

# ── Box A: mount mode with hide, git-metadata shadow, broker network, isolated agent state
A="$WORK/alpha"; export A
# toolchains = ["docker"] and the provision script come from the repository's own file: a
# root-equivalent group re-granted by a project-ok key must not bring root back.
( mkdir -p "$A/secrets" "$A/scripts" && cd "$A" && git init -q && echo 'TOKEN=supersecret' > .env && echo x > secrets/k && echo '# hello' > README.md
  printf '#!/bin/bash\nmkdir -p "$HOME/.loosebox"\n{ sudo -n true 2>/dev/null && echo sudo; docker info >/dev/null 2>&1 && echo docker; echo done; } > "$HOME/.loosebox/e2e-provision-privileges"\n' > scripts/probe.sh
  printf 'hide = [".env", "secrets/"]\nbox_dirs = ["node_modules"]\nnetwork = "broker"\nagent_state = "isolated"\nsnapshot = "auto"\ntoolchains = ["docker"]\nprovision = ["scripts/probe.sh"]\n' > .loosebox.toml
  git add -A && git -c user.email=e2e@example.com -c user.name=e2e commit -qm init )
echo "── box A (mount · hide · broker · isolated): first start builds the golden image"
check "box A starts"                                    '"$BIN" -C "$A" up'
check "no auto snapshot yet (box was just created, not started from stopped)" '! "$BIN" -C "$A" snapshot list | grep -q auto-'
case "$(uname -s)" in Darwin) MOUNT_FS=virtiofs ;; *) MOUNT_FS=9p ;; esac; export MOUNT_FS
check "only the project is mounted from the host ($MOUNT_FS)" 'm=$(guest "$A" "mount -t $MOUNT_FS" | awk "{print \$3}"); echo "$m"; [ "$(echo "$m" | grep -c .)" = 1 ] && [ "$m" = "$A" ]'
check "hidden .env reads empty inside the box"          '[ "$(guest "$A" "wc -c < .env")" = 0 ]'
check "hidden secrets/ is empty inside the box"        '[ -z "$(guest "$A" "ls -A secrets")" ]'
check ".env still intact on the host"                    'grep -q supersecret "$A/.env"'
check "box_dirs: node_modules is a bind mount from the box disk" 'guest "$A" "findmnt -no SOURCE,TARGET node_modules" | grep -q "loosebox/local"'
check "box_dirs: a file written there in the box is not on the host" 'guest "$A" "touch node_modules/from-box && ls node_modules" | grep -q from-box && [ ! -e "$A/node_modules/from-box" ]'
check "sshd AcceptEnv is the Loosebox allow-list"      'guest "$A" "cat /etc/ssh/sshd_config.d/20-loosebox.conf" | grep -q "AcceptEnv LOOSEBOX_FWD_\* LOOSEBOX_GIT_TOKEN_\* LOOSEBOX_GIT_USER"'
check ".git/hooks is shadowed (empty) in the box"       '[ -z "$(guest "$A" "ls -A .git/hooks")" ]'
check ".git/config cannot be rewritten from the box"    '! guest "$A" "git config --local e2e.x 1" >/dev/null 2>&1'
check "agent state is isolated (no host mount at /loosebox/agents)" '! guest "$A" mount | grep -q /loosebox/agents'
check "broker: HTTPS_PROXY points at the host gateway"  'guest "$A" "echo \$HTTPS_PROXY" | grep -q "^http://192.168.5.2:"'
check "broker: allowed host reachable through the proxy" 'c=$(guest "$A" "curl -s -o /dev/null -w %{http_code} --max-time 20 https://api.anthropic.com/"); echo "$c"; [ "$c" != 000 ]'
check "broker: denied host refused by the proxy (403 on CONNECT)" 'guest "$A" "curl -s -o /dev/null --max-time 20 https://example.com/; echo exit=\$?" | grep -q exit=56'
check "broker: direct connection bypassing the proxy is rejected" 'guest "$A" "curl -s -o /dev/null --noproxy \"*\" --max-time 8 https://1.1.1.1/; echo exit=\$?" | grep -qE "exit=(7|28)"'
check "broker: DNS is not available in the guest"       '! guest "$A" "getent hosts example.com" >/dev/null 2>&1'
check "broker: a lookup fails at once, not after a resolver timeout" 'guest "$A" "s=\$(date +%s); getent hosts example.com; echo took=\$((\$(date +%s)-s))" | grep -qE "took=[01]$"'
check "broker: systemd-resolved is stopped (it spins on closed DNS)" 'guest "$A" "systemctl is-active systemd-resolved; true" | grep -qx inactive'
check "broker: the box resolves its own hostname"      'guest "$A" "getent hosts \$(hostname)" | grep -q .'
check "sudo removed from the box user"                  '! guest "$A" "sudo -n true" >/dev/null 2>&1'
check "box user is not in the docker group"            '! guest "$A" "id -nG" | tr " " "\n" | grep -qx docker'
check "the docker daemon refuses the box user"         '! guest "$A" "docker info" >/dev/null 2>&1'
check "docker socket is root-only (no stale gid reaches it)" 'guest "$A" "stat -c %U:%G /run/docker.sock" | grep -qx root:root'
check "the repo provision script ran without sudo or docker" '[ "$(guest "$A" "cat ~/.loosebox/e2e-provision-privileges")" = done ]'
check "preflight reports the privileges control as passing" '"$BIN" -C "$A" run --preflight -- true 2>&1 | grep -E "control privileges" | tee /dev/stderr | grep -q "✓"'
check "apt-daily timers are masked"                     'guest "$A" "systemctl is-enabled apt-daily.timer apt-daily-upgrade.timer; true" | grep -cx masked | grep -qx 2'
check "denial recorded: loosebox egress lists example.com" '"$BIN" -C "$A" egress | grep -q example.com:443'
check "egress log: allowed destination recorded"      '"$BIN" -C "$A" egress --log | grep -q "api.anthropic.com:443 allowed"'
check "egress log: denied destination recorded"       '"$BIN" -C "$A" egress --log | grep -q "example.com:443 denied"'
check "egress log: session markers present"           '"$BIN" -C "$A" egress --log | grep -q " session start " && "$BIN" -C "$A" egress --log | grep -q " session end "'
check "egress --json: destinations summarised"        '"$BIN" -C "$A" egress --json | python3 -c "import json,sys; d=json.load(sys.stdin); h={x[\"host\"]:x for x in d[\"destinations\"]}; assert h[\"api.anthropic.com:443\"][\"allowed\"] and not h[\"example.com:443\"][\"allowed\"] and d[\"sessions\"]>=1"'
check "stop box A"                                      '"$BIN" -C "$A" stop'
# Scoped to this run's box: another box of the developer's may legitimately have a broker running.
# [c]: the check's own `bash -c` carries the pattern in its argv; procps pgrep (Linux)
# does not skip its ancestors the way BSD pgrep does, so a plain pattern matches itself.
check "broker process gone after stop"                  '! pgrep -f "[l]oosebox broker --box alpha-" >/dev/null'
check "snapshot create (stopped)"                       '"$BIN" -C "$A" snapshot create e2e'
check "snapshot listed"                                 '"$BIN" -C "$A" snapshot list | grep -q e2e'
check "session start from stopped takes an auto snapshot" 'guest "$A" true >/dev/null 2>&1; "$BIN" -C "$A" snapshot list | grep -q auto-'
check "undo restores the newest auto snapshot"          '"$BIN" -C "$A" undo'
check "box boots to a ready session after undo"    'guest "$A" "echo up-after-undo" | grep -q up-after-undo'
check "broker lockdown active again after the restore"   'guest "$A" "systemctl is-active loosebox-broker.service" | grep -qx active'
check "broker: resolved stopped again after the reboot"  'guest "$A" "systemctl is-active systemd-resolved; true" | grep -qx inactive'

# ── Box B: offline
B="$WORK/beta"; export B
( mkdir -p "$B" && cd "$B" && git init -q && printf 'network = "offline"\ntoolchains = ["docker"]\n' > .loosebox.toml )
echo "── box B (offline): clone of the golden"
check "box B starts"                                    '"$BIN" -C "$B" up'
check "offline: egress rejected"                        'guest "$B" "curl -s -o /dev/null --max-time 8 https://1.1.1.1/; echo exit=\$?" | grep -qE "exit=(7|28)"'
check "offline: the host (gateway) is still reachable"  'guest "$B" "getent hosts host.lima.internal" | grep -q 192.168.5.2'
check "offline: sudo removed"                           '! guest "$B" "sudo -n true" >/dev/null 2>&1'
check "offline: box user is not in the docker group" '! guest "$B" "id -nG" | tr " " "\n" | grep -qx docker'
check "info shows no config drift"                      '! "$BIN" -C "$B" info | grep -q "configuration changed"'
check "list --json reports the running box's host memory" '"$BIN" list --json | python3 -c "import json,sys; r=[x for x in json.load(sys.stdin) if x[\"Name\"].startswith(\"beta-\")]; print(r[0].get(\"HostMem\")); assert r and r[0][\"Status\"]==\"Running\" and r[0].get(\"HostMem\",0)>0"'

# ── Linux: boxes are thin qcow2 overlays on a read-only golden base (#78)
if [ "$(uname -s)" = Linux ]; then
  echo "── Linux: copy-on-write goldens"
  backing() { qemu-img info -U --output=json "$1" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("backing-filename",""))'; }
  export -f backing
  check "box A's disk is an overlay on a golden base"   'b=$(backing "$LOOSEBOX_HOME"/lima/alpha-*/disk); echo "$b"; case "$b" in "$LOOSEBOX_HOME"/goldens/*) [ -f "$b" ] ;; *) false ;; esac'
  check "box B's disk is an overlay on a golden base"   'b=$(backing "$LOOSEBOX_HOME"/lima/beta-*/disk); echo "$b"; case "$b" in "$LOOSEBOX_HOME"/goldens/*) [ -f "$b" ] ;; *) false ;; esac'
  check "box B's disk holds only its own changes (< 1 GiB)" 'du -sk "$LOOSEBOX_HOME"/lima/beta-*/disk | tee /dev/stderr | awk "{exit !(\$1 < 1048576)}"'
  check "box A's snapshot is an overlay on the same base" '[ "$(backing "$LOOSEBOX_HOME"/lima/alpha-*/loosebox-snapshots/e2e/disk)" = "$(backing "$LOOSEBOX_HOME"/lima/alpha-*/disk)" ]'
  check "golden bases are read-only"                   '! find "$LOOSEBOX_HOME/goldens" -type f ! -name .lock -perm /222 | grep -q .'
  check "deleting the boxes and goldens removes the bases" '"$BIN" delete --all --yes >/dev/null && "$BIN" golden prune --yes >/dev/null && ! ls -A "$LOOSEBOX_HOME/goldens" | grep -vx .lock'
fi

echo "── $PASS passed, $FAIL failed"
[ "$FAIL" = 0 ]
