package model

import (
	"fmt"
	"strings"
	"testing"
)

// Every way a file is refused, with the line where there is one.
func TestRefusals(t *testing.T) {
	sensor := "sensors:\n  - datapoint: A/b:1/C\n    kind: door\n    levels:\n      - full\n"
	output := "outputs:\n  - channel: A/b:1\n    type: siren\n    on:\n      - hazard\n"
	hook := "sensors:\n  - datapoint: Webhook/cam:1/MOTION\n    kind: outdoor\n    token: %s\n"
	hook = fmt.Sprintf(hook, "0123456789abcdefghijklmnopqrstuvwxyzABCD")
	control := "controls:\n  - datapoint: A/k:1/PRESS_SHORT\n    action: disarm\n"
	many := func(head, item string, n int) string {
		var b strings.Builder
		b.WriteString(head)
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, item, i)
		}
		return b.String()
	}
	for _, c := range []struct{ src, want string }{
		{"", "f: the file is empty"},
		{"# nothing\n", "f: the file is empty"},
		{"\xff", "f: the file is not UTF-8"},
		{"name: [", "f:1: did not find expected node content"},
		{"name: a\n---\nname: b\n", "f:2: a second document: a file holds one"},
		{"- a\n", "f:1: the file must be a mapping (key: value lines)"},
		{"name: a\nname: b\n", `f:2: the key "name" is there twice`},
		{"name: a\ncolour: red\n", `f:2: unknown key "colour" in the file`},
		{"name: &x a\n", "f:1: an anchor (&x): the files do not use anchors"},
		{"name: a\nsilent: *x\n", "f: unknown anchor 'x' referenced"},
		{"name: !!str a\n", "f:1: a tag (!!str): the files do not use tags"},
		{"name: a\nsensors: [{datapoint: x}]\n", "f:2: flow style"},
		{"? [a]\n: b\n", "f:1: flow style"},
		{"? - a\n: b\n", "f:1: a key must be a word"},
		{"name: 5\n", "f:1: name must be text: put 5 in quotes"},
		{"name:\n  - a\n", "f:2: name must be a single value"},
		{"name: a\nsilent: ja\n", "f:2: silent must be true or false"},
		{"name: a\nrpc_may_arm: 1\n", "f:2: rpc_may_arm must be true or false"},
		{"name: a\ncontrols_may_bypass: 1\n", "f:2: controls_may_bypass must be true or false"},
		{"name: a\nrpc_may_disarm: 1\n", "f:2: rpc_may_disarm must be true or false"},
		{"name: a\nprograms_may_bypass: perhaps\n", "f:2: programs_may_bypass must be true or false"},
		{"name: a\nrpc_may_arm: true\nrpc_may_disarm: true\n", "f:3: rpc_may_disarm is the former name of rpc_may_arm: the file says both"},
		{"name: a\nprograms_may_bypass: false\ncontrols_may_bypass: false\n", "f:2: programs_may_bypass is the former name of controls_may_bypass: the file says both"},
		{"name: a\nentry_delay: 30\n", `f:2: entry_delay: "30" is not a duration`},
		{"name: a\nentry_delay:\n  - 1\n", "f:3: entry_delay must be a single value"},
		{"name: a\nexit_delay: 30s\n", "f:2: exit_delay must be a mapping"},
		{"name: a\nexit_delay:\n  full: x\n", `f:3: full: "x" is not a duration`},
		{"name: a\nexit_delay:\n  night: 5s\n", `f:3: unknown key "night" in exit_delay (known: perimeter, full)`},
		{"name: a\nalarms_per_arming: 0\n", "f:2: alarms_per_arming must be a whole number from 1 to 10"},
		{"name: a\nalarms_per_arming: 2.5\n", "f:2: alarms_per_arming must be a whole number from 1 to 10"},
		{"name: a\nalarms_per_arming: many\n", "f:2: alarms_per_arming must be a number"},
		{"name: a\nalarms_per_arming:\n  - 1\n", "f:3: alarms_per_arming must be a single value"},
		{"name: a\nsensors: none\n", "f:2: sensors must be a list"},
		{"name: a\nsensors:\n  - x\n", "f:3: a sensor must be a mapping"},
		{"name: a\nsensors:\n  - kind: door\n", "f:3: a sensor needs its datapoint"},
		{"name: a\nsensors:\n  - datapoint: 5\n", "f:3: datapoint must be text"},
		{"name: a\nsensors:\n  - datapoint: nope\n    kind: door\n", `f:3: datapoint: "nope" is not a datapoint`},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n", "f:3: a sensor needs its kind"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: gate\n", `f:4: kind: "gate" is not one of door, window, motion, tamper, hazard, panic`},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    name: 7\n    kind: door\n", "f:4: name must be text"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: door\n    levels: full\n", "f:5: levels must be a list"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: door\n    levels:\n      - night\n", `f:6: levels: "night" is not one of [perimeter full]`},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: door\n    levels:\n      - - full\n", "f:6: an entry of levels must be a single value"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: door\n    levels:\n      - true\n", `f:6: levels: "true" is not one of`},
		{"name: a\n" + sensor + "    always: perhaps\n", "f:7: always must be true or false"},
		{"name: a\n" + sensor + "    active: 1\n", "f:7: active must be a list"},
		{"name: a\n" + sensor + "    active:\n      - ~\n", "f:8: an active value must be true, false, a number or text"},
		{"name: a\n" + sensor + "    active:\n      - - 1\n", "f:8: an active value must be a single value"},
		{"name: a\n" + sensor + "    active:\n      - .nan\n", "f:8: an active value must be a number"},
		{many("name: a\n"+sensor+"    active:\n", "      - %d\n", MaxActive+1), "f:8: at most 16 active values"},
		{"name: a\n" + sensor + "    colour: red\n", `f:7: unknown key "colour" in a sensor`},
		{many("name: a\nsensors:\n", "  - datapoint: A/b:%d/C\n    kind: panic\n", MaxSensors+1), "f:3: an area has at most 250 sensors"},
		{"name: a\noutputs: x\n", "f:2: outputs must be a list"},
		{"name: a\noutputs:\n  - x\n", "f:3: an output must be a mapping"},
		{"name: a\noutputs:\n  - type: siren\n", "f:3: an output needs its channel"},
		{"name: a\noutputs:\n  - channel: 7\n", "f:3: channel must be text"},
		{"name: a\noutputs:\n  - channel: A/b\n    type: siren\n", `f:3: channel: "A/b" is not a channel`},
		{"name: a\noutputs:\n  - channel: A/b:1\n", "f:3: an output needs its type"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: horn\n", `f:4: type: "horn" is not one of siren, light, switch, player`},
		{"name: a\noutputs:\n  - channel: A/b:1\n    name: 1\n    type: siren\n", "f:4: name must be text"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: siren\n    on: fire\n", "f:5: on must be a list"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: siren\n    on:\n      - fire\n", `f:6: on: "fire" is not one of`},
		{"name: a\n" + output + "    not_when_silent: 2\n", "f:7: not_when_silent must be true or false"},
		{"name: a\n" + output + "    confirm: 2\n", "f:7: confirm must be true or false"},
		{"name: a\n" + output + "    values: 2\n", "f:7: values must be a mapping"},
		{"name: a\n" + output + "    values:\n      A:\n        - 1\n", "f:9: A must be a single value"},
		{many("name: a\n"+output+"    values:\n", "      K%d: 1\n", MaxValues+1), "f:8: at most 16 values"},
		{"name: a\n" + output + "    colour: red\n", `f:7: unknown key "colour" in an output`},
		{many("name: a\noutputs:\n", "  - channel: A/b:%d\n    type: light\n    on:\n      - hazard\n", MaxOutputs+1), "f:3: an area has at most 32 outputs"},
		{"name: a\nprealarm: 5min\n", "f:2: prealarm must be a mapping"},
		{"name: a\nprealarm:\n  duration: soon\n", `f:3: duration: "soon" is not a duration`},
		{"name: a\nprealarm:\n  escalate: perhaps\n", "f:3: escalate must be true or false"},
		{"name: a\nprealarm:\n  siren: true\n", `f:3: unknown key "siren" in prealarm (known: duration, cooldown, escalate, window, sustain)`},
		{"name: a\n" + hook + "    token: 5\n", `f:6: the key "token" is there twice`},
		{"name: a\nsensors:\n  - datapoint: Webhook/cam:1/MOTION\n    kind: outdoor\n    token: 5\n", "f:5: token must be text"},
		{"name: a\n" + hook + "    allow: 10.0.0.1\n", "f:6: allow must be a list"},
		{"name: a\n" + hook + "    allow:\n      - 1\n", "f:7: an entry of allow must be text: an address or a range"},
		{"name: a\n" + hook + "    allow:\n      - - x\n", "f:7: an entry of allow must be a single value"},
		{many("name: a\n"+hook+"    allow:\n", "      - 10.0.0.%d\n", MaxAllow+1), "f:7: at most 16 addresses and ranges in allow"},
		{"name: a\n" + output + "    prealarm: 2\n", "f:7: prealarm must be true or false"},
		{"name: a\ncontrols: x\n", "f:2: controls must be a list"},
		{"name: a\ncontrols:\n  - x\n", "f:3: a control device must be a mapping"},
		{"name: a\ncontrols:\n  - action: disarm\n", "f:3: a control device needs its datapoint"},
		{"name: a\ncontrols:\n  - datapoint: 5\n", "f:3: datapoint must be text"},
		{"name: a\ncontrols:\n  - datapoint: nope\n    action: disarm\n", `f:3: datapoint: "nope" is not a datapoint`},
		{"name: a\ncontrols:\n  - datapoint: A/k:1/PRESS_SHORT\n", "f:3: a control device needs its action (arm_full, arm_perimeter, disarm or panic)"},
		{"name: a\ncontrols:\n  - datapoint: A/k:1/PRESS_SHORT\n    action: arm\n", `f:4: action: "arm" is not one of arm_full, arm_perimeter, disarm, panic`},
		{"name: a\ncontrols:\n  - datapoint: A/k:1/PRESS_SHORT\n    name: 7\n    action: disarm\n", "f:4: name must be text"},
		{"name: a\n" + control + "    level: full\n", `f:5: unknown key "level" in a control device`},
		{many("name: a\ncontrols:\n", "  - datapoint: A/k:%d/PRESS_SHORT\n    action: panic\n", MaxControls+1), "f:3: an area has at most 64 control devices"},

		// what Check holds an area to
		{"silent: true\n", "f: the area: a name is needed"},
		{"name: \" a\"\n", "f: the area: the name must be 1 to 80 characters without blanks at its ends"},
		{"name: \"" + strings.Repeat("a", 81) + "\"\n", "f: the area: the name must be 1 to 80 characters"},
		{"name: \"a\\tb\"\n", "f: the area: the name holds a character that is not text"},
		{"name: a\nentry_delay: 6min\n", "f: entry_delay must be from 0s to 5min, in whole seconds"},
		{"name: a\nexit_delay:\n  perimeter: 1h\n", "f: exit_delay.perimeter must be from 0s to 5min"},
		{"name: a\nexit_delay:\n  full: 1h\n", "f: exit_delay.full must be from 0s to 5min"},
		{"name: a\nalarm_duration: 10s\n", "f: alarm_duration must be from 20s to 10min"},
		{"name: a\nalarm_duration: 11min\n", "f: alarm_duration must be from 20s to 10min"},
		{"name: a\nlight_duration: 2h\n", "f: light_duration must be from 1min to 1h"},
		{"name: a\nlight_duration: 1min\n", "f: light_duration must not be shorter than alarm_duration"},
		{"name: a\n" + sensor + "  - datapoint: A/b:1/C\n    kind: door\n    levels:\n      - full\n", "f: sensor A/b:1/C is there twice"},
		{"name: a\n" + sensor + "    name: \" x\"\n", "f: sensor A/b:1/C: the name must be"},
		{"name: a\n" + sensor + "      - full\n", `f: sensor A/b:1/C: level "full" is there twice`},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: door\n", "f: sensor A/b:1/C: levels are needed"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: hazard\n    levels:\n      - full\n", "f: sensor A/b:1/C: a sensor that is always active has no levels"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: door\n    always: true\n    entry_delay: true\n", "f: sensor A/b:1/C: a sensor that is always active cannot have the entry delay"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: tamper\n    entry_delay: true\n    levels:\n      - full\n", "f: sensor A/b:1/C: a tamper sensor cannot have the entry delay"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: panic\n    may_be_open: true\n", "f: sensor A/b:1/C: may_be_open is for sensors that are watched while armed only"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: tamper\n    may_be_open: true\n    levels:\n      - full\n", "f: sensor A/b:1/C: a tamper sensor cannot have may_be_open"},
		{"name: a\n" + sensor + "    silent: true\n", "f: sensor A/b:1/C: silent is for panic sensors"},
		{"name: a\n" + sensor + "    active:\n      - 1\n      - 1.0\n", "f: sensor A/b:1/C: the active value 1 is there twice"},
		{"name: a\n" + sensor + "    active:\n      - \"\"\n", "f: sensor A/b:1/C: an active value: a name is needed"},
		{"name: a\n" + output + "  - channel: A/b:1\n    type: light\n    on:\n      - hazard\n", "f: output A/b:1 is there twice"},
		{"name: a\n" + output + "    name: \"x \"\n", "f: output A/b:1: the name must be"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: siren\n", "f: output A/b:1: on must name at least one of"},
		{"name: a\n" + output + "      - hazard\n", `f: output A/b:1: "hazard" is there twice`},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: light\n    confirm: true\n    on:\n      - hazard\n", "f: output A/b:1: confirm is for sirens"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: switch\n    not_when_silent: true\n    on:\n      - hazard\n", "f: output A/b:1: a switch counts as acoustic"},
		{"name: a\n" + output + "    values:\n      \"a b\": 1\n", `f: output A/b:1: "a b" is not a parameter's name`},
		{"name: a\n" + output + "    values:\n      A: \"\"\n", "f: output A/b:1: the value of A: a name is needed"},
		// the pre-alarm's times
		{"name: a\nprealarm:\n  duration: 5s\n", "f: prealarm.duration must be from 10s to 30min"},
		{"name: a\nprealarm:\n  duration: 31min\n", "f: prealarm.duration must be from 10s to 30min"},
		{"name: a\nprealarm:\n  cooldown: 2h\n", "f: prealarm.cooldown must be from 0s to 1h"},
		{"name: a\nprealarm:\n  window: 5s\n", "f: prealarm.window must be from 10s to 10min"},
		{"name: a\nprealarm:\n  sustain: 10s\n", "f: prealarm.sustain must be from 30s to 30min, in whole seconds, or 0s for never"},
		// an outdoor sensor is watched at full protection and has no switches
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: outdoor\n    levels:\n      - full\n", "f: sensor A/b:1/C: an outdoor sensor is watched at full protection only and has no levels and no switches"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: outdoor\n    entry_delay: true\n", "f: sensor A/b:1/C: an outdoor sensor is watched at full protection only"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: outdoor\n    always: true\n", "f: sensor A/b:1/C: an outdoor sensor is watched at full protection only"},
		// a webhook: an outdoor sensor with its datapoint's form, its token, and nothing else
		{"name: a\nsensors:\n  - datapoint: Webhook/cam:1/MOTION\n    kind: motion\n    levels:\n      - full\n    token: 0123456789abcdefghijklmnopqrstuvwxyzABCD\n", "f: sensor Webhook/cam:1/MOTION: a webhook is an outdoor sensor"},
		{"name: a\nsensors:\n  - datapoint: Webhook/cam:2/MOTION\n    kind: outdoor\n    token: 0123456789abcdefghijklmnopqrstuvwxyzABCD\n", "f: sensor Webhook/cam:2/MOTION: a webhook's datapoint is Webhook/<id>:1/MOTION"},
		{"name: a\nsensors:\n  - datapoint: Webhook/cam:1/STATE\n    kind: outdoor\n    token: 0123456789abcdefghijklmnopqrstuvwxyzABCD\n", "f: sensor Webhook/cam:1/STATE: a webhook's datapoint is Webhook/<id>:1/MOTION"},
		{"name: a\nsensors:\n  - datapoint: Webhook/cam:1/MOTION\n    kind: outdoor\n", "f: sensor Webhook/cam:1/MOTION: a webhook needs its token: 32 to 64 letters, digits, - and _"},
		{"name: a\nsensors:\n  - datapoint: Webhook/cam:1/MOTION\n    kind: outdoor\n    token: short\n", "f: sensor Webhook/cam:1/MOTION: a webhook needs its token"},
		{"name: a\nsensors:\n  - datapoint: Webhook/cam:1/MOTION\n    kind: outdoor\n    token: \"0123456789abcdefghijklmnopqrstuvwxyzABC/\"\n", "f: sensor Webhook/cam:1/MOTION: a webhook needs its token"},
		{"name: a\n" + hook + "    active:\n      - true\n", "f: sensor Webhook/cam:1/MOTION: every call of a webhook counts, active names nothing"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: outdoor\n    token: 0123456789abcdefghijklmnopqrstuvwxyzABCD\n", "f: sensor A/b:1/C: token and allow are for a webhook"},
		{"name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: outdoor\n    allow:\n      - 10.0.0.1\n", "f: sensor A/b:1/C: token and allow are for a webhook"},
		{"name: a\n" + hook + "    allow:\n      - home\n", `f: sensor Webhook/cam:1/MOTION: allow: "home" is neither an address nor a range`},
		{"name: a\n" + hook + "    allow:\n      - 192.168.1.20/24\n", `f: sensor Webhook/cam:1/MOTION: allow: "192.168.1.20/24" is neither an address nor a range`},
		{"name: a\n" + hook + "    allow:\n      - fe80::1%%eth0\n", "f: sensor Webhook/cam:1/MOTION: allow:"},
		{"name: a\n" + hook + "    allow:\n      - 10.0.0.1\n      - 10.0.0.1/32\n", "f: sensor Webhook/cam:1/MOTION: allow: 10.0.0.1 is there twice"},
		// an output is for an alarm, for the pre-alarm, or for both; a switch is on for the alarm duration at most
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: light\n    prealarm: false\n", "f: output A/b:1: on must name at least one of intrusion, tamper, panic, hazard (or prealarm: true)"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    prealarm: true\n", "f: output A/b:1: a player is on for the alarm duration at most"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    not_when_silent: true\n", "f: output A/b:1: a player counts as acoustic"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    values:\n      SOUNDFILE: 254\n", "f: output A/b:1: SOUNDFILE must be a sound file's number from 0 to 253"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    values:\n      SOUNDFILE: 1.5\n", "f: output A/b:1: SOUNDFILE must be"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    values:\n      SOUNDFILE: x\n", "f: output A/b:1: SOUNDFILE must be"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    values:\n      LEVEL: 0\n", "f: output A/b:1: LEVEL (the volume) must be more than 0"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    values:\n      LEVEL: 1.2\n", "f: output A/b:1: LEVEL (the volume)"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    values:\n      DURATION_VALUE: 601\n", "f: output A/b:1: DURATION_VALUE must be whole seconds from 1 to 600"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    values:\n      DURATION_VALUE: 0\n", "f: output A/b:1: DURATION_VALUE must be whole seconds"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: player\n    on:\n      - intrusion\n    values:\n      REPETITIONS: 3\n", "f: output A/b:1: REPETITIONS is not a value of a player"},
		{"name: a\noutputs:\n  - channel: A/b:1\n    type: switch\n    prealarm: true\n", "f: output A/b:1: a switch is on for the alarm duration at most, so with it as a pre-alarm output prealarm.duration must not be longer than alarm_duration"},
		{"name: a\n" + control + "  - datapoint: A/k:1/PRESS_SHORT\n    action: panic\n", "f: control device A/k:1/PRESS_SHORT is there twice"},
		{"name: a\n" + control + "    name: \"x \"\n", "f: control device A/k:1/PRESS_SHORT: the name must be"},
		// a key is a control device or a sensor: not both, whichever of its presses each names
		{"name: a\nsensors:\n  - datapoint: A/k:1/PRESS_LONG\n    kind: panic\n" + control, "f: control device A/k:1/PRESS_SHORT: the channel A/k:1 is a sensor of this area; a key is a control device or a sensor, not both"},
		{"name: a\nsensors:\n  - datapoint: A/k:1/PRESS_SHORT\n    kind: panic\n" + control, "f: control device A/k:1/PRESS_SHORT: the channel A/k:1 is a sensor of this area"},
	} {
		_, err := DecodeArea("f", "k", []byte(c.src))
		if err == nil || !strings.HasPrefix(err.Error(), c.want) {
			src := c.src
			if len(src) > 200 {
				src = src[:200] + "…"
			}
			t.Errorf("%q:\n  got  %v\n  want %s", src, err, c.want)
		}
	}
	if _, err := DecodeArea("f", "Not A Key", []byte("name: a\n")); err == nil || !strings.Contains(err.Error(), "is not a key") {
		t.Errorf("a key that is none: %v", err)
	}
	if _, err := DecodeArea("f", "k", make([]byte, MaxFile+1)); err == nil || err.Error() != "f: the file is larger than 256 KiB" {
		t.Errorf("a large file: %v", err)
	}
}

