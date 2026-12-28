#!/bin/bash
# Renders the brand's raster images with headless Chrome (macOS): from
# tools/brand/card.html the site's social card and app icons and the GitHub org
# avatar and repo social preview; from tools/brand/readme/ the README's banner,
# diagrams and chart. Re-run after changing the mark, the card or a README
# source, and commit the PNGs it writes.
#   tools/brand/render.sh
set -euo pipefail
cd "$(dirname "$0")/../.."

chrome="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
[ -x "$chrome" ] || { echo "render.sh: Chrome not found at $chrome (set CHROME=…)" >&2; exit 1; }
src="file://$PWD/tools/brand/card.html"
site=${SITE:-../loosebox.github.io} # a checkout of github.com/loosebox/loosebox.github.io
[ -d "$site/assets" ] || { echo "render.sh: no website checkout at $site (set SITE=…)" >&2; exit 1; }
out=$site/assets
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT

shot() { # shot <url> <width> <height> <out.png> [scale] — scale > 1 also makes the page transparent
  local scale="${5:-1}" bg=()
  [ "$scale" = 1 ] || bg=(--default-background-color=00000000)
  "$chrome" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor="$scale" ${bg[@]+"${bg[@]}"} \
    --user-data-dir="$tmp/profile" --virtual-time-budget=4000 \
    --window-size="$2,$3" --screenshot="$4" "$1" >/dev/null 2>&1
  [ -s "$4" ] || { echo "render.sh: Chrome wrote no $4" >&2; exit 1; }
  echo "  $4 (${2}×${3})"
}

echo "rendering into $out/"
shot "$src" 1200 630 "$out/og.png"
for s in 48 180 192 512; do
  name="icon-$s.png"
  [ "$s" = 48 ] && name="favicon-48.png"
  [ "$s" = 180 ] && name="apple-touch-icon.png"
  shot "$src?icon=$s" "$s" "$s" "$out/$name"
done

# GitHub has no API for these; upload them by hand (see docs/assets/github/README.md).
gh=docs/assets/github
mkdir -p "$gh"
echo "rendering into $gh/"
shot "$src?w=1280&h=640" 1280 640 "$gh/social-preview.png"
shot "$src?icon=1024" 1024 1024 "$gh/avatar.png"

# README images: 2x for sharp text, on a transparent page so the cards' rounded
# corners sit on either GitHub theme. The sizes match each source's .card.
# (docs/assets/readme/demo.svg and icons/ are hand-written SVG, not rendered.)
rd=docs/assets/readme
mkdir -p "$rd"
echo "rendering into $rd/"
for img in hero:1280x540 boundary:1280x768 lifecycle:1280x680 bench:1280x612; do
  name=${img%%:*} size=${img#*:}
  shot "file://$PWD/tools/brand/readme/$name.html" "${size%x*}" "${size#*x}" "$rd/$name.png" 2
done
