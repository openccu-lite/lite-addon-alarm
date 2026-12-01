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

const haus = "haus"

// house starts a world with the fixture area, every sensor closed.
func house(t testing.TB, change ...func(*model.Area)) *harness.World {
	t.Helper()
	a := harness.House()
	for _, f := range change {
		f(a)
	}
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	w := harness.NewWorld(t, a)
	w.Quiet(a)
	w.Out.Take()
	return w
}

func want(t *testing.T, w *harness.World, status string) {
	t.Helper()
	if got := w.View(haus).Status.String(); got != status {
		t.Fatalf("status %s, want %s", got, status)
	}
	if v := w.Out.Violations(); len(v) > 0 {
		t.Fatalf("output rules broken: %v", v)
	}
}

func taken(w *harness.World) string {
	var s []string
	for _, c := range w.Out.Take() {
		s = append(s, c.String())
	}
	return strings.Join(s, "; ")
}

func events(w *harness.World) string {
	var s []string
	for _, e := range w.Log(haus) {
		s = append(s, string(e.Event))
	}
	return strings.Join(s, " ")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// The rows of the transition table, each as it is told.

func TestArmFullWithExitDelay(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	want(t, w, "ARMING")
	if v := w.View(haus); v.Delay != 30*time.Second || !v.Deadline.Equal(harness.Start.Add(30*time.Second)) || v.Level != model.LevelFull {
		t.Fatalf("the delay: %+v", v)
	}
	if got := taken(w); got != harness.Siren+" confirm exit_delay_full for 30s" {
		t.Fatalf("commands: %s", got)
	}
	// on the way out the door and the motion detector are ignored
	w.Sensor(harness.Door, true)
	w.Sensor(harness.Motion, true)
	w.Sensor(harness.Door, false)
	w.Sensor(harness.Motion, false)
	want(t, w, "ARMING")
	w.Advance(30*time.Second - time.Nanosecond)
	want(t, w, "ARMING")
	w.Advance(time.Nanosecond)
	want(t, w, "ARMED_FULL")
	if got := taken(w); got != harness.Siren+" confirm armed_full for 3s" {
		t.Fatalf("commands: %s", got)
	}
	if got := events(w); !strings.HasSuffix(got, "exit_delay armed") {
		t.Fatalf("log: %s", got)
	}
}

func TestArmPerimeterAtOnce(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.Device))
	want(t, w, "ARMED_PERIMETER")
	if got := taken(w); got != harness.Siren+" confirm armed_perimeter for 3s" {
		t.Fatalf("commands: %s", got)
	}
	// the motion detector belongs to full protection only
	w.Sensor(harness.Motion, true)
	want(t, w, "ARMED_PERIMETER")
	// arming at the same level again is nothing; at the other level it is refused
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	if err := w.Engine.Arm(haus, model.LevelFull, false, harness.User); err != engine.ErrAlreadyArmed {
		t.Fatalf("arming at the other level: %v", err)
	}
	if err := w.Engine.Arm(haus, "night", false, harness.User); err != engine.ErrLevel {
		t.Fatalf("a level that is none: %v", err)
	}
}

func TestArmRefusedNamesTheSensors(t *testing.T) {
	w := house(t)
	w.Sensor(harness.Window, true)
	w.Supervision("HmIP-RF/000A0000000003", engine.CondUnreachable, true)
	err := w.Engine.Arm(haus, model.LevelFull, false, harness.User)
	var nr *engine.NotReadyError
	if !errors.As(err, &nr) || len(nr.Blockers) != 2 || nr.BypassRefused {
		t.Fatalf("the refusal: %v", err)
	}
	if nr.Blockers[0].Label != "Fenster Küche" || nr.Blockers[0].Reason != engine.ReasonOpen || nr.Blockers[1].Label != "Bewegung Flur" || nr.Blockers[1].Reason != engine.ReasonUnreachable {
		t.Fatalf("the blockers: %+v", nr.Blockers)
	}
	if msg := err.Error(); msg != "not ready: Fenster Küche (open), Bewegung Flur (unreachable)" {
		t.Fatalf("the text: %s", msg)
	}
	want(t, w, "DISARMED")
	// a control device may not arm anyway (the area does not say so)
	err = w.Engine.Arm(haus, model.LevelFull, true, harness.Device)
	if !errors.As(err, &nr) || !nr.BypassRefused || !strings.Contains(err.Error(), "may not arm anyway") {
		t.Fatalf("a control device arming anyway: %v", err)
	}
	want(t, w, "DISARMED")
	// a person may: exactly these two are bypassed until the disarm, and the log says so
	must(t, w.Engine.Arm(haus, model.LevelFull, true, harness.User))
	want(t, w, "ARMING")
	v := w.View(haus)
	if len(v.Bypassed) != 2 || v.Bypassed[0] != harness.Window || v.Bypassed[1] != harness.Motion {
		t.Fatalf("bypassed: %v", v.Bypassed)
	}
	log := w.Log(haus)
	if e := log[len(log)-2]; e.Event != engine.LogBypassed || strings.Join(e.Sensors, ",") != "Fenster Küche,Bewegung Flur" || e.Source != "user:admin" {
		t.Fatalf("the bypass in the log: %+v", e)
	}
	w.Advance(30 * time.Second)
	want(t, w, "ARMED_FULL")
	// the bypassed window says nothing, closed and opened again too
	w.Sensor(harness.Window, false)
	w.Sensor(harness.Window, true)
	w.Supervision(harness.WindowDevice, engine.CondTamper, true)
	want(t, w, "ARMED_FULL")
	must(t, w.Engine.Disarm(haus, harness.User))
	if v := w.View(haus); len(v.Bypassed) != 0 {
		t.Fatalf("bypassed after the disarm: %v", v.Bypassed)
	}
}

