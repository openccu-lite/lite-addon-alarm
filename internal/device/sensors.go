package device

import (
	"fmt"
	"strings"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Proposal is a sensor a channel can be, as the page offers it when a channel is picked: the
// datapoint, the kind, the levels and the values that count as active.
type Proposal struct {
	Datapoint string
	Kind      model.SensorKind
	Levels    []model.Level
	// Active names the values that count as active; nil for "true, or any number but 0".
	Active []any
}

// sensorClass is one row of the table of channels that are sensors.
type sensorClass struct {
	// types are the channel types (HmIP's and the classic ones)
	types     []string
	datapoint string
	kind      model.SensorKind
	// active are the entries that count when the datapoint is a list
	active []string
}

// The channels that are sensors, by their type. The order is the order the proposals come in.
var sensorClasses = []sensorClass{
	// contacts: HmIP-SWDO, -SWDO-I, -SWDM; HM-Sec-SC, -SCo, HM-SCI-3-FM; the tilt sensor
	{types: []string{"SHUTTER_CONTACT", "TILT_SENSOR"}, datapoint: "STATE", kind: model.KindWindow, active: []string{"OPEN"}},
	// rotary handles: HmIP-SRH, HM-Sec-RHS - tilted counts as open unless the file says otherwise
	{types: []string{"ROTARY_HANDLE_TRANSCEIVER", "ROTARY_HANDLE_SENSOR"}, datapoint: "STATE", kind: model.KindWindow, active: []string{"TILTED", "OPEN"}},
	// contact interfaces: HmIP-FCI1, -FCI6, -DRSI4 in their contact mode
	{types: []string{"MULTI_MODE_INPUT_TRANSMITTER"}, datapoint: "STATE", kind: model.KindWindow},
	// motion: HmIP-SMI, -SMI55, -SMO; HM-Sec-MDIR, HM-Sen-MDIR-*; presence: HmIP-SPI
	{types: []string{"MOTIONDETECTOR_TRANSCEIVER", "MOTION_DETECTOR"}, datapoint: "MOTION", kind: model.KindMotion},
	{types: []string{"PRESENCEDETECTOR_TRANSCEIVER"}, datapoint: "PRESENCE_DETECTION_STATE", kind: model.KindMotion},
	// smoke: HmIP-SWSD (its own alarm and the one another detector passed on; not the
	// "intrusion alarm" it sounds for a siren group); HM-Sec-SD, -SD-2 and their teams
	{types: []string{"SMOKE_DETECTOR"}, datapoint: "SMOKE_DETECTOR_ALARM_STATUS", kind: model.KindHazard, active: []string{"PRIMARY_ALARM", "SECONDARY_ALARM"}},
	{types: []string{"SMOKE_DETECTOR", "SMOKE_DETECTOR_TEAM", "SMOKE_DETECTOR_TEAM_V2"}, datapoint: "STATE", kind: model.KindHazard},
	// water: HmIP-SWD (water level, then moisture); HM-Sec-WDS
	{types: []string{"WATER_DETECTION_TRANSMITTER"}, datapoint: "WATERLEVEL_DETECTED", kind: model.KindHazard},
	{types: []string{"WATER_DETECTION_TRANSMITTER"}, datapoint: "MOISTURE_DETECTED", kind: model.KindHazard},
	{types: []string{"WATERDETECTIONSENSOR"}, datapoint: "STATE", kind: model.KindHazard, active: []string{"WET", "WATER"}},
	// keys as panic buttons: remotes, wall buttons, key fobs - the long press first, it is the
	// one that does not happen by accident
	{types: []string{"KEY_TRANSCEIVER", "KEY", "MULTI_MODE_INPUT_TRANSMITTER"}, datapoint: "PRESS_LONG", kind: model.KindPanic},
	{types: []string{"KEY_TRANSCEIVER", "KEY", "MULTI_MODE_INPUT_TRANSMITTER"}, datapoint: "PRESS_SHORT", kind: model.KindPanic},
}

// SensorChannelTypes lists the channel types that are sensors, in the table's order.
func SensorChannelTypes() []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range sensorClasses {
		for _, t := range c.types {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// Propose answers the sensors a channel of this type with this description can be: none for a
// channel that is no sensor. The levels come from the kind: doors and windows are watched at
// both levels, motion at full protection only, hazard and panic sensors always.
func Propose(channelType string, ch Channel) []Proposal {
	var out []Proposal
	for _, c := range sensorClasses {
		p, has := ch[c.datapoint]
		if !has || !(p.Read || p.Event) {
			continue
		}
		// a datapoint without a state can only be a panic sensor
		if p.EventOnly() && c.kind != model.KindPanic {
			continue
		}
		match := false
		for _, t := range c.types {
			match = match || t == channelType
		}
		if !match {
			continue
		}
		pr := Proposal{Datapoint: c.datapoint, Kind: c.kind}
		switch c.kind {
		case model.KindDoor, model.KindWindow, model.KindTamper:
			pr.Levels = []model.Level{model.LevelPerimeter, model.LevelFull}
		case model.KindMotion:
			pr.Levels = []model.Level{model.LevelFull}
		case model.KindHazard, model.KindPanic, model.KindOutdoor:
		}
		if p.Type == "ENUM" {
			for _, name := range c.active {
				if _, ok := p.Index(name); ok {
					pr.Active = append(pr.Active, name)
				}
			}
		}
		out = append(out, pr)
	}
	return out
}

// ControlProposal is a control device a channel can be, as the page offers it: the datapoint
// that reports the press, and - for a keypad's code - what the press does by its nature.
type ControlProposal struct {
	Datapoint string
	// Action is what the press does when the channel says it: a keypad's lock arms, its unlock
	// disarms. Empty for a key, which does what the person choosing says.
	Action model.ControlAction
	// Code is the number of the keypad's code the channel belongs to; 0 for a key.
	Code int
}

// controlClass is one row of the table of channels that are control devices.
type controlClass struct {
	types     []string
	datapoint string
	action    model.ControlAction
	keypad    bool
}

// The channels that are control devices, by their type:
//
//   - keys of remotes, key fobs and wall buttons, HmIP's and the classic ones, and the system's
//     own virtual keys: the short press. The long press is left to the panic sensors - it
//     repeats while the key is held, and an arming must not depend on how long a thumb rests.
//   - the keypad HmIP-WKP: it checks the code itself and reports "locked" or "unlocked" on a
//     channel of the code - channels 1 and 2 are the first code's lock and unlock, 3 and 4 the
//     second's, up to the eighth. The alarm system never sees a code.
var controlClasses = []controlClass{
	{types: []string{"KEY_TRANSCEIVER", "KEY", "VIRTUAL_KEY", "MULTI_MODE_INPUT_TRANSMITTER"}, datapoint: "PRESS_SHORT"},
	{types: []string{"ACCESS_TRANSCEIVER"}, datapoint: "PRESS_LOCK", action: model.ActionArmFull, keypad: true},
	{types: []string{"ACCESS_TRANSCEIVER"}, datapoint: "PRESS_UNLOCK", action: model.ActionDisarm, keypad: true},
}

// ControlChannelTypes lists the channel types that are control devices, in the table's order.
func ControlChannelTypes() []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range controlClasses {
		for _, t := range c.types {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// ProposeControl answers the control devices a channel of this type with this description can
// be: none for a channel that reports no presses. index is the channel's number on its device,
// from which a keypad's code follows.
func ProposeControl(channelType string, ch Channel, index int) []ControlProposal {
	var out []ControlProposal
	for _, c := range controlClasses {
		p, has := ch[c.datapoint]
		if !has || !p.Event || !p.EventOnly() {
			continue
		}
		match := false
		for _, t := range c.types {
			match = match || t == channelType
		}
		if !match {
			continue
		}
		pr := ControlProposal{Datapoint: c.datapoint, Action: c.action}
		if c.keypad {
			// (channel 0 is the device's own: no code's)
			if pr.Code = (index + 1) / 2; pr.Code < 1 {
				continue
			}
		}
		out = append(out, pr)
	}
	return out
}

// CheckControl holds a control device of an area's file to its channel's description: the
// datapoint is there, is a press that is reported, and is one of the presses a control device
// takes - a key's short press, a keypad's lock or unlock.
func CheckControl(c *model.Control, ch Channel) error {
	p, ok := ch[c.Datapoint.Param]
	if !ok {
		return fmt.Errorf("the channel has no datapoint %s", c.Datapoint.Param)
	}
	if !p.Event || !p.EventOnly() {
		return fmt.Errorf("%s is no key press that is reported: a control device is a key or a keypad's code", p.ID)
	}
	for _, class := range controlClasses {
		if class.datapoint == p.ID {
			return nil
		}
	}
	return fmt.Errorf("%s is not a press a control device takes: a key's short press (PRESS_SHORT) or a keypad's PRESS_LOCK and PRESS_UNLOCK", p.ID)
}

// CheckSensor holds a sensor of an area's file to its channel's description: the datapoint is
// there and is reported or can be read; the values named as active are ones it can have - an
// entry of its list by name or number, true and false for a switch, numbers within its limits;
// a datapoint without a state - a key press - is a panic sensor and names no values.
func CheckSensor(s *model.Sensor, ch Channel) error {
	p, ok := ch[s.Datapoint.Param]
	if !ok {
		return fmt.Errorf("the channel has no datapoint %s", s.Datapoint.Param)
	}
	if !p.Read && !p.Event {
		return fmt.Errorf("%s is neither reported nor can it be read", p.ID)
	}
	if p.EventOnly() {
		if s.Kind != model.KindPanic {
			return fmt.Errorf("%s is a key press: it has no state to watch, and can only be a panic sensor", p.ID)
		}
		if len(s.Active) > 0 {
			return fmt.Errorf("%s is a key press: every press counts, active names nothing", p.ID)
		}
		return nil
	}
	for _, a := range s.Active {
		switch v := a.(type) {
		case string:
			if p.Type != "ENUM" && p.Type != "STRING" {
				return fmt.Errorf("active: %q is a name, and %s has no list of names", v, p.ID)
			}
			if _, has := p.Index(v); p.Type == "ENUM" && !has {
				return fmt.Errorf("active: %s has no entry %q (it has %s)", p.ID, v, strings.Join(entries(p), ", "))
			}
		case bool:
			if p.Type != "BOOL" {
				return fmt.Errorf("active: %v is for a datapoint that is true or false, and %s is not", v, p.ID)
			}
		case float64:
			switch {
			case p.Type == "STRING":
				return fmt.Errorf("active: %s is a text, %s a number", p.ID, short(v))
			case p.Type == "ENUM" && (v != float64(int(v)) || v < 0 || int(v) >= len(p.Values) || p.Values[int(v)] == ""):
				return fmt.Errorf("active: %s has no entry number %s", p.ID, short(v))
			case p.Type == "BOOL" && v != 0 && v != 1:
				return fmt.Errorf("active: %s is true or false; as a number that is 1 or 0", p.ID)
			case (p.Min != nil && v < *p.Min) || (p.Max != nil && v > *p.Max):
				return fmt.Errorf("active: %s is outside what %s can be", short(v), p.ID)
			}
		}
	}
	return nil
}

func entries(p Param) []string {
	var out []string
	for _, e := range p.Values {
		if e != "" {
			out = append(out, e)
		}
	}
	return out
}

// Present gives a value of a datapoint, as the system reported it, the form the engine takes:
// an entry of a list with its number and its name, true and false for a switch whatever way it
// was written, a number or a text as it is. ok is false for what is no value of this datapoint.
func Present(p Param, raw any) (value any, ok bool) {
	switch p.Type {
	case "ENUM":
		n, isNum := raw.(float64)
		if b, isBool := raw.(bool); isBool {
			n, isNum = map[bool]float64{true: 1, false: 0}[b], true
		}
		if !isNum || n != float64(int(n)) || n < 0 || int(n) >= len(p.Values) {
			return nil, false
		}
		return model.Enum{Index: int(n), Name: p.Values[int(n)]}, true
	case "BOOL", "ACTION":
		switch v := raw.(type) {
		case bool:
			return v, true
		case float64:
			return v != 0, true
		}
		return nil, false
	}
	return raw, model.IsValue(raw)
}

// source is one datapoint that says something about a device: where it is, which condition it
// speaks of, and which of its values mean "on".
type source struct {
	// address is the channel's, "ADDRESS:CH"
	address string
	param   string
	cond    engine.Condition
	// entry is the list entry that means on (an ERROR that has SABOTAGE among others); -1 for a
	// datapoint that is true or false
	entry int
}

// on says whether the source's value means the condition is there.
func (s source) on(raw any) (on, ok bool) {
	switch v := raw.(type) {
	case bool:
		if s.entry < 0 {
			return v, true
		}
	case float64:
		if s.entry < 0 {
			return v != 0, true
		}
		return v == float64(s.entry), true
	}
	return false, false
}

// conditionSources answers what a channel says about its device: the tamper contact (SABOTAGE;
// on classic devices the entry SABOTAGE of ERROR or ERROR_SABOTAGE), reachability (UNREACH)
// and the battery (LOW_BAT, classic LOWBAT). HmIP has them on the maintenance channel 0,
// classic devices partly on the sensor's own channel - both are read.
func conditionSources(address string, ch Channel) []source {
	var out []source
	flag := func(id string, cond engine.Condition) {
		if p, ok := ch[id]; ok && p.Type == "BOOL" && (p.Read || p.Event) {
			out = append(out, source{address: address, param: id, cond: cond, entry: -1})
		}
	}
	flag("SABOTAGE", engine.CondTamper)
	for _, id := range []string{"ERROR", "ERROR_SABOTAGE"} {
		if p, ok := ch[id]; ok && p.Type == "ENUM" && (p.Read || p.Event) {
			if i, has := p.Index("SABOTAGE"); has {
				out = append(out, source{address: address, param: id, cond: engine.CondTamper, entry: i})
			}
		}
	}
	flag("UNREACH", engine.CondUnreachable)
	flag("LOW_BAT", engine.CondLowBattery)
	flag("LOWBAT", engine.CondLowBattery)
	return out
}
