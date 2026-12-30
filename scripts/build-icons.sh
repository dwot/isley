#!/usr/bin/env bash
# Renders the install icons (home screen, app launcher) from favicon.svg.
# Needs rsvg-convert (librsvg). Run it after changing the drawing.
set -euo pipefail
cd "$(dirname "$0")/../web/static/img"

for size in 192 512; do
    rsvg-convert -w "$size" -h "$size" favicon.svg -o "icon-$size.png"
done

# Android and iOS cut these to their own shape, so the tile fills the square
# and the leaf is centred (2 units up), inside the 80% circle Android keeps.
full=$(sed -e 's|viewBox="0 0 64 64"|viewBox="0 2 64 64"|' \
           -e 's|<rect [^>]*>|<rect y="2" width="64" height="64" fill="#1c2126"/>|' favicon.svg)
rsvg-convert -w 512 -h 512 -o icon-maskable-512.png <<<"$full"
rsvg-convert -w 180 -h 180 -o apple-touch-icon.png <<<"$full"