func TestControlsMayBypassWhereTheAreaSaysSo(t *testing.T) {
	w := house(t, func(a *model.Area) { a.ControlsMayBypass, a.RPCMayArm = true, true })
	w.Sensor(harness.Window, true)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, true, harness.Device))
	want(t, w, "ARMED_PERIMETER")
	if err := w.Engine.Arm(haus, model.LevelPerimeter, true, harness.RPC); err != nil {
		t.Fatalf("arming again at the same level: %v", err)
	}
	// a client of the interface never arms anyway, whatever the switches say
	must(t, w.Engine.Disarm(haus, harness.RPC))
	var nr *engine.NotReadyError
	if err := w.Engine.Arm(haus, model.LevelPerimeter, true, harness.RPC); !errors.As(err, &nr) || !nr.BypassRefused {
		t.Fatalf("the interface arming anyway: %v", err)
	}
	want(t, w, "DISARMED")
}

func TestEntryDelayThenDisarm(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	taken(w)
	w.Sensor(harness.Door, true)
	want(t, w, "ENTRY_DELAY")
	if got := taken(w); got != harness.Siren+" confirm entry_delay for 30s" {
		t.Fatalf("commands: %s", got)
	}
	w.Advance(29 * time.Second)
	must(t, w.Engine.Disarm(haus, harness.Device))
	want(t, w, "DISARMED")
	if v := w.View(haus); v.Alarm != nil {
		t.Fatalf("an alarm after a disarm in time: %+v", v.Alarm)
	}
	w.Advance(time.Hour)
	want(t, w, "DISARMED")
}

func TestEntryDelayOverIsAnAlarm(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Door, true)
	taken(w)
	w.Advance(30*time.Second - time.Nanosecond)
	want(t, w, "ENTRY_DELAY")
	w.Advance(time.Nanosecond)
	want(t, w, "TRIGGERED")
	wantCmds := harness.Siren + " signal acoustic+optical for 3min; " + harness.Lamp + " signal optical for 1h; " +
		harness.Relay + " signal acoustic for 3min; " + harness.Strobe + " signal acoustic+optical for 3min; " + harness.Player + " signal acoustic for 3min"
	if got := taken(w); got != wantCmds {
		t.Fatalf("commands:\n%s\nwant\n%s", got, wantCmds)
	}
	v := w.View(haus)
	if v.Alarm == nil || v.Alarm.First.Sensor != "Haustür" || v.Alarm.First.Kind != model.AlarmIntrusion || !v.Sounding || !v.Lit {
		t.Fatalf("the alarm: %+v", v)
	}
	// the alarm duration over: armed again, the sirens' light stays, the alarm stays in the memory
	w.Advance(180*time.Second - time.Nanosecond)
	want(t, w, "TRIGGERED")
	w.Advance(time.Nanosecond)
	want(t, w, "ARMED_PERIMETER")
	wantCmds = harness.Siren + " signal optical for 57min; " + harness.Relay + " stop; " + harness.Strobe + " signal optical for 57min; " + harness.Player + " stop"
	if got := taken(w); got != wantCmds {
		t.Fatalf("commands:\n%s\nwant\n%s", got, wantCmds)
	}
	if w.Out.Acoustic(harness.Siren) || !w.Out.Optical(harness.Siren) || !w.Out.Optical(harness.Lamp) {
		t.Fatalf("what is on: %+v", w.Out.Signals())
	}
	// the light duration over: everything is off, by the stop and by its own limit
	w.Advance(57 * time.Minute)
	if got := taken(w); got != harness.Siren+" stop; "+harness.Lamp+" stop; "+harness.Strobe+" stop" {
		t.Fatalf("commands: %s", got)
	}
	if on := w.Out.Signals(); len(on) != 0 {
		t.Fatalf("still on: %+v", on)
	}
	if v := w.View(haus); v.Alarm == nil || v.Status != engine.StatusArmedPerimeter {
		t.Fatalf("the memory goes with the acknowledgement only: %+v", v)
	}
	must(t, w.Engine.Acknowledge(haus, harness.User))
	if v := w.View(haus); v.Alarm != nil {
		t.Fatalf("the memory after the acknowledgement: %+v", v.Alarm)
	}
}

