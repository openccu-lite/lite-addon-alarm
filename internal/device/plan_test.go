package device

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

func output(t testing.TB, channel string) *model.Output {
	t.Helper()
	o := testArea().Output(channel)
	if o == nil {
		t.Fatalf("no output %s", channel)
	}
	return o
}

func values(w Write) string {
	b, _ := json.Marshal(w.Values)
	return string(b)
}

// What each command becomes on each kind of channel.
func TestPlan(t *testing.T) {
	siren := describe(t, "HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER")
	for _, c := range []struct {
		name    string
		channel string
		cmd     engine.Command
		left    time.Duration
		want    string
		on      bool
	}{
		{"siren, sound and light", "HmIP-RF/SIREN:3", signal("", true, true, 0), 180 * time.Second,
			`{"ACOUSTIC_ALARM_SELECTION":1,"DURATION_UNIT":0,"DURATION_VALUE":180,"OPTICAL_ALARM_SELECTION":1}`, true},
		{"siren, light only (a silent alarm, or after the alarm duration)", "HmIP-RF/SIREN:3", signal("", false, true, 0), time.Hour,
			`{"ACOUSTIC_ALARM_SELECTION":0,"DURATION_UNIT":0,"DURATION_VALUE":3600,"OPTICAL_ALARM_SELECTION":1}`, true},
		{"siren, sound only", "HmIP-RF/SIREN:3", signal("", true, false, 0), 20 * time.Second,
			`{"ACOUSTIC_ALARM_SELECTION":1,"DURATION_UNIT":0,"DURATION_VALUE":20,"OPTICAL_ALARM_SELECTION":0}`, true},
		{"siren, the time that is left is never rounded up", "HmIP-RF/SIREN:3", signal("", true, true, 0), 59900 * time.Millisecond,
			`{"ACOUSTIC_ALARM_SELECTION":1,"DURATION_UNIT":0,"DURATION_VALUE":59,"OPTICAL_ALARM_SELECTION":1}`, true},
		{"siren with its own tone (by name) and light (by number)", "HmIP-RF/SIRENOLD:3", signal("", true, true, 0), 30 * time.Second,
			`{"ACOUSTIC_ALARM_SELECTION":2,"DURATION_UNIT":0,"DURATION_VALUE":30,"OPTICAL_ALARM_SELECTION":3}`, true},
		{"siren, stop: both disabled, for a second, never 0", "HmIP-RF/SIREN:3", stop(""), 0,
			`{"ACOUSTIC_ALARM_SELECTION":0,"DURATION_UNIT":0,"DURATION_VALUE":1,"OPTICAL_ALARM_SELECTION":0}`, false},
		{"tone: disarmed", "HmIP-RF/SIREN:3", confirm("", engine.ToneDisarmed, 0), 3 * time.Second,
			`{"ACOUSTIC_ALARM_SELECTION":11,"DURATION_UNIT":0,"DURATION_VALUE":3,"OPTICAL_ALARM_SELECTION":5}`, true},
		{"tone: armed, perimeter", "HmIP-RF/SIREN:3", confirm("", engine.ToneArmedPerimeter, 0), 3 * time.Second,
			`{"ACOUSTIC_ALARM_SELECTION":12,"DURATION_UNIT":0,"DURATION_VALUE":3,"OPTICAL_ALARM_SELECTION":6}`, true},
		{"tone: armed, full", "HmIP-RF/SIREN:3", confirm("", engine.ToneArmedFull, 0), 3 * time.Second,
			`{"ACOUSTIC_ALARM_SELECTION":13,"DURATION_UNIT":0,"DURATION_VALUE":3,"OPTICAL_ALARM_SELECTION":7}`, true},
		{"tone: exit delay, perimeter", "HmIP-RF/SIREN:3", confirm("", engine.ToneExitDelayPerimeter, 0), 30 * time.Second,
			`{"ACOUSTIC_ALARM_SELECTION":14,"DURATION_UNIT":0,"DURATION_VALUE":30,"OPTICAL_ALARM_SELECTION":0}`, true},
		{"tone: exit delay, full", "HmIP-RF/SIREN:3", confirm("", engine.ToneExitDelayFull, 0), 5 * time.Minute,
			`{"ACOUSTIC_ALARM_SELECTION":15,"DURATION_UNIT":0,"DURATION_VALUE":300,"OPTICAL_ALARM_SELECTION":0}`, true},
		{"tone: entry delay - the siren has none of its own", "HmIP-RF/SIREN:3", confirm("", engine.ToneEntryDelay, 0), 30 * time.Second,
			`{"ACOUSTIC_ALARM_SELECTION":15,"DURATION_UNIT":0,"DURATION_VALUE":30,"OPTICAL_ALARM_SELECTION":0}`, true},
		{"switch on (it counts as acoustic)", "HmIP-RF/PLUG:3", signal("", true, false, 0), 180 * time.Second,
			`{"ON_TIME":{"double":180},"STATE":true}`, true},
		{"switch, nothing acoustic asked: off", "HmIP-RF/PLUG:3", signal("", false, true, 0), 180 * time.Second,
			`{"STATE":false}`, false},
		{"switch off", "HmIP-RF/PLUG:3", stop(""), 0, `{"STATE":false}`, false},
		{"light on a dimmer, with its level", "HmIP-RF/DIMMER:4", signal("", false, true, 0), time.Hour,
			`{"LEVEL":{"double":0.5},"ON_TIME":{"double":3600}}`, true},
		{"light on a dimmer, off", "HmIP-RF/DIMMER:4", stop(""), 0, `{"LEVEL":{"double":0}}`, false},
		{"light, nothing optical asked: off", "HmIP-RF/DIMMER:4", signal("", true, false, 0), time.Minute, `{"LEVEL":{"double":0}}`, false},
		{"light on a classic switch", "BidCos-RF/SWITCH:1", signal("", false, true, 0), 90 * time.Second,
			`{"ON_TIME":{"double":90},"STATE":true}`, true},
		{"switch on a classic dimmer: full level", "BidCos-RF/DIM:1", signal("", true, false, 0), 90 * time.Second,
			`{"LEVEL":{"double":1},"ON_TIME":{"double":90}}`, true},
		{"a wired switch has no on-time, but can be switched off", "BidCos-Wired/WIRE:3", stop(""), 0, `{"STATE":false}`, false},
	} {
		ch := describe(t, testChannels[c.channel])
		c.cmd.Channel = c.channel
		w, err := Plan(output(t, c.channel), c.cmd, c.left, ch)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := values(w); got != c.want || w.On != c.on {
			t.Errorf("%s:\n got  %s on=%v\n want %s on=%v", c.name, got, w.On, c.want, c.on)
		}
		if err := Guard(w, ch); err != nil {
			t.Errorf("%s: the guard refuses it: %v", c.name, err)
		}
		if w.On && w.Seconds != whole(c.left) {
			t.Errorf("%s: %d seconds for %s", c.name, w.Seconds, c.left)
		}
	}
	// a stop needs no output: the description says how
	if w, err := Plan(nil, stop("x"), 0, siren); err != nil || w.On || len(w.Values) != 4 {
		t.Errorf("a stop without an output: %+v %v", w, err)
	}
	// a siren whose file disables everything the command asks for is stopped
	quiet := &model.Output{Type: model.OutputSiren, Values: map[string]any{ParamAcoustic: AcousticOff, ParamOptical: 0.0}}
	if w, err := Plan(quiet, signal("x", true, true, 0), time.Minute, siren); err != nil || w.On || w.Values[ParamDurationValue] != StopSeconds {
		t.Errorf("a siren with both disabled: %+v %v", w, err)
	}
}

