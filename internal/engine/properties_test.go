package engine_test

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The properties: rules that hold after every step of every history, checked on random walks -
// long sequences of commands, sensor values, device reports, time and restarts, in every
// setting. The same walker is the fuzzer's target (FuzzWalk), which looks for a history that
// breaks a rule.

// moves are the walker's steps: the matrix's events and their opposites.
func moves() []act {
	out := acts()
	add := func(name string, do func(w *harness.World) error) { out = append(out, act{name, do}) }
	for _, dp := range []string{harness.Door, harness.Window, harness.Motion, harness.Tilt, harness.Smoke, harness.PanicKey, harness.SilentKey, harness.TamperLoop, harness.Safe} {
		dp := dp
		add("inactive "+dp, func(w *harness.World) error { w.Sensor(dp, false); return nil })
	}
	for _, c := range []engine.Condition{engine.CondTamper, engine.CondUnreachable, engine.CondLowBattery} {
		c := c
		add(fmt.Sprintf("window device: %s over", c), func(w *harness.World) error { w.Supervision(harness.WindowDevice, c, false); return nil })
	}
	add("interface up", func(w *harness.World) error { w.Engine.Interface("HmIP-RF", true); return nil })
	add("siren answers", func(w *harness.World) error { w.Engine.OutputResult(harness.Siren, nil); return nil })
	add("after 7s", func(w *harness.World) error { w.Advance(7 * time.Second); return nil })
	add("after 10min", func(w *harness.World) error { w.Advance(10 * time.Minute); return nil })
	add("a lost write, then a restart", func(w *harness.World) error {
		w.Store.DropState = true
		w.Sensor(harness.Window, true)
		w.Store.DropState = false
		w.Restart()
		w.Replay()
		return nil
	})
	return out
}

// seen is one step of a walk.
type seen struct {
	act           string
	area          *model.Area
	before, after engine.View
	onBefore      map[string]harness.On
	err           error
	cmds          []engine.Command
	w             *harness.World
	// seq is the log's number before the step; blocked is what kept each level from arming at
	// the moment a control device was pressed (after what the act did before the press).
	seq     uint64
	blocked map[model.Level][]engine.Blocker
}

// walk runs a history: the first byte picks the setting, every further one a move. after is
// called with every step; it answers what is wrong.
func walk(t testing.TB, history []byte, after func(s *seen) []string) {
	if len(history) == 0 {
		return
	}
	all := moves()
	w := house(t, settings[int(history[0])%len(settings)].change)
	var trail []string
	for _, b := range history[1:] {
		m := all[int(b)%len(all)]
		s := &seen{act: m.name, area: w.Areas[0], before: w.View(haus), onBefore: w.Out.Signals(), w: w}
		// (only a control device's step needs these two: reading the log at every step of every
		// walk takes most of the walks' time)
		if byControl(m.name) {
			if log := w.Log(haus); len(log) > 0 {
				s.seq = log[len(log)-1].Seq
			}
		}
		s.blocked = s.before.Blockers
		if byControl(m.name) && strings.Contains(m.name, "window open") && s.before.Mode == engine.ModeDisarmed {
			// the act opens the window, then gives the command: what blocks is asked in between
			w.Sensor(harness.Window, true)
			s.blocked = w.View(haus).Blockers
		}
		w.Out.Take()
		s.err = m.do(w)
		s.area = w.Areas[0]
		s.after = w.View(haus)
		s.cmds = w.Out.Take()
		trail = append(trail, m.name)
		if bad := after(s); len(bad) > 0 {
			t.Fatalf("after %s (setting %s):\n  before: %s\n  after:  %s\n  - %s",
				strings.Join(trail, " > "), settings[int(history[0])%len(settings)].name, brief(s.before), brief(s.after), strings.Join(bad, "\n  - "))
		}
	}
}

// histories makes n random histories of the given length.
func histories(seed int64, n, length int) [][]byte {
	r := rand.New(rand.NewSource(seed))
	out := make([][]byte, n)
	for i := range out {
		out[i] = make([]byte, length+1)
		r.Read(out[i])
	}
	return out
}

