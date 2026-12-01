package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// What only the package itself can reach: the answers to what cannot be.

func TestDefensiveAnswers(t *testing.T) {
	cfg := model.NewArea("k", "K")
	m := newMachine(cfg, State{Mode: Mode(9)})
	if m.status(t0) != StatusDisarmed {
		t.Error("the status of a mode that is none")
	}
	if err := (&State{Mode: Mode(9)}).check(); err == nil || !strings.Contains(err.Error(), "unknown mode 9") {
		t.Errorf("a mode that is none: %v", err)
	}
	if l := insert([]string{"a", "b"}, "a"); len(l) != 2 {
		t.Errorf("inserting what is there: %v", l)
	}
	if l := remove([]string{"a"}, "b"); len(l) != 1 {
		t.Errorf("removing what is not there: %v", l)
	}
	if l := remove([]string{"a", "b", "c"}, "b"); strings.Join(l, "") != "ac" {
		t.Errorf("removing from the middle: %v", l)
	}
	// a file change that is none changes nothing
	m = newMachine(cfg, State{})
	if res := m.apply(Event{Kind: EvConfig}, t0); len(res.log) != 0 || len(res.cmds) != 0 {
		t.Errorf("a file change without a file: %+v", res)
	}
	// an event of a kind that is none is nothing
	if res := m.apply(Event{Kind: EventKind(99)}, t0); res.err != nil || len(res.log) != 0 {
		t.Errorf("an event that is none: %+v", res)
	}
}

// deaf is a store that takes any bytes for a state.
type deaf struct{ data []byte }

func (d deaf) LoadState(string, func([]byte) bool) ([]byte, bool) { return d.data, false }
func (deaf) SaveState(string, []byte) error                       { return nil }
func (deaf) RemoveState(string) error                             { return nil }
func (deaf) AppendLog(string, [][]byte) error                     { return nil }
func (deaf) LoadLog(string) ([][]byte, error)                     { return nil, nil }

type mute struct{}

func (mute) Send(Command) {}

// A store that hands over bytes that are no state: the engine does not take them either.
func TestEngineChecksWhatTheStoreHandsOver(t *testing.T) {
	clk := clock.NewFakeClock(t0)
	e, err := New(clk, deaf{data: []byte("nonsense")}, mute{}, []*model.Area{model.NewArea("k", "K")})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := e.View("k"); !v.StateLost || v.Status != StatusDisarmed {
		t.Fatalf("%+v", v)
	}
	// a timer that was replaced, and one for an area that is gone, do nothing
	e.tick("k", 0, t0)
	e.tick("nobody", 1, t0)
	if v, _ := e.View("k"); v.Status != StatusDisarmed {
		t.Fatalf("%+v", v)
	}
}

// A deadline that is still due after its tick - which no state the machine can be in leads to -
// is not spun on: the next try is a second away.
func TestNoSpinOnADeadlineThatStays(t *testing.T) {
	clk := clock.NewFakeClock(t0)
	e, err := New(clk, deaf{}, mute{}, []*model.Area{model.NewArea("k", "K")})
	if err != nil {
		t.Fatal(err)
	}
	if respin(time.Time{}, t0) != 0 || respin(t0.Add(time.Nanosecond), t0) != 0 || respin(t0, t0) != time.Second || respin(t0.Add(-time.Hour), t0) != time.Second {
		t.Fatal("when to wait a second")
	}
	s := e.areas["k"]
	// an alarm that is lit with its lights' time over, frozen: the test's tick does not run
	// the machine, it only arms as the engine does after one
	s.m.st.Memory = &Memory{First: Activation{Kind: model.AlarmHazard, Sensor: "x", At: t0}}
	s.m.st.Episode = &Episode{Kinds: []EpisodeKind{{Kind: model.AlarmHazard}}, Lit: true, SoundUntil: t0, LightUntil: t0}
	e.mu.Lock()
	e.arm(s, time.Second)
	e.mu.Unlock()
	if clk.Pending() != 1 {
		t.Fatalf("%d timers", clk.Pending())
	}
	clk.Advance(999 * time.Millisecond)
	if s.m.st.Episode == nil {
		t.Fatal("the timer ran before its second")
	}
	clk.Advance(time.Millisecond)
	if s.m.st.Episode != nil || clk.Pending() != 0 {
		t.Fatalf("the tick did not end it: %+v", s.m.st.Episode)
	}
}

// A deadline of the area writes a count of refusals whose time came, and forgets a refusal that
// did not come again for its time - also when it writes nothing else.
func TestATickWritesADueCount(t *testing.T) {
	m := newMachine(model.NewArea("k", "K"), State{})
	rpc := func(name string) Event {
		return Event{Kind: EvArm, Level: model.LevelFull, Source: Source{Kind: SourceRPC, Name: name}}
	}
	m.apply(rpc("a"), t0)
	m.apply(rpc("a"), t0.Add(time.Second))
	m.apply(rpc("b"), t0.Add(5*time.Minute))
	res := m.apply(Event{Kind: EvTick}, t0.Add(RefusalQuiet))
	if len(res.log) != 1 || res.log[0].Source != "rpc:a" || res.log[0].Repeated != 1 || !res.log[0].Since.Equal(t0.Add(time.Second)) {
		t.Fatalf("the tick at a's time: %+v", res.log)
	}
	if len(m.rt.refusals) != 2 || m.rt.refusals["rpc:a\x00arm full: not allowed for this source\x00"].quiet != 2*RefusalQuiet {
		t.Fatalf("remembered: %+v", m.rt.refusals)
	}
	// b came once: forgotten at its time; a, written at the tick, stays for twice the time
	if res := m.apply(Event{Kind: EvTick}, t0.Add(5*time.Minute+RefusalQuiet)); len(res.log) != 0 || len(m.rt.refusals) != 1 {
		t.Fatalf("the tick at b's time: %+v, remembered %d", res.log, len(m.rt.refusals))
	}
	if res := m.apply(rpc("b"), t0.Add(16*time.Minute)); len(res.log) != 1 || res.log[0].Repeated != 0 {
		t.Fatalf("b again: %+v", res.log)
	}
}