// What only a caller can get wrong: the reader never hands Check these.
func TestCheckOfAnAreaBuiltByHand(t *testing.T) {
	ok := func() *Area {
		a := NewArea("k", "K")
		a.Sensors = []Sensor{{Datapoint: Ref{"A", "b:1", "C"}, Kind: KindDoor, Levels: []Level{LevelFull}}}
		a.Outputs = []Output{{Channel: "A/b:1", Type: OutputSiren, On: []AlarmKind{AlarmHazard}}}
		return a
	}
	if err := ok().Check(); err != nil {
		t.Fatal(err)
	}
	for want, change := range map[string]func(a *Area){
		"is not a datapoint":         func(a *Area) { a.Sensors[0].Datapoint = Ref{} },
		"is not one of door":         func(a *Area) { a.Sensors[0].Kind = "gate" },
		`level "night"`:              func(a *Area) { a.Sensors[0].Levels = []Level{"night"} },
		"an active value must be":    func(a *Area) { a.Sensors[0].Active = []any{struct{}{}} },
		"at most 16 active values":   func(a *Area) { a.Sensors[0].Active = make([]any, MaxActive+1) },
		"is not a channel":           func(a *Area) { a.Outputs[0].Channel = "x" },
		`type "horn"`:                func(a *Area) { a.Outputs[0].Type = "horn" },
		`"fire" is not one of`:       func(a *Area) { a.Outputs[0].On = []AlarmKind{"fire"} },
		"the value of A must be":     func(a *Area) { a.Outputs[0].Values = map[string]any{"A": []int{1}} },
		"at most 16 values":          func(a *Area) { a.Outputs[0].Values = bigValues() },
		"at most 250 sensors":        func(a *Area) { a.Sensors = make([]Sensor, MaxSensors+1) },
		"at most 32 outputs":         func(a *Area) { a.Outputs = make([]Output, MaxOutputs+1) },
		"at most 64 control devices": func(a *Area) { a.Controls = make([]Control, MaxControls+1) },
		"at most 16 addresses and ranges": func(a *Area) {
			a.Sensors[0] = Sensor{Datapoint: Ref{"Webhook", "c:1", "MOTION"}, Kind: KindOutdoor, Token: strings.Repeat("t", 32), Allow: make([]string, MaxAllow+1)}
		},
		"control device 1: ":                func(a *Area) { a.Controls = []Control{{Action: ActionDisarm}} },
		`action "open"`:                     func(a *Area) { a.Controls = []Control{{Datapoint: Ref{"A", "k:1", "PRESS_SHORT"}, Action: "open"}} },
		"alarms_per_arming must be":         func(a *Area) { a.AlarmsPerArming = 11 },
		"entry_delay must be":               func(a *Area) { a.EntryDelay = 1500 },
		"the name holds a character":        func(a *Area) { a.Name = "a\u2028b" },
		"the name must be 1 to 80":          func(a *Area) { a.Name = "\xff" },
		"an active value: the name must be": func(a *Area) { a.Sensors[0].Active = []any{" x"} },
	} {
		a := ok()
		change(a)
		if err := a.Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	e := &Error{File: "f", Line: 3, Msg: "m"}
	if e.Error() != "f:3: m" || (&Error{File: "f", Msg: "m"}).Error() != "f: m" {
		t.Error("the error's text")
	}
}

func bigValues() map[string]any {
	m := map[string]any{}
	for i := 0; i <= MaxValues; i++ {
		m[fmt.Sprintf("K%d", i)] = 1.0
	}
	return m
}
