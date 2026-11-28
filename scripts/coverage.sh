#!/bin/sh
#
#   The Go test coverage, measured and held to two floors: runs the tests of every package with a
#   coverage profile (the daemon in cmd/ is not counted), prints the figure per package and the
#   total, and fails when the total is below the floor in scripts/coverage-floor (percent) or the
#   engine - the state machine - is below the one in scripts/coverage-floor-engine. COVER_OUT
#   names the profile (build/cover.out by default).
#
set -e
cd "$(dirname "$0")/.."
GO=${GO:-go}
OUT=${COVER_OUT:-build/cover.out}
mkdir -p "$(dirname "$OUT")"
PKGS=$($GO list ./... | grep -v -e '/cmd/')
LOG=$(dirname "$OUT")/cover.log
# never a pipeline here: the tests' exit code is the script's
$GO test -count=1 -covermode=atomic -coverprofile="$OUT" $PKGS > "$LOG" 2>&1 || { cat "$LOG"; echo "the tests failed"; exit 1; }
cat "$LOG"
TOTAL=$($GO tool cover -func="$OUT" | awk '/^total:/ {sub("%","",$3); print $3}')
FLOOR=$(cat scripts/coverage-floor)
echo "Go coverage: $TOTAL % (floor $FLOOR %)"
awk -v t="$TOTAL" -v f="$FLOOR" 'BEGIN { exit (t + 0 < f + 0) ? 1 : 0 }' || { echo "coverage $TOTAL % is below the floor of $FLOOR %"; exit 1; }
# the engine alone, as its own tests' line says it
ENGINE=$(awk '$2 ~ /\/internal\/engine$/ { for (i = 1; i <= NF; i++) if ($i == "coverage:") { sub("%", "", $(i+1)); print $(i+1) } }' "$LOG")
EFLOOR=$(cat scripts/coverage-floor-engine)
echo "engine coverage: $ENGINE % (floor $EFLOOR %)"
[ -n "$ENGINE" ] || { echo "no coverage figure for the engine"; exit 1; }
awk -v t="$ENGINE" -v f="$EFLOOR" 'BEGIN { exit (t + 0 < f + 0) ? 1 : 0 }' || { echo "the engine's coverage $ENGINE % is below its floor of $EFLOOR %"; exit 1; }
