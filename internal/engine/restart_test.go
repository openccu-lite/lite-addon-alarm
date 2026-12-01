package engine_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// down ends the engine as a power cut does, lets time pass, and starts it again.
func down(w *harness.World, d time.Duration) {
	w.Engine.Close()
	w.Clock.Set(w.Clock.Now().Add(d))
	w.Restart()
	w.Replay()
}

func TestRestartDuringTheExitDelay(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	w.Advance(10 * time.Second)
	down(w, 5*time.Second)
	want(t, w, "ARMING")
	w.Advance(15*time.Second - time.Nanosecond)
	want(t, w, "ARMING")
	w.Advance(time.Nanosecond)
	want(t, w, "ARMED_FULL")

	// the delay ended while the system was down: armed at the start
	w = house(t)
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	down(w, time.Minute)
	want(t, w, "ARMED_FULL")
	// armed before any value arrived: every sensor of the level is named as waiting and watched
	// from its first value on
	if v := w.View(haus); len(v.Waiting) != 0 {
		t.Fatalf("waiting with every value there: %v", v.Waiting)
	}
	if got := events(w); !strings.Contains(got, "exit_delay armed waiting resumed watched") {
		t.Fatalf("log: %s", got)
	}
}

func TestRestartDuringTheEntryDelay(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Door, true)
	w.Advance(10 * time.Second)
	down(w, 5*time.Second)
	want(t, w, "ENTRY_DELAY")
	w.Advance(15 * time.Second)
	want(t, w, "TRIGGERED")

	// the delay ended while the system was down: the alarm at the start, for its whole duration
	w = house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Door, true)
	taken(w)
	down(w, 10*time.Minute)
	want(t, w, "TRIGGERED")
	if got := taken(w); !strings.HasPrefix(got, harness.Siren+" signal acoustic+optical for 3min; ") {
		t.Fatalf("commands: %s", got)
	}
	if v := w.View(haus); v.Alarm.First.Sensor != "Haustür" {
		t.Fatalf("the alarm: %+v", v.Alarm)
	}
}

func TestRestartDuringAnAlarm(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Window, true)
	w.Advance(60 * time.Second)
	taken(w)
	down(w, 20*time.Second)
	want(t, w, "TRIGGERED")
	// every output is told again, for the time that is left - never for its whole time anew
	wantCmds := harness.Siren + " signal acoustic+optical for 1min40s; " + harness.Lamp + " signal optical for 58min40s; " +
		harness.Relay + " signal acoustic for 1min40s; " + harness.Strobe + " signal acoustic+optical for 1min40s; " + harness.Player + " signal acoustic for 1min40s"
	if got := taken(w); got != wantCmds {
		t.Fatalf("commands:\n%s\nwant\n%s", got, wantCmds)
	}
	// the window is still open: no second alarm
	if v := w.View(haus); len(v.Alarm.More) != 0 {
		t.Fatalf("the memory: %+v", v.Alarm)
	}

	// the alarm duration ended while the system was down: the outputs are not started again
	down(w, 5*time.Minute)
	want(t, w, "ARMED_PERIMETER")
	wantCmds = harness.Siren + " signal optical for 53min40s; " + harness.Lamp + " signal optical for 53min40s; " +
		harness.Relay + " stop; " + harness.Strobe + " signal optical for 53min40s; " + harness.Player + " stop"
	if got := taken(w); got != wantCmds {
		t.Fatalf("commands:\n%s\nwant\n%s", got, wantCmds)
	}
	// and the lights' time too: everything is told to stop
	down(w, 2*time.Hour)
	if got := taken(w); strings.Count(got, "stop") != 5 || strings.Contains(got, "signal") {
		t.Fatalf("commands: %s", got)
	}
	if v := w.View(haus); v.Alarm == nil || v.Status != engine.StatusArmedPerimeter {
		t.Fatalf("after it all: %+v", v)
	}
	// closed and opened again, it is an alarm again
	w.Sensor(harness.Window, false)
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
}

func TestRestartDisarmedStopsEverything(t *testing.T) {
	w := house(t)
	taken(w)
	w.Restart()
	if got := taken(w); strings.Count(got, "stop") != 5 {
		t.Fatalf("commands at the start: %s", got)
	}
}

func TestRestartKeepsBypassAndWaiting(t *testing.T) {
	w := house(t)
	w.Sensor(harness.Window, true)
	w.Sensor(harness.Tilt, true)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, true, harness.User))
	w.Restart()
	// before any value arrived, and after
	for i := 0; i < 2; i++ {
		v := w.View(haus)
		if len(v.Bypassed) != 1 || v.Bypassed[0] != harness.Window || len(v.Waiting) != 1 || v.Waiting[0] != harness.Tilt {
			t.Fatalf("left out after the restart: %v %v", v.Bypassed, v.Waiting)
		}
		w.Replay()
	}
	want(t, w, "ARMED_PERIMETER")
	// the door was closed when the system went down and is open when it is back: it counts
	w.Restart()
	w.Sensor(harness.Door, true)
	want(t, w, "ENTRY_DELAY")
}