const walks, walkLength = 400, 80

// No siren without a time limit: every command that switches an output on carries one, never
// longer than the area's alarm and light durations; and left alone, everything is off by
// itself.
func noSirenWithoutATimeLimit(s *seen) (bad []string) {
	bad = append(bad, s.w.Out.Violations()...)
	for _, c := range s.cmds {
		switch {
		case c.Op == engine.OpSignal && c.Acoustic && c.For > s.area.AlarmDuration.Std():
			bad = append(bad, c.String()+": longer than the alarm duration")
		case c.Op == engine.OpSignal && c.For > s.area.LightDuration.Std():
			bad = append(bad, c.String()+": longer than the light duration")
		}
	}
	// what the engine reckons is what the outputs do
	on := s.w.Out.Signals()
	for _, o := range s.after.Outputs {
		if got := on[o.Channel]; got.Acoustic != o.Acoustic || got.Optical != o.Optical {
			bad = append(bad, fmt.Sprintf("%s: the engine says acoustic=%v optical=%v, the output does %+v", o.Channel, o.Acoustic, o.Optical, got))
		}
	}
	// a timer waits exactly when a deadline does: nothing runs on without an end
	_, waiting := deadline(s.after, s.area)
	if p := s.w.Clock.Pending(); (p == 1) != waiting || p > 1 {
		bad = append(bad, fmt.Sprintf("%d timers with a deadline waiting: %v", p, waiting))
	}
	return bad
}

func TestPropertyNoSirenWithoutATimeLimit(t *testing.T) {
	for _, h := range histories(1, walks, walkLength) {
		var w *harness.World
		walk(t, h, func(s *seen) []string { w = s.w; return noSirenWithoutATimeLimit(s) })
		// the history ends; nobody does anything: two hours on, all is quiet
		w.Advance(2 * time.Hour)
		if on := w.Out.Signals(); len(on) != 0 || w.Clock.Pending() != 0 {
			t.Fatalf("two hours after a history: on %v, %d timers", on, w.Clock.Pending())
		}
		if v := w.View(haus); v.Status == engine.StatusTriggered || v.Mode == engine.ModeExitDelay || v.Mode == engine.ModeEntryDelay {
			t.Fatalf("two hours after a history: %s", brief(v))
		}
	}
}

// Silence always works: in every state, silence by a person or a control device - and disarm,
// and the acknowledgement of an alarm - tells every output to stop, and none is on afterwards.
func silenceAlwaysWorks(s *seen) (bad []string) {
	if !(took2(s, engine.EvSilence) || took2(s, engine.EvDisarm) || (took2(s, engine.EvAcknowledge) && s.before.Alarm != nil)) {
		return nil
	}
	if strings.HasSuffix(s.act, "by rpc") && !s.area.RPCMayArm {
		return nil
	}
	if s.err != nil {
		bad = append(bad, "refused: "+s.err.Error())
	}
	st := stops(s.cmds)
	for _, o := range s.area.Outputs {
		if !st[o.Channel] {
			bad = append(bad, o.Channel+" was not told to stop")
		}
	}
	if on := s.w.Out.Signals(); len(on) != 0 {
		bad = append(bad, fmt.Sprintf("still on: %v", on))
	}
	if s.after.Sounding || s.after.Lit {
		bad = append(bad, "the area still says sounding or lit")
	}
	return bad
}

func took2(s *seen, k engine.EventKind) bool { return strings.HasPrefix(s.act, k.String()+" by") }

func TestPropertySilenceAlwaysWorks(t *testing.T) {
	for _, h := range histories(2, walks, walkLength) {
		var w *harness.World
		walk(t, h, func(s *seen) []string { w = s.w; return silenceAlwaysWorks(s) })
		// wherever the history ended: silence now
		must(t, w.Engine.Silence(haus, harness.User))
		if on := w.Out.Signals(); len(on) != 0 {
			t.Fatalf("on after the silence: %v", on)
		}
	}
}

