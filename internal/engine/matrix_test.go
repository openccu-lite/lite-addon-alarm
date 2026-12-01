package engine_test

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

var update = flag.Bool("update", false, "write testdata/matrix.golden anew")

// The matrix: every state an area can be in, against every event, in every setting that
// changes what an event does. A state is a mode with an alarm overlay; each is reached the way
// a house reaches it, by commands, sensors and time.

type step struct {
	name string
	do   func(w *harness.World)
}

type act struct {
	name string
	do   func(w *harness.World) error
}

type setting struct {
	name   string
	change func(a *model.Area)
}

var settings = []setting{
	{"default", func(*model.Area) {}},
	{"rpc-may-arm", func(a *model.Area) { a.RPCMayArm = true }},
	{"silent", func(a *model.Area) { a.Silent = true }},
	{"unreachable-is-alarm", func(a *model.Area) { a.UnreachableIsAlarm = true }},
	{"one-alarm", func(a *model.Area) { a.AlarmsPerArming = 1 }},
	{"controls-may-bypass", func(a *model.Area) { a.ControlsMayBypass = true }},
	{"no-delays", func(a *model.Area) { a.ExitDelay.Full, a.EntryDelay = 0, 0 }},
	{"short-light", func(a *model.Area) { a.LightDuration = a.AlarmDuration }},
	// the pre-alarm becomes an alarm: a second outdoor sensor within two minutes, or one that
	// stays active for three
	{"prealarm-escalate", func(a *model.Area) { a.Prealarm.Escalate = true }},
	// ... by a second sensor only; and no cooldown after a pre-alarm
	{"prealarm-two-sensors", func(a *model.Area) { a.Prealarm.Escalate, a.Prealarm.Sustain, a.Prealarm.Cooldown = true, 0, 0 }},
	// the MP3 player plays at a pre-alarm too (no longer than the alarm duration)
	{"prealarm-player", func(a *model.Area) { a.Prealarm.Duration = a.AlarmDuration; a.Output(harness.Player).Prealarm = true }},
}

// pulse is a sensor that becomes active and inactive again: the safe's door opened and closed.
func pulse(w *harness.World, dp string, value any) {
	w.Sensor(dp, value)
	w.Sensor(dp, false)
}

var overlays = []step{
	{"quiet", func(*harness.World) {}},
	{"alarm", func(w *harness.World) { pulse(w, harness.Safe, true) }},
	{"smoke", func(w *harness.World) { pulse(w, harness.Smoke, 1) }},
	{"silenced", func(w *harness.World) { pulse(w, harness.Safe, true); _ = w.Engine.Silence(haus, harness.User) }},
	{"lights", func(w *harness.World) { pulse(w, harness.Safe, true); w.Advance(180 * time.Second) }},
	{"memory", func(w *harness.World) { pulse(w, harness.Safe, true); w.Advance(61 * time.Minute) }},
	{"silent-panic", func(w *harness.World) { pulse(w, harness.SilentKey, true) }},
}

var modes = []step{
	{"disarmed", func(*harness.World) {}},
	{"exit-delay", func(w *harness.World) { _ = w.Engine.Arm(haus, model.LevelFull, false, harness.User) }},
	{"perimeter", func(w *harness.World) { _ = w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User) }},
	{"full", func(w *harness.World) {
		_ = w.Engine.Arm(haus, model.LevelFull, false, harness.User)
		w.Advance(30 * time.Second)
	}},
	{"entry-delay-perimeter", func(w *harness.World) {
		_ = w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User)
		w.Sensor(harness.Door, true)
	}},
	{"entry-delay-full", func(w *harness.World) {
		_ = w.Engine.Arm(haus, model.LevelFull, false, harness.User)
		w.Advance(30 * time.Second)
		w.Sensor(harness.Door, true)
	}},
	// armed at full protection for long enough that the outdoor sensors count ("full" above
	// is armed this moment: whoever armed it is still on the way out)
	{"full-watching", func(w *harness.World) {
		_ = w.Engine.Arm(haus, model.LevelFull, false, harness.User)
		w.Advance(30*time.Second + engine.PrealarmGrace)
	}},
	// ... and the camera has just called: a pre-alarm runs
	{"full-prealarm", func(w *harness.World) {
		_ = w.Engine.Arm(haus, model.LevelFull, false, harness.User)
		w.Advance(30*time.Second + engine.PrealarmGrace)
		w.Hook(harness.Camera)
	}},
}

