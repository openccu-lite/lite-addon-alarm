package engine

import (
	"sort"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// View is an area as the page and the interface show it: a copy, safe to keep.
type View struct {
	Key    string
	Name   string
	Status Status
	Mode   Mode
	// Level is the armed level; empty while disarmed.
	Level model.Level
	// Deadline is when the running exit or entry delay ends, Delay its whole length.
	Deadline time.Time
	Delay    time.Duration
	// Blockers lists, per level, the sensors that keep the area from arming; none: ready.
	Blockers map[model.Level][]Blocker
	// Alarm is the alarm memory, nil when there is none.
	Alarm *Memory
	// Sounding and Lit say whether acoustic and optical outputs are on; Silenced that the
	// running alarm was silenced. AlarmUntil is when the alarm duration ends, LightUntil
	// when the lights go out.
	Sounding   bool
	Lit        bool
	Silenced   bool
	AlarmUntil time.Time
	LightUntil time.Time
	// TestUntil is when the test of an output that runs longest ends; zero when none runs.
	TestUntil time.Time
	// Prealarm is the pre-alarm that runs, or ran last since the arming; nil for none.
	Prealarm *PrealarmView
	// Bypassed and Waiting list the sensors left out, by datapoint.
	Bypassed []string
	Waiting  []string
	Sensors  []SensorView
	Outputs  []OutputView
	Controls []ControlView
	// InterfacesDown lists the interfaces of the area that are not connected.
	InterfacesDown []string
	// StateLost says the state that was kept could not be read at the start; Unsaved why the
	// state or the log could not be written last time.
	StateLost bool
	Unsaved   string
}

// SensorView is a sensor's live state.
type SensorView struct {
	Datapoint string
	Label     string
	Kind      model.SensorKind
	// Known says a value arrived since the start; Active that it counts as active.
	Known  bool
	Active bool
	// LastActive is when the sensor last became active (since the start).
	LastActive  time.Time
	Tamper      bool
	Unreachable bool
	LowBattery  bool
	Bypassed    bool
	Waiting     bool
	// ActiveSince and ActiveUntil are an outdoor sensor's, while the area is armed at full
	// protection: since when it has been active without a break, and - a webhook - until when
	// its last call holds it active.
	ActiveSince time.Time
	ActiveUntil time.Time
}

// OutputView is an output's live state.
type OutputView struct {
	Channel string
	Label   string
	Type    model.OutputType
	// Acoustic and Optical say what the output is doing by the engine's reckoning.
	Acoustic bool
	Optical  bool
	// Testing says the output is on because a person tests it from the page.
	Testing bool
	// Failed says why the last command for the output failed.
	Failed      string
	Unreachable bool
	LowBattery  bool
}

// PrealarmView is a pre-alarm as the page and the interface show it.
type PrealarmView struct {
	// Running: its outputs are on, until Until.
	Running bool
	Until   time.Time
	// Sensor is the outdoor sensor that raised it, At when.
	Sensor string
	At     time.Time
	// Quiet is until when no new pre-alarm starts: this one, and the cooldown after it.
	Quiet time.Time
}

// ControlView is a control device's live state.
type ControlView struct {
	Datapoint string
	Label     string
	Action    model.ControlAction
	// LastPress is when the control device was last pressed (since the start).
	LastPress   time.Time
	Tamper      bool
	Unreachable bool
	LowBattery  bool
}

func (m *machine) view(now time.Time) View {
	now = now.UTC().Round(0)
	m.now = now
	st := m.st.clone()
	v := View{
		Key: m.cfg.Key, Name: m.cfg.Name, Status: m.status(now), Mode: st.Mode, Level: st.Level,
		Deadline: st.Deadline, Alarm: st.Memory, Bypassed: st.Bypassed, Waiting: st.Waiting,
		Blockers:  map[model.Level][]Blocker{},
		StateLost: m.rt.lost, Unsaved: m.rt.unsavedState,
	}
	if v.Unsaved == "" {
		v.Unsaved = m.rt.unsavedLog
	}
	switch st.Mode {
	case ModeExitDelay:
		v.Delay = m.cfg.ExitDelay.For(st.Level).Std()
	case ModeEntryDelay:
		v.Delay = m.cfg.EntryDelay.Std()
	case ModeDisarmed, ModeArmed:
	}
	for _, l := range model.Levels {
		if b := m.blockers(l); len(b) > 0 {
			v.Blockers[l] = b
		}
	}
	if e := st.Episode; e != nil {
		v.Sounding, v.Lit, v.Silenced = e.Sounding, e.Lit, e.Silenced
		v.AlarmUntil, v.LightUntil = e.SoundUntil, e.LightUntil
	}
	if p := st.Pre; p != nil && !p.At.IsZero() {
		v.Prealarm = &PrealarmView{Running: p.Running, Until: p.Until, Sensor: p.Sensor, At: p.At, Quiet: p.Quiet}
	}
	for i := range m.cfg.Sensors {
		s := &m.cfg.Sensors[i]
		dp := s.Datapoint.String()
		dev := s.Datapoint.Device()
		sv := SensorView{
			Datapoint: dp, Label: s.Label(), Kind: s.Kind,
			Tamper: m.cond(dev, CondTamper), Unreachable: m.cond(dev, CondUnreachable), LowBattery: m.cond(dev, CondLowBattery),
			Bypassed: contains(st.Bypassed, dp), Waiting: contains(st.Waiting, dp),
		}
		if rt := m.rt.sensors[dp]; rt != nil {
			sv.Known, sv.Active, sv.LastActive = rt.known, rt.active, rt.last
		}
		if st.Pre != nil && s.Kind == model.KindOutdoor {
			sv.ActiveSince, sv.ActiveUntil = st.Pre.Seen[dp].Since, st.Pre.Seen[dp].Hold
		}
		if s.IsWebhook() {
			// a webhook is there without a value, and active while a call holds it so
			sv.Known = true
			sv.Active = now.Before(sv.ActiveUntil)
		}
		v.Sensors = append(v.Sensors, sv)
	}
	doing := m.desired()
	for i := range m.cfg.Outputs {
		o := &m.cfg.Outputs[i]
		dev := model.DeviceOf(o.Channel)
		d := doing[o.Channel]
		_, testing := m.rt.tests[o.Channel]
		v.Outputs = append(v.Outputs, OutputView{
			Channel: o.Channel, Label: o.Label(), Type: o.Type, Acoustic: d.acoustic, Optical: d.optical, Testing: testing && m.st.Episode == nil,
			Failed: m.rt.failed[o.Channel], Unreachable: m.cond(dev, CondUnreachable), LowBattery: m.cond(dev, CondLowBattery),
		})
	}
	for i := range m.cfg.Controls {
		c := &m.cfg.Controls[i]
		dp, dev := c.Datapoint.String(), c.Datapoint.Device()
		v.Controls = append(v.Controls, ControlView{
			Datapoint: dp, Label: c.Label(), Action: c.Action, LastPress: m.rt.presses[dp],
			Tamper: m.cond(dev, CondTamper), Unreachable: m.cond(dev, CondUnreachable), LowBattery: m.cond(dev, CondLowBattery),
		})
	}
	for _, until := range m.rt.tests {
		if until.After(v.TestUntil) {
			v.TestUntil = until
		}
	}
	for name := range m.rt.down {
		v.InterfacesDown = append(v.InterfacesDown, name)
	}
	sort.Strings(v.InterfacesDown)
	return v
}
