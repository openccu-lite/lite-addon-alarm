package engine_test

import (
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// away arms the house at full protection and waits until its outdoor sensors count.
func away(t *testing.T, w *harness.World) {
	t.Helper()
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	w.Advance(30*time.Second + engine.PrealarmGrace)
	want(t, w, "ARMED_FULL")
	w.Out.Take()
}

func sensorOf(t *testing.T, w *harness.World, dp string) engine.SensorView {
	t.Helper()
	for _, s := range w.View(haus).Sensors {
		if s.Datapoint == dp {
			return s
		}
	}
	t.Fatalf("no sensor %s", dp)
	return engine.SensorView{}
}

// The pre-alarm: while the area is armed at full protection, a camera's call switches the lamp
// inside on for a time - no siren, no alarm, nothing in the alarm memory. It ends by itself,
// and for the cooldown after it no new one starts.
func TestPrealarm(t *testing.T) {
	w := house(t)
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	w.Advance(30 * time.Second)
	want(t, w, "ARMED_FULL")
	w.Out.Take()
	// whoever armed the area leaves past the camera: for a minute it does not count
	w.Hook(harness.Camera)
	if v := w.View(haus); v.Prealarm != nil || taken(w) != "" || sensorOf(t, w, harness.Camera).LastActive.IsZero() {
		t.Fatalf("a call right after the arming: %+v", v.Prealarm)
	}
	w.Advance(engine.PrealarmGrace)
	n := len(w.Log(haus))
	w.Hook(harness.Camera)
	want(t, w, "ARMED_FULL")
	v := w.View(haus)
	if p := v.Prealarm; p == nil || !p.Running || p.Sensor != "Kamera Einfahrt" || !p.At.Equal(w.Clock.Now()) || p.Until.Sub(p.At) != 5*time.Minute || p.Quiet.Sub(p.Until) != 5*time.Minute {
		t.Fatalf("the pre-alarm: %+v", v.Prealarm)
	}
	if v.Alarm != nil || v.Sounding || v.Lit {
		t.Fatalf("a pre-alarm is no alarm: %+v", v)
	}
	if got := taken(w); got != harness.Lamp+" signal optical for 5min" {
		t.Fatalf("commands: %s", got)
	}
	if e := last(t, w); e.Event != engine.LogPrealarm || strings.Join(e.Sensors, ",") != "Kamera Einfahrt" || len(w.Log(haus)) != n+1 {
		t.Fatalf("the log: %+v", e)
	}
	cam := sensorOf(t, w, harness.Camera)
	if !cam.Known || !cam.Active || cam.ActiveUntil.Sub(w.Clock.Now()) != engine.WebhookHold || !cam.ActiveSince.Equal(w.Clock.Now()) {
		t.Fatalf("the camera: %+v", cam)
	}
	// the camera calls again and again: it stays active, and nothing new happens. The time it
	// is held active moves on in steps, so that not every call is written to the disk
	kept := string(w.Store.State(haus)[0])
	w.Advance(5 * time.Second)
	w.Hook(harness.Camera)
	if string(w.Store.State(haus)[0]) != kept {
		t.Fatal("a call five seconds after the last was written to the state")
	}
	w.Advance(15 * time.Second)
	w.Hook(harness.Camera)
	if cam := sensorOf(t, w, harness.Camera); cam.ActiveUntil.Sub(w.Clock.Now()) != engine.WebhookHold || string(w.Store.State(haus)[0]) == kept {
		t.Fatalf("the camera after a call twenty seconds on: %+v", cam)
	}
	if len(w.Log(haus)) != n+1 || taken(w) != "" {
		t.Fatalf("calls of a camera that is active already: %s", events(w))
	}
	// a minute without a call: the camera is inactive again
	w.Advance(engine.WebhookHold)
	if cam := sensorOf(t, w, harness.Camera); cam.Active || !cam.ActiveUntil.IsZero() || !cam.ActiveSince.IsZero() {
		t.Fatalf("the camera a minute after its last call: %+v", cam)
	}
	// ... and calls again while the pre-alarm runs: no second one
	w.Hook(harness.Camera)
	if len(w.Log(haus)) != n+1 || taken(w) != "" {
		t.Fatalf("a call during the pre-alarm: %s", events(w))
	}
	// five minutes after its start it is over: the lamp is told to stop
	w.Advance(5*time.Minute - 80*time.Second)
	if p := w.View(haus).Prealarm; p == nil || p.Running {
		t.Fatalf("after its time: %+v", p)
	}
	if got := taken(w); got != harness.Lamp+" stop" {
		t.Fatalf("commands at the end: %s", got)
	}
	if e := last(t, w); e.Event != engine.LogPrealarmEnd {
		t.Fatalf("the log at the end: %+v", e)
	}
	// the cooldown: a new activation within it starts nothing
	w.Advance(4 * time.Minute)
	w.Hook(harness.Camera)
	if p := w.View(haus).Prealarm; p.Running || taken(w) != "" || last(t, w).Event != engine.LogPrealarmEnd {
		t.Fatalf("during the cooldown: %+v", p)
	}
	// after it the next one does
	w.Advance(2 * time.Minute)
	w.Hook(harness.Camera)
	if p := w.View(haus).Prealarm; !p.Running || last(t, w).Event != engine.LogPrealarm {
		t.Fatalf("after the cooldown: %+v", p)
	}
	if v := w.View(haus); v.Alarm != nil {
		t.Fatalf("the alarm memory after pre-alarms: %+v", v.Alarm)
	}
	// left alone, everything ends
	w.Advance(2 * time.Hour)
	if on := w.Out.Signals(); len(on) != 0 || w.Clock.Pending() != 0 {
		t.Fatalf("two hours on: %v, %d timers", on, w.Clock.Pending())
	}
}

// Only an area that is armed at full protection has a pre-alarm: disarmed, at perimeter and in
// the exit delay the outdoor sensors are shown and do nothing.
func TestNoPrealarmUnlessArmedInFull(t *testing.T) {
	for name, arm := range map[string]func(w *harness.World){
		"disarmed":   func(*harness.World) {},
		"perimeter":  func(w *harness.World) { must(t, w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User)) },
		"exit delay": func(w *harness.World) { must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User)) },
	} {
		w := house(t)
		arm(w)
		w.Advance(20 * time.Second)
		w.Out.Take()
		n := len(w.Log(haus))
		w.Hook(harness.Camera)
		w.Sensor(harness.Garden, true)
		v := w.View(haus)
		if v.Prealarm != nil || taken(w) != "" || len(w.Log(haus)) != n || v.Alarm != nil {
			t.Fatalf("%s: %+v, log %s", name, v.Prealarm, events(w))
		}
		// the page still shows them: the garden's detector active, the camera called just now
		if g, c := sensorOf(t, w, harness.Garden), sensorOf(t, w, harness.Camera); !g.Active || g.LastActive.IsZero() || c.Active || c.LastActive.IsZero() || !c.Known {
			t.Fatalf("%s: the sensors %+v %+v", name, g, c)
		}
		// they are never in the way of an arming
		if len(v.Blockers) != 0 {
			t.Fatalf("%s: an outdoor sensor blocks: %+v", name, v.Blockers)
		}
	}
}