// What is refused.
func TestPlanRefuses(t *testing.T) {
	siren := describe(t, "HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER")
	for _, c := range []struct {
		name    string
		channel string
		out     *model.Output
		cmd     engine.Command
		left    time.Duration
		want    string
	}{
		{"no time left", "HmIP-RF/SIREN:3", nil, signal("", true, true, 0), 999 * time.Millisecond, "time limit"},
		{"no time at all", "HmIP-RF/SIREN:3", nil, signal("", true, true, 0), 0, "time limit"},
		{"a negative time", "HmIP-RF/PLUG:3", nil, signal("", true, false, 0), -time.Minute, "time limit"},
		{"sound beyond the longest alarm duration", "HmIP-RF/SIREN:3", nil, signal("", true, true, 0), 601 * time.Second, "time limit"},
		{"light beyond the longest light duration", "HmIP-RF/DIMMER:4", nil, signal("", false, true, 0), time.Hour + time.Second, "time limit"},
		{"a tone beyond the longest delay", "HmIP-RF/SIREN:3", nil, confirm("", engine.ToneDisarmed, 0), 301 * time.Second, "time limit"},
		{"a wired switch has no on-time", "BidCos-Wired/WIRE:3", nil, signal("", true, false, 0), time.Minute, "ON_TIME"},
		{"a signal light's dimmer channel has no on-time", "HmIP-RF/BSL:8", nil, signal("", false, true, 0), time.Minute, "ON_TIME"},
		{"a siren that is a switch", "HmIP-RF/PLUG:3", &model.Output{Type: model.OutputSiren}, signal("", true, true, 0), time.Minute, "no siren"},
		{"a switch that is a contact", "HmIP-RF/CONTACT:1", &model.Output{Type: model.OutputSwitch}, signal("", true, false, 0), time.Minute, "neither STATE nor LEVEL"},
		{"a light that is a door lock: STATE without an on-time", "BidCos-RF/LOCK:1", &model.Output{Type: model.OutputLight}, signal("", false, true, 0), time.Minute, "ON_TIME"},
		{"a contact cannot be stopped", "HmIP-RF/CONTACT:1", &model.Output{Type: model.OutputSwitch}, stop(""), 0, "nothing that can be switched off"},
		{"a tone on a switch", "HmIP-RF/PLUG:3", nil, confirm("", engine.ToneDisarmed, 0), 3 * time.Second, "confirmation tone"},
		{"no tone", "HmIP-RF/SIREN:3", nil, confirm("", engine.ToneNone, 0), 3 * time.Second, "confirmation tone"},
		{"an unknown tone", "HmIP-RF/SIREN:3", nil, confirm("", engine.Tone(99), 0), 3 * time.Second, "confirmation tone"},
		{"a tone the siren does not have", "HmIP-RF/SIREN:3", &model.Output{Type: model.OutputSiren, Values: map[string]any{ParamAcoustic: "KLINGEL"}}, signal("", true, true, 0), time.Minute, `no entry "KLINGEL"`},
		{"a light pattern beyond the list", "HmIP-RF/SIREN:3", &model.Output{Type: model.OutputSiren, Values: map[string]any{ParamOptical: 8.0}}, signal("", true, true, 0), time.Minute, "no entry number 8"},
		{"a tone that is no entry", "HmIP-RF/SIREN:3", &model.Output{Type: model.OutputSiren, Values: map[string]any{ParamAcoustic: true}}, signal("", true, true, 0), time.Minute, ""},
		{"a siren's value that is none of its settings", "HmIP-RF/SIREN:3", &model.Output{Type: model.OutputSiren, Values: map[string]any{ParamDurationValue: 0.0}}, signal("", true, true, 0), time.Minute, "not a setting"},
		{"a level on a switch", "HmIP-RF/PLUG:3", &model.Output{Type: model.OutputSwitch, Values: map[string]any{ParamLevel: 0.5}}, signal("", true, false, 0), time.Minute, "not a setting"},
		{"a level of 0", "HmIP-RF/DIMMER:4", &model.Output{Type: model.OutputLight, Values: map[string]any{ParamLevel: 0.0}}, signal("", false, true, 0), time.Minute, "more than 0"},
		{"a level above 1", "HmIP-RF/DIMMER:4", &model.Output{Type: model.OutputLight, Values: map[string]any{ParamLevel: 1.5}}, signal("", false, true, 0), time.Minute, "more than 0"},
		{"a level that is a text", "HmIP-RF/DIMMER:4", &model.Output{Type: model.OutputLight, Values: map[string]any{ParamLevel: "hell"}}, signal("", false, true, 0), time.Minute, "more than 0"},
		{"an output of no type", "HmIP-RF/PLUG:3", &model.Output{Type: "horn"}, signal("", true, false, 0), time.Minute, "unknown command"},
		{"an unknown operation", "HmIP-RF/PLUG:3", nil, engine.Command{Op: engine.Op(9), For: time.Minute}, time.Minute, "unknown command"},
	} {
		out := c.out
		if out == nil {
			out = output(t, c.channel)
		}
		c.cmd.Channel = c.channel
		w, err := Plan(out, c.cmd, c.left, describe(t, testChannels[c.channel]))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %+v, %v (want an error with %q)", c.name, w, err, c.want)
		}
	}
	if _, err := Plan(nil, signal("x", true, true, 0), time.Minute, siren); err == nil || !strings.Contains(err.Error(), "no area") {
		t.Errorf("a signal for an output no area has: %v", err)
	}
	// a siren whose list lacks the confirmation signals plays the tone without a light
	bare := Channel{}
	for id, p := range siren {
		bare[id] = p
	}
	o := bare[ParamOptical]
	o.Values = o.Values[:5]
	bare[ParamOptical] = o
	if w, err := Plan(output(t, "HmIP-RF/SIREN:3"), confirm("x", engine.ToneDisarmed, 0), 3*time.Second, bare); err != nil || w.Values[ParamOptical] != 0 {
		t.Errorf("a tone on a siren without confirmation signals: %+v %v", w, err)
	}
	// ... and one whose description refuses what the write needs is refused, stop included
	for _, id := range []string{ParamDurationValue, ParamAcoustic} {
		broken := Channel{}
		for k, p := range siren {
			broken[k] = p
		}
		p := broken[id]
		p.Type = "STRING"
		broken[id] = p
		if _, err := Plan(nil, stop("x"), 0, broken); err == nil {
			t.Errorf("a stop on a siren whose %s is a text", id)
		}
	}
	dim := describe(t, "HmIP-BDT/DIMMER_VIRTUAL_RECEIVER")
	p := dim[ParamOnTime]
	one := 1.0
	p.Max = &one
	dim[ParamOnTime] = p
	if _, err := Plan(output(t, "HmIP-RF/DIMMER:4"), signal("x", false, true, 0), time.Minute, dim); err == nil {
		t.Error("an on-time beyond what the channel takes")
	}
	lvl := describe(t, "HmIP-BDT/DIMMER_VIRTUAL_RECEIVER")
	p = lvl[ParamLevel]
	p.Min = &one
	lvl[ParamLevel] = p
	if _, err := Plan(nil, stop("x"), 0, lvl); err == nil {
		t.Error("a level of 0 on a channel that does not take it")
	}
}

