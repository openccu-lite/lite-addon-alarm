package device

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// What the page is offered for each kind of channel.
func TestPropose(t *testing.T) {
	both := "[perimeter full]"
	for what, want := range map[string]string{
		"HMIP-SWDO/SHUTTER_CONTACT":                 "STATE window " + both + " [OPEN]",
		"HM-Sec-SC/SHUTTER_CONTACT":                 "STATE window " + both + " []",
		"HmIP-SRH/ROTARY_HANDLE_TRANSCEIVER":        "STATE window " + both + " [TILTED OPEN]",
		"HM-Sec-RHS/ROTARY_HANDLE_SENSOR":           "STATE window " + both + " [TILTED OPEN]",
		"HmIP-SMI/MOTIONDETECTOR_TRANSCEIVER":       "MOTION motion [full] []",
		"HM-Sec-MDIR/MOTION_DETECTOR":               "MOTION motion [full] []",
		"HmIP-SPI/PRESENCEDETECTOR_TRANSCEIVER":     "PRESENCE_DETECTION_STATE motion [full] []",
		"HmIP-SWSD/SMOKE_DETECTOR":                  "SMOKE_DETECTOR_ALARM_STATUS hazard [] [PRIMARY_ALARM SECONDARY_ALARM]",
		"HM-Sec-SD/SMOKE_DETECTOR":                  "STATE hazard [] []",
		"HmIP-SWD/WATER_DETECTION_TRANSMITTER":      "WATERLEVEL_DETECTED hazard [] []; MOISTURE_DETECTED hazard [] []",
		"HM-Sec-WDS/WATERDETECTIONSENSOR":           "STATE hazard [] [WET WATER]",
		"HMIP-WRC2/KEY_TRANSCEIVER":                 "PRESS_LONG panic [] []; PRESS_SHORT panic [] []",
		"HM-PB-2-WM55-2/KEY":                        "PRESS_LONG panic [] []; PRESS_SHORT panic [] []",
		"HMIP-PSM/SWITCH_VIRTUAL_RECEIVER":          "",
		"HMIP-SWDO/MAINTENANCE":                     "",
		"HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER": "",
	} {
		p := strings.Split(what, "/")
		var got []string
		for _, pr := range Propose(p[len(p)-1], describe(t, what)) {
			got = append(got, fmt.Sprintf("%s %s %v %v", pr.Datapoint, pr.Kind, pr.Levels, pr.Active))
		}
		if strings.Join(got, "; ") != want {
			t.Errorf("%s: %q, want %q", what, strings.Join(got, "; "), want)
		}
	}
	// a proposal is a sensor the model and the check take
	for key, set := range library {
		q := strings.Split(key, "/")
		ch := channelOf(set)
		for _, pr := range Propose(q[4], ch) {
			s := model.Sensor{Datapoint: model.Ref{Interface: q[0], Address: "X:1", Param: pr.Datapoint}, Kind: pr.Kind, Levels: pr.Levels, Active: pr.Active}
			a := model.NewArea("k", "K")
			a.Sensors = []model.Sensor{s}
			if err := a.Check(); err != nil {
				t.Errorf("%s: the model refuses the proposal %+v: %v", key, pr, err)
			}
			if err := CheckSensor(&a.Sensors[0], ch); err != nil {
				t.Errorf("%s: the check refuses the proposal %+v: %v", key, pr, err)
			}
		}
	}
	if types := SensorChannelTypes(); len(types) != 15 || types[0] != "SHUTTER_CONTACT" {
		t.Errorf("the sensor channel types: %v", types)
	}
	// a contact whose state is only an event is no contact
	if got := Propose("SHUTTER_CONTACT", Channel{"STATE": Param{ID: "STATE", Type: "BOOL", Event: true}}); len(got) != 0 {
		t.Errorf("a contact without a state: %+v", got)
	}
	// a datapoint that is written only is no sensor
	blind := Channel{"STATE": Param{ID: "STATE", Type: "BOOL", Write: true}}
	if got := Propose("SHUTTER_CONTACT", blind); len(got) != 0 {
		t.Errorf("a contact that cannot be read: %+v", got)
	}
}