// An outdoor motion detector: it counts when it becomes active, not while it stays so; one that
// is active at the arming counts once it was inactive; and what its device reports is never an
// alarm.
func TestOutdoorMotionDetector(t *testing.T) {
	w := house(t, func(a *model.Area) { a.UnreachableIsAlarm = true })
	w.Sensor(harness.Garden, true)
	away(t, w)
	n := len(w.Log(haus))
	// still the motion of whoever left: said again, it is nothing
	w.Sensor(harness.Garden, true)
	if w.View(haus).Prealarm != nil || len(w.Log(haus)) != n {
		t.Fatalf("a detector that was active at the arming: %s", events(w))
	}
	w.Sensor(harness.Garden, false)
	w.Sensor(harness.Garden, true)
	if p := w.View(haus).Prealarm; p == nil || !p.Running || p.Sensor != "Bewegung Garten" {
		t.Fatalf("the garden's detector: %+v", p)
	}
	if g := sensorOf(t, w, harness.Garden); !g.ActiveSince.Equal(w.Clock.Now()) || !g.ActiveUntil.IsZero() {
		t.Fatalf("the detector's times: %+v", g)
	}
	w.Advance(10 * time.Second)
	w.Sensor(harness.Garden, false)
	if g := sensorOf(t, w, harness.Garden); !g.ActiveSince.IsZero() || g.Active {
		t.Fatalf("the detector after its motion: %+v", g)
	}
	w.Sensor(harness.Garden, false)
	// its tamper contact, and that it cannot be reached: logged, no alarm
	w.Supervision("HmIP-RF/000A0000000009", engine.CondTamper, true)
	w.Supervision("HmIP-RF/000A0000000009", engine.CondUnreachable, true)
	if v := w.View(haus); v.Alarm != nil || v.Status != engine.StatusArmedFull {
		t.Fatalf("an alarm of an outdoor sensor's device: %+v", v.Alarm)
	}
	if got := events(w); !strings.HasSuffix(got, "prealarm tamper unreachable") {
		t.Fatalf("log: %s", got)
	}
	// during the minute after the arming a detector's motion is not counted - and not later
	// either, while it lasts
	must(t, w.Engine.Disarm(haus, harness.User))
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	w.Advance(40 * time.Second)
	w.Sensor(harness.Garden, true)
	w.Advance(engine.PrealarmGrace)
	w.Sensor(harness.Garden, true)
	if p := w.View(haus).Prealarm; p != nil {
		t.Fatalf("motion that began while whoever armed was leaving: %+v", p)
	}
}