// A write the power cut took: the engine starts with the state before it, a state it has been
// in, and goes on from there.
func TestRestartAfterALostWrite(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Store.DropState = true
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
	w.Store.DropState = false
	w.Restart()
	// the alarm was not kept; the outputs it started are told to stop, and the window, still
	// open, raises it again when its value arrives
	want(t, w, "ARMED_PERIMETER")
	if on := w.Out.Signals(); len(on) != 0 {
		t.Fatalf("on after the restart: %v", on)
	}
	w.Replay()
	want(t, w, "TRIGGERED")
	// the log was written before the state: its numbers go on after the entry that was kept
	log := w.Log(haus)
	for i := 1; i < len(log); i++ {
		if log[i].Seq <= log[i-1].Seq {
			t.Fatalf("the log's numbers: %d after %d", log[i].Seq, log[i-1].Seq)
		}
	}
}

func TestDamagedStateFallsBackAndLostStateIsSaid(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Tilt, true)
	want(t, w, "TRIGGERED")
	// the newest file is torn: the one before it holds the armed area without the alarm
	w.Store.SetState(haus, 0, []byte("alarm-state 1 sha256:00\n{"))
	w.Restart()
	want(t, w, "ARMED_PERIMETER")
	if v := w.View(haus); v.StateLost {
		t.Fatal("a state was found and is called lost")
	}
	// both are: disarmed, and the area says so
	w.Store.SetState(haus, 0, []byte("x"))
	w.Store.SetState(haus, 1, []byte("y"))
	w.Restart()
	want(t, w, "DISARMED")
	if v := w.View(haus); !v.StateLost {
		t.Fatal("a lost state is not said")
	}
	if got := events(w); !strings.HasSuffix(got, "state_lost resumed") {
		t.Fatalf("log: %s", got)
	}
}

func TestStoreFailuresAreWarningsAndTheAlarmStillSounds(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Store.FailState = errors.New("no space left on device")
	w.Store.FailLog = errors.New("read-only file system")
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
	if !w.Out.Acoustic(harness.Siren) {
		t.Fatal("the siren is silent because the disk is full")
	}
	if v := w.View(haus); v.Unsaved != "state: no space left on device" {
		t.Fatalf("the warning: %q", v.Unsaved)
	}
	if _, err := w.Engine.Log(haus, 0); err == nil {
		t.Fatal("the log's error is not told")
	}
	w.Store.FailState = nil
	w.Sensor(harness.Window, false)
	if v := w.View(haus); v.Unsaved != "log: read-only file system" {
		t.Fatalf("the warning: %q", v.Unsaved)
	}
	w.Store.FailLog = nil
	must(t, w.Engine.Disarm(haus, harness.User))
	if v := w.View(haus); v.Unsaved != "" {
		t.Fatalf("the warning stays: %q", v.Unsaved)
	}
	if l, _ := w.Engine.Log(haus, 2); len(l) != 2 || l[1].Event != engine.LogDisarmed {
		t.Fatalf("the newest two of the log: %+v", l)
	}
	if err := w.Engine.Remove(haus); err != nil {
		t.Fatal(err)
	}
}

// The clock: a delay is measured by the timer, so setting the wall clock back does not make it
// longer; a state from a time the clock was ahead never makes anything longer than its length.
func TestClockSetBack(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	w.Advance(10 * time.Second)
	w.Clock.Jump(-time.Hour)
	w.Advance(20 * time.Second)
	want(t, w, "ARMED_FULL")

	// a restart with the clock an hour behind: the alarm goes on for at most its whole time
	w = house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Window, true)
	w.Advance(170 * time.Second)
	w.Engine.Close()
	w.Clock.Set(w.Clock.Now().Add(-time.Hour))
	taken(w)
	w.Restart()
	want(t, w, "TRIGGERED")
	if got := taken(w); !strings.HasPrefix(got, harness.Siren+" signal acoustic+optical for 3min; "+harness.Lamp+" signal optical for 1h;") {
		t.Fatalf("commands: %s", got)
	}
	w.Advance(180 * time.Second)
	want(t, w, "ARMED_PERIMETER")
	if len(w.Out.Violations()) != 0 {
		t.Fatal(w.Out.Violations())
	}
}