func TestInstantSensorAndSecondSensorDuringEntryDelay(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Door, true)
	want(t, w, "ENTRY_DELAY")
	// the door again: the delay runs on; a window: the alarm at once
	w.Sensor(harness.Door, false)
	w.Sensor(harness.Door, true)
	want(t, w, "ENTRY_DELAY")
	w.Advance(5 * time.Second)
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
	v := w.View(haus)
	if v.Alarm.First.Sensor != "Fenster Küche" || v.Mode != engine.ModeArmed || !v.Deadline.IsZero() {
		t.Fatalf("the alarm: %+v", v)
	}
	// the door once more while the alarm runs: no new delay, one more line in the memory
	w.Sensor(harness.Door, false)
	w.Sensor(harness.Door, true)
	want(t, w, "TRIGGERED")
	if v := w.View(haus); len(v.Alarm.More) != 1 || v.Alarm.More[0].Sensor != "Haustür" || v.Mode != engine.ModeArmed {
		t.Fatalf("the memory: %+v", v.Alarm)
	}
}

func TestEntryDelayOfZeroIsAnAlarmAtOnce(t *testing.T) {
	w := house(t, func(a *model.Area) { a.EntryDelay = 0 })
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Door, true)
	want(t, w, "TRIGGERED")
}

func TestSilenceStopsEverythingAndNothingStartsAgain(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
	taken(w)
	must(t, w.Engine.Silence(haus, harness.User))
	if got := taken(w); got != harness.Siren+" stop; "+harness.Lamp+" stop; "+harness.Relay+" stop; "+harness.Strobe+" stop; "+harness.Player+" stop" {
		t.Fatalf("commands: %s", got)
	}
	// the area shows the alarm until the alarm duration is over, silenced
	want(t, w, "TRIGGERED")
	if v := w.View(haus); !v.Silenced || v.Sounding || v.Lit {
		t.Fatalf("silenced: %+v", v)
	}
	// another window of the same alarm: nothing starts again
	w.Sensor(harness.Tilt, true)
	if got := taken(w); got != "" {
		t.Fatalf("commands after the silence: %s", got)
	}
	// smoke is another matter: it sounds
	w.Sensor(harness.Smoke, 1)
	if !w.Out.Acoustic(harness.Siren) || !w.Out.Acoustic(harness.Relay) || w.Out.Acoustic(harness.Strobe) {
		t.Fatalf("smoke after a silenced burglar alarm: %+v", w.Out.Signals())
	}
	must(t, w.Engine.Silence(haus, harness.Device))
	if on := w.Out.Signals(); len(on) != 0 {
		t.Fatalf("still on: %+v", on)
	}
	w.Advance(180 * time.Second)
	want(t, w, "ARMED_PERIMETER")
	// silence with nothing running still sends the stops
	taken(w)
	must(t, w.Engine.Silence(haus, harness.User))
	if got := taken(w); strings.Count(got, "stop") != 5 {
		t.Fatalf("commands: %s", got)
	}
}

func TestDisarmDuringAnAlarmKeepsTheMemory(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Window, true)
	taken(w)
	must(t, w.Engine.Disarm(haus, harness.User))
	want(t, w, "DISARMED")
	wantCmds := harness.Siren + " stop; " + harness.Lamp + " stop; " + harness.Relay + " stop; " + harness.Strobe + " stop; " + harness.Player + " stop; " + harness.Siren + " confirm disarmed for 3s"
	if got := taken(w); got != wantCmds {
		t.Fatalf("commands: %s", got)
	}
	if v := w.View(haus); v.Alarm == nil || v.Sounding || v.Lit {
		t.Fatalf("after the disarm: %+v", v)
	}
	// a disarm of a disarmed area still stops everything, and says nothing more
	n := len(w.Log(haus))
	must(t, w.Engine.Disarm(haus, harness.User))
	if got := taken(w); strings.Count(got, "stop") != 5 || strings.Contains(got, "confirm") || len(w.Log(haus)) != n {
		t.Fatalf("a second disarm: %s", got)
	}
}

