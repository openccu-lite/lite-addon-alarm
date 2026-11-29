package httpapi

import (
	"fmt"
	"sort"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The forms the page's API speaks. An area's file as JSON carries its times as whole seconds;
// everything else is the file's own keys.

// AreaJSON is an area's file.
type AreaJSON struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// ExitDelay, EntryDelay, AlarmDuration and LightDuration are seconds.
	ExitDelay          ExitDelayJSON `json:"exit_delay"`
	EntryDelay         int64         `json:"entry_delay"`
	AlarmDuration      int64         `json:"alarm_duration"`
	LightDuration      int64         `json:"light_duration"`
	AlarmsPerArming    int           `json:"alarms_per_arming"`
	Silent             bool          `json:"silent"`
	UnreachableIsAlarm bool          `json:"unreachable_is_alarm"`
	RPCMayArm          bool          `json:"rpc_may_arm"`
	ControlsMayBypass  bool          `json:"controls_may_bypass"`
	Sensors            []SensorJSON  `json:"sensors"`
	Outputs            []OutputJSON  `json:"outputs"`
	Controls           []ControlJSON `json:"controls"`
}

// ControlJSON is a control device of an area's file.
type ControlJSON struct {
	Datapoint string `json:"datapoint"`
	Name      string `json:"name"`
	Action    string `json:"action"`
}

// ExitDelayJSON is the exit delay of each level, in seconds.
type ExitDelayJSON struct {
	Perimeter int64 `json:"perimeter"`
	Full      int64 `json:"full"`
}