// deadline answers the area's next deadline by its view and its file: the delays, the alarm's
// two times, a test, and the pre-alarm's - its outputs' time, a webhook's hold, and the time an
// outdoor sensor must stay active to become an alarm.
func deadline(v engine.View, a *model.Area) (time.Time, bool) {
	type due struct {
		at time.Time
		on bool
	}
	list := []due{
		{v.Deadline, v.Mode == engine.ModeExitDelay || v.Mode == engine.ModeEntryDelay},
		{v.AlarmUntil, v.Sounding || v.Silenced},
		{v.LightUntil, v.Lit},
		{v.TestUntil, !v.TestUntil.IsZero()},
	}
	if p := v.Prealarm; p != nil {
		list = append(list, due{p.Until, p.Running})
	}
	for _, s := range v.Sensors {
		list = append(list, due{s.ActiveUntil, !s.ActiveUntil.IsZero()},
			due{s.ActiveSince.Add(a.Prealarm.Sustain.Std()), a.Prealarm.Escalate && a.Prealarm.Sustain > 0 && !s.ActiveSince.IsZero()})
	}
	var t time.Time
	for _, c := range list {
		if c.on && (t.IsZero() || c.at.Before(t)) {
			t = c.at
		}
	}
	return t, !t.IsZero()
}

func sources() []engine.Source { return []engine.Source{harness.User, harness.Device, harness.RPC} }

func acts() []act {
	var out []act
	add := func(name string, do func(w *harness.World) error) { out = append(out, act{name, do}) }
	for _, src := range sources() {
		src := src
		for _, l := range model.Levels {
			l := l
			add(fmt.Sprintf("arm %s by %s", l, src.Kind), func(w *harness.World) error { return w.Engine.Arm(haus, l, false, src) })
		}
		add(fmt.Sprintf("arm full with the window open by %s", src.Kind), func(w *harness.World) error {
			w.Sensor(harness.Window, true)
			return w.Engine.Arm(haus, model.LevelFull, false, src)
		})
		add(fmt.Sprintf("arm full anyway with the window open by %s", src.Kind), func(w *harness.World) error {
			w.Sensor(harness.Window, true)
			return w.Engine.Arm(haus, model.LevelFull, true, src)
		})
		add(fmt.Sprintf("disarm by %s", src.Kind), func(w *harness.World) error { return w.Engine.Disarm(haus, src) })
		add(fmt.Sprintf("silence by %s", src.Kind), func(w *harness.World) error { return w.Engine.Silence(haus, src) })
		add(fmt.Sprintf("acknowledge by %s", src.Kind), func(w *harness.World) error { return w.Engine.Acknowledge(haus, src) })
		add(fmt.Sprintf("panic by %s", src.Kind), func(w *harness.World) error { return w.Engine.Panic(haus, src) })
		add(fmt.Sprintf("test the siren by %s", src.Kind), func(w *harness.World) error { return w.Engine.Test(haus, harness.Siren, src) })
	}
	// the control devices: what a press of each key does, by the area's file. The acts are named
	// like the commands - "disarm by the key" - so every rule about a command holds them too.
	for _, k := range []struct{ name, dp string }{
		{"arm full by the key", harness.KeyFull}, {"arm perimeter by the key", harness.KeyPerimeter},
		{"disarm by the key", harness.KeyDisarm}, {"panic by the key", harness.KeyPanic},
		{"arm full by the keypad", harness.PadLock}, {"disarm by the keypad", harness.PadUnlock},
	} {
		k := k
		add(k.name, func(w *harness.World) error { w.Press(k.dp); return nil })
	}
	add("arm full with the window open by the key", func(w *harness.World) error {
		w.Sensor(harness.Window, true)
		w.Press(harness.KeyFull)
		return nil
	})
	for _, c := range []engine.Condition{engine.CondTamper, engine.CondUnreachable, engine.CondLowBattery} {
		c := c
		add(fmt.Sprintf("keypad device: %s", c), func(w *harness.World) error { w.Supervision(harness.PadDevice, c, true); return nil })
	}
	for _, s := range []struct {
		name, dp string
		value    any
	}{
		{"door (entry delay)", harness.Door, true}, {"window", harness.Window, true}, {"motion", harness.Motion, true},
		{"window that may be open", harness.Tilt, true}, {"smoke", harness.Smoke, 3}, {"panic key", harness.PanicKey, true},
		{"silent panic key", harness.SilentKey, true}, {"tamper loop", harness.TamperLoop, true}, {"safe (always)", harness.Safe, true},
	} {
		s := s
		add(s.name+" active", func(w *harness.World) error { w.Sensor(s.dp, s.value); return nil })
	}
	add("door closes", func(w *harness.World) error { w.Sensor(harness.Door, false); return nil })
	// the outdoor sensors: the motion detector in the garden, the camera's webhook, one after
	// the other, and a camera that goes on calling
	add("garden motion", func(w *harness.World) error { w.Sensor(harness.Garden, true); return nil })
	add("garden motion over", func(w *harness.World) error { w.Sensor(harness.Garden, false); return nil })
	add("camera calls", func(w *harness.World) error { w.Hook(harness.Camera); return nil })
	add("camera calls, then garden motion", func(w *harness.World) error {
		w.Hook(harness.Camera)
		w.Advance(10 * time.Second)
		w.Sensor(harness.Garden, true)
		return nil
	})
	add("camera calls for four minutes", func(w *harness.World) error {
		for i := 0; i < 8; i++ {
			w.Hook(harness.Camera)
			w.Advance(30 * time.Second)
		}
		return nil
	})
	for _, c := range []engine.Condition{engine.CondTamper, engine.CondUnreachable, engine.CondLowBattery} {
		c := c
		add(fmt.Sprintf("window device: %s", c), func(w *harness.World) error { w.Supervision(harness.WindowDevice, c, true); return nil })
	}
	add("siren device: unreachable", func(w *harness.World) error {
		w.Supervision(harness.SirenDevice, engine.CondUnreachable, true)
		return nil
	})
	add("interface down", func(w *harness.World) error { w.Engine.Interface("HmIP-RF", false); return nil })
	add("siren command failed", func(w *harness.World) error {
		w.Engine.OutputResult(harness.Siren, errors.New("no answer"))
		return nil
	})
	for _, d := range []time.Duration{time.Second, 30 * time.Second, 180 * time.Second, time.Hour} {
		d := d
		add("after "+model.Duration(d).String(), func(w *harness.World) error { w.Advance(d); return nil })
	}
	add("just before the next deadline", func(w *harness.World) error {
		if at, ok := deadline(w.View(haus), w.Areas[0]); ok {
			w.Advance(at.Sub(w.Clock.Now()) - time.Nanosecond)
		}
		return nil
	})
	add("at the next deadline", func(w *harness.World) error {
		if at, ok := deadline(w.View(haus), w.Areas[0]); ok {
			w.Advance(at.Sub(w.Clock.Now()))
		}
		return nil
	})
	add("restart", func(w *harness.World) error { w.Restart(); w.Replay(); return nil })
	add("restart after an hour", func(w *harness.World) error {
		w.Engine.Close()
		w.Clock.Set(w.Clock.Now().Add(time.Hour))
		w.Restart()
		w.Replay()
		return nil
	})
	add("the siren leaves the file", func(w *harness.World) error {
		a := w.Areas[0].Clone()
		if a.Output(harness.Siren) == nil {
			return nil
		}
		a.Outputs = a.Outputs[1:]
		w.Areas[0] = a
		return w.Engine.Put(a, harness.User)
	})
	return out
}

