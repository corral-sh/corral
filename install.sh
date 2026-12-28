#!/usr/bin/env bash
# Loosebox installer — builds from THIS checkout (no remote download, no
# opaque binary): you can read every line that ends up on your machine.
#
#   git clone https://github.com/loosebox/loosebox.git
#   cd loosebox && ./install.sh
#
# What it does:
#   1. checks the host: macOS ≥ 13.5 (Apple Silicon or Intel), or Linux
#      (experimental: KVM usable by you, QEMU installed)
#   2. installs Lima and Go with Homebrew if they are missing; without
#      Homebrew (macOS or Linux), Lima comes from its GitHub release
#      (checksum-verified) into ~/.loosebox/tools/lima, where loosebox finds it and
#      keeps it at the tested version, and Go must already be installed
#   3. builds loosebox and installs it into Homebrew's bin (or /usr/local/bin,
#      or ~/.local/bin)
#   4. records where the source lives so `loosebox upgrade` can pull + rebuild
set -euo pipefail

BOLD=$'\033[1m'; DIM=$'\033[2m'; AMBER=$'\033[33m'; GREEN=$'\033[32m'; RED=$'\033[31m'; NC=$'\033[0m'
say()  { printf '%s\n' "$*"; }
step() { say "${AMBER}→${NC} $*"; }
ok()   { say "${GREEN}✓${NC} $*"; }
die()  { say "${RED}✗${NC} $*" >&2; exit 1; }

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ORIG_PATH=$PATH
ME="${USER:-$(id -un)}"
cd "$SRC_DIR"
[ -f go.mod ] && grep -q 'loosebox' go.mod || die "run this from the loosebox checkout"

say "✦ ${BOLD}Loosebox installer${NC} ${DIM}($SRC_DIR)${NC}"

# 1. Platform ---------------------------------------------------------------
OS="$(uname -s)"
case "$OS" in
Darwin)
  macos="$(sw_vers -productVersion)"
  major="${macos%%.*}"; rest="${macos#*.}"; minor="${rest%%.*}"
  if [ "$major" -lt 13 ] || { [ "$major" -eq 13 ] && [ "${minor:-0}" -lt 5 ]; }; then
    die "macOS $macos is too old: Apple Virtualization with virtiofs needs 13.5+"
  fi
  ok "macOS $macos ($(uname -m))"
  ;;
Linux)
  ok "Linux $(uname -r) ($(uname -m)) — experimental"
  case "$(uname -m)" in
  x86_64)  QEMU=qemu-system-x86_64;  APT="qemu-system-x86 qemu-utils ovmf";             DNF="qemu-kvm qemu-img edk2-ovmf" ;;
  aarch64) QEMU=qemu-system-aarch64; APT="qemu-system-arm qemu-utils qemu-efi-aarch64"; DNF="qemu-kvm qemu-img edk2-aarch64" ;;
  *) die "unsupported CPU $(uname -m): Loosebox runs on x86_64 and aarch64" ;;
  esac
  [ -e /dev/kvm ] || die "/dev/kvm is missing: enable virtualization (VT-x/AMD-V) in the firmware and load the kvm module (in a cloud VM: an instance type with nested virtualization)"
  [ -r /dev/kvm ] && [ -w /dev/kvm ] || die "/dev/kvm is not usable by $ME: sudo usermod -aG kvm $ME, then log out and back in"
  ok "KVM (/dev/kvm)"
  if ! command -v "$QEMU" >/dev/null 2>&1 || ! command -v qemu-img >/dev/null 2>&1; then
    die "QEMU is missing: sudo apt install $APT   (Fedora: sudo dnf install $DNF)"
  fi
  ok "$("$QEMU" --version | head -1)"
  ;;
*) die "Loosebox runs on macOS and Linux (this is $OS)" ;;
esac

