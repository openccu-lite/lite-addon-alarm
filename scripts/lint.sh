#!/bin/sh
#
#   The static checks: go mod tidy leaves nothing to do, gofmt, go vet, staticcheck, and
#   exhaustive - every switch over one of the model's and the state machine's enums names every
#   value, so a new mode, event or alarm kind cannot be forgotten in one (decisions D-3). A
#   "default:" does not excuse a missing value.
#
#   The two tools are installed into GOBIN at the versions pinned here when they are not there.
#
set -e
cd "$(dirname "$0")/.."
GO=${GO:-go}
STATICCHECK_VERSION=2026.2.2
EXHAUSTIVE_VERSION=v0.17.1
BIN=$($GO env GOBIN)
[ -n "$BIN" ] || BIN=$($GO env GOPATH)/bin

$GO mod tidy
git diff --exit-code go.mod go.sum || { echo "go.mod/go.sum are not tidy: run 'go mod tidy' and commit"; exit 1; }
test -z "$(gofmt -l .)" || { gofmt -l .; echo "gofmt"; exit 1; }
$GO vet ./...
[ -x "$BIN/staticcheck" ] || $GO install honnef.co/go/tools/cmd/staticcheck@$STATICCHECK_VERSION
"$BIN/staticcheck" ./...
[ -x "$BIN/exhaustive" ] || $GO install github.com/nishanths/exhaustive/cmd/exhaustive@$EXHAUSTIVE_VERSION
"$BIN/exhaustive" ./...
echo "lint: ok"
