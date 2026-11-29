package device

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// FuzzDescription gives the package a channel's description as a system could answer it -
// whatever JSON - and holds what is built on it: nothing panics, and a write that the planner
// builds for any command passes the guard and switches nothing on without a time limit.
func FuzzDescription(f *testing.F) {
	for _, key := range []string{
		"HmIP-RF/HmIP-ASIR/1.2.16/2/ALARM_SWITCH_VIRTUAL_RECEIVER/VALUES", "HmIP-RF/HmIP-ASIR/1.2.16/1/ALARM_SWITCH_VIRTUAL_RECEIVER/VALUES",
		"HmIP-RF/HMIP-PSM/2.22.8/7/SWITCH_VIRTUAL_RECEIVER/VALUES", "HmIP-RF/HmIP-BDT/1.4.8/2/DIMMER_VIRTUAL_RECEIVER/VALUES",
		"BidCos-RF/HM-Sec-SC/2.1/16/SHUTTER_CONTACT/VALUES", "HmIP-RF/HmIP-SRH/1.2.12/2/ROTARY_HANDLE_TRANSCEIVER/VALUES",
		"HmIP-RF/HMIP-WRC2/1.18.2/2/KEY_TRANSCEIVER/VALUES", "BidCos-RF/HM-Sec-SFA-SM/1.0/12/ALARMACTUATOR/VALUES",
		"HmIP-RF/HmIP-WKP/1.0.8/2/ACCESS_TRANSCEIVER/VALUES", "HmIP-RF/HmIP-WKP/1.0.8/2/ACCESS_TRANSCEIVER#UNLOCK/VALUES",
	} {
		set, ok := library[key]
		if !ok {
			f.Fatalf("no description %s", key)
		}
		raw := map[string]json.RawMessage{}
		for id, d := range set {
			raw[id] = d.Raw
		}
		b, _ := json.Marshal(raw)
		f.Add(b, uint8(0), uint16(180), "FREQUENCY_RISING", 1.0)
	}
	f.Add([]byte(`{"STATE":{"TYPE":"BOOL","OPERATIONS":7},"ON_TIME":{"TYPE":"FLOAT","OPERATIONS":2,"MIN":0,"MAX":5}}`), uint8(1), uint16(60), "", 0.5)
	f.Add([]byte(`{"LEVEL":{"TYPE":"FLOAT","OPERATIONS":2,"MIN":"x","MAX":0.5},"ON_TIME":{"TYPE":"FLOAT","OPERATIONS":2}}`), uint8(2), uint16(3600), "x", 2.0)
	f.Add([]byte(`{"ACOUSTIC_ALARM_SELECTION":{"TYPE":"ENUM","OPERATIONS":2,"VALUE_LIST":["A"]},"OPTICAL_ALARM_SELECTION":{"TYPE":"ENUM","OPERATIONS":2,"VALUE_LIST":[]},"DURATION_UNIT":{"TYPE":"ENUM","OPERATIONS":2,"VALUE_LIST":["M","S"]},"DURATION_VALUE":{"TYPE":"INTEGER","OPERATIONS":2,"MAX":10}}`), uint8(3), uint16(5), "A", 0.0)
	f.Fuzz(func(t *testing.T, data []byte, pick uint8, seconds uint16, name string, number float64) {
		var set litesource.Paramset
		if json.Unmarshal(data, &set) != nil {
			return
		}
		ch := channelOf(set)
		left := time.Duration(seconds) * time.Second
		outs := []*model.Output{
			{Type: model.OutputSiren, Confirm: true},
			{Type: model.OutputSiren, Values: map[string]any{ParamAcoustic: name, ParamOptical: number}},
			{Type: model.OutputSiren, Values: map[string]any{ParamAcoustic: number}},
			{Type: model.OutputLight}, {Type: model.OutputLight, Values: map[string]any{ParamLevel: number}},
			{Type: model.OutputSwitch}, {Type: model.OutputSwitch, Values: map[string]any{name: number}},
			nil,
		}
		cmds := []engine.Command{
			{Op: engine.OpStop}, {Op: engine.OpSignal, Acoustic: true, Optical: true}, {Op: engine.OpSignal, Acoustic: true},
			{Op: engine.OpSignal, Optical: true}, {Op: engine.OpSignal},
			{Op: engine.OpConfirm, Tone: Tones[int(pick)%len(Tones)]}, {Op: engine.OpConfirm}, {Op: engine.Op(pick)},
		}
		for _, o := range outs {
			for _, c := range cmds {
				c.Channel, c.For = "A/b:1", left
				w, err := Plan(o, c, left, ch)
				if err != nil {
					continue
				}
				if err := Guard(w, ch); err != nil {
					t.Fatalf("the planner built a write the guard refuses: %v\n%s %+v -> %v", err, c, o, w.Values)
				}
				if w.On && (w.Seconds < 1 || time.Duration(w.Seconds)*time.Second > left) {
					t.Fatalf("on for %d s with %s left: %s -> %v", w.Seconds, left, c, w.Values)
				}
				if c.Op == engine.OpStop && w.On {
					t.Fatalf("a stop that switches on: %v", w.Values)
				}
			}
			if o != nil {
				_ = CheckOutput(o, ch)
			}
		}
		// the guard takes any write without a panic
		_ = Guard(Write{Values: map[string]any{ParamAcoustic: int(pick), ParamOptical: name, ParamDurationUnit: number, ParamDurationValue: int(seconds)}}, ch)
		_ = Guard(Write{Values: map[string]any{ParamState: pick%2 == 0, ParamOnTime: litesource.Double(number)}}, ch)
		_ = Guard(Write{Values: map[string]any{ParamLevel: litesource.Double(number), ParamOnTime: name}}, ch)
		// the sensors' side
		_ = ShapeOf(ch)
		_ = conditionSources("X:1", ch)
		for _, typ := range SensorChannelTypes() {
			for _, pr := range Propose(typ, ch) {
				s := model.Sensor{Datapoint: model.Ref{Interface: "A", Address: "b:1", Param: pr.Datapoint}, Kind: pr.Kind, Levels: pr.Levels, Active: pr.Active}
				if err := CheckSensor(&s, ch); err != nil {
					t.Fatalf("a proposal the check refuses: %+v: %v", pr, err)
				}
			}
		}
		// the control devices' side: what is proposed for any description is a press the check
		// takes, and the check takes any datapoint without a panic
		for _, typ := range ControlChannelTypes() {
			for _, pr := range ProposeControl(typ, ch, int(pick)) {
				c := model.Control{Datapoint: model.Ref{Interface: "A", Address: "b:1", Param: pr.Datapoint}, Action: model.ActionDisarm}
				if err := CheckControl(&c, ch); err != nil {
					t.Fatalf("a control device proposed that the check refuses: %+v: %v", pr, err)
				}
				if pr.Code < 0 || (pr.Code > 0) != (typ == "ACCESS_TRANSCEIVER") {
					t.Fatalf("a proposal with the code %d for a %s", pr.Code, typ)
				}
			}
		}
		for id := range ch {
			c := model.Control{Datapoint: model.Ref{Interface: "A", Address: "b:1", Param: id}, Action: model.ActionPanic}
			if CheckControl(&c, ch) == nil && !ch[id].EventOnly() {
				t.Fatalf("%s is taken as a control device and is no press", id)
			}
		}
		for id, p := range ch {
			for _, raw := range []any{name, number, pick%2 == 0, nil} {
				if v, ok := Present(p, raw); ok {
					if !model.IsValue(v) {
						t.Fatalf("%s: %v became %v, which is no value", id, raw, v)
					}
					s := model.Sensor{Datapoint: model.Ref{Interface: "A", Address: "b:1", Param: id}, Kind: model.KindPanic, Active: []any{name, number}}
					_ = s.IsActive(v)
					_ = CheckSensor(&s, ch)
				}
				_, _ = p.Fit(raw)
			}
			_ = p.EventOnly()
		}
	})
}

// FuzzValue reads a value as the state store or the stream could carry it.
func FuzzValue(f *testing.F) {
	for _, s := range []string{`true`, `0`, `1.5`, `"OPEN"`, `null`, `[1]`, `{"a":1}`, `1e999`, `-0`, ``, `tru`} {
		f.Add([]byte(s))
	}
	handle := Param{ID: "STATE", Type: "ENUM", Read: true, Values: []string{"CLOSED", "TILTED", "OPEN"}}
	flag := Param{ID: "STATE", Type: "BOOL", Read: true}
	f.Fuzz(func(t *testing.T, data []byte) {
		v, ok := decode(data)
		if !ok {
			return
		}
		_ = truthy(v)
		for _, p := range []Param{handle, flag, {ID: "X", Type: "FLOAT"}, {ID: "X", Type: "STRING"}} {
			if out, ok := Present(p, v); ok && !model.IsValue(out) {
				t.Fatalf("%s %v became %v, which is no value", p.Type, v, out)
			}
		}
		for _, s := range []source{{entry: -1}, {entry: 7}} {
			_, _ = s.on(v)
		}
	})
}