// cell is one field of the matrix: what was, what happened, what is.
type cell struct {
	setting, mode, overlay, act string
	area                        *model.Area
	before, after               engine.View
	onBefore                    map[string]harness.On
	err                         error
	cmds                        []engine.Command
	log                         []engine.Entry
	w                           *harness.World
}

func (c *cell) name() string { return c.setting + " | " + c.mode + " + " + c.overlay + " | " + c.act }

func run(t testing.TB, s setting, m, o step, a act) *cell {
	w := house(t, s.change)
	o.do(w)
	m.do(w)
	w.Out.Take()
	c := &cell{setting: s.name, mode: m.name, overlay: o.name, act: a.name, area: w.Areas[0], w: w}
	c.before = w.View(haus)
	c.onBefore = w.Out.Signals()
	n := len(w.Log(haus))
	c.err = a.do(w)
	c.after = w.View(haus)
	c.cmds = w.Out.Take()
	c.log = w.Log(haus)[n:]
	return c
}

// line is the cell as the golden file has it.
func (c *cell) line() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s + %s | %s => %s", c.mode, c.overlay, c.act, c.after.Status)
	if c.after.Mode != engine.ModeDisarmed {
		fmt.Fprintf(&b, " (%s %s)", c.after.Mode, c.after.Level)
	}
	if c.err != nil {
		fmt.Fprintf(&b, "; refused: %v", c.err)
	}
	if m := c.after.Alarm; m != nil {
		fmt.Fprintf(&b, "; memory %s %q +%d", m.First.Kind, m.First.Sensor, len(m.More))
	}
	if p := c.after.Prealarm; p != nil && p.Running {
		fmt.Fprintf(&b, "; pre-alarm %q", p.Sensor)
	}
	if len(c.after.Bypassed) > 0 {
		fmt.Fprintf(&b, "; bypassed %d", len(c.after.Bypassed))
	}
	if len(c.after.Waiting) > 0 {
		fmt.Fprintf(&b, "; waiting %d", len(c.after.Waiting))
	}
	var evs []string
	for _, e := range c.log {
		evs = append(evs, string(e.Event))
	}
	if len(evs) > 0 {
		fmt.Fprintf(&b, "; log %s", strings.Join(evs, " "))
	}
	short := strings.NewReplacer(harness.Siren, "siren", harness.Lamp, "lamp", harness.Relay, "relay", harness.Strobe, "strobe", harness.Player, "player")
	var cmds []string
	for _, x := range c.cmds {
		cmds = append(cmds, short.Replace(x.String()))
	}
	if len(cmds) > 0 {
		fmt.Fprintf(&b, "; out %s", strings.Join(cmds, ", "))
	}
	return b.String()
}

// --- what holds in every cell ---

func isArmed(m engine.Mode) bool { return m == engine.ModeArmed || m == engine.ModeEntryDelay }

// took says the cell's act is this command and was not refused. A press of a control device
// answers nothing: it took the command unless the log says it was refused.
func took(c *cell, k engine.EventKind) bool {
	return strings.HasPrefix(c.act, k.String()+" by") && c.err == nil && !(byControl(c.act) && loggedAny(c.log, engine.LogRefused))
}

