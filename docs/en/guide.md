# Alarm: the guide

Alarm is an alarm system for openccu-lite: areas that are armed and disarmed as one, two armed levels, an entry and an exit delay, sirens and lights that always switch off again by themselves, an alarm memory and an alarm log. This guide follows the page: the dashboard first, then the areas, their sensors and outputs, and the log. The page's ?-icons open the section that belongs to what they stand beside.

## <a id="overview"></a>Overview

The page has six places, in the panel at its left side: **Overview** (the dashboard), **Areas**, **Sensors**, **Outputs**, **Control devices** and **Alarm log**. The button on top of the panel folds it to its icons; on a phone the icons are what is shown, and the button opens the panel over the page. The lists of sensors, of outputs and the alarm log are tables: a click on a column's label sorts by it, the search field looks through every column. The address names the place, and for the sensors and outputs the area: a reload stays where it was, a bookmark opens it, and the browser's back and forward walk through what was shown.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/dashboard-dark.png"><img alt="The dashboard with two areas" src="../screenshots/en/dashboard.png"></picture>

Setting up takes four steps:

1. On **Areas**, create an area, for example "House".
2. On **Sensors**, add the door and window contacts, motion detectors and smoke detectors of that area.
3. On **Outputs**, add a siren or a light, and try it with **Test**.
4. On the dashboard, arm the area, open a door, and see the alarm - then disarm and acknowledge.

### <a id="not"></a>What it is not

- **No certified alarm system.** It has no VdS or EN 50131 grade and no insurer recognises it.
- **No alarm while the system or the addon is not running.** The sensors report to the system; when it is switched off, restarting or being updated, nothing is watched. An area that was armed is armed again when the system is back.
- **Radio can be disturbed.** A sensor that cannot be reached is named as a warning, and can count as an alarm if you choose so for the area.
- **The siren's time is yours to choose,** within 20 seconds and 10 minutes. Three minutes are usual; your neighbours and your local rules decide what is right.

## <a id="dashboard"></a>The dashboard

Every area is a panel: the state in large letters with its colour and picture, the readiness, the alarm's place, and three buttons that are always where they are. Beside the areas stand the warnings and the newest entries of the alarm log. Nothing on a panel moves or changes its size when the state changes, so it reads at a glance on a wall tablet as on a phone.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/dashboard-phone-dark.png"><img alt="The dashboard on a phone" src="../screenshots/en/dashboard-phone.png"></picture>

### <a id="states"></a>The states

| State | Meaning |
| --- | --- |
| **Disarmed** | Nothing is watched but the sensors that are always active: hazard sensors (smoke, water), panic buttons and those you marked so. |
| **Exit delay** | The area is armed in a moment. The ring empties with the time that is left: leave now. |
| **Perimeter** | Armed at home: doors and windows are watched, motion detectors are not. |
| **Full protection** | Armed away: all sensors are watched. |
| **Entry delay** | A sensor with the entry delay became active, usually the front door. Disarm before the ring is empty, or the alarm follows. |
| **Alarm** | A sensor raised an alarm. The outputs sound and light for their time. |

### <a id="arming"></a>Arming and disarming

**Perimeter** and **Full protection** arm the area at that level, **Disarm** disarms it and stops every output. The small dot on a level's button says whether the level can be armed right now (green) or a sensor is in the way (amber). The line under the state says the same in words: "Ready", or "Not ready: 2 sensors open". Its tooltip, and the alarm's place below it, name the sensors.

To change from one level to the other, disarm first.

### <a id="arm-anyway"></a>Arm anyway

When sensors are not in order - open, without a value yet, their tamper contact open, unreachable - arming asks first. The dialog lists exactly these sensors. **Arm anyway** arms the area and leaves exactly them out until the area is disarmed: they are *bypassed* and raise no alarm. The alarm log names them. If another sensor opens while the dialog is shown, the dialog is shown again with the new list; nothing is ever armed over a sensor you were not shown.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/arm-anyway-dark.png"><img alt="The dialog that lists the open sensors" src="../screenshots/en/arm-anyway.png"></picture>

### <a id="alarm"></a>The alarm

During an alarm the panel is red and names the kind of alarm (intrusion, tamper, panic, hazard), the sensor that raised it first and the time. **Silence siren** stops sound and light at once, with one tap and no question; the area stays armed and the alarm stays noted. **Disarm** stops everything as well.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/dashboard-alarm-dark.png"><img alt="An area in alarm" src="../screenshots/en/dashboard-alarm.png"></picture>

The sirens stop by themselves after the alarm duration, the lights after the light duration; the area is armed again then, and a new activation sounds again, as often as the area's setting "alarms per arming" says.

### <a id="alarm-memory"></a>The alarm memory