// Disarming ends a pre-alarm and stops its outputs; so does "silence".
func TestPrealarmEndsWithTheDisarmAndTheSilence(t *testing.T) {
	w := house(t)
	away(t, w)
	w.Hook(harness.Camera)
	taken(w)
	must(t, w.Engine.Silence(haus, harness.User))
	if p := w.View(haus).Prealarm; p == nil || p.Running || w.Out.Optical(harness.Lamp) {
		t.Fatalf("after the silence: %+v", p)
	}
	if got := taken(w); !strings.Contains(got, harness.Lamp+" stop") {
		t.Fatalf("commands: %s", got)
	}
	// (silenced, it does not come back within its cooldown)
	w.Advance(2 * time.Minute)
	w.Hook(harness.Camera)
	if w.View(haus).Prealarm.Running {
		t.Fatal("a pre-alarm again right after the silence")
	}
	w.Advance(10 * time.Minute)
	w.Hook(harness.Camera)
	if !w.View(haus).Prealarm.Running || !w.Out.Optical(harness.Lamp) {
		t.Fatal("no pre-alarm after the cooldown")
	}
	taken(w)
	must(t, w.Engine.Disarm(haus, harness.User))
	if v := w.View(haus); v.Prealarm != nil || w.Out.Optical(harness.Lamp) || sensorOf(t, w, harness.Camera).Active {
		t.Fatalf("after the disarm: %+v", v.Prealarm)
	}
	if w.Clock.Pending() != 0 {
		t.Fatalf("%d timers after the disarm", w.Clock.Pending())
	}
}

