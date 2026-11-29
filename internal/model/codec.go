package model

import (
	"fmt"
	"sort"
	"strconv"

	"gopkg.in/yaml.v3"
)

// The keys of the file, in the order the writer has them.
var (
	areaKeys = []string{"name", "exit_delay", "entry_delay", "alarm_duration", "light_duration", "alarms_per_arming", "silent", "unreachable_is_alarm", "rpc_may_arm", "controls_may_bypass", "prealarm", "sensors", "outputs", "controls"}
	// formerKeys are the names two switches had before control devices existed. A file that
	// still says them is read: rpc_may_disarm (clients might disarm, silence and acknowledge;
	// they might always arm) as rpc_may_arm, programs_may_bypass as controls_may_bypass. The
	// writer only knows the names of today.
	formerKeys   = map[string]string{"rpc_may_disarm": "rpc_may_arm", "programs_may_bypass": "controls_may_bypass"}
	exitKeys     = []string{"perimeter", "full"}
	prealarmKeys = []string{"duration", "cooldown", "escalate", "window", "sustain"}
	sensorKeys   = []string{"datapoint", "name", "kind", "levels", "entry_delay", "always", "may_be_open", "silent", "active", "token", "allow"}
	outputKeys   = []string{"channel", "name", "type", "on", "not_when_silent", "confirm", "prealarm", "values"}
	controlKeys  = []string{"datapoint", "name", "action"}
)

