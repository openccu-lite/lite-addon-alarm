# lite-addon-alarm

An alarm system for [openccu-lite](https://github.com/openccu-lite/openccu-lite) as an addon: areas,
perimeter and full protection, entry and exit delay, sirens and lights with a time limit, the alarm
memory and the alarm log.

[Deutsch](README.md)

**In development.** Done: the model, the file format and the state machine with its tests. Still
missing: the devices, the page, the lite-rpc interface. The addon cannot be put to use yet.

## What it is and what it is not

- An area is a part of the house that is armed and disarmed as one. A system has up to 8 areas.
- Two levels: **perimeter** (at home - doors and windows) and **full protection** (away - all
  sensors).
- Sensors: door, window, motion, tamper, hazard (smoke, water), panic.
- Outputs: siren, light, switch. Each is switched on with a time limit; a siren can always be
  silenced.
- A restart or a power cut changes nothing about an area's state.

This is **not a certified alarm system**. There is no alarm while the system or the addon is not
running, and radio can be jammed.

## Documents

- [The file format](docs/en/file-format.md)
- [The state machine](docs/en/state-machine.md)

## Development

Go, static binaries without cgo for `aarch64`, `x86_64` and `armv7l`.

| Command | Does |
| --- | --- |
| `scripts/lint.sh` | `go mod tidy`, `gofmt`, `go vet`, `staticcheck`, `exhaustive` |
| `scripts/coverage.sh` | the tests with coverage; the floors are in `scripts/coverage-floor` and `scripts/coverage-floor-engine` |
| `go test -race ./...` | the tests with the race detector |
| `scripts/fuzz.sh 5m` | every fuzz target for the given time |
| `scripts/build.sh` | the packages in `dist/` |

The state machine's tests: every combination of state and event in every setting that changes
something (`internal/engine/matrix_test.go`, with `testdata/matrix.golden` to read); the properties
"no siren without a time limit", "silence always works", "a restart resumes correctly in every
state", "never armed over an open sensor that is not named" and "lite-rpc does not disarm without the
switch" on random walks; a power cut at every single operation of writing the state file; `kill -9`
on a writing process; fuzzing of every reader.

## Licence

MIT