# 2. Dependencies -----------------------------------------------------------
# Lima from its GitHub release (no Homebrew). The version is the one Loosebox is
# tested with; the tarball is checked against the release's SHA256SUMS before
# anything is unpacked. It goes where loosebox itself installs Lima
# (~/.loosebox/tools/lima): loosebox finds it there without PATH and keeps it at
# the tested version.
LIMA_DIR="${LOOSEBOX_HOME:-$HOME/.loosebox}/tools/lima"
install_lima_release() {
  local v tmp base tgz sum
  v="$(sed -n 's/^[[:space:]]*TestedVersion = "\(.*\)"/\1/p' internal/lima/lima.go)"
  [ -n "$v" ] || die "cannot read the tested Lima version from internal/lima/lima.go"
  tmp="$(mktemp -d)"
  base="https://github.com/lima-vm/lima/releases/download/v$v"
  tgz="lima-$v-$(uname -s)-$(uname -m).tar.gz"   # Darwin-arm64, Darwin-x86_64, Linux-x86_64, Linux-aarch64
  sum="sha256sum"; command -v sha256sum >/dev/null 2>&1 || sum="shasum -a 256"
  step "downloading Lima $v ($tgz)"
  (cd "$tmp" && curl -fsSLO "$base/$tgz" && curl -fsSLO "$base/SHA256SUMS" &&
    grep " $tgz\$" SHA256SUMS | $sum -c - >/dev/null) || die "Lima download or checksum failed"
  rm -rf "$LIMA_DIR.new" && mkdir -p "$LIMA_DIR.new"
  tar -C "$LIMA_DIR.new" -xzf "$tmp/$tgz"
  rm -rf "$LIMA_DIR" && mv "$LIMA_DIR.new" "$LIMA_DIR"
  rm -rf "$tmp"
  export PATH="$LIMA_DIR/bin:$PATH"
}

HAVE_BREW=0; command -v brew >/dev/null 2>&1 && HAVE_BREW=1
[ -x "$LIMA_DIR/bin/limactl" ] && export PATH="$LIMA_DIR/bin:$PATH"   # installed by loosebox or a previous run
if ! command -v limactl >/dev/null 2>&1; then
  if [ "$HAVE_BREW" = 1 ]; then
    step "installing Lima with Homebrew"
    brew install lima
  else
    install_lima_release
  fi
fi
ok "Lima $(limactl --version | awk '{print $3}')"

if ! command -v go >/dev/null 2>&1; then
  if [ "$HAVE_BREW" = 1 ]; then
    step "installing Go (build dependency) with Homebrew"
    brew install go
  else
    die "Go is required to build Loosebox: install it from https://go.dev/dl/ (or your distribution's golang package), then re-run"
  fi
fi
ok "$(go version | cut -d' ' -f3)"

# 3. Build & install --------------------------------------------------------
VERSION="$(git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' || echo dev)"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo '')"
DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
MODULE="github.com/loosebox/loosebox"

BREW_PREFIX=""; [ "$HAVE_BREW" = 1 ] && BREW_PREFIX="$(brew --prefix)"
if [ -n "$BREW_PREFIX" ] && [ -w "$BREW_PREFIX/bin" ]; then PREFIX=$BREW_PREFIX
elif [ -w /usr/local/bin ]; then PREFIX=/usr/local
else PREFIX="$HOME/.local"; fi
PREFIX="${LOOSEBOX_PREFIX:-$PREFIX}"
mkdir -p "$PREFIX/bin"

step "building loosebox $VERSION"
CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X $MODULE/internal/cli.Version=$VERSION -X $MODULE/internal/cli.Commit=$COMMIT -X $MODULE/internal/cli.Date=$DATE" \
  -o "$PREFIX/bin/loosebox" ./cmd/loosebox
ok "installed $PREFIX/bin/loosebox"

# 4. Remember the source for `loosebox upgrade` ----------------------------
mkdir -p "${LOOSEBOX_HOME:-$HOME/.loosebox}"
printf '{"source":"%s","installed_at":"%s","version":"%s","prefix":"%s"}\n' "$SRC_DIR" "$DATE" "$VERSION" "$PREFIX" \
  > "${LOOSEBOX_HOME:-$HOME/.loosebox}/install.json"

LIMA_BIN="$(dirname "$(command -v limactl)")"
[ "$LIMA_BIN" = "$LIMA_DIR/bin" ] && LIMA_BIN=""   # loosebox finds its own Lima without PATH
for dir in "$PREFIX/bin" ${LIMA_BIN:+"$LIMA_BIN"}; do
  case ":$ORIG_PATH:" in
  *":$dir:"*) ;;
  *) say "${AMBER}!${NC} add ${BOLD}$dir${NC} to your PATH, e.g.:  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.${SHELL##*/}rc" ;;
  esac
  ORIG_PATH="$ORIG_PATH:$dir"   # say it once when both are the same directory
done

say ""
say "Next:"
say "  ${BOLD}loosebox setup${NC}     ${DIM}# defaults + prerequisites (1 minute)${NC}"
say "  ${BOLD}cd ~/Code/<project> && loosebox claude${NC}"
