package engine_test

import (
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// last answers the newest entry of the area's log.
func last(t *testing.T, w *harness.World) engine.Entry {
	t.Helper()
	log := w.Log(haus)
	if len(log) == 0 {
		t.Fatal("the log is empty")
	}
	return log[len(log)-1]
}

// A control device - a key of the key fob, a code of the keypad - arms, disarms and raises the
// panic alarm, with the area's switch for the lite-rpc interface off: the two have nothing to
// do with each other. The log names the device.
func TestAControlDeviceArmsAndDisarms(t *testing.T) {
	w := house(t)
	if w.Areas[0].RPCMayArm {
		t.Fatal("the fixture lets lite-rpc clients arm")
	}
	w.Press(harness.KeyFull)
	want(t, w, "ARMING")
	if e := last(t, w); e.Event != engine.LogExitDelay || e.Source != "device:Schlüsselbund Vollschutz" {
		t.Fatalf("the arming in the log: %+v", e)
	}
	if got := taken(w); got != harness.Siren+" confirm exit_delay_full for 30s" {
		t.Fatalf("commands: %s", got)
	}
	// the keypad's unlock: a control device without a name is logged by its datapoint
	w.Advance(5 * time.Second)
	w.Press(harness.PadUnlock)
	want(t, w, "DISARMED")
	if e := last(t, w); e.Event != engine.LogDisarmed || e.Source != "device:"+harness.PadUnlock {
		t.Fatalf("the disarm in the log: %+v", e)
	}
	// the keypad's lock arms at the level its entry says; the same press again is nothing
	w.Press(harness.PadLock)
	w.Advance(30 * time.Second)
	want(t, w, "ARMED_FULL")
	n := len(w.Log(haus))
	w.Press(harness.KeyFull)
	if len(w.Log(haus)) != n {
		t.Fatalf("armed again at the same level: %+v", last(t, w))
	}
	// the other level: refused (disarm first), and the log says who asked
	w.Press(harness.KeyPerimeter)
	want(t, w, "ARMED_FULL")
	if e := last(t, w); e.Event != engine.LogRefused || e.Source != "device:Schlüsselbund Hüllschutz" || e.Detail != "arm perimeter: armed at the other level" {
		t.Fatalf("the refusal in the log: %+v", e)
	}
	// panic: an alarm with the key's name, like a panic sensor's
	taken(w)
	w.Press(harness.KeyPanic)
	want(t, w, "TRIGGERED")
	v := w.View(haus)
	if a := v.Alarm.First; a.Kind != model.AlarmPanic || a.Sensor != "Schlüsselbund Panik" || a.Datapoint != harness.KeyPanic {
		t.Fatalf("the panic alarm: %+v", a)
	}
	if !w.Out.Acoustic(harness.Siren) {
		t.Fatal("the siren is silent")
	}
	// the disarm key ends it all: every output is told to stop
	taken(w)
	w.Press(harness.KeyDisarm)
	want(t, w, "DISARMED")
	got := taken(w)
	for _, ch := range []string{harness.Siren, harness.Lamp, harness.Relay, harness.Strobe, harness.Player} {
		if !strings.Contains(got, ch+" stop") {
			t.Fatalf("%s was not told to stop: %s", ch, got)
		}
	}
	if on := w.Out.Signals(); len(on) != 0 {
		t.Fatalf("still on: %v", on)
	}
	// the view says when each was pressed last
	v = w.View(haus)
	if len(v.Controls) != 6 || v.Controls[2].Label != "Schlüsselbund Unscharf" || v.Controls[2].Action != model.ActionDisarm || !v.Controls[2].LastPress.Equal(w.Clock.Now()) {
		t.Fatalf("the control devices: %+v", v.Controls)
	}
	// a press of a datapoint no area has as a control device is nothing - a sensor's neither
	n = len(w.Log(haus))
	w.Press("HmIP-RF/NOBODY:1/PRESS_SHORT")
	w.Press(harness.PanicKey)
	if len(w.Log(haus)) != n || w.View(haus).Status != engine.StatusDisarmed {
		t.Fatalf("a press of no control device: %+v", last(t, w))
	}
}

// A control device does not arm over a sensor that is not in order - unless the area lets
// control devices arm anyway: then exactly those sensors are bypassed, and the log names them.
func TestAControlDeviceAndAnOpenWindow(t *testing.T) {
	w := house(t)
	w.Sensor(harness.Window, true)
	w.Press(harness.KeyFull)
	want(t, w, "DISARMED")
	if e := last(t, w); e.Event != engine.LogRefused || e.Source != "device:Schlüsselbund Vollschutz" || e.Detail != "arm full: not ready" || strings.Join(e.Sensors, ",") != "Fenster Küche" {
		t.Fatalf("the refusal in the log: %+v", e)
	}

	w = house(t, func(a *model.Area) { a.ControlsMayBypass = true })
	w.Sensor(harness.Window, true)
	w.Press(harness.KeyFull)
	want(t, w, "ARMING")
	if v := w.View(haus); len(v.Bypassed) != 1 || v.Bypassed[0] != harness.Window {
		t.Fatalf("bypassed: %v", v.Bypassed)
	}
	log := w.Log(haus)
	if e := log[len(log)-2]; e.Event != engine.LogBypassed || strings.Join(e.Sensors, ",") != "Fenster Küche" || e.Source != "device:Schlüsselbund Vollschutz" {
		t.Fatalf("the bypass in the log: %+v", e)
	}
	// with nothing in the way nothing is bypassed
	w.Press(harness.KeyDisarm)
	w.Sensor(harness.Window, false)
	w.Press(harness.KeyPerimeter)
	want(t, w, "ARMED_PERIMETER")
	if v := w.View(haus); len(v.Bypassed) != 0 {
		t.Fatalf("bypassed with everything closed: %v", v.Bypassed)
	}
}

// What a control device reports about itself is logged and shown, and never an alarm: a key
// fob leaves the house with its owner, a keypad that is tampered with blocks itself.
func TestAControlDevicesConditions(t *testing.T) {
	w := house(t, func(a *model.Area) { a.UnreachableIsAlarm = true })
	w.Press(harness.KeyPerimeter)
	want(t, w, "ARMED_PERIMETER")
	w.Supervision(harness.FobDevice, engine.CondUnreachable, true)
	w.Supervision(harness.FobDevice, engine.CondLowBattery, true)
	w.Supervision(harness.PadDevice, engine.CondTamper, true)
	want(t, w, "ARMED_PERIMETER")
	if v := w.View(haus); v.Alarm != nil {
		t.Fatalf("an alarm of a control device's condition: %+v", v.Alarm)
	}
	if got := events(w); !strings.HasSuffix(got, "armed unreachable low_battery tamper") {
		t.Fatalf("log: %s", got)
	}
	log := w.Log(haus)
	if e := log[len(log)-2]; len(e.Sensors) != 4 || e.Sensors[0] != "Schlüsselbund Vollschutz" {
		t.Fatalf("the battery in the log: %+v", e)
	}
	v := w.View(haus)
	if c := v.Controls[0]; !c.Unreachable || !c.LowBattery || c.Tamper {
		t.Fatalf("the key fob: %+v", c)
	}
	if c := v.Controls[4]; !c.Tamper || c.Unreachable {
		t.Fatalf("the keypad: %+v", c)
	}
	// away or not: the key still disarms when its press arrives
	w.Press(harness.KeyDisarm)
	want(t, w, "DISARMED")
	// after a restart with the conditions as they were: still no alarm
	w.Press(harness.KeyPerimeter)
	w.Restart()
	w.Replay()
	want(t, w, "ARMED_PERIMETER")
	if v := w.View(haus); v.Alarm != nil || !v.Controls[4].Tamper {
		t.Fatalf("after the restart: %+v", v)
	}
}

// A press is an event: it is acted on once. The arming it led to is kept across a restart,
// the press is not given again, and when it happened is forgotten with the process.
func TestAPressIsNotKeptAcrossARestart(t *testing.T) {
	w := house(t)
	w.Press(harness.KeyPerimeter)
	w.Restart()
	w.Replay()
	want(t, w, "ARMED_PERIMETER")
	if v := w.View(haus); !v.Controls[1].LastPress.IsZero() {
		t.Fatalf("the press after the restart: %+v", v.Controls[1])
	}
	if got := events(w); !strings.HasSuffix(got, "armed resumed") {
		t.Fatalf("log: %s", got)
	}
}

// The control devices follow the area's file: one that leaves it does nothing any more, and an
// interface only control devices are on is the area's interface too.
func TestControlDevicesFollowTheFile(t *testing.T) {
	a := model.NewArea("tor", "Tor")
	a.ExitDelay.Full = 0
	a.Controls = []model.Control{
		{Datapoint: mustRef("BidCos-RF/OEQ0000009:1/PRESS_SHORT"), Name: "Wandtaster oben", Action: model.ActionArmFull},
		{Datapoint: mustRef("BidCos-RF/OEQ0000009:2/PRESS_SHORT"), Name: "Wandtaster unten", Action: model.ActionDisarm},
	}
	w := harness.NewWorld(t, a)
	w.Engine.Interface("HmIP-RF", false)
	w.Engine.Interface("BidCos-RF", false)
	v := w.View("tor")
	if len(v.InterfacesDown) != 1 || v.InterfacesDown[0] != "BidCos-RF" {
		t.Fatalf("interfaces down: %v", v.InterfacesDown)
	}
	w.Engine.Interface("BidCos-RF", true)
	w.Press("BidCos-RF/OEQ0000009:1/PRESS_SHORT")
	if v := w.View("tor"); v.Status != engine.StatusArmedFull || v.Controls[0].LastPress.IsZero() {
		t.Fatalf("armed by the wall button: %+v", v)
	}
	// the upper button leaves the file: its press is nothing, and when it was pressed is gone
	b := a.Clone()
	b.Controls = b.Controls[1:]
	must(t, w.Engine.Put(b, harness.User))
	must(t, w.Engine.Disarm("tor", harness.User))
	w.Press("BidCos-RF/OEQ0000009:1/PRESS_SHORT")
	if v := w.View("tor"); v.Status != engine.StatusDisarmed || len(v.Controls) != 1 {
		t.Fatalf("after the button left: %+v", v)
	}
	must(t, w.Engine.Put(a, harness.User))
	if v := w.View("tor"); !v.Controls[0].LastPress.IsZero() {
		t.Fatalf("a press remembered of a control device that had left: %+v", v.Controls[0])
	}
	// a key of two areas does its work in both
	c := model.NewArea("hof", "Hof")
	c.Controls = []model.Control{{Datapoint: mustRef("BidCos-RF/OEQ0000009:1/PRESS_SHORT"), Action: model.ActionArmPerimeter}}
	must(t, w.Engine.Put(c, harness.User))
	w.Press("BidCos-RF/OEQ0000009:1/PRESS_SHORT")
	if x, y := w.View("tor"), w.View("hof"); x.Status != engine.StatusArmedFull || y.Status != engine.StatusArmedPerimeter {
		t.Fatalf("one key, two areas: %s, %s", x.Status, y.Status)
	}
}

// The engine says whether it does its work: no area waits for a timer that should have come
// long ago. It is what the daemon asks before it tells the system's watchdog "alive".
func TestHealthy(t *testing.T) {
	w := house(t)
	if err := w.Engine.Healthy(5 * time.Second); err != nil {
		t.Fatalf("an engine with nothing to wait for: %v", err)
	}
	must(t, w.Engine.Arm(haus, model.LevelFull, false, harness.User))
	if err := w.Engine.Healthy(5 * time.Second); err != nil {
		t.Fatalf("an exit delay that runs: %v", err)
	}
	// the timer does not come: 40 s on, the exit delay of 30 s is still not over
	w.Clock.Set(w.Clock.Now().Add(40 * time.Second))
	if err := w.Engine.Healthy(15 * time.Second); err != nil {
		t.Fatalf("within the slack: %v", err)
	}
	err := w.Engine.Healthy(5 * time.Second)
	if err == nil || err.Error() != "area haus: a deadline is overdue by 10s" {
		t.Fatalf("a timer that did not come: %v", err)
	}
	// it comes after all: in order again
	w.Advance(0)
	want(t, w, "ARMED_FULL")
	if err := w.Engine.Healthy(5 * time.Second); err != nil {
		t.Fatalf("after the timer came: %v", err)
	}
}
