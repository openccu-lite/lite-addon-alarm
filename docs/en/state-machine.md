# The state machine

Every area runs one small state machine. It takes commands, what the sensors and their devices
report, and the passing of time; it answers with commands for the outputs, entries in the alarm log
and the state it keeps.

This is not a certified alarm system. There is no alarm while the system or the addon is not running,
and radio can be jammed.

## The states

| State | In the interface | Meaning |
| --- | --- | --- |
| Disarmed | `DISARMED` | nothing is watched but the sensors that are always active |
| Exit delay | `ARMING` | armed once the delay is over; sensors are ignored until then |
| Perimeter | `ARMED_PERIMETER` | armed at home: doors and windows |
| Full protection | `ARMED_FULL` | armed away: all sensors |
| Entry delay | `ENTRY_DELAY` | an alarm unless disarmed before the delay is over |
| Alarm | `TRIGGERED` | an alarm is running; shown for the alarm duration, silenced or not |

An alarm is not a mode of its own: it runs **beside** the arming. A smoke alarm in a disarmed area
shows "Alarm" for the alarm duration and the area is disarmed afterwards as before; a burglar alarm
in an armed area leaves it armed.

## The three commands that take an alarm away

- **Disarm:** the area is disarmed, every output is told to stop, bypassed sensors are watched again
  next time. The alarm stays in the alarm memory.
- **Silence siren:** every output is told to stop - sound and light. The arming stays as it is, the
  alarm stays in the memory, and no output starts again for the kinds of this alarm. An alarm of
  another kind (smoke after a silenced burglar alarm) does sound.
- **Acknowledge:** the alarm memory is cleared; what still sounds is stopped.

Disarm and silence send the stop to every output every time, whether the alarm system believes
something is on or not.

## Who may do what

| Command | Person on the page | Control device | lite-rpc client |
| --- | --- | --- | --- |
| Arm, disarm | yes | yes | only with `rpc_may_arm` |
| Arm anyway (bypass open sensors) | yes | only with `controls_may_bypass` | never |
| Silence, acknowledge | yes | (a control device disarms, which silences) | only with `rpc_may_arm` |
| Panic | yes | yes | yes |
| Test an output | yes | no | no |

A control device is a key or a keypad's code entered in the area's file: its press is the command
its entry names, given by the device. A lite-rpc client is whatever software speaks to the system -
a program, Node-RED, Home Assistant, a bridge; the system does not say which, so one switch holds
for all of them. A panic is taken from every source: it can only raise an alarm, never take
protection away.

A refused command is in the alarm log, with who gave it. The same refusal again - the same
source, reason and sensors, a client that tries a command again and again - is counted, not
written each time: the first is written at once; when it keeps coming, the first one after 10
minutes writes a line that says how often it came since (`repeated`, `since`), and the time
doubles with every such line, up to 2 hours. Any other entry of the area - an alarm, a panic,
an arming - writes what was counted before it, and the same refusal after it is written again. A
count not yet written when the alarm system stops is lost; nothing else is folded.

## The transitions

