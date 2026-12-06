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

## <a id="howto"></a>The first steps

A house with motion detectors inside and in the garage, contacts at the front door, the windows and
the garage door, a motion detector outside - and, to begin with, a message to your phone instead of
a siren. Each step names the section with the details.

1. **An area.** On **Areas**, **New area**: "Haus". The times can stay as they are (exit delay 30
   seconds at full protection, entry delay 30 seconds). If the garage is armed on its own, a second
   area "Garage" - otherwise the garage's sensors go into "Haus". See [Areas](#areas).
2. **Motion detectors inside.** On **Sensors**, **Add a sensor**, pick the detector from the list of
   your devices. The kind **Motion** is proposed with **Full protection** only: a motion detector is
   for when nobody is home. The same for the garage's detector, in its area. See [Sensors](#sensors).
3. **Door and window contacts.** Add the contacts of the windows and of the garage door: kind
   **Window** or **Door**, watched at **Perimeter** and **Full protection**. For the front door,
   which you come in through, also tick **With the entry delay**: opening it starts the entry delay,
   time enough to disarm. A window that may stay tilted gets **May be open when arming**.
4. **Outside.** Add the motion detector outside and choose the kind **Outdoor (pre-alarm)**. While
   the house is armed at full protection, it switches the outputs marked "at a pre-alarm" on - a
   light inside, later perhaps an announcement. A camera that calls an address is added with **Add a
   camera (webhook)**. See [The pre-alarm](#prealarm).
5. **A message as the alarm.** No siren yet: install the addon **Notify** and add a channel there,
   then the Areas page offers the rules ready-made - for the beginning "an alarm, with its kind and
   the sensor that raised it" and, for the outside, "a pre-alarm". **Set up in Notify** opens the
   rule there filled in; only choose the channels and save. See
   [Notifications](#notifications).
6. **Try it.** On **Sensors** walk through the house: open each door and window, pass each detector
   and watch **Last activation** (the walk test). Then arm **Full protection** on the dashboard, wait
   for the exit delay, open the front door and let the entry delay run out: the alarm, and the
   message on your phone. **Disarm**, then **Acknowledge** the alarm memory.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/notify-dark.png"><img alt="The ready-made rules for Notify on the Areas page" src="../screenshots/en/notify.png"></picture>

A siren, a light or an MP3 player is added on **Outputs** when you want one; **Test** tries it for five
seconds.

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

During an alarm the panel is red and names the kind of alarm (intrusion, tamper, panic, hazard), the sensor that raised it first and the time. **Silence siren** stops sound and light at once, with one tap and no question; the area stays armed and the alarm stays noted. It is offered only while an output sounds or is lit; otherwise the panel has **Acknowledge** alone. **Disarm** stops everything as well.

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
| Outdoor (pre-alarm) | a [pre-alarm](#prealarm); an alarm only where the area escalates | while the area is armed at full protection |

### <a id="sensor-switches"></a>Options

- **With the entry delay:** an activation starts the entry delay instead of the alarm - for the door you come in through.
- **Always active:** watched while the area is disarmed too - a safe, a cellar door.
- **May be open when arming:** does not keep the area from arming while it is open, and is watched from the moment it closes - a tilted bathroom window.
- **Silent:** the alarm of this panic sensor makes no sound.
- **Active values:** the values of the datapoint that count as active. Empty means "true, and every number but 0".

### <a id="walk-test"></a>The walk test

Walk through the house, open each door and window and pass each detector, and watch the column **Last activation**: it shows how long ago each sensor last became active. A sensor whose time does not change did not report. A sensor that is already active when the system first reads it - a window left open - shows no time until it closes and opens again.

## <a id="outputs"></a>Outputs

What sounds and lights at an alarm: sirens (HmIP-ASIR and its relatives: tone, light signal and duration in one command), lights and switches. **Add an output** lists the channels that can be one. Every command that switches an output on carries a time limit; a channel that takes no on-time with its state - a wired switch, a blind - is shown and cannot be chosen. An output belongs to one area.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/outputs-dark.png"><img alt="The outputs of an area" src="../screenshots/en/outputs.png"></picture>

| Type | Does |
| --- | --- |
| Siren | sounds for the alarm duration; its light stays on until the disarm, at most for the light duration |
| Light | on until the disarm, at most for the light duration |
| Switch | on for the alarm duration, like a siren: never at a silent alarm |
| MP3 player | plays its sound file for the alarm duration, or its own shorter duration: never at a silent alarm |

Per output you choose the kinds of alarm it reacts to, whether it is on at a [pre-alarm](#prealarm) too, for a siren its tone and light signal and whether it plays its own short confirmation tones at arming, disarming and during the delays, for a dimmer its brightness, and whether it stays dark at a silent alarm.

### <a id="player"></a>An MP3 player

The HmIP-MP3P plays a sound file from its memory card: a siren sound, a chime, a spoken announcement ("This house is protected by an alarm system"). Per player you choose the **sound file** by its number on the card (1 is the first file, 0 the player's own sound), the **volume** and, if you like, a **duration** of its own that is shorter than the alarm duration - so an announcement plays once or a few times instead of for three minutes. Without one it plays for the alarm duration.

It counts as acoustic, like a switch: never at a silent alarm, and at a pre-alarm only where the pre-alarm is no longer than the alarm duration. Like every output it is switched on with a time limit: the sound, the volume and the duration in seconds go out in one command, and the sound is repeated at most fourteen times, never endlessly - so it ends even if the player did not stop at the end of the duration. Its stop is the volume at 0 for a second. The player's light ring is not an output.

### <a id="output-test"></a>Test

**Test** switches one output on for five seconds, with all it can - a siren with sound and light. It works only while the area is disarmed and no alarm is running, and every test is an entry in the alarm log.

## <a id="prealarm"></a>The pre-alarm

While nobody is home, somebody in the garden or at the driveway is worth a reaction before they are inside: the pre-alarm. While an area is **armed at full protection**, its outdoor sensors - motion detectors outside and cameras that call a [webhook](#webhooks) - switch on the outputs marked **at a pre-alarm**: lights inside, a chime, an announcement on an MP3 player. A siren never sounds for a pre-alarm; a siren marked for it shows its light signal only.

- **When it counts:** only at full protection, and from a minute after the arming (or the exit delay, if that is longer) - whoever arms leaves past the outdoor sensors. At perimeter and disarmed an outdoor sensor does nothing; the column **Last activation** still shows it, for the walk test.
- **How long:** the outputs are on for the **pre-alarm duration** (5 minutes by default, never longer than the light duration). Further activations do not lengthen it; after it a **pause** (5 minutes) during which no new pre-alarm starts. A switch or an MP3 player sounds no longer than the alarm duration, so with one of them marked for the pre-alarm its duration may not be longer than that.
- **What ends it:** disarming, and "silence siren". An alarm takes the outputs over with its own times.
- **The dashboard** shows a running pre-alarm in the alarm's place with the sensor and until when; the log has "Pre-alarm", "The pre-alarm is over" and, with escalation, "The pre-alarm becomes an alarm". The datapoint `PREALARM` of the area's device is true meanwhile, for a [message](#notifications).
- Door, window and motion sensors inside keep raising the ordinary burglar alarm at full protection; the pre-alarm is beside it, not instead of it.

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/prealarm-dark.png"><img alt="A pre-alarm on the dashboard" src="../screenshots/en/prealarm.png"></picture>

**Escalation** (off by default): with **Becomes an alarm with siren** on, two different outdoor sensors within the **window** (2 minutes), or one sensor that stays active for the time given (3 minutes; 0: never), raise an ordinary burglar alarm with siren. Coming home with escalation on, disarm before you walk past two cameras - with a key fob or a keypad at the door, or on the phone.

### <a id="webhooks"></a>Cameras (webhooks)

Many cameras and video recorders can call an address when they see somebody: Reolink, UniFi Protect (its alarm manager), Synology Surveillance Station (action rules) and others. Frigate has no such call of its own; it sends its events over MQTT, and a flow (Node-RED, for example) calls the address. **Add a camera (webhook)** on the sensors page makes a sensor for one camera with an address of its own:

`https://<your system>/hooks/alarm/<token>`

<picture><source media="(prefers-color-scheme: dark)" srcset="../screenshots/en/camera-dark.png"><img alt="A camera's webhook sensor" src="../screenshots/en/camera.png"></picture>

- **The address is outside the system's login**, because a camera cannot log in. **The token is the key:** 40 random characters, made in your browser; whoever knows the address can report motion at this sensor - a pre-alarm while the area is armed at full protection, with escalation perhaps an alarm, nothing else. Treat it like a password, and give it to the camera only.
- **New token** makes another one; the old address stops working once the sensor is saved, and the camera needs the new one.
- **Only from these addresses:** a list of addresses and ranges (`192.168.1.20`, `192.168.30.0/24`, IPv6 as well) the camera calls from. A call from another address is refused (403) and noted in the service's log. It is worth setting: the address then works for that camera only, even if the token became known. The address is the one the system's web server saw.
- Any call means "motion now": GET, POST or PUT, with whatever content the camera sends. A call counts as motion for a minute; calls in that minute keep it active, and more than one call a second is answered but not counted again. Calls and refusals are noted in the service's log, the same line at most once a minute.
- Only an administrator sees the token on the page; it stands in the area's file.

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
- **HmIP keys are told that they are used:** a key of an HmIP remote or wall button reports its presses only while the system has been told that it is used; the alarm system says so for every key it uses (the document "The devices" says how).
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
| `ARM_LEVEL` | list: `NONE`, `PERIMETER`, `FULL` | read | the level being armed during the exit delay (`STATE` `ARMING` does not say which), the armed level after it - through an entry delay and an alarm too - and `NONE` when disarmed; the numbers are `ARM`'s |
| `ALARM` | yes/no | read | an alarm is running or is noted and not acknowledged |
| `ALARM_KIND` | list: `NONE`, `INTRUSION`, `TAMPER`, `PANIC`, `HAZARD` | read | what kind the alarm is |
| `ALARM_SENSOR` | text | read | the name of the sensor that raised it first |
| `READY` | yes/no | read | nothing keeps the area from arming at full protection |
| `OPEN_SENSORS` | number | read | how many sensors keep it from that |
| `DELAY` | seconds | read | the length of the exit or entry delay that is running, 0 when none is: it changes at the start and at the end of a delay, not in between |
| `PREALARM` | yes/no | read | a [pre-alarm](#prealarm) is running: its outputs are on |
| `SILENCE` | action | write | silence the siren |
| `ACKNOWLEDGE` | action | write | acknowledge the alarm |
| `PANIC` | action | write | raise a panic alarm |

What a write may do is decided by the alarm system, not by who sends it:

- **Arming, disarming, silencing and acknowledging are refused** unless the area's switch [Allow arming and disarming over lite-rpc](#area-switches) is on. The system does not tell the alarm system which software made a call, so the switch is for all of them: a program of yours and every other client that holds a credential for the system. It is off for a new area.
- **With the switch on, arming still never goes over sensors that are not in order:** the write is refused with the names of the sensors ("not ready: Kitchen window (open)"). `READY` says beforehand whether it will work. Arming anyway is done on the page, and by a control device where the area allows it.
- **A panic alarm can always be raised.** It can only raise an alarm, never take protection away; and software that may switch the system's devices could switch a siren itself.
- A refused write answers with an error that says why, and stands in the alarm log as "Refused". A client that tries again and again does not fill the log: the first refusal is written, then now and then one line that says how often it came (["Who may do what"](state-machine.md#who-may-do-what) has the times). Everything done this way is in the log as done by "Interface client".
- An output cannot be tested, and an area cannot be changed, through the interface.

Who may read and write at all is the system's: a credential that may read devices sees the areas, one that may operate devices switches them.

### <a id="programs"></a>A key fob, a keypad, a schedule

- **A key fob, a wall button, a keypad:** these are [control devices](#controls) of the area. They need no program and no switch, and they work while the Logic addon does not run.
- **A schedule:** the alarm system has no timetable of its own. A program at a time of day writes `ARM` with `PERIMETER` in the evening; the area's switch for lite-rpc must be on for it. When a window is open the write is refused and the program's run says so - make `READY` a condition, or let the program tell you.
- **What else should happen:** a light that shows the state, a spoken message during the entry delay, a message to your phone - programs with `STATE` or `ALARM` as their trigger.

### <a id="notifications"></a>Notifications

The alarm system sends no messages itself. The addon **Notify** does - by Pushover, Telegram, email and more - and it reads an area's datapoints like any device's: a *datapoint rule* in Notify on a datapoint of the area's device makes the message.

When Notify is installed, the Areas page offers these rules ready-made. **Set up in Notify** opens the rule's form in Notify, filled in with the datapoint, the condition, the text, the priority and a name; there you only choose the channels the message goes to and save. With several areas you choose above the list which one the rules are for. The buttons need Notify 0.2.0 or later; the page names an older one and asks for the update.

| A message for | Datapoint | Condition | The message says | Priority | Also when it is over |
| --- | --- | --- | --- | --- | --- |
| an alarm, with its kind and the sensor that raised it | `ALARM` | is true | "Intrusion: front door" - the kind from `ALARM_KIND`, the sensor from `ALARM_SENSOR` | high, during the quiet hours too | yes: the message closes when the alarm is acknowledged |
| a panic alarm only | `ALARM_KIND` | is equal to `PANIC` | "Panic: panic button" | high, during the quiet hours too | yes |
| a tamper alarm only | `ALARM_KIND` | is equal to `TAMPER` | "Tamper: bathroom window" | high, during the quiet hours too | yes |
| armed or disarmed (three rules) | `STATE` | is equal to `ARMED_FULL`, `ARMED_PERIMETER` or `DISARMED` | "Armed: full protection", "Armed: perimeter", "Disarmed" | normal | no |
| a window left open | `READY` | is false for ten minutes (the time can be changed in Notify) | "Not ready: 2 sensors open" - the number from `OPEN_SENSORS` | normal | yes |
| a pre-alarm: somebody outside while nobody is home | `PREALARM` | is true | "Pre-alarm" | normal | yes |

Each of these rules reports every time - an alarm five minutes after the last one is an alarm - and its message leads to the alarm system in the system's interface when Notify's settings hold the system's address. "A panic alarm only" and "a tamper alarm only" are meant for channels that are not to get every alarm; together with the first rule to the same channel the message would come twice. After an alarm that ran out or was acknowledged while the area stays armed, the rule for "armed" reports the state once more.

By hand it works the same way: in Notify a new rule of the kind "datapoint", the interface **Alarm**, the device `area-<key>` with its channel 1, the datapoint and the condition from the table, and the channels.

A sensor that cannot be reached and a low battery are service messages of the devices themselves; Notify has a rule of its own for those. Without Notify a program can send a message as well: with `ALARM` as its trigger.

### <a id="from-ccu"></a>Coming from a CCU

A CCU has no alarm system: there it is built from a system variable ("disarmed / armed at home / armed away") and a handful of programs. Here the area is that variable and those programs in one: its state is `STATE`, and the delays, the time-limited siren, the alarm memory and the log are built in. Programs that switched the variable switch `ARM` instead; programs that reacted to the variable react to `STATE`. An alarm variable taken over from the CCU ("Alarmzone 1") stays what it was, a variable; nothing connects it to an area.