// A restart in every state resumes it: the area is the same, the same outputs are on for the
// same time, and the kept state is unchanged but for the log's number.
func TestPropertyRestartResumes(t *testing.T) {
	for _, h := range histories(3, walks, walkLength) {
		walk(t, h, func(s *seen) (bad []string) {
			w := s.w
			if w.Store.DropState {
				return nil
			}
			kept := unnumbered(w.Store.State(haus)[0])
			on := untested(w.Out.Signals(), s.after)
			w.Restart()
			w.Replay()
			if again := w.View(haus); !sameArea(s.after, again) {
				bad = append(bad, "after a restart: "+brief(again))
			}
			if again := w.Out.Signals(); !reflect.DeepEqual(on, again) {
				bad = append(bad, fmt.Sprintf("after a restart the outputs: was %v, is %v", on, again))
			}
			if again := unnumbered(w.Store.State(haus)[0]); again != kept {
				bad = append(bad, "a restart changed the kept state:\n  was "+kept+"\n  is  "+again)
			}
			return bad
		})
	}
}

// Arming never succeeds with an open sensor that is not named: whatever blocks is bypassed
// and in the log, whatever waits is named, and what is watched has a value.
func neverArmedOverAnUnlistedOpenSensor(s *seen) (bad []string) {
	v := s.after
	if strings.HasPrefix(s.act, "arm ") && s.err == nil && s.before.Mode == engine.ModeDisarmed {
		for _, sv := range v.Sensors {
			cfg := s.area.Sensor(sv.Datapoint)
			if cfg.IsAlways() || !cfg.InLevel(v.Level) || cfg.MayBeOpen || cfg.Kind == model.KindMotion {
				continue
			}
			if (sv.Active || !sv.Known) && !sv.Bypassed {
				bad = append(bad, "armed over "+sv.Label+", which is not bypassed")
			}
		}
		if len(v.Bypassed) > 0 {
			log := s.w.Log(haus)
			found := false
			for i := len(log) - 1; i >= 0 && i >= len(log)-3; i-- {
				found = found || (log[i].Event == engine.LogBypassed && len(log[i].Sensors) == len(v.Bypassed))
			}
			if !found {
				bad = append(bad, "a bypass is not in the log")
			}
		}
	}
	if isArmed(v.Mode) {
		for _, sv := range v.Sensors {
			cfg := s.area.Sensor(sv.Datapoint)
			if cfg.IsAlways() || !cfg.InLevel(v.Level) || sv.Bypassed || sv.Waiting {
				continue
			}
			if !sv.Known {
				bad = append(bad, sv.Label+" is watched without a value")
			}
		}
	} else if v.Mode == engine.ModeDisarmed && (len(v.Bypassed) > 0 || len(v.Waiting) > 0) {
		bad = append(bad, "a disarmed area with sensors left out")
	}
	return bad
}

func TestPropertyNeverArmedOverAnUnlistedOpenSensor(t *testing.T) {
	for _, h := range histories(4, walks, walkLength) {
		walk(t, h, neverArmedOverAnUnlistedOpenSensor)
	}
}

// A lite-rpc client that is not allowed never changes the state: without the area's switch its
// arm, disarm, silence and acknowledge are refused, nothing is sent, the area and its outputs
// are as they were.
func rpcChangesNothingWithoutTheSwitch(s *seen) (bad []string) {
	if !plainRPC(s.act) || s.area.RPCMayArm {
		return nil
	}
	if !(strings.HasPrefix(s.act, "arm ") || took2(s, engine.EvSilence) || took2(s, engine.EvDisarm) || took2(s, engine.EvAcknowledge)) {
		return nil
	}
	if s.err != engine.ErrNotAllowed {
		bad = append(bad, fmt.Sprintf("not refused: %v", s.err))
	}
	if len(s.cmds) > 0 {
		bad = append(bad, fmt.Sprintf("sent %v", s.cmds))
	}
	if !sameArea(s.before, s.after) || !reflect.DeepEqual(s.onBefore, s.w.Out.Signals()) {
		bad = append(bad, "the area changed")
	}
	return bad
}

