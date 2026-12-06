# Changelog

## [1.0.0-dev.4] - 2026-12-06

- **Notifications with one click:** when the addon Notify is installed, the Areas page offers the
  rules that make messages of an area ready-made - an alarm with its kind and the sensor that raised
  it ("Intrusion: front door"), a panic or a tamper alarm only, armed at either level, disarmed, a
  window left open for ten minutes, a pre-alarm. **Set up in Notify** opens the rule in Notify with
  everything filled in; there you only choose the channels and save. With several areas you choose
  which one the rules are for. The alarm rules are sent during Notify's quiet hours too, every rule
  reports every time, and a message leads back to the alarm system. Needs Notify 0.2.0 or later; the
  page names an older one.

## [1.0.0-dev.3] - 2026-12-01

- **A client that retries a refused command no longer fills the alarm log:** the same refusal
  again - the same source, reason and sensors - is counted instead of written each time. The first
  is written at once; while it keeps coming, one line now and then says how often it came, first
  after 10 minutes, then at doubling times up to every 2 hours. Any other entry - an alarm, a
  panic, an arming - writes the count before it. Home Assistant and HomeKit retry an arming the
  area's lite-rpc switch refuses; the log's 500 entries now keep the real events.
- **"Settings changed" in the log names who changed them** on the page.
- **The sensor picker lists the system's virtual remotes last:** the fifty keys of the HmIP and
  BidCos virtual remotes come after the real devices.
- **"Silence siren" only while something sounds or is lit:** an area without outputs, or whose
  light duration runs on with nothing lit, shows "Acknowledge" alone after the alarm duration.
- **"Last activation" of a sensor that is already active at its first reading** - a window left
  open when the system starts - stays empty until the sensor closes and opens again; the walk test
  is not fooled by it.
- **The page's top bar is gone:** the navigation is the panel at the side; the `?nav=header`
  switch for comparing the two is removed.

## [1.0.0-dev.2] - 2026-11-30

- **The level being armed can be read:** the area's device has the datapoint `ARM_LEVEL` (`NONE`,
  `PERIMETER`, `FULL`, with events). During the exit delay it says which level is being armed -
  `STATE` only says `ARMING` - whoever armed the area: the page, a control device or a program. While
  armed it is the armed level, and `NONE` when disarmed. The numbers are the ones `ARM` takes.
- **HmIP keys report their presses:** an HmIP key reports its presses to the system only while it is
  known to be used. The alarm system now says so itself for the keys of its control devices and key
  sensors - at the start and whenever an area changes. The call needs only the right to operate
  devices (`rpc:operate`) and changes no device's settings; for that the addon now requires
  openccu-lite 2.1.0-dev.1 or later.

## [1.0.0-dev.1] - 2026-11-29

- **Pre-alarm:** while an area is armed at full protection, outdoor sensors - motion detectors
  outside and cameras that call a webhook - switch on the outputs marked "at a pre-alarm": lights
  inside, a chime, an announcement. A siren never sounds for it. Its duration and a pause after it
  are set per area; disarming and "Silence siren" end it. Optionally (off by default) two different
  outdoor sensors within a window, or one that stays active, make it an ordinary burglar alarm with
  siren. The dashboard shows a running pre-alarm, the log has its start, end and escalation, and the
  area's device has the datapoint `PREALARM` for a message by Notify.
- **Cameras as sensors (webhooks):** a camera that can call an address when it sees somebody
  (Reolink, UniFi Protect, Synology Surveillance Station; Frigate through a flow) gets a sensor with
  an address of its own, `/hooks/alarm/<token>`. The address is outside the system's login - the
  token is the credential; the page copies it and makes a new token. A list of addresses and ranges
  limits where it may be called from; other callers are refused and logged.
- **MP3 player as an output:** the HmIP-MP3P plays a sound file - a siren sound, a chime, an
  announcement - at an alarm and, where wanted, at a pre-alarm: the file's number, the volume and a
  duration of its own. Like every output it is switched on with a time limit, and its sound is never
  repeated endlessly. Built on the device's description; not yet heard on a real one.
- The documents explain the pre-alarm, the webhook (and that it is outside the login) and the MP3
  player, in German and English.

A state file written by this version while an area is armed at full protection is not read by
1.0.0-dev.0: going back to it while armed starts the area disarmed, and says so.

## [1.0.0-dev.0] - 2026-11-29

The first pre-release: an alarm system for openccu-lite as an addon. It is a development version -
tested against simulated devices and on a lab system, not yet in a house. No certified alarm
system: there is no alarm while the system or the addon is not running.

- **Areas** (up to 8) that are armed and disarmed as one, at two levels: perimeter (at home - doors
  and windows) and full protection (away - all sensors). Exit and entry delay, alarm duration,
  alarms per arming, silent alarm.
- **Sensors:** contacts, window handles, motion and presence detectors, smoke and water detectors
  and keys as panic buttons, Homematic IP and classic, picked from the system's devices. Tamper
  contact, reachability and battery of their devices are watched. An area does not arm over a
  sensor that is open or unknown without naming it; "Arm anyway" bypasses exactly the sensors it
  showed.
- **Outputs:** sirens (tone, light and duration in one command, with their own confirmation tones),
  lights and switches. Every output is switched on with a time limit; "Silence siren" and the
  disarm always stop all of them. "Test" switches one on for five seconds.
- **Control devices:** keys of remote controls, key fobs and wall buttons and the codes of the
  keypad HmIP-WKP arm an area, disarm it or raise a panic alarm - always, and without a program.
- **The dashboard:** every area with its state, a ring that counts the delays down, what keeps it
  from arming, the alarm with the sensor that raised it, the alarm memory until it is acknowledged,
  warnings. The alarm log, by area and kind, and as CSV. German and English, light and dark, at a
  desk's and a phone's width, behind the system's login (read, operate, administer).
- **The interface "Alarm":** every area is a device of the system (`area-<key>`) that programs,
  Node-RED, an MQTT bridge or Home Assistant read and follow through the system's API; its `STATE`
  has Home Assistant's alarm panel states. Such software arms and disarms an area only where the
  area's switch "Allow arming and disarming over lite-rpc" is on.
- **Notifications** by the addon Notify: the Areas page lists the rules that make messages of an
  area's alarm and state.
- **Robustness:** an area's state is kept across restarts and power cuts; a daemon that dies is
  started again and resumes it, and one that hangs is restarted by the system's watchdog (on
  systems that offer it).
- The guide, the file format, the state machine and the devices as documents, German and English.

Not proven on a device yet, only against the devices' own descriptions: sirens, the keypad
HmIP-WKP, and whether a battery-powered remote control reports its key presses to the system. See
"Not proven on a device" in the document "The devices".
