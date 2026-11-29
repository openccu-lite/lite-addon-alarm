package device_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/fakesys"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The whole way once: the sensors are read, the area arms, the door opens, the entry delay
// runs out, the siren sounds for the alarm duration and is quiet again, the light stays.
func TestAlarmThroughTheDevices(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	b := start(t, clk, sys, harness.House())
	b.ready()
	b.settle()
	// at the start every output got its stop
	if n := len(sys.Writes()); n != 5 {
		t.Fatalf("writes at the start: %d: %+v", n, sys.Writes())
	}
	if err := b.eng.Arm("haus", model.LevelPerimeter, false, harness.User); err != nil {
		t.Fatal(err)
	}
	b.settle()
	sys.Report(harness.Door, 1)
	eventually(t, "the entry delay runs", func() bool { return b.view().Status.String() == "ENTRY_DELAY" })
	b.settle()
	if d := sys.Doing(harness.Siren); d.Acoustic != "DELAYED_EXTERNALLY_ARMED" {
		t.Fatalf("during the entry delay the siren does %+v", d)
	}
	b.advance(30 * time.Second)
	b.settle()
	if got := b.view().Status.String(); got != "TRIGGERED" {
		t.Fatalf("after the entry delay: %s", got)
	}
	d := sys.Doing(harness.Siren)
	if d.Acoustic != "FREQUENCY_RISING" || d.Optical != "BLINKING_ALTERNATELY_REPEATING" || d.Forever {
		t.Fatalf("the siren does %+v", d)
	}
	if left := d.Until.Sub(clk.Now()); left > 180*time.Second || left < 175*time.Second {
		t.Fatalf("the siren sounds for another %s", left)
	}
	if d := sys.Doing(harness.Lamp); !d.On || d.Forever {
		t.Fatalf("the lamp does %+v", d)
	}
	if d := sys.Doing(harness.Relay); !d.On || d.Forever || d.Until.Sub(clk.Now()) > 180*time.Second {
		t.Fatalf("the relay does %+v", d)
	}
	if d := sys.Doing(harness.Player); d.Acoustic != "SOUNDFILE_003" || d.Forever || d.Until.Sub(clk.Now()) > 180*time.Second {
		t.Fatalf("the player does %+v", d)
	}
	b.advance(181 * time.Second)
	b.settle()
	if d := sys.Doing(harness.Player); d.Acoustic != "" {
		t.Fatalf("after the alarm duration the player does %+v", d)
	}
	if d := sys.Doing(harness.Siren); d.Acoustic != "" || d.Optical == "" {
		t.Fatalf("after the alarm duration the siren does %+v", d)
	}
	if d := sys.Doing(harness.Relay); d.On {
		t.Fatalf("after the alarm duration the relay does %+v", d)
	}
	if err := b.eng.Disarm("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	b.settle()
	for _, ch := range []string{harness.Siren, harness.Lamp, harness.Relay, harness.Strobe} {
		if d := sys.Doing(ch); d.On || (d.Acoustic != "" && d.Acoustic != "DISARMED") || (d.Optical != "" && d.Optical != "CONFIRMATION_SIGNAL_0") {
			t.Errorf("after the disarm %s does %+v", ch, d)
		}
	}
	if u := sys.Unlimited(); len(u) != 0 {
		t.Errorf("switched on without a time limit: %v", u)
	}
	for _, w := range sys.Writes() {
		if w.Fault != "" {
			t.Errorf("a device refused %+v", w)
		}
	}
}

// alarm brings the house to a running burglar alarm at full protection: every output is on.
func alarm(t *testing.T, b *bench) {
	t.Helper()
	b.ready()
	b.settle()
	if err := b.eng.Arm("haus", model.LevelPerimeter, false, harness.User); err != nil {
		t.Fatal(err)
	}
	b.settle()
	b.sys.Report(harness.Window, 1)
	eventually(t, "the alarm", func() bool { return b.view().Status.String() == "TRIGGERED" })
	b.settle()
	for _, ch := range []string{harness.Siren, harness.Lamp, harness.Relay, harness.Strobe} {
		if d := b.sys.Doing(ch); !d.On && d.Acoustic == "" && d.Optical == "" {
			t.Fatalf("at the alarm %s does nothing", ch)
		}
	}
}

func isOn(d fakesys.Doing) bool { return d.On || d.Acoustic != "" || d.Optical != "" }

// Silence always works: with the radio module's duty cycle used up - every command that
// switches on is refused, and so are the first stops - the stops are sent again until every
// output is off, they go before everything else, and no tone is sent.
func TestSilenceUnderASaturatedDutyCycle(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	b := start(t, clk, sys, harness.House())
	alarm(t, b)
	sys.SetDutyCycle("HmIP-RF", 100)
	sys.SetDutyCycle("BidCos-RF", 100)
	eventually(t, "the outputs know the duty cycle", func() bool {
		d, ok := b.layer.Outputs.DutyCycle("HmIP-RF")
		return ok && d == 100
	})
	refused := map[string]int{}
	sys.Fail(func(w fakesys.Write) string {
		on := w.Values["STATE"] == true
		if l, ok := w.Values["LEVEL"].(float64); ok && l > 0 {
			on = true
		}
		if a, ok := w.Values["ACOUSTIC_ALARM_SELECTION"].(float64); ok && (a != 0 || w.Values["OPTICAL_ALARM_SELECTION"] != 0.0) {
			on = true
		}
		if refused[w.Channel()]++; on || refused[w.Channel()] <= 2 {
			return "duty cycle exceeded"
		}
		return ""
	})
	before := len(sys.Writes())
	if err := b.eng.Silence("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	b.advance(time.Minute)
	for _, ch := range []string{harness.Siren, harness.Lamp, harness.Relay, harness.Strobe, harness.Player} {
		if d := sys.Doing(ch); isOn(d) {
			t.Errorf("after silence %s does %+v", ch, d)
		}
	}
	writes := sys.Writes()[before:]
	if len(writes) != 15 {
		t.Errorf("%d writes after silence, want three for each of the five outputs: %+v", len(writes), writes)
	}
	// and a disarm in the same weather: the stops again, and no tone
	before = len(sys.Writes())
	if err := b.eng.Disarm("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	b.advance(time.Minute)
	for _, w := range sys.Writes()[before:] {
		if a, _ := w.Values["ACOUSTIC_ALARM_SELECTION"].(float64); a != 0 {
			t.Errorf("a tone at a duty cycle of 100 %%: %+v", w)
		}
	}
	if n := len(sys.Writes()) - before; n != 5 {
		t.Errorf("%d writes after the disarm, want one stop for each output", n)
	}
	if u := sys.Unlimited(); len(u) != 0 {
		t.Errorf("switched on without a time limit: %v", u)
	}
}

// A restart in the middle of an alarm: the outputs are commanded again, for the time that is
// left and not a second more.
func TestRestartDuringAnAlarm(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	b := start(t, clk, sys, harness.House())
	alarm(t, b)
	// (what the engine says; the devices were told a little less, in whole seconds)
	until, lamp := b.view().AlarmUntil, b.view().LightUntil
	if d := sys.Doing(harness.Siren); d.Until.After(until) || sys.Doing(harness.Lamp).Until.After(lamp) {
		t.Fatalf("the siren sounds until %s, the engine says %s", d.Until, until)
	}
	b.advance(100 * time.Second)
	before := len(sys.Writes())
	b.restart()
	eventually(t, "the reading after the restart", func() bool { return b.layer.Reader.Rounds() >= 1 })
	b.settle()
	if n := len(sys.Writes()) - before; n != 5 {
		t.Fatalf("%d writes after the restart: %+v", n, sys.Writes()[before:])
	}
	d := sys.Doing(harness.Siren)
	if d.Acoustic == "" || d.Until.After(until) || until.Sub(d.Until) > 2*time.Second {
		t.Errorf("after the restart the siren sounds until %s, before until %s", d.Until, until)
	}
	if d := sys.Doing(harness.Lamp); !d.On || d.Until.After(lamp) || lamp.Sub(d.Until) > 2*time.Second {
		t.Errorf("after the restart the lamp is on until %s, before until %s", d.Until, lamp)
	}
	if got := b.view().Status.String(); got != "TRIGGERED" {
		t.Errorf("after the restart: %s", got)
	}
	// the window is still open: read again, it is not a second alarm
	if m := b.view().Alarm; m == nil || len(m.More) != 0 {
		t.Errorf("the alarm memory after the restart: %+v", m)
	}
}

// Until the sensors are read the area does not arm; the devices' conditions and a key count.
func TestSensorsThroughTheDevices(t *testing.T) {
	clk, sys := newSystem(t)
	b := start(t, clk, sys, harness.House())
	eventually(t, "the first reading", func() bool { return b.layer.Reader.Rounds() >= 1 })
	// nothing is in the store: only the keys are known
	if s := b.sensor(harness.Door); s.Known {
		t.Fatalf("the door is known without a value: %+v", s)
	}
	if s := b.sensor(harness.PanicKey); !s.Known || s.Active {
		t.Fatalf("a key that was not pressed: %+v", s)
	}
	err := b.eng.Arm("haus", model.LevelFull, false, harness.User)
	if nr, ok := err.(*engine.NotReadyError); !ok || len(nr.Blockers) < 5 || nr.Blockers[0].Reason != engine.ReasonUnknown {
		t.Fatalf("arming over unknown sensors: %v", err)
	}
	// the devices report: the area is ready
	for _, dp := range []string{harness.Door, harness.Window, harness.Tilt, harness.Safe, harness.Smoke} {
		sys.Report(dp, 0)
	}
	sys.Report(harness.Motion, false)
	sys.Report(harness.TamperLoop, false)
	b.ready()
	// a handle that is tilted counts as open - the file names no values
	sys.Report(harness.Tilt, 1)
	eventually(t, "the tilted handle", func() bool { return b.sensor(harness.Tilt).Active })
	if err := b.eng.Arm("haus", model.LevelFull, false, harness.User); err != nil {
		t.Fatal(err)
	}
	b.advance(31 * time.Second)
	// the tamper contact of a watched sensor's device: a tamper alarm
	sys.Report("HmIP-RF/000A0000000002:0/SABOTAGE", true)
	eventually(t, "the tamper alarm", func() bool { v := b.view(); return v.Alarm != nil && v.Alarm.First.Kind == model.AlarmTamper })
	if err := b.eng.Disarm("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	if err := b.eng.Acknowledge("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	// the smoke detector's own alarm, by the entry's name in the file - whether armed or not
	sys.Report(harness.Smoke, 1)
	eventually(t, "the smoke alarm", func() bool { v := b.view(); return v.Alarm != nil && v.Alarm.First.Kind == model.AlarmHazard })
	sys.Report(harness.Smoke, 0)
	if err := b.eng.Acknowledge("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	// each press of a key is a panic alarm
	for i := 0; i < 2; i++ {
		sys.Report(harness.PanicKey, true)
		eventually(t, "the panic alarm", func() bool { v := b.view(); return v.Alarm != nil && v.Alarm.First.Kind == model.AlarmPanic })
		if err := b.eng.Acknowledge("haus", harness.User); err != nil {
			t.Fatal(err)
		}
	}
	b.settle()
	if u := sys.Unlimited(); len(u) != 0 {
		t.Errorf("switched on without a time limit: %v", u)
	}
	// a low battery and a device that is away show on the sensor
	sys.Report("HmIP-RF/000A0000000003:0/LOW_BAT", true)
	sys.Report("HmIP-RF/000A0000000003:0/UNREACH", true)
	eventually(t, "the motion detector's conditions", func() bool { s := b.sensor(harness.Motion); return s.LowBattery && s.Unreachable })
	if ev := b.events(); !has(ev, engine.LogLowBattery) || !has(ev, engine.LogUnreachable) || !has(ev, engine.LogTamper) {
		t.Errorf("the log: %v", ev)
	}
}

// The control devices through the devices: a key fob's keys and a keypad's code arm and disarm
// the area, with the area's switch for the lite-rpc interface off; each press counts once, and
// the store's own reading of a key is no press.
func TestControlDevicesThroughTheDevices(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	b := start(t, clk, sys, harness.House())
	b.ready()
	if b.areas[0].RPCMayArm {
		t.Fatal("the fixture lets lite-rpc clients arm")
	}
	status := func(want engine.Status) func() bool { return func() bool { return b.view().Status == want } }
	sys.Report(harness.KeyPerimeter, true)
	eventually(t, "armed at perimeter by the key", status(engine.StatusArmedPerimeter))
	// what the store reads by itself, and a key that says "false", change nothing
	sys.Sweep(harness.KeyDisarm, true)
	sys.Report(harness.KeyDisarm, false)
	sys.Report(harness.PadUnlock, true)
	eventually(t, "disarmed by the keypad's code", status(engine.StatusDisarmed))
	if ev := b.events(); !has(ev, engine.LogArmed) || !has(ev, engine.LogDisarmed) {
		t.Fatalf("the log: %v", ev)
	}
	sys.Report(harness.PadLock, true)
	eventually(t, "arming by the keypad's code", status(engine.StatusArming))
	b.advance(31 * time.Second)
	eventually(t, "armed in full by the keypad's code", status(engine.StatusArmedFull))
	// the panic key: the siren sounds - with its time limit - until the disarm key is pressed
	sys.Report(harness.KeyPanic, true)
	eventually(t, "the panic alarm", func() bool {
		v := b.view()
		return v.Alarm != nil && v.Alarm.First.Kind == model.AlarmPanic && v.Alarm.First.Sensor == "Schlüsselbund Panik"
	})
	b.settle()
	if d := sys.Doing(harness.Siren); d.Acoustic == "" || d.Forever {
		t.Fatalf("the siren after the panic key: %+v", d)
	}
	sys.Report(harness.KeyDisarm, true)
	eventually(t, "disarmed by the key", status(engine.StatusDisarmed))
	// (the siren says "disarmed" with its own tone, for three seconds)
	b.advance(4 * time.Second)
	if d := sys.Doing(harness.Siren); d.Acoustic != "" || d.Optical != "" {
		t.Fatalf("the siren after the disarm key: %+v", d)
	}
	if u := sys.Unlimited(); len(u) != 0 {
		t.Errorf("switched on without a time limit: %v", u)
	}
	// the key fob's battery and the keypad's tamper contact show, and are no alarm
	if err := b.eng.Acknowledge("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	sys.Report(harness.KeyPerimeter, true)
	eventually(t, "armed again", status(engine.StatusArmedPerimeter))
	sys.Report("HmIP-RF/000E0000000001:0/LOW_BAT", true)
	sys.Report("HmIP-RF/000F0000000001:0/SABOTAGE", true)
	eventually(t, "the control devices' conditions", func() bool { c := b.view().Controls; return c[0].LowBattery && c[4].Tamper })
	if v := b.view(); v.Alarm != nil || v.Status != engine.StatusArmedPerimeter {
		t.Fatalf("an alarm of a control device's condition: %+v", v.Alarm)
	}
	// a restart of the device layer's reader reads no press that is long over
	if v := b.view(); v.Controls[1].LastPress.IsZero() || !v.Controls[3].LastPress.Before(v.Controls[1].LastPress) {
		t.Fatalf("when the keys were pressed: %+v", v.Controls)
	}
}

// An output that fails is told to the engine, and when it answers again.
func TestOutputResults(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	sys.Fail(func(w fakesys.Write) string {
		if w.Channel() == harness.Lamp {
			return "Failure"
		}
		return ""
	})
	b := start(t, clk, sys, harness.House())
	b.ready()
	b.settle()
	eventually(t, "the failed output", func() bool { return has(b.events(), engine.LogOutputFailed) })
	for _, o := range b.view().Outputs {
		if (o.Failed != "") != (o.Channel == harness.Lamp) {
			t.Errorf("the output %s: failed %q", o.Channel, o.Failed)
		}
	}
	sys.Fail(nil)
	b.advance(2 * time.Minute)
	eventually(t, "the output answers again", func() bool { return has(b.events(), engine.LogOutputOK) })
	// an interface that stops and comes back shows in the log, and the area is not ready meanwhile
	sys.Stop("HmIP-RF")
	eventually(t, "the interface is down", func() bool { return len(b.view().InterfacesDown) == 1 })
	if err := b.eng.Arm("haus", model.LevelFull, false, harness.User); err == nil {
		t.Error("armed with an interface down")
	}
	sys.Start("HmIP-RF")
	b.ready()
	if ev := b.events(); !has(ev, engine.LogInterfaceDown) || !has(ev, engine.LogInterfaceUp) {
		t.Errorf("the log: %v", ev)
	}
}

// The check of a file against the system's devices, as the page will ask for it before saving.
func TestLayerCheck(t *testing.T) {
	clk, sys := newSystem(t)
	sys.Add("HMW-LC-Sw2-DR", "WIR0000001")
	sys.Add("HmIP-BSL", "000B0000000009")
	b := start(t, clk, sys, harness.House())
	problems, err := b.layer.Check(context.Background(), harness.House())
	if err != nil || len(problems) != 0 {
		t.Fatalf("the house: %v %v", problems, err)
	}
	a := harness.House()
	a.Outputs = append(a.Outputs,
		model.Output{Channel: "BidCos-Wired/WIR0000001:3", Type: model.OutputSwitch, On: []model.AlarmKind{model.AlarmIntrusion}},
		model.Output{Channel: "HmIP-RF/000B0000000009:8", Type: model.OutputLight, On: []model.AlarmKind{model.AlarmIntrusion}},
		model.Output{Channel: "HmIP-RF/000B0000000009:4", Type: model.OutputLight, On: []model.AlarmKind{model.AlarmIntrusion}})
	a.Sensors[0].Active = []any{"AUF"}
	// control devices: a key's long press, and a key the system does not have
	for _, dp := range []string{"HmIP-RF/000E0000000001:1/PRESS_LONG", "HmIP-RF/000E0000000077:1/PRESS_SHORT"} {
		ref, _ := model.ParseRef(dp)
		a.Controls = append(a.Controls, model.Control{Datapoint: ref, Action: model.ActionDisarm})
	}
	problems, err = b.layer.Check(context.Background(), a)
	if err != nil || len(problems) != 5 {
		t.Fatalf("problems: %v %v", problems, err)
	}
	if p := problems[3]; p.Control != "HmIP-RF/000E0000000001:1/PRESS_LONG" || p.Sensor != "" || p.Output != "" {
		t.Errorf("the control device's problem: %+v", p)
	}
	for i, want := range []string{"sensor " + harness.Door + `: active: STATE has no entry "AUF"`, "output BidCos-Wired/WIR0000001:3: the channel has no ON_TIME", "output HmIP-RF/000B0000000009:8: the channel has no ON_TIME",
		"control device HmIP-RF/000E0000000001:1/PRESS_LONG: PRESS_LONG is not a press a control device takes", "control device HmIP-RF/000E0000000077:1/PRESS_SHORT: the system has no such channel"} {
		if !strings.HasPrefix(problems[i].Error(), want) {
			t.Errorf("problem %d: %v", i, problems[i])
		}
	}
	sys.Break(true)
	b.layer.Catalog.Forget("HmIP-RF")
	if _, err := b.layer.Check(context.Background(), a); err == nil {
		t.Error("a check without a system")
	}
}
