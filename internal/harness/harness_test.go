package harness

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The recorder is the judge of the output rules: it must see every way a command breaks one.
func TestRecorderNotesEveryBrokenRule(t *testing.T) {
	now := Start
	r := NewRecorder(func() time.Time { return now })
	ok := []engine.Command{
		{Area: "a", Channel: "c1", Op: engine.OpSignal, Acoustic: true, Optical: true, For: 3 * time.Minute},
		{Area: "a", Channel: "c2", Op: engine.OpSignal, Optical: true, For: time.Hour},
		{Area: "a", Channel: "c3", Op: engine.OpConfirm, Tone: engine.ToneDisarmed, For: 3 * time.Second},
		{Area: "a", Channel: "c1", Op: engine.OpStop},
	}
	for _, c := range ok {
		r.Send(c)
	}
	if v := r.Violations(); len(v) != 0 {
		t.Fatalf("good commands are called bad: %v", v)
	}
	if on := r.Signals(); len(on) != 1 || !on["c2"].Optical || on["c2"].Left != time.Hour || r.Acoustic("c1") || !r.Optical("c2") {
		t.Fatalf("what is on: %+v", on)
	}
	if r.Tone("c3") != engine.ToneDisarmed || r.Tone("c1") != engine.ToneNone || r.Tone("nobody") != engine.ToneNone {
		t.Fatal("the tones")
	}
	// the outputs are off by their own time limits
	now = now.Add(time.Hour)
	if on := r.Signals(); len(on) != 0 || r.Tone("c3") != engine.ToneNone {
		t.Fatalf("on after the time limit: %+v", on)
	}
	if len(r.All()) != 4 || len(r.Take()) != 4 || len(r.Take()) != 0 {
		t.Fatal("the record")
	}
	bad := map[string]engine.Command{
		"without its area or channel":       {Channel: "c1", Op: engine.OpStop},
		"switches nothing on":               {Area: "a", Channel: "c1", Op: engine.OpSignal, For: time.Second},
		"without a time limit":              {Area: "a", Channel: "c1", Op: engine.OpSignal, Acoustic: true},
		"longer than the longest alarm":     {Area: "a", Channel: "c1", Op: engine.OpSignal, Acoustic: true, For: 11 * time.Minute},
		"longer than the longest light":     {Area: "a", Channel: "c1", Op: engine.OpSignal, Optical: true, For: 61 * time.Minute},
		"without a tone or a time limit":    {Area: "a", Channel: "c9", Op: engine.OpConfirm, For: time.Second},
		"without a tone or a time limit: c": {Area: "a", Channel: "c9", Op: engine.OpConfirm, Tone: engine.ToneDisarmed},
		"an unknown operation":              {Area: "a", Channel: "c9", Op: engine.Op(9)},
	}
	for want, c := range bad {
		before := len(r.Violations())
		r.Send(c)
		v := r.Violations()
		if len(v) != before+1 || !strings.Contains(v[len(v)-1], strings.TrimSuffix(want, ": c")) {
			t.Errorf("%+v: want %q, got %v", c, want, v[before:])
		}
	}
	// a tone over a running alarm
	r.Send(engine.Command{Area: "a", Channel: "c5", Op: engine.OpSignal, Acoustic: true, For: time.Minute})
	before := len(r.Violations())
	r.Send(engine.Command{Area: "a", Channel: "c5", Op: engine.OpConfirm, Tone: engine.ToneArmedFull, For: time.Second})
	if v := r.Violations(); len(v) != before+1 || !strings.Contains(v[before], "over a running alarm") {
		t.Errorf("a tone over an alarm: %v", v[before:])
	}
}