func TestShapes(t *testing.T) {
	for what, want := range map[string]Shape{
		"HmIP-ASIR/1/ALARM_SWITCH_VIRTUAL_RECEIVER":  ShapeSiren,
		"HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER":  ShapeSiren,
		"HMIP-PSM/SWITCH_VIRTUAL_RECEIVER":           ShapeState,
		"HmIP-BDT/DIMMER_VIRTUAL_RECEIVER":           ShapeLevel,
		"HM-LC-Sw1-Pl/SWITCH":                        ShapeState,
		"HM-LC-Dim1L-Pl/DIMMER":                      ShapeLevel,
		"HM-Sec-SFA-SM/ALARMACTUATOR":                ShapeState,
		"HMW-LC-Sw2-DR/SWITCH":                       ShapeState,
		"HMIP-SWDO/SHUTTER_CONTACT":                  ShapeNone,
		"HMIP-SWDO/MAINTENANCE":                      ShapeNone,
		"HmIP-MP3P/ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER": ShapePlayer,
		"HmIP-MP3P/DIMMER_VIRTUAL_RECEIVER":          ShapeLevel,
	} {
		if got := ShapeOf(describe(t, what)); got != want {
			t.Errorf("%s: shape %d, want %d", what, got, want)
		}
	}
	for what, want := range map[string]bool{"HMIP-PSM/SWITCH_VIRTUAL_RECEIVER": true, "HM-Sec-SFA-SM/ALARMACTUATOR": true, "HMW-LC-Sw2-DR/SWITCH": false,
		"HmIP-BSL/DIMMER_VIRTUAL_RECEIVER": false, "HmIP-MP3P/ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER": false} {
		if got := Timed(describe(t, what)); got != want {
			t.Errorf("%s: timed %v", what, got)
		}
	}
	// every tone has an entry in both sirens' lists
	for _, v := range []string{"1", "2"} {
		ch := describe(t, "HmIP-ASIR/"+v+"/ALARM_SWITCH_VIRTUAL_RECEIVER")
		for _, tone := range Tones {
			a, o := ToneEntries(tone)
			if _, ok := ch[ParamAcoustic].Index(a); !ok {
				t.Errorf("version %s has no tone %s", v, a)
			}
			if _, ok := ch[ParamOptical].Index(o); !ok && o != "" {
				t.Errorf("version %s has no light %s", v, o)
			}
		}
		for _, name := range []string{DefaultTone, AcousticOff} {
			if _, ok := ch[ParamAcoustic].Index(name); !ok {
				t.Errorf("version %s has no %s", v, name)
			}
		}
		for _, name := range []string{DefaultLight, OpticalOff} {
			if _, ok := ch[ParamOptical].Index(name); !ok {
				t.Errorf("version %s has no %s", v, name)
			}
		}
	}
	if a, o := ToneEntries(engine.ToneNone); a != "" || o != "" {
		t.Error("no tone has entries")
	}
}