func TestRetriggerUpToTheCount(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	for i := 1; i <= 4; i++ {
		w.Sensor(harness.Window, true)
		if i <= 3 {
			want(t, w, "TRIGGERED")
		} else {
			// the fourth activation is logged and remembered, and sounds nothing
			want(t, w, "ARMED_PERIMETER")
			if on := w.Out.Signals(); on[harness.Siren].Acoustic {
				t.Fatalf("the fourth alarm sounds: %+v", on)
			}
		}
		w.Sensor(harness.Window, false)
		w.Advance(180 * time.Second)
		want(t, w, "ARMED_PERIMETER")
	}
	if got := events(w); strings.Count(got, " alarm ") != 3 || !strings.Contains(got, "alarm_not_sounded") {
		t.Fatalf("log: %s", got)
	}
	if v := w.View(haus); len(v.Alarm.More) != 3 {
		t.Fatalf("the memory: %+v", v.Alarm)
	}
	// smoke has its own count
	w.Sensor(harness.Smoke, 3)
	want(t, w, "TRIGGERED")
	// the acknowledgement starts the count anew
	must(t, w.Engine.Acknowledge(haus, harness.User))
	want(t, w, "ARMED_PERIMETER")
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
}

func TestHazardAndPanicAlwaysAndTheStateStays(t *testing.T) {
	w := house(t)
	w.Sensor(harness.Smoke, "PRIMARY_ALARM")
	want(t, w, "TRIGGERED")
	if v := w.View(haus); v.Mode != engine.ModeDisarmed || v.Alarm.First.Kind != model.AlarmHazard {
		t.Fatalf("smoke while disarmed: %+v", v)
	}
	// the strobe is not for smoke
	if on := w.Out.Signals(); !on[harness.Siren].Acoustic || !on[harness.Relay].Acoustic || on[harness.Strobe].Acoustic || on[harness.Strobe].Optical {
		t.Fatalf("what is on: %+v", on)
	}
	// arming while the smoke alarm runs: the alarm goes on, the siren plays no tone over it
	taken(w)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	if got := taken(w); got != "" {
		t.Fatalf("commands: %s", got)
	}
	want(t, w, "TRIGGERED")
	w.Advance(180 * time.Second)
	want(t, w, "ARMED_PERIMETER")
	must(t, w.Engine.Disarm(haus, harness.User))
	must(t, w.Engine.Acknowledge(haus, harness.User))

	// the panic key, the panic command, the safe's door: an alarm in a disarmed area
	w.Sensor(harness.PanicKey, true)
	want(t, w, "TRIGGERED")
	if v := w.View(haus); v.Alarm.First.Kind != model.AlarmPanic || v.Mode != engine.ModeDisarmed {
		t.Fatalf("panic: %+v", v)
	}
	must(t, w.Engine.Disarm(haus, harness.User))
	must(t, w.Engine.Acknowledge(haus, harness.User))
	for _, src := range []engine.Source{harness.User, harness.Device, harness.RPC} {
		must(t, w.Engine.Panic(haus, src))
	}
	if v := w.View(haus); v.Alarm.First.Sensor != "panic (user:admin)" || len(v.Alarm.More) != 2 {
		t.Fatalf("the panic command: %+v", v.Alarm)
	}
	must(t, w.Engine.Acknowledge(haus, harness.User))
	w.Sensor(harness.Safe, true)
	if v := w.View(haus); v.Alarm.First.Kind != model.AlarmIntrusion || v.Status != engine.StatusTriggered {
		t.Fatalf("a sensor that is always active: %+v", v)
	}
}

func TestSilentAlarm(t *testing.T) {
	// the silent panic key: nothing acoustic; lights show unless the output says not to
	w := house(t)
	w.Sensor(harness.SilentKey, true)
	want(t, w, "TRIGGERED")
	wantCmds := harness.Siren + " signal optical for 1h; " + harness.Lamp + " signal optical for 1h"
	if got := taken(w); got != wantCmds {
		t.Fatalf("commands: %s", got)
	}
	if v := w.View(haus); !v.Alarm.First.Silent {
		t.Fatalf("the memory: %+v", v.Alarm)
	}
	// the loud key after it: now it sounds, for what is left of the alarm duration
	w.Advance(60 * time.Second)
	w.Sensor(harness.PanicKey, true)
	wantCmds = harness.Siren + " signal acoustic+optical for 2min; " + harness.Strobe + " signal acoustic+optical for 2min; " + harness.Player + " signal acoustic for 2min"
	if got := taken(w); got != wantCmds {
		t.Fatalf("commands: %s", got)
	}
	must(t, w.Engine.Acknowledge(haus, harness.User))

	// a silent area: burglary, tamper and panic are silent, smoke never is
	w = house(t, func(a *model.Area) { a.Silent = true })
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
	for ch, on := range w.Out.Signals() {
		if on.Acoustic {
			t.Fatalf("%s sounds at a silent alarm", ch)
		}
	}
	w.Sensor(harness.Smoke, 1)
	if !w.Out.Acoustic(harness.Siren) {
		t.Fatal("smoke is silent in a silent area")
	}
}