// outdoorAct says an act is one of the outdoor sensors' alone.
func outdoorAct(act string) bool {
	return strings.HasPrefix(act, "garden motion") || strings.HasPrefix(act, "camera calls")
}

// byControl says an act is a press of a control device.
func byControl(act string) bool {
	return strings.HasSuffix(act, "by the key") || strings.HasSuffix(act, "by the keypad")
}

// plainRPC says an act is one command of a lite-rpc client and nothing before it (not the
// ones that open the window first).
func plainRPC(act string) bool {
	return strings.HasSuffix(act, "by rpc") && !strings.Contains(act, "window open")
}

func stops(cmds []engine.Command) map[string]bool {
	out := map[string]bool{}
	for _, x := range cmds {
		if x.Op == engine.OpStop {
			out[x.Channel] = true
		}
	}
	return out
}

// check holds a cell to the rules that hold everywhere.
func check(c *cell) []string {
	var bad []string
	fail := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	w, v := c.w, c.after

	// 1. no output is switched on without a time limit, and none beyond the area's times
	for _, msg := range w.Out.Violations() {
		fail("output rule: %s", msg)
	}
	for _, x := range c.cmds {
		if x.Op != engine.OpSignal {
			continue
		}
		if x.Acoustic && x.For > c.area.AlarmDuration.Std() {
			fail("%s sounds longer than the alarm duration", x)
		}
		if x.For > c.area.LightDuration.Std() {
			fail("%s is on longer than the light duration", x)
		}
	}

	// 2. disarm, silence and acknowledge by a source that may: every output is told to stop,
	// and none is on afterwards
	disarmed, silenced, acked := took(c, engine.EvDisarm), took(c, engine.EvSilence), took(c, engine.EvAcknowledge)
	if disarmed || silenced || (acked && (c.before.Alarm != nil)) {
		st := stops(c.cmds)
		for _, o := range c.area.Outputs {
			if !st[o.Channel] {
				fail("%s was not told to stop", o.Channel)
			}
		}
		if on := w.Out.Signals(); len(on) > 0 {
			fail("still on: %v", on)
		}
		if v.Sounding || v.Lit {
			fail("the view still says sounding or lit")
		}
	}
	if disarmed && (v.Mode != engine.ModeDisarmed || v.Level != "" || len(v.Bypassed) > 0 || len(v.Waiting) > 0) {
		fail("a disarm left the area %s", v.Mode)
	}
	if acked && v.Alarm != nil {
		fail("an acknowledgement left the alarm memory")
	}

	// 3. a client of the lite-rpc interface changes nothing without the switch: it neither arms
	// nor takes an alarm away
	if plainRPC(c.act) && !c.area.RPCMayArm {
		for _, k := range []engine.EventKind{engine.EvArm, engine.EvDisarm, engine.EvSilence, engine.EvAcknowledge} {
			if !strings.HasPrefix(c.act, k.String()+" ") {
				continue
			}
			if c.err != engine.ErrNotAllowed {
				fail("the interface was not refused: %v", c.err)
			}
			if len(c.cmds) > 0 {
				fail("a refused command sent %v", c.cmds)
			}
			if !sameArea(c.before, v) || !reflect.DeepEqual(c.onBefore, w.Out.Signals()) {
				fail("a refused command changed the area")
			}
			if len(c.log) != 1 || c.log[0].Event != engine.LogRefused {
				fail("a refused command is not in the log")
			}
		}
	}

	// 3a. a control device always works: its disarm disarms in every state and every setting,
	// its panic is an alarm, and its arming is accepted whenever the area is disarmed and
	// nothing is in the way (or the area lets control devices arm anyway)
	if byControl(c.act) {
		refused := loggedAny(c.log, engine.LogRefused)
		switch {
		case strings.HasPrefix(c.act, "disarm by"):
			if refused || v.Mode != engine.ModeDisarmed {
				fail("a control device's disarm left the area %s", v.Mode)
			}
		case strings.HasPrefix(c.act, "arm ") && c.before.Mode == engine.ModeDisarmed:
			level := model.LevelFull
			if strings.HasPrefix(c.act, "arm perimeter") {
				level = model.LevelPerimeter
			}
			open := strings.Contains(c.act, "window open") || len(c.before.Blockers[level]) > 0
			if accepted := v.Mode != engine.ModeDisarmed && v.Level == level; accepted != (!open || c.area.ControlsMayBypass) || accepted == refused {
				fail("a control device's arming: accepted=%v refused=%v with open=%v", accepted, refused, open)
			}
		}
		for _, e := range c.log {
			if e.Source != "" && !strings.HasPrefix(e.Source, "device:") {
				fail("a control device's command is logged as %q", e.Source)
			}
		}
	}

	// 3b. the pre-alarm: one runs only in an area that is armed at full protection; what is on
	// without an alarm is on for the pre-alarm (or a test) and says so in the area's file - and
	// nothing sounds for it but a switch or a player; and the outdoor sensors alone never raise an alarm unless the
	// area says they may
	if p := v.Prealarm; p != nil && p.Running {
		if !isArmed(v.Mode) || v.Level != model.LevelFull {
			fail("a pre-alarm runs in an area that is %s %s", v.Mode, v.Level)
		}
		if p.Until.Sub(w.Clock.Now()) > c.area.PrealarmTime().Std() || p.Sensor == "" {
			fail("a pre-alarm without its sensor, or for longer than the area says: %+v", p)
		}
	}
	if !v.Sounding && !v.Lit {
		for _, o := range v.Outputs {
			if !o.Acoustic && !o.Optical || o.Testing {
				continue
			}
			cfg := c.area.Output(o.Channel)
			if v.Prealarm == nil || !v.Prealarm.Running || !cfg.Prealarm || (o.Acoustic && !cfg.Type.Acoustic()) {
				fail("%s is on (acoustic=%v optical=%v) without an alarm and without a pre-alarm that is its", o.Channel, o.Acoustic, o.Optical)
			}
		}
	}
	if _, _, stated := expectAlarm(c); outdoorAct(c.act) && stated && !c.area.Prealarm.Escalate && activations(v.Alarm) != activations(c.before.Alarm) {
		fail("an outdoor sensor raised an alarm in an area that does not say so")
	}

	// 4. an area never arms with a sensor that is open and not named: whatever is not in order
	// when the arming is accepted is bypassed, and whatever is not in order while armed and is
	// neither bypassed nor waiting has been counted
	if strings.HasPrefix(c.act, "arm ") && c.err == nil && c.before.Mode == engine.ModeDisarmed && v.Mode != engine.ModeDisarmed {
		level := v.Level
		for _, b := range c.before.Blockers[level] {
			if !has(v.Bypassed, b.Datapoint) {
				fail("armed over %s, which is not bypassed", b.Label)
			}
		}
		for _, b := range blockersNow(c, level) {
			if !has(v.Bypassed, b.Datapoint) {
				fail("armed over %s, which is not bypassed", b.Label)
			}
		}
		if len(v.Bypassed) > 0 && !logged(c.log, engine.LogBypassed, len(v.Bypassed)) {
			fail("a bypass is not in the log")
		}
	}
	if !isArmed(c.before.Mode) && isArmed(v.Mode) && len(v.Waiting) > 0 && !logged(c.log, engine.LogWaiting, len(v.Waiting)) {
		fail("sensors wait without the log naming them")
	}
	if isArmed(v.Mode) {
		for _, s := range v.Sensors {
			cfg := c.area.Sensor(s.Datapoint)
			if cfg == nil || cfg.IsAlways() || !cfg.InLevel(v.Level) || s.Bypassed || s.Waiting {
				continue
			}
			if !s.Known {
				fail("%s is watched without a value", s.Label)
			}
		}
	}
	if !isArmed(v.Mode) && v.Mode != engine.ModeExitDelay && (len(v.Bypassed) > 0 || len(v.Waiting) > 0) {
		fail("a disarmed area with sensors left out")
	}

	// 5. the status is the mode, or the alarm while its duration runs
	now := w.Clock.Now()
	triggered := !v.AlarmUntil.IsZero() && now.Before(v.AlarmUntil)
	if (v.Status == engine.StatusTriggered) != triggered {
		fail("status %s with the alarm duration until %s at %s", v.Status, v.AlarmUntil, now)
	}
	if (v.Sounding || v.Lit || v.Silenced) && v.Alarm == nil {
		fail("an alarm runs without its memory")
	}
	if v.Sounding && !triggered {
		fail("sounding after the alarm duration")
	}

	// 6. what the engine reckons is on is on, and nothing else
	on := w.Out.Signals()
	for _, o := range v.Outputs {
		if got := on[o.Channel]; got.Acoustic != o.Acoustic || got.Optical != o.Optical {
			fail("%s: the engine says acoustic=%v optical=%v, the output does %+v", o.Channel, o.Acoustic, o.Optical, got)
		}
	}

	// 7. the log counts on, and its entries carry the status
	for i, e := range c.log {
		if i > 0 && e.Seq != c.log[i-1].Seq+1 {
			fail("the log skips from %d to %d", c.log[i-1].Seq, e.Seq)
		}
		if e.Status == "" || e.Time.IsZero() {
			fail("a log entry without status or time: %+v", e)
		}
	}
	if c.before.Mode != v.Mode && len(c.log) == 0 {
		fail("the mode changed from %s to %s without a log entry", c.before.Mode, v.Mode)
	}
	if c.before.Alarm == nil && v.Alarm != nil && !loggedAny(c.log, engine.LogAlarm, engine.LogNotSounded) {
		fail("an alarm without a log entry")
	}

	// 8. a timer waits exactly when a deadline does
	_, waiting := deadline(v, c.area)
	if p := w.Clock.Pending(); (p == 1) != waiting || p > 1 {
		fail("%d timers with a deadline waiting: %v", p, waiting)
	}

	// 9. what was kept is what is: the state file reads back, and a restart shows the same area
	// with the same outputs on for the same time
	kept := w.Store.State(haus)[0]
	if _, err := engine.DecodeState(kept); err != nil {
		fail("the kept state does not read back: %v", err)
	}
	on = untested(on, v)
	w.Restart()
	w.Replay()
	if again := w.View(haus); !sameArea(v, again) {
		fail("after a restart:\n  was %s\n  is  %s", brief(v), brief(again))
	}
	if again := w.Out.Signals(); !reflect.DeepEqual(on, again) {
		fail("after a restart the outputs: was %v, is %v", on, again)
	}
	if a, b := unnumbered(kept), unnumbered(w.Store.State(haus)[0]); a != b {
		fail("a restart changed the kept state:\n  was %s\n  is  %s", a, b)
	}
	for _, msg := range w.Out.Violations() {
		fail("output rule after the restart: %s", msg)
	}

	// 10. everything ends by itself: two hours on, with nobody doing anything, no delay runs
	// and no output is on
	w.Advance(2 * time.Hour)
	end := w.View(haus)
	if end.Mode == engine.ModeExitDelay || end.Mode == engine.ModeEntryDelay || end.Status == engine.StatusTriggered || end.Sounding || end.Lit {
		fail("two hours on: %s", brief(end))
	}
	if on := w.Out.Signals(); len(on) > 0 {
		fail("two hours on, still on: %v", on)
	}
	if p := w.Clock.Pending(); p != 0 {
		fail("two hours on, %d timers", p)
	}
	return bad
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func logged(log []engine.Entry, ev engine.LogEvent, sensors int) bool {
	for _, e := range log {
		if e.Event == ev && len(e.Sensors) == sensors {
			return true
		}
	}
	return false
}

func loggedAny(log []engine.Entry, evs ...engine.LogEvent) bool {
	for _, e := range log {
		for _, ev := range evs {
			if e.Event == ev {
				return true
			}
		}
	}
	return false
}

// blockersNow answers what blocks the level by the sensors' values after the act.
func blockersNow(c *cell, level model.Level) []engine.Blocker {
	var out []engine.Blocker
	for _, s := range c.after.Sensors {
		cfg := c.area.Sensor(s.Datapoint)
		if cfg.IsAlways() || !cfg.InLevel(level) || cfg.MayBeOpen || cfg.Kind == model.KindMotion {
			continue
		}
		if !s.Known || s.Active {
			out = append(out, engine.Blocker{Datapoint: s.Datapoint, Label: s.Label})
		}
	}
	return out
}

// sameArea compares what an area keeps across a restart.
func sameArea(a, b engine.View) bool { return brief(a) == brief(b) }

func brief(v engine.View) string {
	mem := "none"
	if v.Alarm != nil {
		mem = fmt.Sprintf("%s %q +%d", v.Alarm.First.Kind, v.Alarm.First.Sensor, len(v.Alarm.More))
	}
	var sensors []string
	for _, s := range v.Sensors {
		flags := ""
		for i, on := range []bool{s.Active, s.Tamper, s.Unreachable, s.Bypassed, s.Waiting} {
			if on {
				flags += string("atubw"[i])
			}
		}
		if flags != "" {
			sensors = append(sensors, s.Label+":"+flags)
		}
	}
	sort.Strings(sensors)
	pre := "none"
	if p := v.Prealarm; p != nil {
		pre = fmt.Sprintf("%q running=%v until=%s quiet=%s", p.Sensor, p.Running, stamp(p.Until), stamp(p.Quiet))
	}
	return fmt.Sprintf("%s %s %s deadline=%s memory=%s sounding=%v lit=%v silenced=%v until=%s/%s bypassed=%v waiting=%v sensors=%v pre=%s",
		v.Status, v.Mode, v.Level, stamp(v.Deadline), mem, v.Sounding, v.Lit, v.Silenced, stamp(v.AlarmUntil), stamp(v.LightUntil), v.Bypassed, v.Waiting, sensors, pre)
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Sub(harness.Start).String()
}

// --- what a cell is expected to become: the transition table, written a second time ---

// expectMode answers the mode and the level a cell must end in, by the table of the state
// machine's document: the commands, the sensors and the supervision; ok is false for the acts
// the table does not cover (time, restart, the file).
func expectMode(c *cell) (mode engine.Mode, level model.Level, ok bool) {
	b := c.before
	mode, level = b.Mode, b.Level
	a := c.area
	armed := isArmed(b.Mode)
	alarm := func() (engine.Mode, model.Level, bool) {
		if b.Mode == engine.ModeEntryDelay {
			return engine.ModeArmed, level, true
		}
		return mode, level, true
	}
	src := c.act[strings.LastIndex(c.act, " ")+1:]
	switch {
	case strings.HasPrefix(c.act, "disarm by"):
		if src == "rpc" && !a.RPCMayArm {
			return mode, level, true
		}
		return engine.ModeDisarmed, "", true
	case strings.HasPrefix(c.act, "silence by"), strings.HasPrefix(c.act, "acknowledge by"), strings.HasPrefix(c.act, "panic by"):
		return mode, level, true
	case strings.HasPrefix(c.act, "arm "):
		want := model.LevelFull
		if strings.HasPrefix(c.act, "arm perimeter") {
			want = model.LevelPerimeter
		}
		open := strings.Contains(c.act, "window open")
		if b.Mode != engine.ModeDisarmed {
			if open && armed && !windowLeftOut(b) {
				// the window opens first: an alarm in an armed area
				return alarm()
			}
			return mode, level, true
		}
		if src == "rpc" && !a.RPCMayArm {
			return mode, level, true
		}
		if open {
			// a press of a control device asks for "anyway" by itself; the area says whether it may
			control := src == "key" || src == "keypad"
			may := src == "user" || ((src == "device" || control) && a.ControlsMayBypass)
			if !(strings.Contains(c.act, "anyway") || control) || !may {
				return mode, level, true
			}
		}
		if a.ExitDelay.For(want) > 0 {
			return engine.ModeExitDelay, want, true
		}
		return engine.ModeArmed, want, true
	case c.act == "door (entry delay) active":
		// the door is open already in the entry delay: nothing new
		if b.Mode == engine.ModeArmed {
			if a.EntryDelay == 0 || (b.Status == engine.StatusTriggered && intrusionRuns(c)) {
				return mode, level, true
			}
			return engine.ModeEntryDelay, level, true
		}
		return mode, level, true
	case c.act == "window active", c.act == "window that may be open active", c.act == "tamper loop active":
		if armed {
			return alarm()
		}
		return mode, level, true
	case c.act == "motion active":
		if armed && level == model.LevelFull {
			return alarm()
		}
		return mode, level, true
	case c.act == "window device: tamper":
		if armed {
			return alarm()
		}
		return mode, level, true
	case c.act == "window device: unreachable":
		if armed && a.UnreachableIsAlarm {
			return alarm()
		}
		return mode, level, true
	case outdoorAct(c.act):
		// an outdoor sensor never changes the arming: at most it raises an alarm beside it.
		// (Four minutes of a camera's calls are four minutes: a delay that runs ends in them.)
		return mode, level, c.act != "camera calls for four minutes" || (b.Mode != engine.ModeExitDelay && b.Mode != engine.ModeEntryDelay)
	case strings.HasSuffix(c.act, " active"), c.act == "door closes", strings.HasPrefix(c.act, "window device:"),
		strings.HasPrefix(c.act, "keypad device:"), strings.HasPrefix(c.act, "siren"), c.act == "interface down":
		// smoke, the panic keys and the safe raise their alarm beside the mode
		return mode, level, true
	}
	return mode, level, false
}

func windowLeftOut(v engine.View) bool {
	return has(v.Bypassed, harness.Window) || has(v.Waiting, harness.Window)
}

// intrusionRuns says whether the running alarm of the cell's state is a burglar alarm.
func intrusionRuns(c *cell) bool { return c.overlay == "alarm" || c.overlay == "silenced" }

// expectAlarm answers whether the act must add to the alarm memory, and of which kind.
func expectAlarm(c *cell) (kind model.AlarmKind, added, ok bool) {
	b := c.before
	armed := isArmed(b.Mode)
	switch {
	case strings.HasPrefix(c.act, "panic by"):
		return model.AlarmPanic, true, true
	case c.act == "smoke active":
		return model.AlarmHazard, true, true
	case c.act == "panic key active", c.act == "silent panic key active":
		return model.AlarmPanic, true, true
	case c.act == "safe (always) active":
		return model.AlarmIntrusion, true, true
	case c.act == "window active", c.act == "window that may be open active":
		return model.AlarmIntrusion, armed, true
	case c.act == "motion active":
		return model.AlarmIntrusion, armed && b.Level == model.LevelFull, true
	case c.act == "tamper loop active", c.act == "window device: tamper":
		return model.AlarmTamper, armed, true
	case outdoorAct(c.act):
		// The outdoor sensors count once the area has been armed in full for a while, and are
		// an alarm only where the area says so: a second sensor within the window of another -
		// the garden's detector after the camera, which in "full-prealarm" has just called -,
		// or one that stays active for as long as the area takes - the camera that goes on
		// calling, the one activation there is of it.
		watching := c.mode == "full-watching" || c.mode == "full-prealarm"
		esc := c.area.Prealarm
		second := c.act == "camera calls, then garden motion" || (c.act == "garden motion" && c.mode == "full-prealarm")
		sustained := c.act == "camera calls for four minutes" && esc.Sustain > 0
		// (in four minutes an area that was armed this moment begins to watch, and a delay
		// that runs ends: what follows from those is the time's, and held by the other rules)
		ok := c.act != "camera calls for four minutes" || watching || b.Mode == engine.ModeDisarmed || c.mode == "perimeter"
		return model.AlarmIntrusion, watching && esc.Escalate && (second || sustained), ok
	case strings.HasPrefix(c.act, "keypad device:"):
		// a control device's conditions are logged and shown, and never an alarm
		return "", false, true
	case c.act == "window device: unreachable":
		return model.AlarmTamper, armed && c.area.UnreachableIsAlarm, true
	case c.act == "door (entry delay) active":
		// in the entry delay the door is open already; with no delay, or with the burglar alarm
		// running, it is an alarm at once
		at := !b.Sensors[0].Active && b.Mode == engine.ModeArmed && (c.area.EntryDelay == 0 || (b.Status == engine.StatusTriggered && intrusionRuns(c)))
		return model.AlarmIntrusion, at, true
	case strings.HasPrefix(c.act, "disarm by"), strings.HasPrefix(c.act, "silence by"), c.act == "door closes",
		c.act == "window device: low_battery", strings.HasPrefix(c.act, "siren"), c.act == "interface down":
		return "", false, true
	}
	return "", false, false
}

// untested leaves the outputs out that are on for a test from the page: a test is not kept
// across a restart - the stop every start sends ends it, and the restart must show them off.
func untested(on map[string]harness.On, v engine.View) map[string]harness.On {
	out := map[string]harness.On{}
	for ch, o := range on {
		out[ch] = o
	}
	for _, o := range v.Outputs {
		if o.Testing {
			delete(out, o.Channel)
		}
	}
	return out
}

func activations(m *engine.Memory) int {
	if m == nil {
		return 0
	}
	return 1 + len(m.More) + m.Dropped
}

func TestMatrix(t *testing.T) {
	all := acts()
	var golden bytes.Buffer
	cells, failures := 0, 0
	for _, s := range settings {
		for _, m := range modes {
			for _, o := range overlays {
				for _, a := range all {
					c := run(t, s, m, o, a)
					cells++
					if s.name == "default" {
						golden.WriteString(c.line())
						golden.WriteByte('\n')
					}
					// ... and what the outdoor sensors do where the area lets them raise an alarm
					if s.name == "prealarm-escalate" && outdoorAct(a.name) && strings.HasPrefix(m.name, "full-") {
						golden.WriteString("with prealarm.escalate: " + c.line())
						golden.WriteByte('\n')
					}
					var bad []string
					if mode, level, ok := expectMode(c); ok && (c.after.Mode != mode || c.after.Level != level) {
						bad = append(bad, fmt.Sprintf("the table says %s %s, the engine %s %s", mode, level, c.after.Mode, c.after.Level))
					}
					if kind, added, ok := expectAlarm(c); ok {
						n := activations(c.after.Alarm) - activations(c.before.Alarm)
						if strings.HasPrefix(c.act, "acknowledge") {
							n = 0
						}
						switch {
						case added && n != 1:
							bad = append(bad, fmt.Sprintf("the table says a %s alarm, the memory grew by %d", kind, n))
						case !added && n != 0:
							bad = append(bad, fmt.Sprintf("the table says no alarm, the memory grew by %d", n))
						case added && c.after.Alarm != nil:
							last := c.after.Alarm.First
							if l := len(c.after.Alarm.More); l > 0 {
								last = c.after.Alarm.More[l-1]
							}
							if last.Kind != kind {
								bad = append(bad, fmt.Sprintf("the table says a %s alarm, the memory a %s one", kind, last.Kind))
							}
						}
					}
					bad = append(bad, check(c)...)
					if len(bad) > 0 {
						failures++
						if failures <= 6 {
							t.Errorf("%s\n  before: %s\n  after:  %s\n  - %s", c.name(), brief(c.before), brief(c.after), strings.Join(bad, "\n  - "))
						}
					}
				}
			}
		}
	}
	t.Logf("%d cells: %d settings x %d modes x %d overlays x %d events", cells, len(settings), len(modes), len(overlays), len(all))
	if failures > 0 {
		t.Fatalf("%d of %d cells failed", failures, cells)
	}
	const file = "testdata/matrix.golden"
	if *update {
		must2(t, os.MkdirAll("testdata", 0o755))
		must2(t, os.WriteFile(file, golden.Bytes(), 0o644))
		return
	}
	old, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%v (run the test with -update to write it)", err)
	}
	if !bytes.Equal(old, golden.Bytes()) {
		oldLines, newLines := strings.Split(string(old), "\n"), strings.Split(golden.String(), "\n")
		shown := 0
		for i := 0; i < len(oldLines) && i < len(newLines) && shown < 10; i++ {
			if oldLines[i] != newLines[i] {
				t.Errorf("line %d\n  was %s\n  is  %s", i+1, oldLines[i], newLines[i])
				shown++
			}
		}
		t.Fatalf("the matrix of the default setting differs from %s (%d lines, now %d); if the change is meant, run the test with -update and read the diff", file, len(oldLines), len(newLines))
	}
}

func must2(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// unnumbered is a kept state without the log's sequence number, which a restart moves on.
func unnumbered(data []byte) string {
	st, err := engine.DecodeState(data)
	if err != nil {
		return err.Error()
	}
	st.Seq = 0
	return string(engine.EncodeState(st))
}