// The guard, against writes the planner never builds.
func TestGuard(t *testing.T) {
	siren := describe(t, "HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER")
	plug := describe(t, "HMIP-PSM/SWITCH_VIRTUAL_RECEIVER")
	d := func(f float64) litesource.Double { return litesource.Double(f) }
	for _, c := range []struct {
		name string
		v    map[string]any
		ch   Channel
		want string
	}{
		{"nothing", map[string]any{}, siren, "not a write"},
		{"something else", map[string]any{"COMBINED_PARAMETER": "x"}, plug, "not a write"},
		{"a siren and a switch at once", map[string]any{ParamAcoustic: 1, ParamState: true}, siren, "not a write"},
		{"a siren without its duration", map[string]any{ParamAcoustic: 1, ParamOptical: 1, ParamDurationUnit: 0}, siren, "together"},
		{"a siren with one more", map[string]any{ParamAcoustic: 1, ParamOptical: 1, ParamDurationUnit: 0, ParamDurationValue: 5, "X": 1}, siren, "together"},
		{"a siren with a duration of 0", map[string]any{ParamAcoustic: 1, ParamOptical: 1, ParamDurationUnit: 0, ParamDurationValue: 0}, siren, "without a duration"},
		{"a stop with a duration of 0", map[string]any{ParamAcoustic: 0, ParamOptical: 0, ParamDurationUnit: 0, ParamDurationValue: 0}, siren, "without a duration"},
		{"a siren in minutes", map[string]any{ParamAcoustic: 1, ParamOptical: 1, ParamDurationUnit: 1, ParamDurationValue: 5}, siren, "another unit"},
		{"a siren sounding for 601 s", map[string]any{ParamAcoustic: 1, ParamOptical: 1, ParamDurationUnit: 0, ParamDurationValue: 601}, siren, "longer"},
		{"a siren's light for 3601 s", map[string]any{ParamAcoustic: 0, ParamOptical: 1, ParamDurationUnit: 0, ParamDurationValue: 3601}, siren, "longer"},
		{"a siren with a name", map[string]any{ParamAcoustic: "FREQUENCY_RISING", ParamOptical: 1, ParamDurationUnit: 0, ParamDurationValue: 5}, siren, "no entry"},
		{"a siren with a float", map[string]any{ParamAcoustic: 1, ParamOptical: 1, ParamDurationUnit: 0, ParamDurationValue: 5.0}, siren, "no entry"},
		{"a siren's write for a channel that is none", map[string]any{ParamAcoustic: 1, ParamOptical: 1, ParamDurationUnit: 0, ParamDurationValue: 5}, plug, "no entry"},
		{"on without an on-time", map[string]any{ParamState: true}, plug, "without an on-time"},
		{"on with an on-time of 0", map[string]any{ParamState: true, ParamOnTime: d(0)}, plug, "without an on-time"},
		{"on with a negative on-time", map[string]any{ParamState: true, ParamOnTime: d(-5)}, plug, "without an on-time"},
		{"on with an on-time that is no double", map[string]any{ParamState: true, ParamOnTime: 60}, plug, "without an on-time"},
		{"on for more than an hour", map[string]any{ParamState: true, ParamOnTime: d(3601)}, plug, "longer"},
		{"a level without an on-time", map[string]any{ParamLevel: d(0.2)}, plug, "without an on-time"},
		{"a level that is no double", map[string]any{ParamLevel: 1, ParamOnTime: d(5)}, plug, "no level"},
		{"a level above 1", map[string]any{ParamLevel: d(1.01), ParamOnTime: d(5)}, plug, "no level"},
		{"a state that is a number", map[string]any{ParamState: 1, ParamOnTime: d(5)}, plug, "neither true nor false"},
		{"a state and a level", map[string]any{ParamState: true, ParamLevel: d(1), ParamOnTime: d(5)}, plug, "both"},
		{"an on-time alone", map[string]any{ParamOnTime: d(5)}, plug, "without a state"},
		{"off with an on-time", map[string]any{ParamState: false, ParamOnTime: d(5)}, plug, "switches off"},
	} {
		err := Guard(Write{Values: c.v}, c.ch)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want an error with %q)", c.name, err, c.want)
		}
	}
	for _, v := range []map[string]any{
		{ParamState: false}, {ParamLevel: d(0)}, {ParamState: true, ParamOnTime: d(3600)}, {ParamLevel: d(1), ParamOnTime: d(0.5)},
	} {
		if err := Guard(Write{Values: v}, plug); err != nil {
			t.Errorf("%v: %v", v, err)
		}
	}
	if got := (Write{Values: map[string]any{"B": 1, "A": 2}}).Keys(); len(got) != 2 || got[0] != "A" {
		t.Errorf("keys: %v", got)
	}
}