func TestMayBeOpenIsWatchedOnceClosed(t *testing.T) {
	w := house(t)
	w.Sensor(harness.Tilt, true)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	want(t, w, "ARMED_PERIMETER")
	if v := w.View(haus); len(v.Waiting) != 1 || v.Waiting[0] != harness.Tilt {
		t.Fatalf("waiting: %v", v.Waiting)
	}
	if got := events(w); !strings.HasSuffix(got, "armed waiting") {
		t.Fatalf("log: %s", got)
	}
	w.Sensor(harness.Tilt, false)
	if v := w.View(haus); len(v.Waiting) != 0 {
		t.Fatalf("waiting after it closed: %v", v.Waiting)
	}
	if got := events(w); !strings.HasSuffix(got, "waiting watched") {
		t.Fatalf("log: %s", got)
	}
	w.Sensor(harness.Tilt, true)
	want(t, w, "TRIGGERED")
}

func TestOpenAtTheEndOfTheExitDelayWaits(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	w.Sensor(harness.Door, true)
	w.Advance(30 * time.Second)
	// the door is still open: armed, the door named and watched once it closed
	want(t, w, "ARMED_FULL")
	if v := w.View(haus); len(v.Waiting) != 1 || v.Waiting[0] != harness.Door {
		t.Fatalf("waiting: %v", v.Waiting)
	}
	w.Sensor(harness.Door, false)
	w.Sensor(harness.Door, true)
	want(t, w, "ENTRY_DELAY")
}

func TestTamper(t *testing.T) {
	w := house(t)
	// disarmed: a warning, the log, and not ready
	w.Supervision(harness.WindowDevice, engine.CondTamper, true)
	want(t, w, "DISARMED")
	v := w.View(haus)
	if b := v.Blockers[model.LevelFull]; len(b) != 1 || b[0].Reason != engine.ReasonTamper || !v.Sensors[1].Tamper {
		t.Fatalf("not ready by tamper: %+v", v.Blockers)
	}
	w.Supervision(harness.WindowDevice, engine.CondTamper, false)
	if got := events(w); !strings.HasSuffix(got, "tamper tamper_end") {
		t.Fatalf("log: %s", got)
	}
	// armed: an alarm, with no entry delay
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.Door, true)
	want(t, w, "ENTRY_DELAY")
	w.Supervision(harness.WindowDevice, engine.CondTamper, true)
	want(t, w, "TRIGGERED")
	if v := w.View(haus); v.Alarm.First.Kind != model.AlarmTamper || v.Alarm.First.Sensor != "Fenster Küche" || v.Mode != engine.ModeArmed {
		t.Fatalf("the alarm: %+v", v)
	}
	must(t, w.Engine.Disarm(haus, harness.User))
	must(t, w.Engine.Acknowledge(haus, harness.User))
	w.Supervision(harness.WindowDevice, engine.CondTamper, false)
	w.Sensor(harness.Door, false)

	// the tamper loop, a sensor of its own: an alarm when armed, not ready when not
	w.Sensor(harness.TamperLoop, true)
	want(t, w, "DISARMED")
	if b := w.View(haus).Blockers[model.LevelPerimeter]; len(b) != 1 || b[0].Reason != engine.ReasonTamper {
		t.Fatalf("the loop open: %+v", b)
	}
	w.Sensor(harness.TamperLoop, false)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Sensor(harness.TamperLoop, true)
	want(t, w, "TRIGGERED")
	if v := w.View(haus); v.Alarm.First.Kind != model.AlarmTamper {
		t.Fatalf("the alarm: %+v", v.Alarm)
	}
}