// With the area's switch the outdoor sensors can raise the alarm: a second one within the
// window of another, or one that stays active for as long as the area says.
func TestPrealarmBecomesAnAlarm(t *testing.T) {
	w := house(t, func(a *model.Area) { a.Prealarm.Escalate = true })
	away(t, w)
	w.Hook(harness.Camera)
	w.Advance(90 * time.Second)
	w.Sensor(harness.Garden, true)
	want(t, w, "TRIGGERED")
	v := w.View(haus)
	if a := v.Alarm.First; a.Kind != model.AlarmIntrusion || a.Sensor != "Bewegung Garten" || a.Datapoint != harness.Garden {
		t.Fatalf("the alarm: %+v", a)
	}
	if !w.Out.Acoustic(harness.Siren) || !w.Out.Acoustic(harness.Relay) {
		t.Fatal("the siren is silent")
	}
	log := w.Log(haus)
	esc, alarm := log[len(log)-2], log[len(log)-1]
	if esc.Event != engine.LogPrealarmAlarm || esc.Detail != "a second outdoor sensor within 2min" || strings.Join(esc.Sensors, ",") != "Bewegung Garten" ||
		alarm.Event != engine.LogAlarm || alarm.Detail != "pre-alarm: a second outdoor sensor within 2min" {
		t.Fatalf("the log: %+v %+v", esc, alarm)
	}
	// what was counted is not counted again: the garden's detector alone, later, is no alarm
	must(t, w.Engine.Silence(haus, harness.User))
	must(t, w.Engine.Acknowledge(haus, harness.User))
	w.Sensor(harness.Garden, false)
	w.Advance(30 * time.Second)
	w.Sensor(harness.Garden, true)
	if v := w.View(haus); v.Alarm != nil {
		t.Fatalf("one sensor after the alarm: %+v", v.Alarm)
	}

	// further apart than the window: two pre-alarm activations, no alarm
	w = house(t, func(a *model.Area) { a.Prealarm.Escalate, a.Prealarm.Sustain = true, 0 })
	away(t, w)
	w.Hook(harness.Camera)
	w.Advance(2*time.Minute + time.Second)
	w.Sensor(harness.Garden, true)
	if v := w.View(haus); v.Alarm != nil || v.Status != engine.StatusArmedFull {
		t.Fatalf("two sensors further apart than the window: %+v", v.Alarm)
	}
	// ... and exactly at its end it still is one
	w = house(t, func(a *model.Area) { a.Prealarm.Escalate = true })
	away(t, w)
	w.Sensor(harness.Garden, true)
	w.Sensor(harness.Garden, false)
	w.Advance(2 * time.Minute)
	w.Hook(harness.Camera)
	if v := w.View(haus); v.Alarm == nil || v.Alarm.First.Sensor != "Kamera Einfahrt" {
		t.Fatalf("two sensors exactly the window apart: %+v", v.Alarm)
	}
	// without the switch: never
	w = house(t)
	away(t, w)
	w.Hook(harness.Camera)
	w.Sensor(harness.Garden, true)
	w.Advance(10 * time.Minute)
	if v := w.View(haus); v.Alarm != nil {
		t.Fatalf("an alarm of outdoor sensors in an area that does not say so: %+v", v.Alarm)
	}
}

// One sensor that stays active: an alarm after the area's time for it - the detector that goes
// on reporting motion, the camera that goes on calling. A break starts the time anew.
func TestOutdoorSensorThatStaysActive(t *testing.T) {
	w := house(t, func(a *model.Area) { a.Prealarm.Escalate = true })
	away(t, w)
	w.Sensor(harness.Garden, true)
	w.Advance(3*time.Minute - time.Second)
	want(t, w, "ARMED_FULL")
	w.Advance(time.Second)
	want(t, w, "TRIGGERED")
	if e := last(t, w); e.Event != engine.LogAlarm || e.Detail != "pre-alarm: active for 3min" || strings.Join(e.Sensors, ",") != "Bewegung Garten" {
		t.Fatalf("the log: %+v", e)
	}
	// it stays active: no second alarm of it
	w.Advance(10 * time.Minute)
	if v := w.View(haus); len(v.Alarm.More) != 0 {
		t.Fatalf("a second alarm of the same motion: %+v", v.Alarm)
	}

	// the camera: every call holds it active for a minute
	w = house(t, func(a *model.Area) { a.Prealarm.Escalate = true })
	away(t, w)
	for i := 0; i < 5; i++ {
		w.Hook(harness.Camera)
		w.Advance(40 * time.Second)
	}
	want(t, w, "TRIGGERED")
	if a := w.View(haus).Alarm.First; a.Sensor != "Kamera Einfahrt" || a.At.Sub(harness.Start) != 90*time.Second+3*time.Minute {
		t.Fatalf("the alarm of a camera that went on calling: %+v", a)
	}
	// a break of more than its hold: the time starts anew, and two minutes of calls are none
	w = house(t, func(a *model.Area) { a.Prealarm.Escalate = true })
	away(t, w)
	for i := 0; i < 3; i++ {
		w.Hook(harness.Camera)
		w.Advance(40 * time.Second)
	}
	w.Advance(30 * time.Second)
	for i := 0; i < 3; i++ {
		w.Hook(harness.Camera)
		w.Advance(40 * time.Second)
	}
	if v := w.View(haus); v.Alarm != nil {
		t.Fatalf("an alarm of two short visits: %+v", v.Alarm)
	}
	// with the time set to 0 one sensor alone never is one
	w = house(t, func(a *model.Area) { a.Prealarm.Escalate, a.Prealarm.Sustain = true, 0 })
	away(t, w)
	w.Sensor(harness.Garden, true)
	w.Advance(time.Hour)
	if v := w.View(haus); v.Alarm != nil || w.Clock.Pending() != 0 {
		t.Fatalf("one sensor with no time for it: %+v, %d timers", v.Alarm, w.Clock.Pending())
	}
}