| From | Event | To | What happens |
| --- | --- | --- | --- |
| Disarmed | arm, ready | Exit delay, or armed at once when the delay is 0 | log; the sirens' tone for "delayed armed" or "armed" |
| Disarmed | arm, not ready | Disarmed | refused; the blocking sensors come back by name |
| Disarmed | arm anyway | as ready | exactly the blocking sensors are bypassed until the disarm; the log names them |
| Exit delay | the delay is over | Perimeter / Full protection | sensors that are still open are named in the log and watched once they closed; tone "armed" |
| Exit delay | disarm | Disarmed | |
| armed | a watched sensor with the entry delay becomes active | Entry delay | the sirens' tone for the delay |
| armed | a watched sensor without it becomes active | armed, **burglar alarm** | outputs for `intrusion` |
| armed | tamper contact of a watched sensor's device, or a tamper sensor | armed, **tamper alarm** | no entry delay |
| armed | a watched sensor becomes unreachable | armed | warning and log; a tamper alarm with `unreachable_is_alarm` |
| Entry delay | disarm | Disarmed | no alarm |
| Entry delay | the delay is over | armed, **burglar alarm** | the sensor that started the delay is the first in the memory |
| Entry delay | a sensor without the entry delay, or tamper | armed, **alarm** at once | |
| any | a sensor that is always active becomes active (smoke, water, panic, a safe) | unchanged, **alarm** | hazard, panic or burglar alarm by the sensor's kind |
| any | the panic command, or the press of a control device whose action is panic | unchanged, **panic alarm** | |
| any | the press of a control device that arms or disarms | as the command | the log names the device |
| Alarm | the alarm duration is over | as before the alarm | sound stops; lights stay until the disarm, at most for the light duration |
| Alarm | silence | Alarm until the alarm duration is over | every output stopped |
| any | disarm | Disarmed | every output stopped; the memory stays |
| any | acknowledge | unchanged | the memory is cleared |
| any | restart | the state that was kept | see *A restart* |

A sensor is **watched** when the area is armed at one of its levels and the sensor is neither
bypassed nor waiting. Not armed means: disarmed, or in the exit delay.

## Ready, bypassed, waiting

An area is **ready** for a level when no sensor blocks it. A sensor blocks when

- its interface is not connected, its device is unreachable or its tamper contact is open - for every
  sensor of the area, whatever its levels;
- it belongs to the level and is open, or no value of it is known yet (after a start).

A sensor with `may_be_open` does not block by being open, and a motion detector does not block by
still reporting motion (whoever arms from inside stands in front of one). Low battery never blocks; it
is a warning.

- **Bypassed** ("arm anyway"): the sensors that blocked at the arming. Neither they nor their
  devices' tamper contacts count until the next disarm.
- **Waiting:** sensors that were not in order at the moment the area became armed - a window that
  may be open, a motion detector that still reports motion, a door still open when the exit delay
  ended. They are named in the log and watched
  from the moment they are in order; then the log says so.

An area never arms over an open sensor without naming it in the log.

## Alarms

- **Kinds:** burglary (`intrusion`), tamper, panic, hazard. Each output lists the kinds it reacts to.
- **The alarm memory** holds the first activation (kind, sensor, time) and up to 32 further ones,
  until acknowledged.
- **The alarm duration** applies to everything acoustic: sirens' sound and switches. **Lights** -
  a siren's optical signal, light outputs - stay on until the disarm, at most for the light
  duration.
- **Again:** when the alarm duration is over the area is armed as before, and a new activation
  sounds again - per alarm kind at most `alarms_per_arming` times between an arming and the disarm
  or the acknowledgement. Beyond that, activations go to the log and the memory and sound nothing.
- **Another kind while an alarm runs** joins it: its outputs start, and the alarm duration counts
  from then.
- **A silent alarm** - the area's switch, or a silent panic sensor - switches nothing acoustic on.
  Optical signals show unless the output says `not_when_silent`. A hazard alarm is never silent. A
  loud activation of the same kind makes a silent alarm loud.
- **A sensor that stays active** does not raise its alarm twice: only becoming active counts.

## The pre-alarm

- **Only at full protection:** while an area is armed at full protection (and during its entry
  delay), its `outdoor` sensors are watched; at perimeter and disarmed they do nothing. They count
  from a minute after the arming, or after the exit delay at full protection when that is longer:
  whoever arms leaves past them. A detector that is active at that moment counts once it was
  inactive.
- **An activation** - a detector that becomes active, a webhook that is called - starts a pre-alarm
  unless one runs or its pause does: the outputs marked `prealarm` go on for `prealarm.duration`
  (never longer than the light duration). A light and a siren's light signal show; a switch and a
  player are on; **a siren never sounds for it.** Further activations do not lengthen it. After it,
  `prealarm.cooldown` during which no new one starts.