func TestUnreachableAndLowBattery(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	// a warning and the log, no alarm
	w.Supervision(harness.WindowDevice, engine.CondUnreachable, true)
	w.Supervision(harness.WindowDevice, engine.CondLowBattery, true)
	w.Supervision(harness.SirenDevice, engine.CondUnreachable, true)
	want(t, w, "ARMED_PERIMETER")
	v := w.View(haus)
	if !v.Sensors[1].Unreachable || !v.Sensors[1].LowBattery || !v.Outputs[0].Unreachable {
		t.Fatalf("the warnings: %+v %+v", v.Sensors[1], v.Outputs[0])
	}
	w.Supervision(harness.WindowDevice, engine.CondUnreachable, false)
	w.Supervision(harness.WindowDevice, engine.CondLowBattery, false)
	w.Supervision(harness.WindowDevice, engine.CondLowBattery, false)
	w.Supervision("HmIP-RF/nobody", engine.CondTamper, true)
	w.Supervision(harness.WindowDevice, engine.Condition(9), true)
	if got := events(w); !strings.HasSuffix(got, "armed unreachable low_battery unreachable reachable battery_ok") {
		t.Fatalf("log: %s", got)
	}

	// where the area counts it as an alarm: a tamper alarm
	w = house(t, func(a *model.Area) { a.UnreachableIsAlarm = true })
	w.Supervision(harness.WindowDevice, engine.CondUnreachable, true)
	want(t, w, "DISARMED")
	w.Supervision(harness.WindowDevice, engine.CondUnreachable, false)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Supervision(harness.SirenDevice, engine.CondUnreachable, true)
	want(t, w, "ARMED_PERIMETER")
	w.Supervision(harness.WindowDevice, engine.CondUnreachable, true)
	want(t, w, "TRIGGERED")
	log := w.Log(haus)
	if e := log[len(log)-1]; e.Event != engine.LogAlarm || e.Kind != model.AlarmTamper || e.Detail != "unreachable" {
		t.Fatalf("log: %+v", e)
	}
}

func TestInterfaceDown(t *testing.T) {
	w := house(t)
	w.Engine.Interface("HmIP-RF", false)
	w.Engine.Interface("HmIP-RF", false)
	w.Engine.Interface("CUxD", false)
	v := w.View(haus)
	if len(v.InterfacesDown) != 1 || len(v.Blockers[model.LevelPerimeter]) != 8 || v.Blockers[model.LevelPerimeter][0].Reason != engine.ReasonInterface {
		t.Fatalf("an interface down: %+v", v)
	}
	// never an alarm, armed or not
	w.Engine.Interface("HmIP-RF", true)
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	w.Engine.Interface("BidCos-RF", false)
	want(t, w, "ARMED_PERIMETER")
	w.Engine.Interface("BidCos-RF", true)
	if got := events(w); !strings.HasSuffix(got, "interface_down interface_up armed interface_down interface_up") {
		t.Fatalf("log: %s", got)
	}
}

func TestSensorWithoutAValueBlocks(t *testing.T) {
	a := harness.House()
	w := harness.NewWorld(t, a)
	err := w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User)
	var nr *engine.NotReadyError
	if !errors.As(err, &nr) || len(nr.Blockers) != 4 || nr.Blockers[0].Reason != engine.ReasonUnknown {
		t.Fatalf("arming before any value: %v", err)
	}
	// a value that is none says nothing
	w.Sensor(harness.Window, nil)
	w.Sensor(harness.Window, []int{1})
	w.Sensor("HmIP-RF/nobody:1/STATE", true)
	if v := w.View(haus); v.Sensors[1].Known {
		t.Fatal("a value that is none made the sensor known")
	}
	// an entry of a list comes with its number and its name: the file may say either
	w.Sensor(harness.Window, model.Enum{Index: 0, Name: "CLOSED"})
	if v := w.View(haus); !v.Sensors[1].Known || v.Sensors[1].Active {
		t.Fatalf("a closed window: %+v", v.Sensors[1])
	}
	w.Sensor(harness.Window, model.Enum{Index: 1, Name: "OPEN"})
	w.Sensor(harness.Smoke, model.Enum{Index: 3, Name: "SECONDARY_ALARM"})
	w.Sensor(harness.Tilt, model.Enum{Index: 0, Name: "CLOSED"})
	if v := w.View(haus); !v.Sensors[1].Active || !v.Sensors[4].Active || v.Sensors[3].Active {
		t.Fatalf("entries by number: %+v", v.Sensors)
	}
	w.Sensor(harness.Smoke, model.Enum{Index: 2, Name: "INTRUSION_ALARM"})
	if v := w.View(haus); v.Sensors[4].Active {
		t.Fatal("an entry the file does not name is active")
	}
	w.Sensor(harness.Smoke, model.Enum{Index: 7, Name: "PRIMARY_ALARM"})
	if v := w.View(haus); !v.Sensors[4].Active {
		t.Fatal("an entry the file names by its name is not active")
	}
}

func TestOutputFailureIsAWarning(t *testing.T) {
	w := house(t)
	w.Engine.OutputResult(harness.Siren, errors.New("UNREACH"))
	w.Engine.OutputResult(harness.Siren, errors.New("UNREACH"))
	w.Engine.OutputResult("HmIP-RF/nobody:1", errors.New("x"))
	if v := w.View(haus); v.Outputs[0].Failed != "UNREACH" {
		t.Fatalf("the warning: %+v", v.Outputs[0])
	}
	w.Engine.OutputResult(harness.Lamp, errors.New(""))
	w.Engine.OutputResult(harness.Siren, nil)
	if v := w.View(haus); v.Outputs[0].Failed != "" || v.Outputs[1].Failed != "failed" {
		t.Fatalf("the warning: %+v", v.Outputs)
	}
	if got := events(w); !strings.HasSuffix(got, "output_failed output_failed output_ok") {
		t.Fatalf("log: %s", got)
	}
}

