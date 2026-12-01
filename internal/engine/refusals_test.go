package engine_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// refusals answers the area's refused entries.
func refusals(w *harness.World) []engine.Entry {
	var out []engine.Entry
	for _, e := range w.Log(haus) {
		if e.Event == engine.LogRefused {
			out = append(out, e)
		}
	}
	return out
}

// retry has the interface's client try to arm every five seconds for d.
func retry(t *testing.T, w *harness.World, d time.Duration) {
	t.Helper()
	for end := w.Clock.Now().Add(d); w.Clock.Now().Before(end); w.Advance(5 * time.Second) {
		if err := w.Engine.Arm(haus, model.LevelFull, false, harness.RPC); err != engine.ErrNotAllowed {
			t.Fatalf("arm from the interface: %v", err)
		}
	}
}

// A client of the interface that tries a command the area does not take, again and again, does
// not fill the log: the first refusal is written at once, then one line now and then says how
// often it came - and nothing of it writes the state.
func TestARetriedRefusalIsCounted(t *testing.T) {
	w := house(t)
	saves, seq := w.Store.Saves, len(w.Log(haus))
	retry(t, w, 5*time.Minute) // 60 tries
	r := refusals(w)
	if len(r) != 1 || r[0].Repeated != 0 || r[0].Source != "rpc:hm2mqtt" || r[0].Detail != "arm full: not allowed for this source" || !r[0].Time.Equal(harness.Start) {
		t.Fatalf("the refusals after five minutes: %+v", r)
	}
	if w.Store.Saves != saves+1 || len(w.Log(haus)) != seq+1 {
		t.Fatalf("%d states and %d lines written for one line", w.Store.Saves-saves, len(w.Log(haus))-seq)
	}
	if w.Clock.Pending() != 0 {
		t.Fatal("a timer waits for a count")
	}
	// the first try after ten minutes writes the count, itself included
	retry(t, w, 5*time.Minute+5*time.Second)
	r = refusals(w)
	if len(r) != 2 || r[1].Repeated != 120 || !r[1].Since.Equal(harness.Start.Add(5*time.Second)) || !r[1].Time.Equal(harness.Start.Add(10*time.Minute)) || r[1].Detail != r[0].Detail || r[1].Source != r[0].Source {
		t.Fatalf("the count after ten minutes: %+v", r)
	}
	// then after twenty, forty, eighty minutes, and every two hours from then on
	retry(t, w, 10*time.Hour+30*time.Minute)
	var at []time.Duration
	for _, e := range refusals(w)[1:] {
		at = append(at, e.Time.Sub(harness.Start))
	}
	if got := fmt.Sprint(at); got != "[10m0s 30m0s 1h10m0s 2h30m0s 4h30m0s 6h30m0s 8h30m0s 10h30m0s]" {
		t.Fatalf("the counts were written at %s", got)
	}
}

// Another source, another reason, other sensors are another refusal, written at once.
func TestOtherRefusalsAreWritten(t *testing.T) {
	w := house(t)
	other := engine.Source{Kind: engine.SourceRPC, Name: "homekit"}
	for range 3 {
		w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
		w.Engine.Arm(haus, model.LevelPerimeter, false, harness.RPC)
		w.Engine.Arm(haus, model.LevelFull, false, other)
		w.Engine.Disarm(haus, harness.RPC)
		w.Advance(time.Second)
	}
	var got []string
	for _, e := range refusals(w) {
		got = append(got, e.Source+" "+e.Detail)
	}
	if fmt.Sprint(got) != "[rpc:hm2mqtt arm full: not allowed for this source rpc:hm2mqtt arm perimeter: not allowed for this source rpc:homekit arm full: not allowed for this source rpc:hm2mqtt disarm: not allowed for this source]" {
		t.Fatalf("the refusals: %q", got)
	}

	// a person arming over an open window: each new set of sensors is a line
	w = house(t, func(a *model.Area) { a.RPCMayArm = true })
	w.Sensor(harness.Window, true)
	for range 3 {
		if err := w.Engine.Arm(haus, model.LevelFull, false, harness.RPC); err == nil {
			t.Fatal("armed over an open window")
		}
	}
	w.Sensor(harness.Door, true)
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	if r := refusals(w); len(r) != 2 || len(r[0].Sensors) != 1 || len(r[1].Sensors) != 2 {
		t.Fatalf("the refusals: %+v", r)
	}
}

// Any other entry writes what was counted before it, and the same refusal after it is written
// again: the log keeps its order, and a panic is never hidden among refusals.
func TestAnotherEntryWritesTheCount(t *testing.T) {
	w := house(t)
	retry(t, w, time.Minute) // 12 tries
	must(t, w.Engine.Panic(haus, harness.RPC))
	log := w.Log(haus)
	n := len(log)
	if log[n-3].Event != engine.LogRefused || log[n-3].Repeated != 0 || log[n-2].Event != engine.LogRefused || log[n-2].Repeated != 11 || log[n-1].Event != engine.LogAlarm || log[n-1].Kind != model.AlarmPanic {
		t.Fatalf("the log: %+v", log[n-3:])
	}
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	if r := refusals(w); len(r) != 3 || r[2].Repeated != 0 {
		t.Fatalf("the refusal after the panic: %+v", r)
	}
	// nothing counted: the other entry writes nothing more
	must(t, w.Engine.Acknowledge(haus, harness.User))
	if r := refusals(w); len(r) != 3 {
		t.Fatalf("refusals after the acknowledgement: %+v", r)
	}
}