After an alarm the panel keeps what happened - "Alarm memory · Intrusion · Front door · 21:14" and how many more sensors were active - until you press **Acknowledge**. The panel at the side counts the areas with an alarm that is not acknowledged, and leads to them.

### <a id="warnings"></a>Warnings

The warnings name what is not in order, the gravest first: a state that could not be written, an interface of the system that is not connected (its sensors are not watched), an output whose last command failed, an open tamper contact, a device that cannot be reached, a sensor without a value yet, a low battery.

### <a id="rights"></a>Who may do what

The page is behind the system's login, and what you may do follows your level there:

| Level in the system | On the page |
| --- | --- |
| read | sees everything, changes nothing: the dashboard is a view |
| operate, configure | arms, disarms, silences and acknowledges |
| administer | also changes areas, sensors, outputs and control devices, and tests outputs |

## <a id="areas"></a>Areas

An area is a part of the house that is armed and disarmed as one - the house, the garage, the office. Each has its own sensors, outputs, times and state. A system has at most eight areas. An area can be removed only while it is disarmed; its log stays on the system.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/areas-dark.png"><img alt="The areas" src="../screenshots/en/areas.png"></picture>

### <a id="area-times"></a>Times

| Setting | Meaning | Range |
| --- | --- | --- |
| Exit delay, perimeter | the time between arming at home and the area being armed | 0 to 300 seconds, usually 0 |
| Exit delay, full protection | the time to leave after arming | 0 to 300 seconds, usually 30 |
| Entry delay | the time to disarm after a sensor with the entry delay became active | 0 to 300 seconds |
| Alarm duration | how long sirens sound | 20 to 600 seconds; 180 are usual |
| Light duration | how long lights and a siren's light stay on when nobody disarms | 1 to 60 minutes, not shorter than the alarm duration |
| Alarms per arming | how often the outputs start between an arming and the disarm; further activations are only noted | 1 to 10 |

### <a id="area-switches"></a>Switches

