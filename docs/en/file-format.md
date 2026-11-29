# The file format

An area of the alarm system is one file, `areas/<key>.yaml`, in the addon's data directory
(`/usr/local/etc/config/addons/alarm/tree/`). The files are the truth: the page writes them, and a
file edited by hand is read at the next start. The directory is a git working tree, so every change
has a history. A system has at most 8 areas.

What an area is doing right now (armed or not, a running delay, an alarm) is **not** in this file; it
is kept beside it, see [The state machine](state-machine.md#what-is-kept).

## An example

```yaml
name: Haus
exit_delay:
  perimeter: 0s
  full: 30s
entry_delay: 30s
alarm_duration: 3min
light_duration: 1h
alarms_per_arming: 3
silent: false
unreachable_is_alarm: false
rpc_may_arm: false
controls_may_bypass: false
prealarm:
  duration: 5min
  cooldown: 5min
  escalate: false
  window: 2min
  sustain: 3min
sensors:
  - datapoint: HmIP-RF/0000DA498D1234:1/STATE
    name: Haustür
    kind: door
    levels:
      - perimeter
      - full
    entry_delay: true
  - datapoint: HmIP-RF/000BD569A41234:1/MOTION
    name: Bewegung Flur
    kind: motion
    levels:
      - full
  - datapoint: HmIP-RF/00109A498F1234:1/STATE
    name: Fenstergriff Bad
    kind: window
    levels:
      - perimeter
      - full
    may_be_open: true
    active:
      - 2
      - OPEN
  - datapoint: HmIP-RF/000A1BE9A71234:1/SMOKE_DETECTOR_ALARM_STATUS
    name: Rauchmelder Flur
    kind: hazard
    active:
      - 1
      - 3
  - datapoint: HmIP-RF/0002DA498C1234:1/PRESS_LONG
    kind: panic
    silent: true
  - datapoint: BidCos-RF/OEQ1234567:1/STATE
    name: Tresor
    kind: door
    always: true
  - datapoint: HmIP-RF/00091F29A51234:1/MOTION
    name: Bewegung Garten
    kind: outdoor
  - datapoint: Webhook/kamera-einfahrt:1/MOTION
    name: Kamera Einfahrt
    kind: outdoor
    token: kV3pXw9Tz1LqR7mYc2Nf8BhJ4sGd6AeU0oKiPx5W
    allow:
      - 192.168.1.20
      - 192.168.30.0/24
outputs:
  - channel: HmIP-RF/00245A498E1234:3
    name: Sirene Flur
    type: siren
    on:
      - intrusion
      - tamper
      - panic
      - hazard
    confirm: true
    values:
      ACOUSTIC_ALARM_SELECTION: FREQUENCY_RISING
      OPTICAL_ALARM_SELECTION: BLINKING_ALTERNATELY_REPEATING
  - channel: HmIP-RF/0001D3C99C1234:4
    name: Licht Flur
    type: light
    on:
      - intrusion
      - panic
    not_when_silent: true
    prealarm: true
  - channel: BidCos-RF/OEQ7654321:1
    type: switch
    on:
      - intrusion
  - channel: HmIP-RF/0039DD898C1234:2
    name: Ansage Flur
    type: player
    on:
      - intrusion
      - panic
    values:
      DURATION_VALUE: 30
      LEVEL: 0.6
      SOUNDFILE: 3
controls:
  - datapoint: HmIP-RF/000B5D898B1234:1/PRESS_SHORT
    name: Schlüsselbund Vollschutz
    action: arm_full
  - datapoint: HmIP-RF/000B5D898B1234:2/PRESS_SHORT
    name: Schlüsselbund Hüllschutz
    action: arm_perimeter
  - datapoint: HmIP-RF/000B5D898B1234:3/PRESS_SHORT
    name: Schlüsselbund Unscharf
    action: disarm
  - datapoint: BidCos-RF/OEQ2345678:4/PRESS_SHORT
    action: panic
  - datapoint: HmIP-RF/0034DD898A1234:1/PRESS_LOCK
    name: Keypad Code 1
    action: arm_full
  - datapoint: HmIP-RF/0034DD898A1234:2/PRESS_UNLOCK
    name: Keypad Code 1
    action: disarm
```

## The area

The key is the file's name without `.yaml`: lower-case letters, digits and hyphens, at most 48
characters. It never changes; the name can.

| Key | Meaning | Values | Default |
| --- | --- | --- | --- |
| `name` | the area's name | 1 to 80 characters | required |
| `exit_delay.perimeter` | exit delay when arming perimeter protection | `0s` to `5min` | `0s` |
| `exit_delay.full` | exit delay when arming full protection | `0s` to `5min` | `30s` |
| `entry_delay` | entry delay | `0s` to `5min` | `30s` |
| `alarm_duration` | how long the acoustic outputs sound | `20s` to `10min` | `3min` |
| `light_duration` | how long the optical outputs stay on when nobody disarms | `1min` to `1h`, not shorter than `alarm_duration` | `1h` |
| `alarms_per_arming` | how often the outputs start, per alarm kind, between an arming and the disarm or the acknowledgement | 1 to 10 | 3 |
| `silent` | silent alarm: burglary, tamper and panic sound nothing (smoke and water always sound) | `true`, `false` | `false` |
| `unreachable_is_alarm` | a sensor that becomes unreachable while armed is a tamper alarm, not only a warning | `true`, `false` | `false` |
| `rpc_may_arm` | clients of the lite-rpc interface may arm, disarm, silence and acknowledge; without it they see the area and can raise a panic alarm, nothing more | `true`, `false` | `false` |
| `controls_may_bypass` | a control device may arm anyway while sensors are open (they are bypassed and named in the log) | `true`, `false` | `false` |
| `prealarm.duration` | how long the outputs marked `prealarm` are on at a pre-alarm; never longer than `light_duration`, and not longer than `alarm_duration` while a switch or a player is marked | `10s` to `30min` | `5min` |
| `prealarm.cooldown` | the pause after a pre-alarm during which no new one starts | `0s` to `1h` | `5min` |
| `prealarm.escalate` | the pre-alarm becomes a burglar alarm: a second, different outdoor sensor within `prealarm.window`, or one sensor active without a break for `prealarm.sustain` | `true`, `false` | `false` |
| `prealarm.window` | the time within which a second outdoor sensor escalates | `10s` to `10min` | `2min` |
| `prealarm.sustain` | how long one outdoor sensor active without a break escalates; `0s`: never | `0s`, or `30s` to `30min` | `3min` |
| `sensors` | the sensors, at most 250 | a list | none |
| `outputs` | the outputs, at most 32 | a list | none |
| `controls` | the control devices, at most 64 | a list | none |

Two of the switches had other names before control devices existed, and a file that still says them
is read: `rpc_may_disarm` (clients might disarm, silence and acknowledge, and might always arm) as
`rpc_may_arm`, and `programs_may_bypass` as `controls_may_bypass`. `true` stays `true`: an area whose
clients might disarm lets them arm and disarm; one whose clients might only arm does not let them
arm any more, until the switch is set. A file that says a switch under both names is refused. The
page writes the names of today.

A duration is whole hours, minutes and seconds, in that order: `30s`, `5min`, `1h`, `1min30s`. 3
minutes is the usual alarm duration; it is a convention, not a law.

## Sensors

A sensor is a datapoint and which of its values count as active.

| Key | Meaning |
| --- | --- |
| `datapoint` | `Interface/ADDRESS:CHANNEL/PARAMETER`; once per area. Required |
| `name` | what the alarm log and the refusals call the sensor; the datapoint when absent |
| `kind` | `door`, `window`, `motion`, `tamper`, `hazard` (smoke, water), `panic` or `outdoor` (a pre-alarm's sensor). Required |
| `levels` | the levels the sensor is watched in: `perimeter`, `full` or both. Required unless the sensor is always active, which has none |
| `entry_delay` | `true`: an activation starts the entry delay instead of the alarm |
| `always` | `true`: watched whether the area is armed or not. Hazard and panic sensors always are; the key is for the others (a safe's door) |
| `may_be_open` | `true`: the sensor does not block arming while it is open; it is watched from the moment it closed |
| `silent` | `true`: this panic sensor's alarm is silent |
| `active` | the values that count as active: `true`, `false`, numbers, texts. Absent: `true` and every number other than 0 (of a list: every entry but the first) |
| `token` | a webhook sensor's secret: 32 to 64 of `A-Z a-z 0-9 _ -`, once per system. Required for a webhook sensor, none for another |
| `allow` | the addresses and ranges a webhook sensor may be called from, at most 16 (`192.168.1.20`, `192.168.30.0/24`, IPv6 too); absent: from anywhere |

- Door, window and motion sensors raise a burglar alarm (`intrusion`), a tamper sensor a tamper alarm,
  a hazard sensor a hazard alarm, a panic sensor a panic alarm.
- An entry delay, `may_be_open` and levels are for sensors that are watched while armed only; a tamper
  sensor has neither an entry delay nor `may_be_open`.
- `active` is how a window handle's "tilted" can count as closed: list only the value for "open". An
  entry of a datapoint's list is named by its name or its number; see
  [The devices](devices.md#values-by-name-or-by-number).
- A datapoint that only reports events (a key press) counts each event as one activation; it can
  only be a panic sensor.
- An `outdoor` sensor has no levels and none of the switches: it counts while the area is armed at
  full protection, for a pre-alarm - an alarm only with `prealarm.escalate`; see
  [The state machine](state-machine.md#the-pre-alarm). Its device's tamper contact and reachability
  are warnings, never an alarm.
- A **webhook sensor** is a camera that calls an address: its datapoint is
  `Webhook/<id>:1/MOTION` (the id is lower-case letters, digits and hyphens), its kind is `outdoor`,
  and it has a `token`; the address is `/hooks/alarm/<token>` on the system, outside its login. The
  token stands in this file; the page shows it to administrators only.
- The tamper contact, the reachability and the battery of every device that has a sensor here are
  supervised without being listed.

## Outputs

| Key | Meaning |
| --- | --- |
| `channel` | `Interface/ADDRESS:CHANNEL`; once per system: an output belongs to one area. Required |
| `name` | what the alarm log calls the output; the channel when absent |
| `type` | `siren`, `light`, `switch` or `player` (an MP3 player). Required |
| `on` | the alarm kinds the output reacts to: `intrusion`, `tamper`, `panic`, `hazard`; at least one, unless `prealarm` is set |
| `not_when_silent` | `true`: nothing at a silent alarm. Absent, a siren's or a light's optical signal shows at a silent alarm; an acoustic one never does |
| `confirm` | `true`: the siren plays its own tones when the area is armed, disarmed and during the delays |
| `prealarm` | `true`: on at a pre-alarm too - a light and a siren's light signal for `prealarm.duration`, a switch or a player as well; a siren never sounds for it |
| `values` | the output's own settings: a siren's tone and light pattern, a dimmer's level, a player's `SOUNDFILE` (0 to 253), `LEVEL` (the volume, more than 0 to 1) and `DURATION_VALUE` (its own duration, 1 to 600 seconds); see [The devices](devices.md#outputs) |

- A **siren** sounds for the alarm duration and shows its optical signal until the disarm, at most
  for the light duration.
- A **light** is on until the disarm, at most for the light duration.
- A **switch** is on for the alarm duration and counts as acoustic (an external sounder): never at a
  silent alarm.
- A **player** plays its sound file for the alarm duration, or for its own `DURATION_VALUE` when that
  is shorter; it counts as acoustic like a switch.
- Every output is switched on with a time limit and is told to stop at the disarm and at "silence
  siren".
- Which channels can be what, and what is sent to them: [The devices](devices.md).

## Control devices

A control device is a key - of a remote control, a key fob, a wall button - or a code of a keypad:
a datapoint that reports a press, and what the press does.

| Key | Meaning |
| --- | --- |
| `datapoint` | `Interface/ADDRESS:CHANNEL/PARAMETER`: a key's `PRESS_SHORT`, a keypad's `PRESS_LOCK` or `PRESS_UNLOCK`; once per area. Required |
| `name` | what the alarm log calls the control device; the datapoint when absent |
| `action` | what a press does: `arm_full`, `arm_perimeter`, `disarm` or `panic`. Required |

- A control device always works: `rpc_may_arm` is not about it.
- A press arms over sensors that are not in order only with `controls_may_bypass`; without it the
  arming is refused and logged.
- The channel of a control device is no sensor's, in this area or another: a key is a control device
  or a sensor, not both. The same datapoint can be a control device of several areas.
- A keypad's code is two entries: its lock channel's `PRESS_LOCK` with `arm_full` or `arm_perimeter`,
  and its unlock channel's `PRESS_UNLOCK` with `disarm`; see [The devices](devices.md#control-devices).

## What the reader refuses

The files are a strict subset of YAML: block style only (an empty list is `[]`), no anchors, aliases
or tags, one document, no key twice, no key the format does not know. A file that is refused - with
its name and line in the log - does not exist for the alarm system until it is put right; the other
areas run. The same holds for a ninth area, for an area whose output another area has, and for an area whose
control device is on a channel that is a sensor of another area.

The writer writes one form only: every setting of the area, the defaults too; of a sensor, an
output and a control device only what differs from "no". Reading a file and writing it again changes nothing in it.