// During the entry delay the escalation is the alarm at once, like any sensor without the delay.
func TestPrealarmEscalatesDuringTheEntryDelay(t *testing.T) {
	w := house(t, func(a *model.Area) { a.Prealarm.Escalate, a.EntryDelay = true, model.Duration(5*time.Minute) })
	away(t, w)
	w.Hook(harness.Camera)
	w.Sensor(harness.Door, true)
	want(t, w, "ENTRY_DELAY")
	w.Sensor(harness.Garden, true)
	want(t, w, "TRIGGERED")
	if v := w.View(haus); v.Mode != engine.ModeArmed || v.Alarm.First.Sensor != "Bewegung Garten" {
		t.Fatalf("after the escalation: %+v", v)
	}
}

// The outputs of a pre-alarm: a light and a siren's light for its duration - never longer than
// the area's light duration -, a switch as long, a siren never sounds; an alarm takes them over.
func TestPrealarmOutputs(t *testing.T) {
	w := house(t, func(a *model.Area) {
		a.Prealarm.Duration = model.Duration(2 * time.Minute)
		a.Outputs[0].Prealarm, a.Outputs[2].Prealarm = true, true
		a.Output(harness.Player).Prealarm = true
	})
	away(t, w)
	w.Hook(harness.Camera)
	if got := taken(w); got != harness.Siren+" signal optical for 2min; "+harness.Lamp+" signal optical for 2min; "+harness.Relay+" signal acoustic for 2min; "+harness.Player+" signal acoustic for 2min" {
		t.Fatalf("commands: %s", got)
	}
	if w.Out.Acoustic(harness.Siren) || w.View(haus).Sounding {
		t.Fatal("a siren sounds for a pre-alarm")
	}
	// a window opens: the alarm has the outputs, with its own times
	w.Advance(30 * time.Second)
	w.Sensor(harness.Window, true)
	want(t, w, "TRIGGERED")
	if !w.Out.Acoustic(harness.Siren) {
		t.Fatal("the siren is silent at the alarm")
	}
	// the pre-alarm's time ends during the alarm: nothing of the alarm stops
	w.Advance(90 * time.Second)
	if p := w.View(haus).Prealarm; p.Running || !w.Out.Acoustic(harness.Siren) || !w.Out.Optical(harness.Lamp) {
		t.Fatalf("the alarm after the pre-alarm's end: %+v", p)
	}
	if v := w.Out.Violations(); len(v) != 0 {
		t.Fatalf("the outputs' rules: %v", v)
	}

	// a light duration shorter than the pre-alarm's: the light duration it is
	w = house(t, func(a *model.Area) { a.LightDuration = a.AlarmDuration })
	away(t, w)
	w.Hook(harness.Camera)
	if got := taken(w); got != harness.Lamp+" signal optical for 3min" {
		t.Fatalf("commands with a short light duration: %s", got)
	}
}