func TestPutAndRemoveAreas(t *testing.T) {
	w := house(t)
	var seen []string
	w.Engine.Subscribe(func(key string) { seen = append(seen, key) })
	garage := model.NewArea("garage", "Garage")
	garage.Sensors = []model.Sensor{{Datapoint: harness.House().Sensors[0].Datapoint, Kind: model.KindDoor, Levels: []model.Level{model.LevelFull}}}
	must(t, w.Engine.Put(garage, harness.User))
	if vs := w.Engine.Views(); len(vs) != 2 || vs[0].Key != "garage" || vs[1].Key != haus {
		t.Fatalf("the views: %+v", vs)
	}
	// the door is a sensor of both areas: both see it
	w.Sensor(harness.Door, false)
	garage.ExitDelay.Full = 0
	must(t, w.Engine.Put(garage, harness.User))
	must(t, w.Engine.Arm("garage", model.LevelFull, false, harness.User))
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Door, true)
	if a, b := w.View("garage").Status, w.View(haus).Status; a != engine.StatusTriggered || b != engine.StatusEntryDelay {
		t.Fatalf("the door in two areas: %s %s", a, b)
	}
	if len(seen) < 6 {
		t.Fatalf("the subscriber heard %v", seen)
	}
	// an output cannot be in two areas, and an area must be one
	bad := garage.Clone()
	bad.Outputs = []model.Output{{Channel: harness.Siren, Type: model.OutputSiren, On: []model.AlarmKind{model.AlarmIntrusion}}}
	if err := w.Engine.Put(bad, harness.User); err == nil || !strings.Contains(err.Error(), "belongs to the area") {
		t.Fatalf("an output in two areas: %v", err)
	}
	bad = garage.Clone()
	bad.AlarmDuration = 0
	if err := w.Engine.Put(bad, harness.User); err == nil {
		t.Fatal("an area that is none was taken")
	}
	must(t, w.Engine.Remove("garage"))
	if _, ok := w.Engine.View("garage"); ok {
		t.Fatal("the area is still there")
	}
	if g := w.Store.State("garage"); g[0] != nil {
		t.Fatal("the state is still there")
	}

	// the file changes while the alarm runs: a removed output is stopped, a removed sensor leaves
	// the state, a new one waits until it is in order, shorter times hold at once
	taken(w)
	must(t, w.Engine.Disarm(haus, harness.User))
	w.Sensor(harness.Door, false)
	w.Sensor(harness.Window, true)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, true, harness.User))
	w.Sensor(harness.Tilt, true)
	want(t, w, "TRIGGERED")
	taken(w)
	a := w.Areas[0].Clone()
	a.Outputs = a.Outputs[:2]
	a.Sensors = append(a.Sensors[:1], a.Sensors[2:]...)
	a.Sensors = append(a.Sensors, model.Sensor{Datapoint: mustRef("HmIP-RF/000A0000000009:1/STATE"), Kind: model.KindWindow, Levels: []model.Level{model.LevelPerimeter}})
	a.AlarmDuration = model.Duration(60 * time.Second)
	a.LightDuration = model.Duration(10 * time.Minute)
	must(t, w.Engine.Put(a, harness.User))
	got := taken(w)
	if !strings.Contains(got, harness.Relay+" stop") || !strings.Contains(got, harness.Strobe+" stop") || !strings.Contains(got, harness.Siren+" signal acoustic+optical for 1min") || !strings.Contains(got, harness.Lamp+" signal optical for 10min") {
		t.Fatalf("commands: %s", got)
	}
	v := w.View(haus)
	if len(v.Bypassed) != 0 || len(v.Waiting) != 1 || v.Waiting[0] != "HmIP-RF/000A0000000009:1/STATE" {
		t.Fatalf("left out after the change: %v %v", v.Bypassed, v.Waiting)
	}
	w.Sensor("HmIP-RF/000A0000000009:1/STATE", false)
	if v := w.View(haus); len(v.Waiting) != 0 {
		t.Fatalf("waiting: %v", v.Waiting)
	}
	if len(w.Out.Violations()) != 0 {
		t.Fatal(w.Out.Violations())
	}

	// a closed engine takes nothing
	w.Engine.Close()
	if err := w.Engine.Disarm(haus, harness.User); err != engine.ErrUnknownArea {
		t.Fatalf("a closed engine: %v", err)
	}
	if err := w.Engine.Put(a, harness.User); err != engine.ErrUnknownArea {
		t.Fatalf("a closed engine: %v", err)
	}
	w.Engine.Sensor(harness.Door, true)
	if err := w.Engine.Remove(haus); err != engine.ErrUnknownArea {
		t.Fatalf("a closed engine: %v", err)
	}
}

func mustRef(s string) model.Ref {
	r, err := model.ParseRef(s)
	if err != nil {
		panic(err)
	}
	return r
}

func TestNewRefusesASetThatIsNone(t *testing.T) {
	a, b := harness.House(), harness.House()
	clk, st := harness.NewWorld(t).Clock, harness.NewMemStore()
	out := harness.NewRecorder(clk.Now)
	if _, err := engine.New(clk, st, out, []*model.Area{a, b}); err == nil {
		t.Fatal("an area twice")
	}
	a.Name = ""
	if _, err := engine.New(clk, st, out, []*model.Area{a}); err == nil || !strings.Contains(err.Error(), "area haus") {
		t.Fatalf("an area without a name: %v", err)
	}
}