func TestPropertyRPCChangesNothingWithoutTheSwitch(t *testing.T) {
	hits := 0
	for _, h := range histories(5, walks, walkLength) {
		walk(t, h, func(s *seen) []string {
			if plainRPC(s.act) && !s.area.RPCMayArm && !strings.HasPrefix(s.act, "panic") && !strings.HasPrefix(s.act, "test") {
				hits++
			}
			return rpcChangesNothingWithoutTheSwitch(s)
		})
	}
	if hits < 1000 {
		t.Fatalf("only %d commands of a client that may not: the walks do not try the rule", hits)
	}
}

// A control device always works, whatever the area's switch for the lite-rpc interface says
// and whatever state the area is in: its disarm disarms and stops every output; its panic is an
// alarm in the memory; its arming is accepted whenever the area is disarmed and no sensor is in
// the way - and with sensors in the way exactly where the area lets control devices arm anyway,
// with those sensors bypassed. Nothing it does is refused for being a device.
func controlAlwaysWorks(s *seen) (bad []string) {
	if !byControl(s.act) {
		return nil
	}
	v := s.after
	log := s.w.Log(haus)
	var mine []engine.Entry
	for i := len(log) - 1; i >= 0 && log[i].Seq > s.seq; i-- {
		mine = append(mine, log[i])
	}
	refused := ""
	for _, e := range mine {
		if e.Repeated > 0 {
			// the count of earlier refusals, written before this press's own entries
			continue
		}
		if e.Event == engine.LogRefused {
			refused = e.Detail
		}
		if strings.Contains(e.Detail, "not allowed") {
			bad = append(bad, "a control device was refused as a source: "+e.Detail)
		}
	}
	switch {
	case strings.HasPrefix(s.act, "disarm by"):
		if refused != "" || v.Mode != engine.ModeDisarmed || v.Sounding || v.Lit {
			bad = append(bad, "the disarm left "+brief(v))
		}
		if on := s.w.Out.Signals(); len(on) != 0 {
			bad = append(bad, fmt.Sprintf("still on after the disarm: %v", on))
		}
	case strings.HasPrefix(s.act, "panic by"):
		if activations(v.Alarm) != activations(s.before.Alarm)+1 {
			bad = append(bad, "the panic is not in the alarm memory")
		}
	case strings.HasPrefix(s.act, "arm ") && s.before.Mode == engine.ModeDisarmed:
		level := model.LevelFull
		if strings.HasPrefix(s.act, "arm perimeter") {
			level = model.LevelPerimeter
		}
		// what was in the way just before the press (the act may open the window first)
		blocked := len(s.blocked[level]) > 0
		accepted := v.Mode != engine.ModeDisarmed && v.Level == level
		switch {
		case !blocked && !accepted:
			bad = append(bad, "nothing was in the way and the area is "+brief(v)+" ("+refused+")")
		case blocked && accepted != s.area.ControlsMayBypass:
			bad = append(bad, fmt.Sprintf("sensors were in the way, the area lets control devices arm anyway: %v, accepted: %v", s.area.ControlsMayBypass, accepted))
		case blocked && accepted && len(v.Bypassed) != len(s.blocked[level]):
			bad = append(bad, fmt.Sprintf("armed over %d sensors, bypassed %d", len(s.blocked[level]), len(v.Bypassed)))
		}
	}
	return bad
}

func TestPropertyAControlDeviceAlwaysWorks(t *testing.T) {
	hits := map[string]int{}
	for _, h := range histories(8, walks, walkLength) {
		walk(t, h, func(s *seen) []string {
			if byControl(s.act) {
				hits[strings.Fields(s.act)[0]]++
			}
			return controlAlwaysWorks(s)
		})
	}
	for _, k := range []string{"arm", "disarm", "panic"} {
		if hits[k] < 300 {
			t.Fatalf("only %d presses of a key that %ss: the walks do not try the rule", hits[k], k)
		}
	}
}

