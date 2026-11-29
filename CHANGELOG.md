# Changelog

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