func TestMemStore(t *testing.T) {
	s := NewMemStore()
	valid := func(b []byte) bool { return strings.HasPrefix(string(b), "ok") }
	if data, damaged := s.LoadState("a", valid); data != nil || damaged {
		t.Fatal("a first start")
	}
	for _, d := range []string{"ok 1", "ok 2"} {
		if err := s.SaveState("a", []byte(d)); err != nil {
			t.Fatal(err)
		}
	}
	if g := s.State("a"); string(g[0]) != "ok 2" || string(g[1]) != "ok 1" || s.Saves != 2 {
		t.Fatalf("%q", g)
	}
	// the newest is damaged: the one before, and the store says so
	s.SetState("a", 0, []byte("torn"))
	if data, damaged := s.LoadState("a", valid); string(data) != "ok 1" || !damaged {
		t.Fatalf("%q %v", data, damaged)
	}
	// a write the power cut took
	s.DropState = true
	if err := s.SaveState("a", []byte("ok 3")); err != nil || string(s.State("a")[1]) != "ok 1" {
		t.Fatal("a dropped write")
	}
	s.DropState = false
	s.FailState = errors.New("full")
	if err := s.SaveState("a", []byte("ok 4")); err == nil {
		t.Fatal("a failing write")
	}
	if err := s.RemoveState("a"); err == nil {
		t.Fatal("a failing removal")
	}
	s.FailState = nil
	if err := s.RemoveState("a"); err != nil || s.State("a")[0] != nil {
		t.Fatal("the removal")
	}
	if err := s.AppendLog("a", [][]byte{[]byte("l1"), []byte("l2")}); err != nil {
		t.Fatal(err)
	}
	if l, err := s.LoadLog("a"); err != nil || len(l) != 2 {
		t.Fatal("the log")
	}
	s.FailLog = errors.New("full")
	if err := s.AppendLog("a", nil); err == nil {
		t.Fatal("a failing log")
	}
	if _, err := s.LoadLog("a"); err == nil {
		t.Fatal("a failing log")
	}
}

func TestWorld(t *testing.T) {
	a := House()
	w := NewWorld(t, a)
	w.Quiet(a)
	if v := w.View("haus"); v.Status != engine.StatusDisarmed || len(v.Blockers) != 0 {
		t.Fatalf("%+v", v)
	}
	if err := w.Engine.Arm("haus", model.LevelPerimeter, false, User); err != nil {
		t.Fatal(err)
	}
	w.Sensor(Window, true)
	w.Supervision(WindowDevice, engine.CondLowBattery, true)
	w.Supervision(WindowDevice, engine.CondLowBattery, true)
	w.Advance(time.Second)
	w.Restart()
	// before the values are given again the engine knows none
	if v := w.View("haus"); v.Sensors[1].Known || v.Sensors[1].LowBattery {
		t.Fatalf("a restart kept the values: %+v", v.Sensors[1])
	}
	w.Replay()
	if v := w.View("haus"); !v.Sensors[1].Active || !v.Sensors[1].LowBattery || v.Status != engine.StatusTriggered {
		t.Fatalf("after the replay: %+v", v)
	}
	if l := w.Log("haus"); len(l) == 0 {
		t.Fatal("no log")
	}
}

// fatal catches what a World reports as fatal.
type fatal struct {
	testing.TB
	msg string
}

func (f *fatal) Helper() {}
func (f *fatal) Fatalf(format string, args ...any) {
	f.msg = format
	panic(f)
}

func TestWorldFailsTheTest(t *testing.T) {
	for want, do := range map[string]func(tb testing.TB){
		"starting the engine": func(tb testing.TB) { NewWorld(tb, House(), House()) },
		"no area":             func(tb testing.TB) { NewWorld(tb).View("nobody") },
		"the log of":          func(tb testing.TB) { w := NewWorld(tb); w.Store.FailLog = errors.New("x"); w.Log("a") },
	} {
		f := &fatal{TB: t}
		func() {
			defer func() { recover() }()
			do(f)
		}()
		if !strings.Contains(f.msg, want) {
			t.Errorf("want %q, got %q", want, f.msg)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a datapoint that is none")
		}
	}()
	ref("x")
}