// A deadline of the area writes a count whose time came; a refusal that did not come again is
// forgotten then, and is written at once when it comes later.
func TestADeadlineWritesTheCount(t *testing.T) {
	w := house(t)
	w.Engine.Disarm(haus, harness.RPC)
	retry(t, w, time.Minute)                                          // 1 written, 11 counted
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User)) // writes the count of 11 first
	retry(t, w, 15*time.Second)                                       // during the exit delay: 1 written, 2 counted
	w.Advance(time.Minute)                                            // the exit delay's end writes the count before "armed"
	want(t, w, "ARMED_FULL")
	log := w.Log(haus)
	n := len(log)
	if log[n-2].Event != engine.LogRefused || log[n-2].Repeated != 2 || log[n-1].Event != engine.LogArmed {
		t.Fatalf("the log: %+v", log[n-2:])
	}
	if r := refusals(w); len(r) != 5 || r[2].Repeated != 11 {
		t.Fatalf("the refusals: %+v", r)
	}

	// counted and due at a deadline that writes nothing else: the tick writes it
	w = house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Window, true) // the alarm: sound for three minutes, light for an hour
	w.Engine.Disarm(haus, harness.RPC)
	w.Engine.Disarm(haus, harness.RPC)
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	w.Advance(11 * time.Minute) // the end of the sound comes first, then nothing until the light's end
	w.Advance(time.Hour)
	var got []string
	for _, e := range refusals(w) {
		got = append(got, fmt.Sprintf("%s x%d", e.Detail, e.Repeated))
	}
	if fmt.Sprint(got) != "[disarm: not allowed for this source x0 arm full: not allowed for this source x0 disarm: not allowed for this source x1]" {
		t.Fatalf("the refusals: %q", got)
	}
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	if r := refusals(w); len(r) != 4 || r[3].Repeated != 0 {
		t.Fatalf("a refusal forgotten at the deadline: %+v", r)
	}
}

// What is remembered is bounded; a restart forgets the counts; a clock set back does not make
// the quiet time longer.
func TestRefusalMemory(t *testing.T) {
	w := house(t)
	for i := range 70 {
		src := engine.Source{Kind: engine.SourceRPC, Name: fmt.Sprintf("c%02d", i)}
		w.Engine.Arm(haus, model.LevelFull, false, src)
		w.Engine.Arm(haus, model.LevelFull, false, src)
	}
	r := refusals(w)
	// 70 first lines; the 65th source wrote the 64 counts first
	if len(r) != 70+64 || r[64].Repeated != 1 || r[64].Source != "rpc:c00" || r[127].Source != "rpc:c63" || r[128].Source != "rpc:c64" || r[128].Repeated != 0 {
		t.Fatalf("%d refusals", len(r))
	}

	w = house(t)
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	w.Engine.Close()
	w.Restart()
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	if r := refusals(w); len(r) != 2 || r[1].Repeated != 0 {
		t.Fatalf("after a restart: %+v", r)
	}

	w = house(t)
	w.Clock.Jump(time.Hour)
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	w.Clock.Jump(-time.Hour)
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC) // counted: now the quiet time starts here
	w.Advance(10 * time.Minute)
	w.Engine.Arm(haus, model.LevelFull, false, harness.RPC)
	if r := refusals(w); len(r) != 2 || r[1].Repeated != 2 {
		t.Fatalf("with the clock set back: %+v", r)
	}
}

// The last activation of a sensor is a step from inactive to active: a sensor that is active at
// its first reading - a window open when the system starts - has none yet.
func TestTheFirstReadingIsNoActivation(t *testing.T) {
	a := harness.House()
	w := harness.NewWorld(t, a)
	w.Sensor(harness.Window, true)
	w.Sensor(harness.Garden, true)
	if s, g := sensorOf(t, w, harness.Window), sensorOf(t, w, harness.Garden); !s.Active || !s.LastActive.IsZero() || !g.Active || !g.LastActive.IsZero() {
		t.Fatalf("after the first reading: %+v %+v", s, g)
	}
	w.Advance(time.Minute)
	w.Sensor(harness.Window, false)
	w.Sensor(harness.Window, true)
	w.Sensor(harness.Garden, false)
	w.Sensor(harness.Garden, true)
	if s, g := sensorOf(t, w, harness.Window), sensorOf(t, w, harness.Garden); !s.LastActive.Equal(harness.Start.Add(time.Minute)) || !g.LastActive.Equal(harness.Start.Add(time.Minute)) {
		t.Fatalf("after a step: %+v %+v", s, g)
	}
}