- **A webhook** has no state of its own: a call holds it active for a minute; calls within that
  minute hold it longer and are no new activation.
- **Escalation**, with `prealarm.escalate`: a second, different outdoor sensor that becomes active
  within `prealarm.window` of another, or one sensor active without a break for
  `prealarm.sustain`, raises an ordinary burglar alarm (`intrusion`) with the sensor's name; what was
  counted for it is not counted again. Without `prealarm.escalate` an outdoor sensor never raises an
  alarm, and its device's tamper contact and reachability are warnings only.
- **What ends it:** its time; disarming; "silence siren", which stops its outputs. An alarm takes the
  outputs over with its own times; when the pre-alarm's time ends during an alarm, nothing of the
  alarm stops.
- A restart resumes a running pre-alarm for the time that is left, as an alarm is resumed.

## Time

- Every command that switches an output on carries a time limit: the device is off by itself when
  the system is not there to switch it off. No sound is ever commanded for longer than the alarm
  duration (at most 10 minutes), no light for longer than the light duration (at most 60 minutes).
- Delays and durations are kept as points in time. They run on the system's timer, so setting the
  clock back does not lengthen a running delay.
- A point in time that lies further ahead than its whole length (the clock was wrong when it was
  kept) is cut to that length.

## A restart

The state is written at every change, before the outputs are told. After a restart - an update, a
power cut - every area is where it was:

- a delay goes on to its end; one whose end passed while the system was down ends at the start: the
  exit delay arms, the entry delay raises the alarm;
- a running alarm's outputs are told again, for the time that is left; one whose time passed is told
  to stop. Nothing is ever started again for its whole time;
- every output is told once what it should be doing - the stop where nothing runs;
- sensors have no value until the device layer has read them: until then nothing new can arm, and a
  sensor of an armed area that is open when its value arrives counts - unless it was open and
  counted before the restart.

## What is kept

Beside the areas' files, in `/usr/local/etc/config/addons/alarm/state/`:

- `<key>.state` and `<key>.state.1`: the area's state in two generations. A write goes to a new
  file, is synced, and replaces the old one, which is kept as the generation before; the directory is
  synced. A power cut at any moment leaves a whole state: the newest, or the one before it. Each
  file carries a checksum; a file that does not hold is not used. When neither can be read the area
  starts disarmed and says so on the page and in the log.
- `<key>.log`: the alarm log, the newest 500 entries, one JSON object per line.

The alarm log is written first, then the state, then the outputs are told.

## The alarm log

| Event | Meaning |
| --- | --- |
| `exit_delay`, `armed`, `disarmed` | arming and disarming, with who did it |
| `refused` | a command that was refused, with who gave it and why; with `repeated`, how often the same refusal came again since `since` |
| `bypassed`, `waiting`, `watched` | sensors left out at the arming, sensors waiting to be in order, sensors watched again |
| `entry_delay` | the entry delay started, with the sensor |
| `alarm`, `alarm_more`, `alarm_not_sounded` | an alarm that started the outputs, a further activation of a running alarm, an activation beyond `alarms_per_arming` |
| `alarm_duration_over`, `light_duration_over` | sound and lights ended by their time |
| `silenced`, `acknowledged` | with who did it |
| `tamper`, `tamper_end`, `unreachable`, `reachable`, `low_battery`, `battery_ok` | what devices report |
| `interface_down`, `interface_up` | an interface the area uses |
| `output_failed`, `output_ok` | a command for an output failed; the output answers again |
| `output_test` | a person tested an output from the page: on for five seconds, only while the area is disarmed and no alarm is running |
| `resumed`, `state_lost` | a start; a start without a readable state |
| `config_changed` | the area's file changed, with who changed it on the page |
| `prealarm` | a pre-alarm started, with the outdoor sensor |
| `prealarm_over` | the pre-alarm's time is over |
| `prealarm_escalated` | the outdoor sensors became a burglar alarm, with the sensor and why: a second outdoor sensor within the window, or one active for the time given |
