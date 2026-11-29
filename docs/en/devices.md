# The devices

The alarm system reads its sensors and switches its outputs through the system's own interface
(lite-rpc) with the addon's token; it needs the right to operate devices (`rpc:operate`), and the right
to configure them (`rpc:configure`) for one call only: telling the interface process which keys it
uses (see [Control devices](#control-devices)). It changes no device's settings. It speaks to no device directly and pairs, configures and links nothing: that stays with
Homematic Manager.

Which channel is what is read from the channel's own description, as the interface process gives it.
So a device type that is not listed here works when its channel has the datapoints named below.

## Sensors

When a channel is picked as a sensor, its type proposes the datapoint, the kind and the levels:

| Channel type | Devices (examples) | Datapoint | Kind | Counts as active |
| --- | --- | --- | --- | --- |
| `SHUTTER_CONTACT`, `TILT_SENSOR` | HmIP-SWDO, HmIP-SWDO-I, HmIP-SWDM; HM-Sec-SC, HM-Sec-SCo, HM-Sec-TiS | `STATE` | `window` (or `door`) | `OPEN`; `true` on the classic ones |
| `ROTARY_HANDLE_TRANSCEIVER`, `ROTARY_HANDLE_SENSOR` | HmIP-SRH; HM-Sec-RHS | `STATE` | `window` | `TILTED` and `OPEN` |
| `MULTI_MODE_INPUT_TRANSMITTER` | HmIP-FCI1, HmIP-FCI6 as contact inputs | `STATE` | `window` (or `door`) | `true` |
| `MOTIONDETECTOR_TRANSCEIVER`, `MOTION_DETECTOR` | HmIP-SMI, HmIP-SMI55, HmIP-SMO; HM-Sec-MDIR, HM-Sen-MDIR-O | `MOTION` | `motion` | `true` |
| `PRESENCEDETECTOR_TRANSCEIVER` | HmIP-SPI | `PRESENCE_DETECTION_STATE` | `motion` | `true` |
| `SMOKE_DETECTOR` (HmIP) | HmIP-SWSD | `SMOKE_DETECTOR_ALARM_STATUS` | `hazard` | `PRIMARY_ALARM` and `SECONDARY_ALARM` |
| `SMOKE_DETECTOR`, `SMOKE_DETECTOR_TEAM`, `SMOKE_DETECTOR_TEAM_V2` (classic) | HM-Sec-SD, HM-Sec-SD-2 and their teams | `STATE` | `hazard` | `true` |
| `WATER_DETECTION_TRANSMITTER` | HmIP-SWD | `WATERLEVEL_DETECTED`, or `MOISTURE_DETECTED` | `hazard` | `true` |
| `WATERDETECTIONSENSOR` | HM-Sec-WDS | `STATE` | `hazard` | `WET` and `WATER` |
| `KEY_TRANSCEIVER`, `KEY` | remotes, wall buttons, key fobs (HmIP-KRCA, HmIP-WRC2; HM-PB-2-WM55-2) | `PRESS_LONG`, or `PRESS_SHORT` | `panic` | every press |

- Doors and windows are proposed for both levels, motion for full protection only; hazard and panic
  sensors are always active.
- A motion detector outside (HmIP-SMO, HM-Sen-MDIR-O) is proposed as `motion` like any other: choose
  the kind `outdoor` to make it a sensor of the pre-alarm.
- The smoke detector's `INTRUSION_ALARM` - the sound it makes as part of a siren group - is not a
  smoke alarm and does not count.
- Any other datapoint of any channel can be a sensor: write it into the file with the values that
  count as active.

### Values by name or by number

A datapoint that is a list - a window contact's `CLOSED` and `OPEN`, a handle's `CLOSED`, `TILTED`
and `OPEN`, the smoke detector's alarm status - can be named in `active` either way: by the entry's
name or by its number, counted from 0. Without `active`, every entry but the first counts. To have a
tilted handle count as closed, write `active: [OPEN]`.

A name that the datapoint's list does not have is refused when the area is saved. In a file edited
by hand it is found at the start: the sensor then stays **unknown** - visible on the page, and the
area does not arm over it - instead of never being active.

### Keys

A key press has no state: it is reported when it happens and stands for nothing afterwards. Each
press that is reported counts as one activation; what the system still remembers of an earlier press
is not read at a start. A key can only be a `panic` sensor and names no `active` values.

A key that arms and disarms is not a sensor but a control device, see below; a key is one or the
other.

## Control devices

The control devices of an area are datapoints of this kind - a press that is reported, never read:

| Channel type | Press | Devices |
| --- | --- | --- |
| `KEY_TRANSCEIVER`, `MULTI_MODE_INPUT_TRANSMITTER` | `PRESS_SHORT` | HmIP remote controls, key fobs and wall buttons (HmIP-KRCA, -KRC4, -WRC2, -WRC6, -BRC2), inputs in their key mode |
| `KEY`, `VIRTUAL_KEY` | `PRESS_SHORT` | the classic ones (HM-RC-4-2, HM-RC-Sec4-2, HM-RC-Key4-2, HM-PB-2-WM55 and their relatives), the system's own virtual keys |
| `ACCESS_TRANSCEIVER` | `PRESS_LOCK`, `PRESS_UNLOCK` | the keypad HmIP-WKP |

- **Only the short press.** A long press is reported again and again while the key is held; an
  arming must not depend on how long a thumb rests on a key. `PRESS_LONG` stays a panic sensor's.
- **Each reported press counts once**, as it arrives. What the system still remembers of an earlier
  press is not read at a start, and a press that happened while the addon was not running is lost:
  nothing is armed or disarmed late.
- **The keypad** checks its codes itself and has two channels per code: channels 1 and 2 are the
  first code's lock and unlock, 3 and 4 the second's, up to 15 and 16 for the eighth. The lock arms
  at the level the area's file says, the unlock disarms. A code never leaves the keypad.
- **Supervision:** the battery, the reachability and the tamper contact of a control device's
  device are read like a sensor's and are warnings, never an alarm.
- A datapoint that is no reported press, or a press other than these three, is refused when the area
  is saved; in a file edited by hand it is said in the service's log at the start, and does nothing.

**HmIP keys are told that they are used.** An HmIP key reports its presses to the system only while
somebody has said that its datapoint is used; on a CCU the logic layer says it for the keys its
programs use. Here the alarm system says it itself: `reportValueUsage` with the channel, the datapoint and a count,
on `HmIP-RF` for every `PRESS_SHORT`, `PRESS_LONG`, `PRESS_LOCK` and `PRESS_UNLOCK` of its control
devices and key sensors - at the start, and whenever an area's file changes; the count is how many
uses the areas have, 0 when the last one went. The interface process keeps one count per datapoint,
whoever sets it: another addon that uses the same key is told nothing by this, and a key removed
here goes to 0 even if something else still relies on it - say it again there. A use that went away
while the addon was not running is not taken back. A device that must be reached first (the process
answers "no") is tried again every 10 minutes. Classic (BidCos-RF) keys report without it.

Whether a battery-powered HmIP remote control then reports its key presses is still the device's
matter: a key whose presses do not show in the column "Last press" is not heard by the alarm system
either.

## Reading at the start and after an interruption

At the start, and again whenever values may have been missed - an interface process restarted, the
event stream lost its place, the system restarted, a device was added - everything is read anew, in
this order:

1. the descriptions of the channels;
2. the devices' conditions: tamper contact, reachability, battery;
3. the sensors' values;
4. and only then the interface counts as connected.

Until a sensor's value has arrived, the sensor is **unknown**: the area is not ready, and an armed
area names the sensor as waiting.

- The values come from the system's state store: one read, nothing is sent over the radio. A value
  the store read back from its file after a restart of the system counts as the value: it is the
  last the system knows.
- What the store does not keep is asked from the interface process where that costs nothing on air:
  for Homematic IP, and for the maintenance channel of every device. **A classic sensor on batteries
  is never asked;** it is unknown until it reports - at its next change or its next cyclic message.
- While an interface process is not running, the area is not ready and no sensor of it counts as
  closed. That is logged (`interface_down`, `interface_up`) and never an alarm.

## Supervision

The tamper contact, the reachability and the battery of every device that has a sensor or an output
in an area are watched without being listed in the file:

| Datapoint | Where | Means |
| --- | --- | --- |
| `SABOTAGE` | maintenance channel `:0` (Homematic IP) | tamper contact open |
| `ERROR` with the entry `SABOTAGE` | the sensor's own channel (classic: HM-Sec-SC, HM-Sec-RHS, HM-Sec-MDIR) | tamper contact open |
| `ERROR_SABOTAGE` | maintenance channel or the output's channel (classic: HM-Sec-SFA-SM) | tamper contact open |
| `UNREACH` | maintenance channel `:0` | the device does not answer |
| `LOW_BAT`, classic `LOWBAT` | maintenance channel `:0`; on classic sensors also their own channel | battery low |

What follows from each is the state machine's: a tamper alarm while armed, a warning otherwise; see
[The state machine](state-machine.md#alarms). A device without a tamper contact has none to watch.

## Outputs

| Type | What the channel needs | Switched on | Switched off |
| --- | --- | --- | --- |
| `siren` | `ACOUSTIC_ALARM_SELECTION`, `OPTICAL_ALARM_SELECTION`, `DURATION_UNIT` and `DURATION_VALUE` (HmIP-ASIR, and its relatives where their channel has the same four) | tone, light pattern and duration in one command | both disabled, for one second |
| `light` | `STATE` or `LEVEL`, and `ON_TIME` | `STATE` true or the `LEVEL`, with `ON_TIME` | `STATE` false, `LEVEL` 0 |
| `switch` | `STATE` or `LEVEL`, and `ON_TIME` | `STATE` true or the `LEVEL`, with `ON_TIME` | `STATE` false, `LEVEL` 0 |
| `player` | `SOUNDFILE`, `LEVEL`, `REPETITIONS` (with `REPETITIONS_014`), `DURATION_UNIT` and `DURATION_VALUE` (the HmIP-MP3P's `ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER`, channels 2 to 4) | sound file, volume, `REPETITIONS_014` and the duration in seconds in one command | `LEVEL` 0 for one second |

- **A channel without `ON_TIME` is not taken as a light or a switch.** Nothing is switched on that
  does not switch itself off: wired switch actuators without an on-time, blinds, door locks and the
  signal lights' own channels are refused.
- `values` of a siren: `ACOUSTIC_ALARM_SELECTION` and `OPTICAL_ALARM_SELECTION`, each an entry of the
  siren's list by name or number. Without them the siren sounds `FREQUENCY_RISING` and shows
  `BLINKING_ALTERNATELY_REPEATING`. An entry of "no signal" (`DISABLE_ACOUSTIC_SIGNAL`,
  `DISABLE_OPTICAL_SIGNAL`) leaves that half out.
- `values` of a light or a switch on a dimmer: `LEVEL`, more than 0 and at most 1; without it 1.
- `values` of a player: `SOUNDFILE`, the number of the file (0 the player's own sound, 1 to 252 the
  files on its card, 253 a random one), without it 1; `LEVEL`, the volume, more than 0 and at most 1,
  without it 0.5; `DURATION_VALUE`, its own duration in seconds (1 to 600), used when it is shorter
  than the time the alarm gives. The sound is repeated `REPETITIONS_014` times at most,
  `INFINITE_REPETITIONS` is never sent - so a sound ends even where the duration should not end it.
  The player's light ring (`DIMMER_VIRTUAL_RECEIVER`) takes no `ON_TIME` and is not an output.
- A stop never carries a duration of 0.
- Not used: the sirens' own alarm zones and direct links, smoke detectors as sounders, signal lights
  and sound modules as built-in outputs - the last two are driven by programs on the area's state.

### Confirmation tones

With `confirm: true` a siren plays its own tones:

| When | Tone | Light signal |
| --- | --- | --- |
| disarmed | `DISARMED` | `CONFIRMATION_SIGNAL_0` |
| armed, perimeter | `INTERNALLY_ARMED` | `CONFIRMATION_SIGNAL_1` |
| armed, full protection | `EXTERNALLY_ARMED` | `CONFIRMATION_SIGNAL_2` |
| exit delay, perimeter | `DELAYED_INTERNALLY_ARMED` | none |
| exit delay, full protection | `DELAYED_EXTERNALLY_ARMED` | none |
| entry delay | `DELAYED_EXTERNALLY_ARMED` | none |

The tones for a moment are given three seconds, the tones of a delay the delay's length. The siren's
list has no tone for the entry delay; its tone for a running delay is played. A siren that is
sounding an alarm plays no tone.

## Time limits

- Every command that switches something on carries a time limit: a siren's or a player's duration, a
  switch's or light's `ON_TIME`. The device switches itself off, whatever happens to the system afterwards.
- The limit is given in whole seconds and never rounded up; a command that had to wait goes out with
  the time that is left of its limit, not with the time it was given. With less than a second left it
  goes out as a stop.
- Before a command leaves, it is checked once more, apart from the code that built it: without a
  time limit of at least a second, or with a longer one than the model allows (10 minutes of sound, an
  hour of light), it is not sent.

## Order, pauses and new attempts

- Commands go out one after the other per interface, each awaiting its answer.
- **Stops go first** and do not wait. Then alarm signals, then confirmation tones; before each of
  those there is a pause of 0.3 s on a radio interface, so an alarm does not become a burst on air.
- Per output only the newest command waits. A stop followed by a tone is the tone; when the tone is
  not sent after all, the stop is. The last stop is never dropped.
- **A stop that fails is tried again:** after 5, 10, 20 and 40 seconds, then every minute - for two
  minutes at least, and for as long as the output can still be on. When the interface comes back, at
  once.
- An alarm signal that fails is tried again while its time lasts. A confirmation tone is not.
- A failure shows on the page and in the alarm log (`output_failed`, `output_ok`).

## Duty cycle

The radio modules' duty cycle is read once a minute. At 80 % or more, confirmation tones are left
out; alarm signals and stops are always sent. When the module refuses a stop because its airtime is
used up, the stop is tried again as above, and every output is off by its own time limit at the
latest.

## What is refused

When an area is saved, it is held to the devices the system has:

- a sensor whose channel or datapoint the system does not have, or whose `active` names a value the
  datapoint cannot have;
- an output whose channel is not there, cannot do what its type asks (a `siren` that is no siren, a
  `light` or `switch` without `ON_TIME`, a `player` that is no MP3 player), or whose `values` it does
  not have;
- a siren with `confirm: true` whose list lacks the tones.

A file edited by hand is not saved by the page, so the same is found at the start: such a sensor
stays unknown, and such an output is shown as failed from the first stop it gets - not only when an
alarm needs it.

## Not proven on a device

No siren was on the bench. What the alarm system sends a siren is built on the sirens' own
descriptions and held by tests against a simulated one. Still to be heard and seen on a real one:

- what each confirmation tone and light signal is like and how long it lasts;
- durations above 65 seconds on old siren firmware;
- whether the optical signal runs for an hour when asked to;
- the outdoor siren's own limits;
- the keypad HmIP-WKP: no keypad was on the bench. That its lock and unlock events arrive like key
  presses, and that channels 1 and 2 belong to its first code, is read from its description alone;
- whether an HmIP remote control or key fob reports its key presses once the alarm system has told
  the interface process that the key is used (the system's own virtual keys report without it);
- the MP3 player HmIP-MP3P: no player was on the bench yet. What it is sent is built on its
  description: that `DURATION_VALUE` ends the playing, that the sound is repeated within it, and that
  `LEVEL` 0 stops what plays, are to be heard on a real one.