- **Silent alarm:** intrusion, tamper and panic alarms make no sound; lights still show unless an output says otherwise. Hazard alarms (smoke, water) always sound.
- **Unreachable counts as an alarm:** a watched sensor that cannot be reached any more while the area is armed raises a tamper alarm. Without this it is a warning and an entry in the log.
- **Allow arming and disarming over lite-rpc:** software that speaks to the system - programs of the Logic addon, Node-RED, Home Assistant, an MQTT bridge - may arm and disarm this area, silence its siren and acknowledge its alarm. Without the switch the area is only shown to such software; a panic alarm it can raise all the same. See [Programs and other software](#interface). The [control devices](#controls) of the area do not need this switch: they always work.
- **Control devices may arm anyway:** a key or a keypad's code arms although sensors are open; these sensors are bypassed and named in the log. Without the switch such an arming is refused, and the log says which sensors were in the way.

## <a id="sensors"></a>Sensors

The sensors of an area with what each is, the levels it is watched at, its state right now and when it last became active. **Add a sensor** lists the channels of your devices that look like sensors - contacts, window handles, motion and presence detectors, smoke and water detectors, keys - with the names they have in the system. A kind, the levels and the values that count as active are proposed; change them as you need. Any other datapoint can be entered by hand as `Interface/ADDRESS:CHANNEL/PARAMETER`.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/sensors-dark.png"><img alt="The sensors of an area" src="../screenshots/en/sensors.png"></picture>

When a sensor is saved it is held to the device: a datapoint the channel does not have, or a value it cannot take, is refused and said at the sensor.

Tamper contact, reachability and battery of every device that has a sensor or an output in an area are watched without being listed.

### <a id="sensor-kinds"></a>Kinds

| Kind | Raises | Watched |
| --- | --- | --- |
| Door, Window | an intrusion alarm | at both levels |
| Motion | an intrusion alarm | at full protection |
| Tamper | a tamper alarm | at both levels |
| Hazard (smoke, water) | a hazard alarm, which always sounds | always, armed or not |
| Panic | a panic alarm | always, armed or not |

### <a id="sensor-switches"></a>Options

- **With the entry delay:** an activation starts the entry delay instead of the alarm - for the door you come in through.
- **Always active:** watched while the area is disarmed too - a safe, a cellar door.
- **May be open when arming:** does not keep the area from arming while it is open, and is watched from the moment it closes - a tilted bathroom window.
- **Silent:** the alarm of this panic sensor makes no sound.
- **Active values:** the values of the datapoint that count as active. Empty means "true, and every number but 0".

### <a id="walk-test"></a>The walk test

Walk through the house, open each door and window and pass each detector, and watch the column **Last activation**: it shows how long ago each sensor last became active. A sensor whose time does not change did not report.

## <a id="outputs"></a>Outputs

What sounds and lights at an alarm: sirens (HmIP-ASIR and its relatives: tone, light signal and duration in one command), lights and switches. **Add an output** lists the channels that can be one. Every command that switches an output on carries a time limit; a channel that takes no on-time with its state - a wired switch, a blind - is shown and cannot be chosen. An output belongs to one area.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/outputs-dark.png"><img alt="The outputs of an area" src="../screenshots/en/outputs.png"></picture>

| Type | Does |
| --- | --- |
| Siren | sounds for the alarm duration; its light stays on until the disarm, at most for the light duration |
| Light | on until the disarm, at most for the light duration |
| Switch | on for the alarm duration, like a siren: never at a silent alarm |

Per output you choose the kinds of alarm it reacts to, for a siren its tone and light signal and whether it plays its own short confirmation tones at arming, disarming and during the delays, for a dimmer its brightness, and whether it stays dark at a silent alarm.

### <a id="output-test"></a>Test

**Test** switches one output on for five seconds, with all it can - a siren with sound and light. It works only while the area is disarmed and no alarm is running, and every test is an entry in the alarm log.

## <a id="controls"></a>Control devices

The keys and codes that arm and disarm an area from the wall and from your pocket: keys of remote controls, key fobs and wall buttons, and the codes of a keypad. **Add a control device** lists the keys of your devices with the names they have in the system; for each you choose what a press does:

| A press | Does |
| --- | --- |
| Full protection | arms the area at full protection, with its exit delay |
| Perimeter | arms the area at perimeter |
| Disarm | disarms the area - in every state: during the exit and the entry delay, and during an alarm, whose sirens and lights stop |
| Panic | raises a panic alarm, armed or not |

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/controls-dark.png"><img alt="The control devices of an area" src="../screenshots/en/controls.png"></picture>

- **A control device always works.** The area's switch for software that speaks to the system is not about it: an area that no software may arm is still armed and disarmed by its keys.
- **It is the short press that counts.** A long press repeats for as long as the key is held; it stays what it is for a [panic sensor](#sensor-kinds).
- **A key is a control device or a sensor, not both:** a key that arms an area cannot also be a panic sensor, of this area or another - one press would do two things. Such a choice is refused when it is saved. The same key can be a control device of several areas: one press then arms the house and the garage.
- **Open sensors:** a key does not arm over sensors that are not in order. The arming is refused and the alarm log names the sensors - unless the area's switch [Control devices may arm anyway](#area-switches) is on: then they are bypassed, as on the page. A siren with confirmation tones tells at the door whether the arming was taken.
- **The log names the key:** every arming, disarming and alarm by a control device stands in the alarm log with the device's name. The column **Last press** shows when each key last reported - press a key and watch it.
- **What a control device reports about itself** - a low battery, that it cannot be reached, an open tamper contact - is a warning and an entry in the log, and never an alarm: a key fob leaves the house with its owner.

Whoever holds a key that disarms can disarm: keep count of your key fobs, and remove a lost one here.

### <a id="keypad"></a>A keypad

The keypad HmIP-WKP checks its codes itself; the alarm system never sees one. It reports that a code was used to lock or to unlock, and which of its up to eight codes it was. **Add a control device** lists each code of a keypad; you choose the level its **lock** arms at, and its **unlock** disarms. So one code can arm at full protection and another at perimeter, and a code of a guest can be taken out again without touching the others. The codes themselves, and how often a wrong one may be tried, are set in the keypad's device settings in the system.

## <a id="log"></a>The alarm log

Every arming and disarming with who or what did it, every alarm with its sensor, bypassed sensors, silences and acknowledgements, warnings as they come and go, failed outputs, tests and changed settings - the newest first, by area and by what an entry is about, and as a CSV file. Each area keeps its newest 500 entries.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/log-dark.png"><img alt="The alarm log" src="../screenshots/en/log.png"></picture>

## <a id="interface"></a>Programs and other software

The alarm system is an interface of the system, called **Alarm**, beside the radio interfaces: every area is a device there. Whatever reads and switches devices through the system's API - programs of the Logic addon, Node-RED, an MQTT bridge, Home Assistant - sees an area like any other device, follows its datapoints and switches it. Nothing has to be set up for it; the devices appear when the areas do, with the areas' names.

An area is the device `area-<key>` of the type `ALARM-AREA` (the key is the one in the page's address, `#/sensors/<key>`; it stays when the area is renamed). Its datapoints are on channel 1:

| Datapoint | Type | | Meaning |
| --- | --- | --- | --- |
| `STATE` | list: `DISARMED`, `ARMING`, `ARMED_PERIMETER`, `ARMED_FULL`, `ENTRY_DELAY`, `TRIGGERED` | read | the area's state: disarmed, exit delay, perimeter, full protection, entry delay, alarm. They are Home Assistant's `disarmed`, `arming`, `armed_home`, `armed_away`, `pending` and `triggered`, in this order |
| `ARM` | list: `DISARMED`, `PERIMETER`, `FULL` | write | arm at a level, or disarm; the entry's name or its number |
| `ALARM` | yes/no | read | an alarm is running or is noted and not acknowledged |
| `ALARM_KIND` | list: `NONE`, `INTRUSION`, `TAMPER`, `PANIC`, `HAZARD` | read | what kind the alarm is |
| `ALARM_SENSOR` | text | read | the name of the sensor that raised it first |
| `READY` | yes/no | read | nothing keeps the area from arming at full protection |
| `OPEN_SENSORS` | number | read | how many sensors keep it from that |
| `DELAY` | seconds | read | the length of the exit or entry delay that is running, 0 when none is: it changes at the start and at the end of a delay, not in between |
| `SILENCE` | action | write | silence the siren |
| `ACKNOWLEDGE` | action | write | acknowledge the alarm |
| `PANIC` | action | write | raise a panic alarm |

What a write may do is decided by the alarm system, not by who sends it:

- **Arming, disarming, silencing and acknowledging are refused** unless the area's switch [Allow arming and disarming over lite-rpc](#area-switches) is on. The system does not tell the alarm system which software made a call, so the switch is for all of them: a program of yours and every other client that holds a credential for the system. It is off for a new area.
- **With the switch on, arming still never goes over sensors that are not in order:** the write is refused with the names of the sensors ("not ready: Kitchen window (open)"). `READY` says beforehand whether it will work. Arming anyway is done on the page, and by a control device where the area allows it.
- **A panic alarm can always be raised.** It can only raise an alarm, never take protection away; and software that may switch the system's devices could switch a siren itself.
- A refused write answers with an error that says why, and stands in the alarm log as "Refused". Everything done this way is in the log as done by "Interface client".
- An output cannot be tested, and an area cannot be changed, through the interface.

Who may read and write at all is the system's: a credential that may read devices sees the areas, one that may operate devices switches them.

### <a id="programs"></a>A key fob, a keypad, a schedule

- **A key fob, a wall button, a keypad:** these are [control devices](#controls) of the area. They need no program and no switch, and they work while the Logic addon does not run.
- **A schedule:** the alarm system has no timetable of its own. A program at a time of day writes `ARM` with `PERIMETER` in the evening; the area's switch for lite-rpc must be on for it. When a window is open the write is refused and the program's run says so - make `READY` a condition, or let the program tell you.
- **What else should happen:** a light that shows the state, a spoken message during the entry delay, a message to your phone - programs with `STATE` or `ALARM` as their trigger.

### <a id="notifications"></a>Notifications

The alarm system sends no messages itself. The addon **Notify** does - by Pushover, Telegram, email and more - and it reads an area's datapoints like any device's: a *datapoint rule* in Notify on a datapoint of the area's device makes the message. When Notify is installed, the Areas page lists the areas' devices and these rules:

| A message for | Datapoint | Condition | Priority | Also when it is over |
| --- | --- | --- | --- | --- |
| an alarm, with the sensor that raised it | `ALARM_SENSOR` | is not equal to nothing (leave the value empty) | high | yes: the message closes when the alarm is acknowledged |
| an alarm, without the sensor | `ALARM` | is true | high | yes |
| a panic alarm only | `ALARM_KIND` | is equal to 3 (1 intrusion, 2 tamper, 4 hazard) | high | yes |
| armed or disarmed | `STATE` | is equal to 3 (full protection), 2 (perimeter) or 0 (disarmed) | normal | no |
| a window left open | `READY` | is false, for longer than a time you choose | normal | yes |

In Notify: a new rule of the kind "datapoint", the interface **Alarm**, the device `area-<key>` with its channel 1, the datapoint and the condition from the table, and the channels the message goes to. For an alarm let the rule ignore the quiet hours.

A sensor that cannot be reached and a low battery are service messages of the devices themselves; Notify has a rule of its own for those. Without Notify a program can send a message as well: with `ALARM` as its trigger.

### <a id="from-ccu"></a>Coming from a CCU

A CCU has no alarm system: there it is built from a system variable ("disarmed / armed at home / armed away") and a handful of programs. Here the area is that variable and those programs in one: its state is `STATE`, and the delays, the time-limited siren, the alarm memory and the log are built in. Programs that switched the variable switch `ARM` instead; programs that reacted to the variable react to `STATE`. An alarm variable taken over from the CCU ("Alarmzone 1") stays what it was, a variable; nothing connects it to an area.