func sensor(dp string, kind model.SensorKind, active ...any) *model.Sensor {
	r, err := model.ParseRef(dp)
	if err != nil {
		panic(err)
	}
	return &model.Sensor{Datapoint: r, Kind: kind, Active: active}
}

func TestCheckSensor(t *testing.T) {
	contact := describe(t, "HMIP-SWDO/SHUTTER_CONTACT")
	classic := describe(t, "HM-Sec-SC/SHUTTER_CONTACT")
	handle := describe(t, "HmIP-SRH/ROTARY_HANDLE_TRANSCEIVER")
	key := describe(t, "HMIP-WRC2/KEY_TRANSCEIVER")
	maint := describe(t, "HMIP-SWDO/MAINTENANCE")
	plug := describe(t, "HMIP-PSM/SWITCH_VIRTUAL_RECEIVER")
	text := Channel{"NAME": Param{ID: "NAME", Type: "STRING", Read: true}}
	for _, c := range []struct {
		name string
		s    *model.Sensor
		ch   Channel
		want string
	}{
		{"a contact", sensor("A/b:1/STATE", model.KindDoor), contact, ""},
		{"a contact, by name", sensor("A/b:1/STATE", model.KindDoor, "OPEN"), contact, ""},
		{"a contact, by number", sensor("A/b:1/STATE", model.KindDoor, 1.0), contact, ""},
		{"a classic contact, true", sensor("A/b:1/STATE", model.KindDoor, true), classic, ""},
		{"a classic contact, 1", sensor("A/b:1/STATE", model.KindDoor, 1.0), classic, ""},
		{"a handle, tilted counts as closed", sensor("A/b:1/STATE", model.KindWindow, "OPEN"), handle, ""},
		{"a key", sensor("A/b:1/PRESS_LONG", model.KindPanic), key, ""},
		{"the voltage, above a number", sensor("A/b:0/OPERATING_VOLTAGE", model.KindTamper, 3.0), maint, ""},
		{"a text", sensor("A/b:1/NAME", model.KindDoor, "x"), text, ""},
		{"no such datapoint", sensor("A/b:1/OPEN", model.KindDoor), contact, "no datapoint OPEN"},
		{"a datapoint that is written only", sensor("A/b:1/ON_TIME", model.KindDoor), plug, "neither reported nor"},
		{"a key as a door", sensor("A/b:1/PRESS_LONG", model.KindDoor), key, "only be a panic sensor"},
		{"a key with values", sensor("A/b:1/PRESS_LONG", model.KindPanic, true), key, "every press counts"},
		{"a name the list lacks", sensor("A/b:1/STATE", model.KindWindow, "GEKIPPT"), handle, `no entry "GEKIPPT" (it has CLOSED, TILTED, OPEN)`},
		{"a name for a switch", sensor("A/b:1/STATE", model.KindDoor, "OPEN"), classic, "no list of names"},
		{"true for a list", sensor("A/b:1/STATE", model.KindDoor, true), contact, "true or false"},
		{"a number beyond the list", sensor("A/b:1/STATE", model.KindWindow, 3.0), handle, "no entry number 3"},
		{"half an entry", sensor("A/b:1/STATE", model.KindWindow, 1.5), handle, "no entry number 1.5"},
		{"an entry without a name", sensor("A/b:1/ERROR", model.KindTamper, 3.0), classic, "no entry number 3"},
		{"2 for a switch", sensor("A/b:1/STATE", model.KindDoor, 2.0), classic, "1 or 0"},
		{"a number beyond the limits", sensor("A/b:0/OPERATING_VOLTAGE", model.KindTamper, 99.0), maint, "outside"},
		{"a number below the limits", sensor("A/b:0/RSSI_DEVICE", model.KindTamper, -500.0), maint, "outside"},
		{"a number for a text", sensor("A/b:1/NAME", model.KindDoor, 1.0), text, "is a text"},
	} {
		err := CheckSensor(c.s, c.ch)
		if (err == nil) != (c.want == "") || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v (want %q)", c.name, err, c.want)
		}
	}
}