// The lite-rpc interface arms, disarms, silences and acknowledges only where the area's switch
// says so; a panic it may always raise.
func TestRPCOperatesOnlyWithTheSwitch(t *testing.T) {
	w := house(t)
	for _, l := range model.Levels {
		if err := w.Engine.Arm(haus, l, false, harness.RPC); err != engine.ErrNotAllowed {
			t.Fatalf("arm %s from the interface: %v", l, err)
		}
	}
	want(t, w, "DISARMED")
	if got := events(w); !strings.HasSuffix(got, "refused refused") {
		t.Fatalf("log: %s", got)
	}
	log := w.Log(haus)
	if e := log[len(log)-1]; e.Source != "rpc:hm2mqtt" || e.Detail != "arm full: not allowed for this source" {
		t.Fatalf("the refusal in the log: %+v", e)
	}
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	// armed at this very level: still no word for a client that may not
	if err := w.Engine.Arm(haus, model.LevelPerimeter, false, harness.RPC); err != engine.ErrNotAllowed {
		t.Fatalf("arm again from the interface: %v", err)
	}
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
	before := w.Store.State(haus)[0]
	taken(w)
	for name, f := range map[string]func(string, engine.Source) error{"disarm": w.Engine.Disarm, "silence": w.Engine.Silence, "acknowledge": w.Engine.Acknowledge} {
		if err := f(haus, harness.RPC); err != engine.ErrNotAllowed {
			t.Fatalf("%s from the interface: %v", name, err)
		}
		if err := f(haus, engine.Source{}); err != engine.ErrNotAllowed {
			t.Fatalf("%s without a source: %v", name, err)
		}
	}
	want(t, w, "TRIGGERED")
	if got := taken(w); got != "" {
		t.Fatalf("commands after the refusals: %s", got)
	}
	if !w.Out.Acoustic(harness.Siren) {
		t.Fatal("the siren stopped")
	}
	st, _ := engine.DecodeState(w.Store.State(haus)[0])
	old, _ := engine.DecodeState(before)
	if st.Mode != old.Mode || st.Episode == nil || st.Seq != old.Seq+6 {
		t.Fatalf("the state after the refusals: %+v", st)
	}
	log = w.Log(haus)
	if e := log[len(log)-1]; e.Event != engine.LogRefused {
		t.Fatalf("the refusal in the log: %+v", e)
	}
	if err := w.Engine.Arm(haus, model.LevelFull, false, engine.Source{}); err != engine.ErrNotAllowed {
		t.Fatalf("arming without a source: %v", err)
	}
	if err := w.Engine.Panic(haus, engine.Source{}); err != engine.ErrNotAllowed {
		t.Fatalf("panic without a source: %v", err)
	}
	// a panic is taken from the interface without the switch: it can only raise an alarm
	must(t, w.Engine.Panic(haus, harness.RPC))
	if v := w.View(haus); len(v.Alarm.More) != 1 || v.Alarm.More[0].Kind != model.AlarmPanic {
		t.Fatalf("the panic from the interface: %+v", v.Alarm)
	}

	w = house(t, func(a *model.Area) { a.RPCMayArm = true })
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.RPC))
	want(t, w, "ARMED_PERIMETER")
	w.Sensor(harness.Window, true)
	must(t, w.Engine.Silence(haus, harness.RPC))
	must(t, w.Engine.Disarm(haus, harness.RPC))
	must(t, w.Engine.Acknowledge(haus, harness.RPC))
	want(t, w, "DISARMED")
}

func TestUnknownArea(t *testing.T) {
	w := house(t)
	if err := w.Engine.Arm("garage", model.LevelFull, false, harness.User); err != engine.ErrUnknownArea {
		t.Fatal(err)
	}
	if _, ok := w.Engine.View("garage"); ok {
		t.Fatal("a view of no area")
	}
	if err := w.Engine.Remove("garage"); err != engine.ErrUnknownArea {
		t.Fatal(err)
	}
}

func TestExitDelayAtPerimeter(t *testing.T) {
	w := house(t, func(a *model.Area) { a.ExitDelay.Perimeter = model.Duration(10 * time.Second) })
	must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User))
	want(t, w, "ARMING")
	if got := taken(w); got != harness.Siren+" confirm exit_delay_perimeter for 10s" {
		t.Fatalf("commands: %s", got)
	}
	// a disarm during the exit delay
	must(t, w.Engine.Disarm(haus, harness.User))
	want(t, w, "DISARMED")
	w.Advance(time.Minute)
	want(t, w, "DISARMED")
}