// A restart during a pre-alarm resumes it: the lamp is commanded for the time that is left, the
// camera is still held active, a detector that is still active is not counted again - and with
// the area's switch its time towards the alarm runs on.
func TestRestartDuringAPrealarm(t *testing.T) {
	w := house(t, func(a *model.Area) { a.Prealarm.Escalate = true })
	away(t, w)
	w.Sensor(harness.Garden, true)
	w.Advance(70 * time.Second)
	before := w.View(haus)
	w.Restart()
	w.Replay()
	v := w.View(haus)
	if p := v.Prealarm; p == nil || !p.Running || !p.Until.Equal(before.Prealarm.Until) || v.Alarm != nil {
		t.Fatalf("after the restart: %+v", v.Prealarm)
	}
	if got := taken(w); !strings.Contains(got, harness.Lamp+" signal optical for 3min50s") || !w.Out.Optical(harness.Lamp) {
		t.Fatalf("the lamp after the restart: %s", got)
	}
	if got := events(w); !strings.HasSuffix(got, "prealarm resumed") {
		t.Fatalf("log: %s", got)
	}
	// three minutes after the motion began - across the restart - it is the alarm
	w.Advance(110 * time.Second)
	want(t, w, "TRIGGERED")

	// a state from before there were pre-alarms: armed in full, the outdoor sensors count at once
	w = house(t)
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	w.Advance(31 * time.Second)
	st, err := engine.DecodeState(w.Store.State(haus)[0])
	must(t, err)
	st.Pre = nil
	w.Engine.Close()
	w.Store.SetState(haus, 0, engine.EncodeState(st))
	w.Restart()
	w.Replay()
	w.Hook(harness.Camera)
	if p := w.View(haus).Prealarm; p == nil || !p.Running {
		t.Fatalf("an area armed by a version before the pre-alarm: %+v", p)
	}
}

// The area's file changes while it is armed: an outdoor sensor that left it is forgotten, a
// call of what is no webhook of the area is nothing, and a clock that was set back never makes
// a pre-alarm longer than its time.
func TestPrealarmFollowsTheFile(t *testing.T) {
	w := house(t, func(a *model.Area) { a.Prealarm.Escalate = true })
	away(t, w)
	w.Hook(harness.Camera)
	// the camera leaves the file: what it did is forgotten, and the garden's detector alone is
	// no second sensor
	a := w.Areas[0].Clone()
	a.Sensors = a.Sensors[:len(a.Sensors)-1]
	w.Areas[0] = a
	must(t, w.Engine.Put(a, harness.User))
	w.Hook(harness.Camera)
	w.Sensor(harness.Garden, true)
	if v := w.View(haus); v.Alarm != nil || len(v.Sensors) != 10 {
		t.Fatalf("after the camera left the file: %+v", v.Alarm)
	}
	// what is no webhook: a call of a device's datapoint, a value for a webhook
	w = house(t)
	away(t, w)
	n := len(w.Log(haus))
	w.Hook(harness.Garden)
	w.Hook("Webhook/nobody:1/MOTION")
	w.Sensor(harness.Camera, true)
	if v := w.View(haus); v.Prealarm != nil || len(w.Log(haus)) != n || sensorOf(t, w, harness.Camera).Active {
		t.Fatalf("what is no call of a webhook: %+v", v.Prealarm)
	}
	// the clock is set back an hour during a pre-alarm: it still ends after its five minutes
	w.Hook(harness.Camera)
	w.Clock.Jump(-time.Hour)
	w.Hook(harness.Camera)
	v := w.View(haus)
	if left := v.Prealarm.Until.Sub(w.Clock.Now()); left > 5*time.Minute || sensorOf(t, w, harness.Camera).ActiveUntil.Sub(w.Clock.Now()) > engine.WebhookHold {
		t.Fatalf("a pre-alarm for %s after the clock was set back", left)
	}
	w.Advance(5 * time.Minute)
	if p := w.View(haus).Prealarm; p.Running || w.Out.Optical(harness.Lamp) {
		t.Fatalf("still running: %+v", p)
	}
}