func TestPresent(t *testing.T) {
	handle := describe(t, "HmIP-SRH/ROTARY_HANDLE_TRANSCEIVER")["STATE"]
	flag := describe(t, "HM-Sec-SC/SHUTTER_CONTACT")["STATE"]
	volt := describe(t, "HMIP-SWDO/MAINTENANCE")["OPERATING_VOLTAGE"]
	for _, c := range []struct {
		p    Param
		raw  any
		want any
	}{
		{handle, 2.0, model.Enum{Index: 2, Name: "OPEN"}},
		{handle, 0.0, model.Enum{Index: 0, Name: "CLOSED"}},
		{handle, true, model.Enum{Index: 1, Name: "TILTED"}},
		{handle, 3.0, nil}, {handle, -1.0, nil}, {handle, 1.5, nil}, {handle, "OPEN", nil},
		{flag, true, true}, {flag, false, false}, {flag, 1.0, true}, {flag, 0.0, false}, {flag, "true", nil},
		{volt, 2.9, 2.9}, {volt, "x", "x"}, {volt, nil, nil}, {volt, math.NaN(), nil}, {volt, []int{1}, nil},
	} {
		got, ok := Present(c.p, c.raw)
		if ok != (c.want != nil) || (ok && got != c.want) {
			t.Errorf("%s %v: %v %v, want %v", c.p.ID, c.raw, got, ok, c.want)
		}
	}
	// the model takes the entry by its number and by its name
	s := model.Sensor{Active: []any{"TILTED", 2.0}}
	for i, want := range []bool{false, true, true} {
		v, _ := Present(handle, float64(i))
		if s.IsActive(v) != want {
			t.Errorf("entry %d of a handle with %v: active %v", i, s.Active, !want)
		}
	}
	if (&model.Sensor{}).IsActive(model.Enum{Index: 0, Name: "CLOSED"}) || !(&model.Sensor{}).IsActive(model.Enum{Index: 1, Name: "TILTED"}) {
		t.Error("without active values every entry but the first counts")
	}
}

