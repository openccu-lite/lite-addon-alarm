# Changelog

## [Unreleased]

### Added

- The model of an area and its file format (`areas/<key>.yaml`): sensors with their kinds and
  switches, outputs, the delays, the alarm and light durations, the switches for silent alarms,
  unreachable sensors, lite-rpc clients and programs. At most 8 areas.
- The state machine: disarmed, exit delay, perimeter and full protection, entry delay and the alarm
  beside them; arm, arm anyway, disarm, silence, acknowledge, panic; the alarm memory and the alarm
  log; tamper, unreachable and low battery; every output switched on with a time limit.
- The state kept across restarts and power cuts, in two generations with a checksum.
- The documents: the file format and the state machine, German and English.
