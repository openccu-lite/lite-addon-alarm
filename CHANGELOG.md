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
- The device integration: the sensors' values and the devices' tamper contact, reachability and
  battery are read from the system at the start and after every interruption, conditions first; a
  sensor without a value stays unknown and the area does not arm over it. Contacts, rotary handles,
  motion and presence detectors, smoke and water detectors and keys as panic buttons, Homematic IP
  and classic; values of a list by name or by number.
- Outputs: a siren's tone, light pattern and duration in one command, with its own confirmation
  tones; lights and switches with their on-time. A channel that cannot be switched on for a time is
  refused. Stops go first, are never dropped and are tried again while the output can still be on;
  no command leaves without a time limit.
- The document "The devices", German and English.