func TestConditionSources(t *testing.T) {
	text := func(list []source) string {
		var out []string
		for _, s := range list {
			out = append(out, fmt.Sprintf("%s/%s=%s@%d", s.address, s.param, s.cond, s.entry))
		}
		return strings.Join(out, " ")
	}
	for what, want := range map[string]string{
		"HMIP-SWDO/MAINTENANCE":       "X:0/SABOTAGE=tamper@-1 X:0/UNREACH=unreachable@-1 X:0/LOW_BAT=low_battery@-1",
		"HM-Sec-SC/MAINTENANCE":       "X:0/UNREACH=unreachable@-1 X:0/LOWBAT=low_battery@-1",
		"HM-Sec-SC/SHUTTER_CONTACT":   "X:0/ERROR=tamper@7 X:0/LOWBAT=low_battery@-1",
		"HM-Sec-SFA-SM/ALARMACTUATOR": "X:0/ERROR_SABOTAGE=tamper@1 X:0/LOWBAT=low_battery@-1",
		"HM-LC-Dim1L-Pl/DIMMER":       "",
		"HMIP-PSM/MAINTENANCE":        "X:0/UNREACH=unreachable@-1",
	} {
		if got := text(conditionSources("X:0", describe(t, what))); got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	flag, entry := source{entry: -1}, source{entry: 7}
	for _, c := range []struct {
		s      source
		raw    any
		on, ok bool
	}{
		{flag, true, true, true}, {flag, false, false, true}, {flag, 1.0, true, true}, {flag, 0.0, false, true}, {flag, "x", false, false},
		{entry, 7.0, true, true}, {entry, 0.0, false, true}, {entry, true, false, false}, {entry, nil, false, false},
	} {
		if on, ok := c.s.on(c.raw); on != c.on || ok != c.ok {
			t.Errorf("%+v %v: %v %v", c.s, c.raw, on, ok)
		}
	}
}

func TestParams(t *testing.T) {
	key := describe(t, "HMIP-WRC2/KEY_TRANSCEIVER")["PRESS_LONG"]
	state := describe(t, "HMIP-SWDO/SHUTTER_CONTACT")["STATE"]
	if !key.EventOnly() || state.EventOnly() || !(Param{Event: true}).EventOnly() || (Param{Read: true, Event: true}).EventOnly() {
		t.Error("which datapoints have no state")
	}
	if _, ok := state.Index(""); ok {
		t.Error("an empty name is no entry")
	}
	if number(json.RawMessage(`"x"`)) != nil || number(nil) != nil || *number(json.RawMessage(`2.5`)) != 2.5 {
		t.Error("reading a limit")
	}
	one, ten := 1.0, 10.0
	for _, c := range []struct {
		p     Param
		value any
		want  any
		err   string
	}{
		{Param{ID: "B", Type: "BOOL"}, true, true, ""},
		{Param{ID: "B", Type: "ACTION"}, 1.0, true, ""},
		{Param{ID: "B", Type: "BOOL"}, 0.0, false, ""},
		{Param{ID: "B", Type: "BOOL"}, 2.0, nil, "true or false"},
		{Param{ID: "B", Type: "BOOL"}, "x", nil, "true or false"},
		{Param{ID: "F", Type: "FLOAT", Min: &one, Max: &ten}, 2.5, litesource.Double(2.5), ""},
		{Param{ID: "F", Type: "FLOAT", Min: &one}, 0.5, nil, "outside 1 to …"},
		{Param{ID: "F", Type: "FLOAT", Max: &ten}, 11.0, nil, "outside … to 10"},
		{Param{ID: "F", Type: "FLOAT"}, "x", nil, "takes a number"},
		{Param{ID: "F", Type: "FLOAT"}, true, nil, "takes a number"},
		{Param{ID: "F", Type: "FLOAT"}, math.NaN(), nil, "not a number"},
		{Param{ID: "F", Type: "FLOAT"}, math.Inf(1), nil, "not a number"},
		{Param{ID: "I", Type: "INTEGER", Min: &one, Max: &ten}, 2.4, 2, ""},
		{Param{ID: "I", Type: "INTEGER", Min: &one, Max: &ten}, 10.6, nil, "outside"},
		{Param{ID: "I", Type: "INTEGER"}, "x", nil, "whole number"},
		{Param{ID: "I", Type: "INTEGER"}, 1e12, nil, "too large"},
		{Param{ID: "E", Type: "ENUM", Values: []string{"A", "", "C"}}, "C", 2, ""},
		{Param{ID: "E", Type: "ENUM", Values: []string{"A", "", "C"}}, 2.0, 2, ""},
		{Param{ID: "E", Type: "ENUM", Values: []string{"A", "", "C"}}, 1.0, nil, "no entry number 1"},
		{Param{ID: "E", Type: "ENUM", Values: []string{"A", "", "C"}}, 3.0, nil, "no entry number 3"},
		{Param{ID: "E", Type: "ENUM", Values: []string{"A", "", "C"}}, -1.0, nil, "no entry number -1"},
		{Param{ID: "E", Type: "ENUM", Values: []string{"A", "", "C"}}, "", nil, "no entry"},
		{Param{ID: "E", Type: "ENUM", Values: []string{"A", "", "C"}}, "B", nil, `no entry "B"`},
		{Param{ID: "E", Type: "ENUM", Values: []string{"A"}}, true, nil, "one of its entries"},
		{Param{ID: "S", Type: "STRING"}, "x", nil, "cannot be set here"},
	} {
		got, err := c.p.Fit(c.value)
		if (err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) || (err == nil && got != c.want) {
			t.Errorf("%s %v: %v, %v (want %v, %q)", c.p.Type, c.value, got, err, c.want, c.err)
		}
	}
}

// The check of a whole file against the system.
func TestCheckArea(t *testing.T) {
	sys := &system{clock: clock.NewFakeClock(harness.Start)}
	cat := &Catalog{Lite: sys, Clock: sys.clock}
	a := testArea()
	a.Outputs = a.Outputs[:7]
	a.Sensors = []model.Sensor{*sensor("HmIP-RF/CONTACT:1/STATE", model.KindDoor, "OPEN")}
	a.Sensors[0].Levels = []model.Level{model.LevelFull}
	problems, err := CheckArea(context.Background(), cat, a)
	if err != nil || len(problems) != 0 || Problems(problems) != nil {
		t.Fatalf("a good file: %v %v", problems, err)
	}
	bad := testArea()
	bad.Sensors = []model.Sensor{
		*sensor("HmIP-RF/CONTACT:1/STATE", model.KindDoor, "AUF"),
		*sensor("HmIP-RF/NOPE:1/STATE", model.KindDoor),
	}
	bad.Outputs = append(bad.Outputs, model.Output{Channel: "HmIP-RF/GONE:1", Type: model.OutputSwitch},
		model.Output{Channel: "HmIP-RF/CONTACT:1", Type: model.OutputSiren}, model.Output{Channel: "nowhere", Type: model.OutputLight},
		model.Output{Channel: "HmIP-RF/PLUG:3", Type: model.OutputSiren, Confirm: true})
	problems, err = CheckArea(context.Background(), cat, bad)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range problems {
		got = append(got, p.Error())
	}
	want := []string{
		`sensor HmIP-RF/CONTACT:1/STATE: active: STATE has no entry "AUF" (it has CLOSED, OPEN)`,
		"sensor HmIP-RF/NOPE:1/STATE: the system has no such channel",
		"output BidCos-Wired/WIRE:3: the channel has no ON_TIME: it cannot be switched on for a time, and nothing is switched on without one",
		"output HmIP-RF/BSL:8: the channel has no ON_TIME: it cannot be switched on for a time, and nothing is switched on without one",
		"output HmIP-RF/GONE:1: the system has no such channel",
		"output HmIP-RF/CONTACT:1: the channel has nothing that can be switched off (no siren, no STATE, no LEVEL)",
		"output nowhere: the system has no such channel",
		"output HmIP-RF/PLUG:3: the channel is no siren: it lacks ACOUSTIC_ALARM_SELECTION, OPTICAL_ALARM_SELECTION, DURATION_UNIT or DURATION_VALUE",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if err := Problems(problems); err == nil || !strings.HasSuffix(err.Error(), "(and 7 more)") {
		t.Errorf("the problems as one: %v", err)
	}
	if err := Problems(problems[:1]); err == nil || strings.Contains(err.Error(), "more") {
		t.Errorf("one problem: %v", err)
	}
	// a siren with tones needs the tones: one whose list ends before them is refused
	short := describe(t, "HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER")
	p := short[ParamAcoustic]
	p.Values = p.Values[:10]
	short[ParamAcoustic] = p
	if err := CheckOutput(&model.Output{Type: model.OutputSiren, Confirm: true}, short); err == nil || !strings.Contains(err.Error(), "DISARMED") {
		t.Errorf("a siren without tones: %v", err)
	}
	if err := CheckOutput(&model.Output{Type: model.OutputSiren}, short); err != nil {
		t.Errorf("the same siren without confirm: %v", err)
	}
	// when the system cannot be asked, nothing is known
	sys.noDescriptions = true
	cat.Forget("HmIP-RF")
	cat.Forget("BidCos-RF")
	cat.Forget("BidCos-Wired")
	if problems, err := CheckArea(context.Background(), cat, a); err == nil || problems != nil {
		t.Errorf("a system that does not answer: %v %v", problems, err)
	}
}