// SensorJSON is a sensor of an area's file.
type SensorJSON struct {
	Datapoint  string   `json:"datapoint"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Levels     []string `json:"levels"`
	EntryDelay bool     `json:"entry_delay"`
	Always     bool     `json:"always"`
	MayBeOpen  bool     `json:"may_be_open"`
	Silent     bool     `json:"silent"`
	Active     []any    `json:"active"`
}

// OutputJSON is an output of an area's file.
type OutputJSON struct {
	Channel       string         `json:"channel"`
	Name          string         `json:"name"`
	Type          string         `json:"type"`
	On            []string       `json:"on"`
	NotWhenSilent bool           `json:"not_when_silent"`
	Confirm       bool           `json:"confirm"`
	Values        map[string]any `json:"values"`
}

func seconds(d model.Duration) int64 { return int64(d.Std() / time.Second) }

// maxSeconds bounds a time the page sends, so the product with a second cannot overflow.
const maxSeconds = 366 * 24 * 3600

func duration(what string, s int64) (model.Duration, error) {
	if s < 0 || s > maxSeconds {
		return 0, fmt.Errorf("%s is not a time in seconds", what)
	}
	return model.Duration(time.Duration(s) * time.Second), nil
}

func areaJSON(a *model.Area) AreaJSON {
	out := AreaJSON{
		Key: a.Key, Name: a.Name,
		ExitDelay:  ExitDelayJSON{Perimeter: seconds(a.ExitDelay.Perimeter), Full: seconds(a.ExitDelay.Full)},
		EntryDelay: seconds(a.EntryDelay), AlarmDuration: seconds(a.AlarmDuration), LightDuration: seconds(a.LightDuration),
		AlarmsPerArming: a.AlarmsPerArming, Silent: a.Silent, UnreachableIsAlarm: a.UnreachableIsAlarm,
		RPCMayArm: a.RPCMayArm, ControlsMayBypass: a.ControlsMayBypass,
		Sensors: []SensorJSON{}, Outputs: []OutputJSON{}, Controls: []ControlJSON{},
	}
	for i := range a.Controls {
		c := &a.Controls[i]
		out.Controls = append(out.Controls, ControlJSON{Datapoint: c.Datapoint.String(), Name: c.Name, Action: string(c.Action)})
	}
	for i := range a.Sensors {
		s := &a.Sensors[i]
		j := SensorJSON{Datapoint: s.Datapoint.String(), Name: s.Name, Kind: string(s.Kind), Levels: []string{},
			EntryDelay: s.EntryDelay, Always: s.Always, MayBeOpen: s.MayBeOpen, Silent: s.Silent, Active: []any{}}
		for _, l := range s.Levels {
			j.Levels = append(j.Levels, string(l))
		}
		j.Active = append(j.Active, s.Active...)
		out.Sensors = append(out.Sensors, j)
	}
	for i := range a.Outputs {
		o := &a.Outputs[i]
		j := OutputJSON{Channel: o.Channel, Name: o.Name, Type: string(o.Type), On: []string{},
			NotWhenSilent: o.NotWhenSilent, Confirm: o.Confirm, Values: map[string]any{}}
		for _, k := range o.On {
			j.On = append(j.On, string(k))
		}
		for k, v := range o.Values {
			j.Values[k] = v
		}
		out.Outputs = append(out.Outputs, j)
	}
	return out
}

// toArea makes an area of what the page sent, under the key the address names. What it holds
// is held to the model by Area.Check afterwards; only the forms are read here.
func (j *AreaJSON) toArea(key string) (*model.Area, error) {
	a := &model.Area{Key: key, Name: j.Name, AlarmsPerArming: j.AlarmsPerArming, Silent: j.Silent,
		UnreachableIsAlarm: j.UnreachableIsAlarm, RPCMayArm: j.RPCMayArm, ControlsMayBypass: j.ControlsMayBypass}
	for _, t := range []struct {
		what string
		s    int64
		into *model.Duration
	}{
		{"exit_delay.perimeter", j.ExitDelay.Perimeter, &a.ExitDelay.Perimeter},
		{"exit_delay.full", j.ExitDelay.Full, &a.ExitDelay.Full},
		{"entry_delay", j.EntryDelay, &a.EntryDelay},
		{"alarm_duration", j.AlarmDuration, &a.AlarmDuration},
		{"light_duration", j.LightDuration, &a.LightDuration},
	} {
		d, err := duration(t.what, t.s)
		if err != nil {
			return nil, err
		}
		*t.into = d
	}
	for i, s := range j.Sensors {
		ref, err := model.ParseRef(s.Datapoint)
		if err != nil {
			return nil, fmt.Errorf("sensor %d: %v", i+1, err)
		}
		m := model.Sensor{Datapoint: ref, Name: s.Name, Kind: model.SensorKind(s.Kind), EntryDelay: s.EntryDelay,
			Always: s.Always, MayBeOpen: s.MayBeOpen, Silent: s.Silent}
		for _, l := range s.Levels {
			m.Levels = append(m.Levels, model.Level(l))
		}
		m.Active = append(m.Active, s.Active...)
		a.Sensors = append(a.Sensors, m)
	}
	for _, o := range j.Outputs {
		m := model.Output{Channel: o.Channel, Name: o.Name, Type: model.OutputType(o.Type), NotWhenSilent: o.NotWhenSilent, Confirm: o.Confirm}
		for _, k := range o.On {
			m.On = append(m.On, model.AlarmKind(k))
		}
		if len(o.Values) > 0 {
			m.Values = map[string]any{}
			for k, v := range o.Values {
				m.Values[k] = v
			}
		}
		a.Outputs = append(a.Outputs, m)
	}
	for i, c := range j.Controls {
		ref, err := model.ParseRef(c.Datapoint)
		if err != nil {
			return nil, fmt.Errorf("control device %d: %v", i+1, err)
		}
		a.Controls = append(a.Controls, model.Control{Datapoint: ref, Name: c.Name, Action: model.ControlAction(c.Action)})
	}
	return a, nil
}

// BlockerJSON is a sensor that keeps an area from arming, and why.
type BlockerJSON struct {
	Datapoint string `json:"datapoint"`
	Label     string `json:"label"`
	Reason    string `json:"reason"`
}

func blockersJSON(list []engine.Blocker) []BlockerJSON {
	out := []BlockerJSON{}
	for _, b := range list {
		out = append(out, BlockerJSON{Datapoint: b.Datapoint, Label: b.Label, Reason: string(b.Reason)})
	}
	return out
}

// ActivationJSON is one sensor that raised an alarm.
type ActivationJSON struct {
	Kind      string    `json:"kind"`
	Sensor    string    `json:"sensor"`
	Datapoint string    `json:"datapoint,omitempty"`
	At        time.Time `json:"at"`
	Silent    bool      `json:"silent,omitempty"`
}

// MemoryJSON is the alarm memory.
type MemoryJSON struct {
	First   ActivationJSON   `json:"first"`
	More    []ActivationJSON `json:"more"`
	Dropped int              `json:"dropped"`
}

func activationJSON(a engine.Activation) ActivationJSON {
	return ActivationJSON{Kind: string(a.Kind), Sensor: a.Sensor, Datapoint: a.Datapoint, At: a.At, Silent: a.Silent}
}

// SensorView is a sensor's live state.
type SensorView struct {
	Datapoint string `json:"datapoint"`
	Label     string `json:"label"`
	// SystemName is the name the system has for the sensor's channel or device ("" for none).
	SystemName  string     `json:"system_name,omitempty"`
	Kind        string     `json:"kind"`
	Known       bool       `json:"known"`
	Active      bool       `json:"active"`
	LastActive  *time.Time `json:"last_active,omitempty"`
	Tamper      bool       `json:"tamper"`
	Unreachable bool       `json:"unreachable"`
	LowBattery  bool       `json:"low_battery"`
	Bypassed    bool       `json:"bypassed"`
	Waiting     bool       `json:"waiting"`
}

// OutputView is an output's live state.
type OutputView struct {
	Channel     string `json:"channel"`
	Label       string `json:"label"`
	SystemName  string `json:"system_name,omitempty"`
	Type        string `json:"type"`
	Acoustic    bool   `json:"acoustic"`
	Optical     bool   `json:"optical"`
	Testing     bool   `json:"testing"`
	Failed      string `json:"failed,omitempty"`
	Unreachable bool   `json:"unreachable"`
	LowBattery  bool   `json:"low_battery"`
}

// ControlView is a control device's live state.
type ControlView struct {
	Datapoint   string     `json:"datapoint"`
	Label       string     `json:"label"`
	SystemName  string     `json:"system_name,omitempty"`
	Action      string     `json:"action"`
	LastPress   *time.Time `json:"last_press,omitempty"`
	Tamper      bool       `json:"tamper"`
	Unreachable bool       `json:"unreachable"`
	LowBattery  bool       `json:"low_battery"`
}

// AreaView is an area as the page shows it: its live state and its file.
type AreaView struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Status string `json:"status"`
	// Level is the armed level, "" while disarmed.
	Level string `json:"level"`
	// Deadline is when the running delay ends; Delay its whole length in seconds.
	Deadline *time.Time `json:"deadline,omitempty"`
	Delay    float64    `json:"delay"`
	// Blockers lists, per level, the sensors that keep the area from arming.
	Blockers       map[string][]BlockerJSON `json:"blockers"`
	Alarm          *MemoryJSON              `json:"alarm"`
	Sounding       bool                     `json:"sounding"`
	Lit            bool                     `json:"lit"`
	Silenced       bool                     `json:"silenced"`
	AlarmUntil     *time.Time               `json:"alarm_until,omitempty"`
	LightUntil     *time.Time               `json:"light_until,omitempty"`
	Sensors        []SensorView             `json:"sensors"`
	Outputs        []OutputView             `json:"outputs"`
	Controls       []ControlView            `json:"controls"`
	InterfacesDown []string                 `json:"interfaces_down"`
	StateLost      bool                     `json:"state_lost"`
	Unsaved        string                   `json:"unsaved,omitempty"`
	Config         AreaJSON                 `json:"config"`
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func areaView(v engine.View, cfg *model.Area, name func(channel string) string) AreaView {
	out := AreaView{
		Key: v.Key, Name: v.Name, Status: v.Status.String(), Level: string(v.Level),
		Deadline: timeOrNil(v.Deadline), Delay: v.Delay.Seconds(),
		Blockers: map[string][]BlockerJSON{}, Sounding: v.Sounding, Lit: v.Lit, Silenced: v.Silenced,
		AlarmUntil: timeOrNil(v.AlarmUntil), LightUntil: timeOrNil(v.LightUntil),
		Sensors: []SensorView{}, Outputs: []OutputView{}, Controls: []ControlView{}, InterfacesDown: append([]string{}, v.InterfacesDown...),
		StateLost: v.StateLost, Unsaved: v.Unsaved, Config: areaJSON(cfg),
	}
	for _, l := range model.Levels {
		out.Blockers[string(l)] = blockersJSON(v.Blockers[l])
	}
	if m := v.Alarm; m != nil {
		out.Alarm = &MemoryJSON{First: activationJSON(m.First), More: []ActivationJSON{}, Dropped: m.Dropped}
		for _, a := range m.More {
			out.Alarm.More = append(out.Alarm.More, activationJSON(a))
		}
	}
	for _, s := range v.Sensors {
		ref, _ := model.ParseRef(s.Datapoint)
		out.Sensors = append(out.Sensors, SensorView{Datapoint: s.Datapoint, Label: s.Label, SystemName: name(ref.Channel()), Kind: string(s.Kind),
			Known: s.Known, Active: s.Active, LastActive: timeOrNil(s.LastActive), Tamper: s.Tamper, Unreachable: s.Unreachable,
			LowBattery: s.LowBattery, Bypassed: s.Bypassed, Waiting: s.Waiting})
	}
	for _, o := range v.Outputs {
		out.Outputs = append(out.Outputs, OutputView{Channel: o.Channel, Label: o.Label, SystemName: name(o.Channel), Type: string(o.Type),
			Acoustic: o.Acoustic, Optical: o.Optical, Testing: o.Testing, Failed: o.Failed, Unreachable: o.Unreachable, LowBattery: o.LowBattery})
	}
	for _, c := range v.Controls {
		ref, _ := model.ParseRef(c.Datapoint)
		out.Controls = append(out.Controls, ControlView{Datapoint: c.Datapoint, Label: c.Label, SystemName: name(ref.Channel()), Action: string(c.Action),
			LastPress: timeOrNil(c.LastPress), Tamper: c.Tamper, Unreachable: c.Unreachable, LowBattery: c.LowBattery})
	}
	return out
}

// LogEntry is one line of the alarm log with its area.
type LogEntry struct {
	Area     string `json:"area"`
	AreaName string `json:"area_name"`
	engine.Entry
}

// newestFirst sorts log entries of several areas: by time, the newest first; entries of one
// area at the same time by their number.
func newestFirst(list []LogEntry) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if !a.Time.Equal(b.Time) {
			return a.Time.After(b.Time)
		}
		if a.Area == b.Area {
			return a.Seq > b.Seq
		}
		return a.Area < b.Area
	})
}