// The alarm memory lists the first activation and the next 32; beyond them it counts.
func TestAlarmMemoryIsBounded(t *testing.T) {
	w := house(t)
	for i := 0; i < 40; i++ {
		must(t, w.Engine.Panic(haus, harness.User))
	}
	v := w.View(haus)
	if len(v.Alarm.More) != engine.MaxMemory || v.Alarm.Dropped != 40-1-engine.MaxMemory {
		t.Fatalf("the memory: %d more, %d dropped", len(v.Alarm.More), v.Alarm.Dropped)
	}
	w.Restart()
	if again := w.View(haus); again.Alarm.Dropped != v.Alarm.Dropped {
		t.Fatal("the count is not kept")
	}
}

// An interface that only an output of the area is on, and what the file's change takes out of
// the state: counted activations of a sensor and of a device that are gone.
func TestInterfaceOfAnOutputAndPruning(t *testing.T) {
	a := model.NewArea("garage", "Garage")
	a.UnreachableIsAlarm = true
	a.Sensors = []model.Sensor{
		{Datapoint: mustRef("HmIP-RF/000A:1/STATE"), Kind: model.KindWindow, Levels: []model.Level{model.LevelPerimeter}},
		{Datapoint: mustRef("HmIP-RF/000C:1/STATE"), Kind: model.KindWindow, Levels: []model.Level{model.LevelPerimeter}},
	}
	a.Outputs = []model.Output{{Channel: "BidCos-RF/OEQ1:1", Type: model.OutputSwitch, On: []model.AlarmKind{model.AlarmIntrusion}}}
	w := harness.NewWorld(t, a)
	w.Quiet(a)
	w.Engine.Interface("BidCos-RF", false)
	if v := w.View("garage"); len(v.InterfacesDown) != 1 {
		t.Fatalf("an output's interface: %+v", v.InterfacesDown)
	}
	must(t, w.Engine.Arm("garage", model.LevelPerimeter, false, harness.User))
	w.Sensor("HmIP-RF/000A:1/STATE", true)
	w.Supervision("HmIP-RF/000C", engine.CondUnreachable, true)
	st, _ := engine.DecodeState(w.Store.State("garage")[0])
	if len(st.Tripped) != 2 {
		t.Fatalf("counted: %v", st.Tripped)
	}
	// both sensors leave the file: nothing of them stays in the state
	b := a.Clone()
	b.Sensors = nil
	must(t, w.Engine.Put(b, harness.User))
	st, _ = engine.DecodeState(w.Store.State("garage")[0])
	if len(st.Tripped) != 0 || len(st.Waiting) != 0 {
		t.Fatalf("after the change: %+v", st)
	}
}

// Whoever arms from the hallway stands in front of the motion detector, and a detector holds
// its report for a while: motion does not block the arming. A detector that still reports
// motion when the area becomes armed is named and watched from its next "no motion" on.
func TestMotionDoesNotBlockArming(t *testing.T) {
	w := house(t)
	w.Sensor(harness.Motion, true)
	if b := w.View(haus).Blockers[model.LevelFull]; len(b) != 0 {
		t.Fatalf("motion blocks: %+v", b)
	}
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.Device))
	want(t, w, "ARMING")
	// gone before the exit delay ends: watched from the start
	w.Sensor(harness.Motion, false)
	w.Advance(30 * time.Second)
	want(t, w, "ARMED_FULL")
	if v := w.View(haus); len(v.Waiting) != 0 {
		t.Fatalf("waiting: %v", v.Waiting)
	}
	w.Sensor(harness.Motion, true)
	want(t, w, "TRIGGERED")
	must(t, w.Engine.Disarm(haus, harness.User))
	must(t, w.Engine.Acknowledge(haus, harness.User))

	// still reporting at the end of the exit delay: named, and watched once it is over
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	w.Advance(30 * time.Second)
	want(t, w, "ARMED_FULL")
	if v := w.View(haus); len(v.Waiting) != 1 || v.Waiting[0] != harness.Motion {
		t.Fatalf("waiting: %v", v.Waiting)
	}
	w.Sensor(harness.Motion, false)
	w.Sensor(harness.Motion, true)
	want(t, w, "TRIGGERED")
	// a detector without a value, or one that is unreachable, blocks like any sensor
	w = harness.NewWorld(t, harness.House())
	for _, s := range harness.House().Sensors {
		if dp := s.Datapoint.String(); dp != harness.Motion {
			w.Sensor(dp, false)
		}
	}
	if b := w.View(haus).Blockers[model.LevelFull]; len(b) != 1 || b[0].Reason != engine.ReasonUnknown {
		t.Fatalf("a detector without a value: %+v", b)
	}
}
