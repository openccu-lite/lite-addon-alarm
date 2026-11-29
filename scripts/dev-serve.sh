#!/bin/sh
#
#   Runs the daemon against the fake system, for the page's development and the Playwright
#   tests: the fake system on 127.0.0.1:18091 (with its /dev/ routes), the page on
#   http://127.0.0.1:18311/addons/alarm/ without the session check (the cookie alarm-dev-level
#   names the level: read, operate, administer). A fresh data directory each run unless
#   ALARM_CONF_DIR names one. The page is served from ui/dist (npm run build first).
#
#   The interface "Alarm" answers on the page's port plus 1000 (19311). ALARM_PORT and
#   ALARM_SYSTEM_PORT name other ports; ALARM_NOTIFY=1 makes the page believe lite-addon-notify is installed; ALARM_SEED names a directory whose
#   content becomes the tree (areas/); TZ is the daemon's time zone.
#
set -e
cd "$(dirname "$0")/.."
PORT=${ALARM_PORT:-18311}
SYSTEM_PORT=${ALARM_SYSTEM_PORT:-18091}
DIR=${ALARM_CONF_DIR:-$(mktemp -d)}
GO=${GO:-go}
mkdir -p build "$DIR/addon"
# (two of these may start at once: one builds, the other waits)
flock build/.build.lock $GO build -o build/fakesystem ./cmd/fakesystem
flock build/.build.lock $GO build -o build/alarm-dev ./cmd/alarm
echo dev > "$DIR/token"
if [ -n "$ALARM_SEED" ]; then
    mkdir -p "$DIR/tree"
    cp -r "$ALARM_SEED"/. "$DIR/tree/"
fi
[ -n "$ALARM_NOTIFY" ] && touch "$DIR/notify-rc"
build/fakesystem -addr "127.0.0.1:$SYSTEM_PORT" &
FAKE=$!
sleep 0.5
build/alarm-dev -system "http://127.0.0.1:$SYSTEM_PORT" -no-session-check -port "$PORT" -rpc-port "$((PORT + 1000))" -notify-rc "$DIR/notify-rc" -conf-dir "$DIR" -addon-dir "$DIR/addon" -www ui/dist -token-file "$DIR/token" &
DAEMON=$!
trap 'kill $DAEMON $FAKE 2>/dev/null' EXIT INT TERM
wait $DAEMON