// The pre-alarm: it runs only while the area is armed at full protection; a siren never sounds
// for it - its sound comes only with an alarm, which an outdoor sensor raises only where the
// area escalates; and without escalation an outdoor sensor never grows the alarm memory.
func prealarmRules(s *seen) (bad []string) {
	v := s.after
	if p := v.Prealarm; p != nil && p.Running && (v.Level != model.LevelFull || (v.Mode != engine.ModeArmed && v.Mode != engine.ModeEntryDelay)) {
		bad = append(bad, "a pre-alarm runs in "+brief(v))
	}
	for _, o := range v.Outputs {
		if o.Type == model.OutputSiren && o.Acoustic && !o.Testing && !v.Sounding {
			bad = append(bad, o.Channel+": a siren sounds without an alarm")
		}
	}
	if !s.area.Prealarm.Escalate {
		for _, a := range outdoorActivations(s) {
			bad = append(bad, a.Datapoint+": an outdoor sensor raised an alarm without escalation")
		}
	}
	return bad
}

// outdoorActivations answers the activations the step added to the alarm memory that name an
// outdoor sensor.
func outdoorActivations(s *seen) (out []engine.Activation) {
	m := s.after.Alarm
	added := activations(m) - activations(s.before.Alarm)
	if m == nil || added <= 0 {
		return nil
	}
	all := append([]engine.Activation{m.First}, m.More...)
	for _, a := range all[max(0, len(all)-added):] {
		if a.Datapoint == harness.Garden || a.Datapoint == harness.Camera {
			out = append(out, a)
		}
	}
	return out
}

func TestPropertyPrealarm(t *testing.T) {
	ran, escalated := 0, 0
	for _, h := range histories(9, walks, walkLength) {
		walk(t, h, func(s *seen) []string {
			if p := s.after.Prealarm; p != nil && p.Running && (s.before.Prealarm == nil || !s.before.Prealarm.Running) {
				ran++
			}
			if len(outdoorActivations(s)) > 0 {
				escalated++
			}
			return prealarmRules(s)
		})
	}
	if ran < 100 || escalated < 5 {
		t.Fatalf("%d pre-alarms and %d escalations: the walks do not try the rule", ran, escalated)
	}
}

// everything holds a step to all the rules at once: the fuzzer's check.
func everything(s *seen) (bad []string) {
	bad = append(bad, noSirenWithoutATimeLimit(s)...)
	bad = append(bad, silenceAlwaysWorks(s)...)
	bad = append(bad, neverArmedOverAnUnlistedOpenSensor(s)...)
	bad = append(bad, rpcChangesNothingWithoutTheSwitch(s)...)
	bad = append(bad, controlAlwaysWorks(s)...)
	bad = append(bad, prealarmRules(s)...)
	v := s.after
	now := s.w.Clock.Now()
	if triggered := !v.AlarmUntil.IsZero() && now.Before(v.AlarmUntil); (v.Status == engine.StatusTriggered) != triggered {
		bad = append(bad, fmt.Sprintf("status %s with the alarm duration until %s", v.Status, stamp(v.AlarmUntil)))
	}
	if (v.Sounding || v.Lit || v.Silenced) && v.Alarm == nil {
		bad = append(bad, "an alarm runs without its memory")
	}
	if _, err := engine.DecodeState(s.w.Store.State(haus)[0]); err != nil {
		bad = append(bad, "the kept state does not read back: "+err.Error())
	}
	return bad
}

func TestPropertyAllRulesOnLongWalks(t *testing.T) {
	for _, h := range histories(6, 60, 600) {
		walk(t, h, everything)
	}
}

func FuzzWalk(f *testing.F) {
	for _, h := range histories(7, 8, 40) {
		f.Add(h)
	}
	f.Fuzz(func(t *testing.T, history []byte) {
		if len(history) > 400 {
			history = history[:400]
		}
		walk(t, history, everything)
	})
}
