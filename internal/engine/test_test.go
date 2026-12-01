package engine_test

import (
	"errors"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

func testing5s(w *harness.World, channel string) bool {
	for _, o := range w.View(haus).Outputs {
		if o.Channel == channel {
			return o.Testing
		}
	}
	return false
}

// A person tests each kind of output from the page: on for five seconds with all it can, an
// entry in the log, off again by its own limit.
func TestOutputTest(t *testing.T) {
	w := house(t)
	for _, c := range []struct{ channel, cmd string }{
		{harness.Siren, harness.Siren + " signal acoustic+optical for 5s"},
		{harness.Lamp, harness.Lamp + " signal optical for 5s"},
		{harness.Relay, harness.Relay + " signal acoustic for 5s"},
	} {
		must(t, w.Engine.Test(haus, c.channel, harness.User))
		if got := taken(w); got != c.cmd {
			t.Fatalf("test of %s sent %q, want %q", c.channel, got, c.cmd)
		}
		if !testing5s(w, c.channel) {
			t.Fatalf("%s is not shown as tested", c.channel)
		}
	}
	want(t, w, "DISARMED")
	if got := events(w); got != "resumed output_test output_test output_test" {
		t.Fatalf("log: %s", got)
	}
	e := w.Log(haus)[1]
	if e.Source != "user:"+harness.User.Name || len(e.Sensors) != 1 || e.Sensors[0] != "Sirene Flur" {
		t.Fatalf("entry: %+v", e)
	}
	if until := w.View(haus).TestUntil; !until.Equal(harness.Start.Add(engine.TestTime)) {
		t.Fatalf("the test ends at %s", until)
	}
	told := 0
	w.Engine.Subscribe(func(string) { told++ })
	w.Advance(engine.TestTime - time.Nanosecond)
	if !w.Out.Acoustic(harness.Siren) || !testing5s(w, harness.Siren) {
		t.Fatal("the siren is off before its five seconds are over")
	}
	w.Advance(time.Nanosecond)
	if len(w.Out.Signals()) != 0 || testing5s(w, harness.Siren) {
		t.Fatalf("after five seconds: %v", w.Out.Signals())
	}
	// who watches the area is told when the test is over, and no timer is left
	if told == 0 || w.Clock.Pending() != 0 || !w.View(haus).TestUntil.IsZero() {
		t.Fatalf("at the end of the test: told %d times, %d timers", told, w.Clock.Pending())
	}
	want(t, w, "DISARMED")
}

// Who may not, and when not: only a person on the page, only an output of the area, only while
// the area is disarmed and no alarm is running.
func TestOutputTestRefused(t *testing.T) {
	w := house(t)
	for _, src := range []engine.Source{harness.Device, harness.RPC, {}} {
		if err := w.Engine.Test(haus, harness.Siren, src); !errors.Is(err, engine.ErrNotAllowed) {
			t.Fatalf("%s: %v", src, err)
		}
	}
	if err := w.Engine.Test(haus, "HmIP-RF/NOSUCH:1", harness.User); !errors.Is(err, engine.ErrUnknownOutput) {
		t.Fatalf("unknown output: %v", err)
	}
	if err := w.Engine.Test("nowhere", harness.Siren, harness.User); !errors.Is(err, engine.ErrUnknownArea) {
		t.Fatalf("unknown area: %v", err)
	}
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	if err := w.Engine.Test(haus, harness.Siren, harness.User); !errors.Is(err, engine.ErrNotDisarmed) {
		t.Fatalf("armed: %v", err)
	}
	must(t, w.Engine.Disarm(haus, harness.User))
	// a smoke alarm in a disarmed area: a test would take its signal away
	w.Sensor(harness.Smoke, 3)
	want(t, w, "TRIGGERED")
	w.Out.Take()
	if err := w.Engine.Test(haus, harness.Siren, harness.User); !errors.Is(err, engine.ErrNotDisarmed) {
		t.Fatalf("during an alarm: %v", err)
	}
	if got := taken(w); got != "" {
		t.Fatalf("a refused test sent %q", got)
	}
	if !w.Out.Acoustic(harness.Siren) || w.Out.Signals()[harness.Siren].Left <= engine.TestTime {
		t.Fatal("the alarm's signal was taken away")
	}
}

// What ends a test before its time: an alarm takes the output over, disarm, silence and
// acknowledge stop it, a restart stops it, and an output that leaves the file is forgotten.
func TestOutputTestEnds(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Test(haus, harness.Siren, harness.User))
	must(t, w.Engine.Test(haus, harness.Lamp, harness.User))
	w.Advance(2 * time.Second)
	w.Sensor(harness.Smoke, 3)
	want(t, w, "TRIGGERED")
	if left := w.Out.Signals()[harness.Siren].Left; left != 180*time.Second {
		t.Fatalf("the alarm sounds for %s", left)
	}
	if testing5s(w, harness.Siren) {
		t.Fatal("a sounding alarm is shown as a test")
	}
	must(t, w.Engine.Acknowledge(haus, harness.User))

	for name, stop := range map[string]func() error{
		"disarm":  func() error { return w.Engine.Disarm(haus, harness.User) },
		"silence": func() error { return w.Engine.Silence(haus, harness.User) },
		"acknowledge": func() error {
			w.Sensor(harness.Safe, true)
			w.Sensor(harness.Safe, false)
			return w.Engine.Acknowledge(haus, harness.User)
		},
		"restart": func() error { w.Restart(); w.Replay(); return nil },
	} {
		must(t, w.Engine.Disarm(haus, harness.User))
		must(t, w.Engine.Acknowledge(haus, harness.User))
		must(t, w.Engine.Test(haus, harness.Relay, harness.User))
		if name == "acknowledge" {
			// (the alarm of the safe takes the relay over; what is acknowledged is off)
			must(t, w.Engine.Silence(haus, harness.User))
			must(t, w.Engine.Disarm(haus, harness.User))
			must(t, w.Engine.Test(haus, harness.Lamp, harness.User))
		}
		must(t, stop())
		if on := w.Out.Signals(); len(on) != 0 {
			t.Fatalf("after %s: %v", name, on)
		}
		for _, o := range w.View(haus).Outputs {
			if o.Testing || o.Acoustic || o.Optical {
				t.Fatalf("after %s the engine says %+v", name, o)
			}
		}
	}

	// the output leaves the file while it is tested: stopped, and nothing is left of the test
	must(t, w.Engine.Test(haus, harness.Siren, harness.User))
	a := w.Areas[0].Clone()
	a.Outputs = a.Outputs[1:]
	w.Areas[0] = a
	must(t, w.Engine.Put(a, harness.User))
	if w.Out.Acoustic(harness.Siren) {
		t.Fatal("an output that left the file still sounds")
	}
	a = harness.House()
	w.Areas[0] = a
	must(t, w.Engine.Put(a, harness.User))
	if testing5s(w, harness.Siren) || len(w.Out.Signals()) != 0 {
		t.Fatal("the output came back tested")
	}
	if v := w.Out.Violations(); len(v) > 0 {
		t.Fatal(v)
	}
}
