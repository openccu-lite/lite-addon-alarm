#!/bin/sh
#
#   Runs every fuzz target for a time each (10s by default): scripts/fuzz.sh 5m
#
#   The targets: the area file's reader, the duration and the datapoint reference (model), the
#   state file's reader and whole histories of the state machine (engine), a channel's
#   description, a datapoint's value and whole histories of the outputs (device), a call of the
#   interface (rpciface). A finding is written
#   to the package's testdata/fuzz/ and fails every later test run until it is fixed; commit it
#   with the fix.
#
set -e
cd "$(dirname "$0")/.."
GO=${GO:-go}
T=${1:-10s}
for target in model:FuzzDecodeArea model:FuzzParseDuration model:FuzzParseRef model:FuzzParseAllow engine:FuzzDecodeState engine:FuzzWalk device:FuzzDescription device:FuzzValue device:FuzzOutputs rpciface:FuzzDecodeCall httpapi:FuzzCallerOf; do
    pkg=${target%%:*}
    name=${target##*:}
    echo "fuzz $pkg $name for $T"
    $GO test "./internal/$pkg" -run '^$' -fuzz "^$name\$" -fuzztime "$T"
done
