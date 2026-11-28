#!/bin/sh
#
#   Takes the guide's pictures (docs/screenshots/<language>/*.png, light and dark, German and
#   English) from the page against the fake system: builds the page, starts the daemon the way
#   the Playwright tests do, and runs ui/e2e/screenshots.spec.ts. The pictures are written over
#   the ones that are there (the daemon embeds the directory: it must not be empty).
#
set -e
cd "$(dirname "$0")/../ui"
npm run build
ALARM_SCREENSHOTS=1 env -u WAYLAND_DISPLAY -u DISPLAY npx playwright test screenshots --project=desktop-light
ls -la ../docs/screenshots/de ../docs/screenshots/en
