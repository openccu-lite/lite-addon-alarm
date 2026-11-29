# Changelog

## [Unreleased]

### Changed

- **One switch per area for software that speaks to the system:** "Allow arming and disarming over
  lite-rpc" covers arming, disarming, silencing and acknowledging by programs, Node-RED, Home
  Assistant and MQTT bridges alike. Until now such software could always arm, and a switch let it
  disarm. An area whose switch was on keeps it on; an area whose switch was off no longer lets
  software arm it until the switch is set. A panic alarm can still always be raised.
- The area's file: `rpc_may_disarm` is `rpc_may_arm` now, `programs_may_bypass` is
  `controls_may_bypass`. Files with the former names are read as before.

### Added

- **Control devices:** keys of remote controls, key fobs and wall buttons (Homematic IP and classic)
  and the codes of the keypad HmIP-WKP arm an area at full protection or perimeter, disarm it, or
  raise a panic alarm - always, whatever the area allows software, and without a program. A new
  place "Control devices" lists them per area with what a press does and when each was pressed
  last; the picker offers the keys of the system's devices and each code of a keypad (its lock arms
  at the level chosen, its unlock disarms; the keypad checks the code itself). The alarm log names
  the key. A key is a control device or a panic sensor, never both. An area can let its control
  devices arm anyway while sensors are open.
- The daemon tells the system's service manager that it is ready and, while its engine answers and
  none of its timers is overdue, that it is alive - so that a system that sets a watchdog time for
  the service restarts a daemon that hangs.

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
- The page, in German and English, light and dark, at a desk's and a phone's width:
  - the dashboard as the start page: every area as a panel with its state, a ring that counts the
    exit and the entry delay down, the readiness, the alarm with the sensor that raised it, "Silence
    siren" and "Acknowledge", three buttons that never move; warnings and the newest log entries
    beside them. Arming over sensors that are not in order asks with exactly these sensors, and
    again when the list changed meanwhile;
  - areas with their times and switches, at most eight; sensors picked from the system's devices
    with what each channel proposes, held to the device when saved, with their live state and last
    activation (the walk test); outputs with a siren's tone and light lists and "Test" - on for
    five seconds, only while the area is disarmed and no alarm runs, noted in the log; the alarm
    log by area and kind, and as CSV;
  - the navigation as a panel at the side that folds to its icons and, on a phone, opens over the
    page - no second bar under the system's own; the lists of sensors and outputs and the alarm
    log as tables that sort by a click on a column and search through all of them;
  - every place and area in the address: reload, links, back and forward;
  - behind the system's login: reading shows the dashboard, operating arms and disarms, only
    administering changes areas and tests outputs.
- The guide, German and English, with pictures; the page's ?-icons open its sections.
- The interface "Alarm": the alarm system is an interface of the system, and every area a device
  there (`area-<key>`, type `ALARM-AREA`) that programs, Node-RED, an MQTT bridge or Home Assistant
  read, follow and switch through the system's API. `STATE` has Home Assistant's alarm panel
  states; `ARM`, `SILENCE`, `ACKNOWLEDGE` and `PANIC` are written. A client arms - never over
  sensors that are not in order -, disarms, silences and acknowledges only where the area's switch
  allows it; a refusal says why and is in the alarm log. The guide's chapter "Programs and
  other software" has the datapoints, a key fob, a keypad, a schedule, and coming from a CCU.
- Notifications with the addon Notify: the Areas page says whether it is installed and lists the
  datapoint rules that make messages of an area's alarm and state (the alarm with the sensor that
  raised it, closed when it is acknowledged; armed and disarmed; a window left open). The alarm
  system itself sends nothing.
