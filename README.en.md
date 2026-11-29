# lite-addon-alarm

An alarm system for [openccu-lite](https://github.com/openccu-lite/openccu-lite) as an addon: areas,
perimeter and full protection, entry and exit delay, sirens and lights with a time limit, the alarm
memory and the alarm log.

[Deutsch](README.md)

**In development.** Pre-releases (`1.0.0-dev.N`) are on the
[releases page](https://github.com/openccu-lite/lite-addon-alarm/releases) and, marked as pre-releases, in
openccu-lite's addon catalogue: tested against simulated devices and on a lab system, not yet in a house.
What changed is in the [changelog](CHANGELOG.md).

![The dashboard](docs/screenshots/en/dashboard.png)

## What it is and what it is not

- An area is a part of the house that is armed and disarmed as one. A system has up to 8 areas.
- Two levels: **perimeter** (at home - doors and windows) and **full protection** (away - all
  sensors).
- Sensors: door, window, motion, tamper, hazard (smoke, water), panic.
- Pre-alarm: at full protection, outdoor sensors and cameras (through a webhook) switch on a light, a
  chime or an announcement before anybody is inside - never a siren; where wanted, two of them make it
  an alarm. The webhook's address is outside the login: the token in it is the key.
- Control devices: keys of remote controls and wall buttons and the codes of a keypad arm and disarm
  an area - always, without a program. Software that speaks to the system (programs, Node-RED, Home
  Assistant, MQTT) only where a switch of the area allows it.
- Outputs: siren, light, switch, MP3 player. Each is switched on with a time limit; a siren can always be
  silenced.
- A restart or a power cut changes nothing about an area's state.

This is **not a certified alarm system**. There is no alarm while the system or the addon is not
running, and radio can be jammed.

## Documents

- [The guide](docs/en/guide.md): the dashboard, areas, sensors, outputs, control devices and the alarm log, as the
  page's ?-icons open it
- [The file format](docs/en/file-format.md)
- [The state machine](docs/en/state-machine.md)
- [The devices](docs/en/devices.md): which sensors, control devices and outputs, what is sent to them, time limits

## Development

Go, static binaries without cgo for `aarch64`, `x86_64` and `armv7l`.

| Command | Does |
| --- | --- |
| `scripts/lint.sh` | `go mod tidy`, `gofmt`, `go vet`, `staticcheck`, `exhaustive` |
| `scripts/coverage.sh` | the tests with coverage; the floors are in `scripts/coverage-floor` and `scripts/coverage-floor-engine` |
| `go test -race ./...` | the tests with the race detector |
| `scripts/fuzz.sh 5m` | every fuzz target for the given time |
| `scripts/build.sh` | the packages in `dist/`, with the page |
| `npm run check`, `npm run coverage` in `ui/` | the page: svelte-check, the unit tests with coverage |
| `npx playwright test` in `ui/` | the page in a browser against the daemon on the simulated system |
| `scripts/dev-serve.sh` | the daemon against the simulated system, for working on the page |
| `scripts/screenshots.sh` | the guide's pictures |

The state machine's tests: every combination of state and event in every setting that changes
something (`internal/engine/matrix_test.go`, with `testdata/matrix.golden` to read); the properties
"no siren without a time limit", "silence always works", "a restart resumes correctly in every
state", "never armed over an open sensor that is not named", "lite-rpc changes nothing without the
switch" and "a control device always works" on random walks; a power cut at every single operation of writing the state file; `kill -9`
on a writing process; fuzzing of every reader.

The device integration's tests run against the devices' own descriptions and a simulated system
(`internal/fakesys`: a siren that sounds for its duration, switches with an on-time, the state store,
the event stream): every command on every kind of channel; a second, separate check that no write
leaves without a time limit; random histories of commands, failing devices and a used-up duty cycle,
after which every output that was told to stop is off.

The page (`ui/`, Svelte on occulite-ui) is tested in a browser against the daemon and the simulated
system (`cmd/fakesystem`): arming, both countdowns, the alarm, silence, disarm and acknowledge,
arming over open sensors, a login that only reads, the test of an output, every address, at desktop
and phone width, light and dark, German and English.

## Licence

MIT