// EncodeArea writes an area's file: the one form of record. Every setting of the area is
// written, the defaults too, so a file says what holds; a sensor and an output carry only what
// differs from "no". The area is expected to have passed Check.
func EncodeArea(a *Area) []byte {
	e := &emitter{}
	e.kv(0, false, "name", str(a.Name))
	e.key(0, false, "exit_delay")
	e.kv(2, false, "perimeter", a.ExitDelay.Perimeter.String())
	e.kv(2, false, "full", a.ExitDelay.Full.String())
	e.kv(0, false, "entry_delay", a.EntryDelay.String())
	e.kv(0, false, "alarm_duration", a.AlarmDuration.String())
	e.kv(0, false, "light_duration", a.LightDuration.String())
	e.kv(0, false, "alarms_per_arming", strconv.Itoa(a.AlarmsPerArming))
	e.kv(0, false, "silent", strconv.FormatBool(a.Silent))
	e.kv(0, false, "unreachable_is_alarm", strconv.FormatBool(a.UnreachableIsAlarm))
	e.kv(0, false, "rpc_may_arm", strconv.FormatBool(a.RPCMayArm))
	e.kv(0, false, "controls_may_bypass", strconv.FormatBool(a.ControlsMayBypass))
	e.key(0, false, "prealarm")
	e.kv(2, false, "duration", a.Prealarm.Duration.String())
	e.kv(2, false, "cooldown", a.Prealarm.Cooldown.String())
	e.kv(2, false, "escalate", strconv.FormatBool(a.Prealarm.Escalate))
	e.kv(2, false, "window", a.Prealarm.Window.String())
	e.kv(2, false, "sustain", a.Prealarm.Sustain.String())
	if len(a.Sensors) == 0 {
		e.kv(0, false, "sensors", "[]")
	} else {
		e.key(0, false, "sensors")
	}
	for i := range a.Sensors {
		s := &a.Sensors[i]
		e.kv(4, true, "datapoint", str(s.Datapoint.String()))
		if s.Name != "" {
			e.kv(4, false, "name", str(s.Name))
		}
		e.kv(4, false, "kind", string(s.Kind))
		if len(s.Levels) > 0 {
			e.key(4, false, "levels")
			for _, l := range s.Levels {
				e.line(6, "- "+string(l))
			}
		}
		if s.EntryDelay {
			e.kv(4, false, "entry_delay", "true")
		}
		if s.Always {
			e.kv(4, false, "always", "true")
		}
		if s.MayBeOpen {
			e.kv(4, false, "may_be_open", "true")
		}
		if s.Silent {
			e.kv(4, false, "silent", "true")
		}
		if len(s.Active) > 0 {
			e.key(4, false, "active")
			for _, v := range s.Active {
				e.line(6, "- "+item(v))
			}
		}
		if s.Token != "" {
			e.kv(4, false, "token", str(s.Token))
		}
		if len(s.Allow) > 0 {
			e.key(4, false, "allow")
			for _, v := range s.Allow {
				e.line(6, "- "+item(v))
			}
		}
	}
	if len(a.Outputs) == 0 {
		e.kv(0, false, "outputs", "[]")
	} else {
		e.key(0, false, "outputs")
	}
	for i := range a.Outputs {
		o := &a.Outputs[i]
		e.kv(4, true, "channel", str(o.Channel))
		if o.Name != "" {
			e.kv(4, false, "name", str(o.Name))
		}
		e.kv(4, false, "type", string(o.Type))
		if len(o.On) > 0 {
			e.key(4, false, "on")
			for _, k := range o.On {
				e.line(6, "- "+string(k))
			}
		}
		if o.NotWhenSilent {
			e.kv(4, false, "not_when_silent", "true")
		}
		if o.Confirm {
			e.kv(4, false, "confirm", "true")
		}
		if o.Prealarm {
			e.kv(4, false, "prealarm", "true")
		}
		if len(o.Values) > 0 {
			e.key(4, false, "values")
			names := make([]string, 0, len(o.Values))
			for k := range o.Values {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, k := range names {
				e.kv(6, false, k, scalar(o.Values[k]))
			}
		}
	}
	if len(a.Controls) == 0 {
		e.kv(0, false, "controls", "[]")
	} else {
		e.key(0, false, "controls")
	}
	for i := range a.Controls {
		c := &a.Controls[i]
		e.kv(4, true, "datapoint", str(c.Datapoint.String()))
		if c.Name != "" {
			e.kv(4, false, "name", str(c.Name))
		}
		e.kv(4, false, "action", string(c.Action))
	}
	return []byte(e.b.String())
}

// DecodeArea reads an area's file. file names it in the errors, key is the file's name without
// .yaml. A key the format does not know, a value out of its range and everything outside the
// subset of YAML the writer uses are refused with the file and the line.
func DecodeArea(file, key string, data []byte) (*Area, error) {
	d := &decoder{file: file}
	if len(data) > MaxFile {
		return nil, &Error{File: file, Msg: fmt.Sprintf("the file is larger than %d KiB", MaxFile>>10)}
	}
	root, err := d.document(data)
	if err != nil {
		return nil, err
	}
	f, err := d.mapping(root, "the file")
	if err != nil {
		return nil, err
	}
	a := NewArea(key, "")
	if a.Name, err = f.str("name"); err != nil {
		return nil, err
	}
	if n := f.get("exit_delay"); n != nil {
		x, err := d.mapping(n, "exit_delay")
		if err != nil {
			return nil, err
		}
		for _, p := range []struct {
			key string
			to  *Duration
		}{{"perimeter", &a.ExitDelay.Perimeter}, {"full", &a.ExitDelay.Full}} {
			if !x.has(p.key) {
				continue
			}
			if *p.to, err = x.duration(p.key); err != nil {
				return nil, err
			}
		}
		if err := x.done("exit_delay", exitKeys...); err != nil {
			return nil, err
		}
	}
	for _, p := range []struct {
		key string
		to  *Duration
	}{{"entry_delay", &a.EntryDelay}, {"alarm_duration", &a.AlarmDuration}, {"light_duration", &a.LightDuration}} {
		if !f.has(p.key) {
			continue
		}
		if *p.to, err = f.duration(p.key); err != nil {
			return nil, err
		}
	}
	if f.has("alarms_per_arming") {
		if a.AlarmsPerArming, err = f.integer("alarms_per_arming", 1, MaxAlarmsPerArming); err != nil {
			return nil, err
		}
	}
	for _, p := range []struct {
		key string
		to  *bool
	}{{"silent", &a.Silent}, {"unreachable_is_alarm", &a.UnreachableIsAlarm}, {"rpc_may_arm", &a.RPCMayArm}, {"controls_may_bypass", &a.ControlsMayBypass}} {
		if *p.to, err = f.boolean(p.key, false); err != nil {
			return nil, err
		}
	}
	if n := f.get("prealarm"); n != nil {
		x, err := d.mapping(n, "prealarm")
		if err != nil {
			return nil, err
		}
		for _, p := range []struct {
			key string
			to  *Duration
		}{{"duration", &a.Prealarm.Duration}, {"cooldown", &a.Prealarm.Cooldown}, {"window", &a.Prealarm.Window}, {"sustain", &a.Prealarm.Sustain}} {
			if !x.has(p.key) {
				continue
			}
			if *p.to, err = x.duration(p.key); err != nil {
				return nil, err
			}
		}
		if a.Prealarm.Escalate, err = x.boolean("escalate", false); err != nil {
			return nil, err
		}
		if err := x.done("prealarm", prealarmKeys...); err != nil {
			return nil, err
		}
	}
	// a file from before the control devices: its two switches under their former names
	for _, p := range []struct {
		key string
		to  *bool
	}{{"rpc_may_disarm", &a.RPCMayArm}, {"programs_may_bypass", &a.ControlsMayBypass}} {
		if !f.has(p.key) {
			continue
		}
		if f.has(formerKeys[p.key]) {
			return nil, d.errf(f.vals[p.key], "%s is the former name of %s: the file says both", p.key, formerKeys[p.key])
		}
		if *p.to, err = f.boolean(p.key, false); err != nil {
			return nil, err
		}
	}
	items, err := f.list("sensors")
	if err != nil {
		return nil, err
	}
	if len(items) > MaxSensors {
		return nil, d.errf(f.vals["sensors"], "an area has at most %d sensors", MaxSensors)
	}
	for _, n := range items {
		s, err := d.sensor(n)
		if err != nil {
			return nil, err
		}
		a.Sensors = append(a.Sensors, *s)
	}
	if items, err = f.list("outputs"); err != nil {
		return nil, err
	}
	if len(items) > MaxOutputs {
		return nil, d.errf(f.vals["outputs"], "an area has at most %d outputs", MaxOutputs)
	}
	for _, n := range items {
		o, err := d.output(n)
		if err != nil {
			return nil, err
		}
		a.Outputs = append(a.Outputs, *o)
	}
	if items, err = f.list("controls"); err != nil {
		return nil, err
	}
	if len(items) > MaxControls {
		return nil, d.errf(f.vals["controls"], "an area has at most %d control devices", MaxControls)
	}
	for _, n := range items {
		c, err := d.control(n)
		if err != nil {
			return nil, err
		}
		a.Controls = append(a.Controls, *c)
	}
	if err := f.done("the file", append([]string{"rpc_may_disarm", "programs_may_bypass"}, areaKeys...)...); err != nil {
		return nil, err
	}
	if err := a.Check(); err != nil {
		return nil, &Error{File: file, Msg: err.Error()}
	}
	return a, nil
}

func (d *decoder) sensor(n *yaml.Node) (*Sensor, error) {
	f, err := d.mapping(n, "a sensor")
	if err != nil {
		return nil, err
	}
	s := &Sensor{}
	ref, err := f.str("datapoint")
	if err != nil {
		return nil, err
	}
	if !f.has("datapoint") {
		return nil, d.errf(n, "a sensor needs its datapoint")
	}
	if s.Datapoint, err = ParseRef(ref); err != nil {
		return nil, d.errf(f.vals["datapoint"], "datapoint: %v", err)
	}
	if s.Name, err = f.str("name"); err != nil {
		return nil, err
	}
	kind, err := f.word("kind", "door", "window", "motion", "tamper", "hazard", "panic", "outdoor")
	if err != nil {
		return nil, err
	}
	if !f.has("kind") {
		return nil, d.errf(n, "a sensor needs its kind (door, window, motion, tamper, hazard, panic or outdoor)")
	}
	s.Kind = SensorKind(kind)
	levels, err := d.words(f, "levels", "perimeter", "full")
	if err != nil {
		return nil, err
	}
	for _, l := range levels {
		s.Levels = append(s.Levels, Level(l))
	}
	for _, p := range []struct {
		key string
		to  *bool
	}{{"entry_delay", &s.EntryDelay}, {"always", &s.Always}, {"may_be_open", &s.MayBeOpen}, {"silent", &s.Silent}} {
		if *p.to, err = f.boolean(p.key, false); err != nil {
			return nil, err
		}
	}
	items, err := f.list("active")
	if err != nil {
		return nil, err
	}
	if len(items) > MaxActive {
		return nil, d.errf(f.vals["active"], "at most %d active values", MaxActive)
	}
	for _, it := range items {
		v, err := d.scalarValue(it, "an active value")
		if err != nil {
			return nil, err
		}
		s.Active = append(s.Active, v)
	}
	if s.Token, err = f.str("token"); err != nil {
		return nil, err
	}
	if items, err = f.list("allow"); err != nil {
		return nil, err
	}
	if len(items) > MaxAllow {
		return nil, d.errf(f.vals["allow"], "at most %d addresses and ranges in allow", MaxAllow)
	}
	for _, it := range items {
		if err := d.scalarNode(it, "an entry of allow"); err != nil {
			return nil, err
		}
		if !isString(it) {
			return nil, d.errf(it, "an entry of allow must be text: an address or a range")
		}
		s.Allow = append(s.Allow, it.Value)
	}
	if err := f.done("a sensor", sensorKeys...); err != nil {
		return nil, err
	}
	return s, nil
}

func (d *decoder) control(n *yaml.Node) (*Control, error) {
	f, err := d.mapping(n, "a control device")
	if err != nil {
		return nil, err
	}
	c := &Control{}
	ref, err := f.str("datapoint")
	if err != nil {
		return nil, err
	}
	if !f.has("datapoint") {
		return nil, d.errf(n, "a control device needs its datapoint")
	}
	if c.Datapoint, err = ParseRef(ref); err != nil {
		return nil, d.errf(f.vals["datapoint"], "datapoint: %v", err)
	}
	if c.Name, err = f.str("name"); err != nil {
		return nil, err
	}
	action, err := f.word("action", "arm_full", "arm_perimeter", "disarm", "panic")
	if err != nil {
		return nil, err
	}
	if !f.has("action") {
		return nil, d.errf(n, "a control device needs its action (arm_full, arm_perimeter, disarm or panic)")
	}
	c.Action = ControlAction(action)
	if err := f.done("a control device", controlKeys...); err != nil {
		return nil, err
	}
	return c, nil
}

func (d *decoder) output(n *yaml.Node) (*Output, error) {
	f, err := d.mapping(n, "an output")
	if err != nil {
		return nil, err
	}
	o := &Output{}
	if o.Channel, err = f.str("channel"); err != nil {
		return nil, err
	}
	if !f.has("channel") {
		return nil, d.errf(n, "an output needs its channel")
	}
	if err := ParseChannel(o.Channel); err != nil {
		return nil, d.errf(f.vals["channel"], "channel: %v", err)
	}
	if o.Name, err = f.str("name"); err != nil {
		return nil, err
	}
	typ, err := f.word("type", "siren", "light", "switch", "player")
	if err != nil {
		return nil, err
	}
	if !f.has("type") {
		return nil, d.errf(n, "an output needs its type (siren, light or switch)")
	}
	o.Type = OutputType(typ)
	on, err := d.words(f, "on", "intrusion", "tamper", "panic", "hazard")
	if err != nil {
		return nil, err
	}
	for _, k := range on {
		o.On = append(o.On, AlarmKind(k))
	}
	if o.NotWhenSilent, err = f.boolean("not_when_silent", false); err != nil {
		return nil, err
	}
	if o.Confirm, err = f.boolean("confirm", false); err != nil {
		return nil, err
	}
	if o.Prealarm, err = f.boolean("prealarm", false); err != nil {
		return nil, err
	}
	if n := f.get("values"); n != nil {
		x, err := d.mapping(n, "values")
		if err != nil {
			return nil, err
		}
		if len(x.keys) > MaxValues {
			return nil, d.errf(n, "at most %d values", MaxValues)
		}
		for _, k := range x.keys {
			v, err := d.scalarValue(x.get(k.Value), k.Value)
			if err != nil {
				return nil, err
			}
			if o.Values == nil {
				o.Values = map[string]any{}
			}
			o.Values[k.Value] = v
		}
	}
	if err := f.done("an output", outputKeys...); err != nil {
		return nil, err
	}
	return o, nil
}

// words reads a list of words, each one of the given.
func (d *decoder) words(f *fields, key string, allowed ...string) ([]string, error) {
	items, err := f.list(key)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, it := range items {
		if err := d.scalarNode(it, "an entry of "+key); err != nil {
			return nil, err
		}
		ok := false
		for _, w := range allowed {
			ok = ok || (isString(it) && it.Value == w)
		}
		if !ok {
			return nil, d.errf(it, "%s: %q is not one of %v", key, it.Value, allowed)
		}
		out = append(out, it.Value)
	}
	return out, nil
}

// scalarValue reads a bool, a number or a text.
func (d *decoder) scalarValue(n *yaml.Node, what string) (any, error) {
	if err := d.scalarNode(n, what); err != nil {
		return nil, err
	}
	switch t := n.ShortTag(); {
	case t == "!!bool" && (n.Value == "true" || n.Value == "false"):
		return n.Value == "true", nil
	case t == "!!int" || t == "!!float":
		return d.float(n, what)
	case isString(n):
		return n.Value, nil
	}
	return nil, d.errf(n, "%s must be true, false, a number or text (an empty text is \"\")", what)
}

// item writes a value as an entry of a list: a text only plain where it reads back as the same
// text there too ("- x" as a mapping's value is a text, as a list's entry a list).
func item(v any) string {
	s, ok := v.(string)
	if !ok {
		return scalar(v)
	}
	if plain(s) {
		var n yaml.Node
		if err := yaml.Unmarshal([]byte("- "+s+"\n"), &n); err == nil && n.Kind == yaml.DocumentNode && len(n.Content) == 1 &&
			n.Content[0].Kind == yaml.SequenceNode && len(n.Content[0].Content) == 1 {
			if c := n.Content[0].Content[0]; c.Kind == yaml.ScalarNode && c.ShortTag() == "!!str" && c.Value == s && c.Style == 0 {
				return s
			}
		}
	}
	return quoted(s)
}
