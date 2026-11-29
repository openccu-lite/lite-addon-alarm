package device_test

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/fakesys"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// judge holds every write the devices got to the first promise, read from what arrived on the
// wire: whatever switches something on carries a time limit - a siren a duration of at least a
// second and, sounding, at most the longest alarm duration; a switch or a light an on-time of
// more than nothing and at most the longest light duration; an MP3 player a duration of 1 to
// 600 seconds and never endless repetitions.
func judge(t testing.TB, writes []fakesys.Write) {
	t.Helper()
	for _, w := range writes {
		if a, siren := w.Values["ACOUSTIC_ALARM_SELECTION"].(float64); siren {
			n, _ := w.Values["DURATION_VALUE"].(float64)
			unit, _ := w.Values["DURATION_UNIT"].(float64)
			if _, optical := w.Values["OPTICAL_ALARM_SELECTION"].(float64); !optical || len(w.Values) != 4 || unit != 0 || n < 1 || n > 3600 || (a != 0 && n > 600) {
				t.Fatalf("a siren's write that breaks the rule: %+v", w)
			}
			continue
		}
		if _, player := w.Values["DURATION_VALUE"].(float64); player {
			// an MP3 player: a volume, seconds, 1 to 600 of them; playing, a sound file and
			// repetitions short of endless (15)
			n, _ := w.Values["DURATION_VALUE"].(float64)
			unit, _ := w.Values["DURATION_UNIT"].(float64)
			l, _ := w.Values["LEVEL"].(float64)
			_, sound := w.Values["SOUNDFILE"].(float64)
			rep, reps := w.Values["REPETITIONS"].(float64)
			playing := l > 0
			if unit != 0 || n < 1 || n > 600 || !w.Doubles["LEVEL"] || (playing && (!sound || !reps || rep >= 15 || len(w.Values) != 5)) || (!playing && len(w.Values) != 3) {
				t.Fatalf("a player's write that breaks the rule: %+v", w)
			}
			continue
		}
		on := w.Values["STATE"] == true
		if l, ok := w.Values["LEVEL"].(float64); ok && l > 0 {
			on = true
		}
		if secs, timed := w.Values["ON_TIME"].(float64); on && (!timed || secs <= 0 || secs > 3600 || !w.Doubles["ON_TIME"]) {
			t.Fatalf("switched on without a time limit: %+v", w)
		}
	}
}

// Whole histories through the engine, the device layer and the devices: arming and disarming,
// alarms of every kind, devices that fail and interfaces that stop, restarts, a duty cycle
// that comes and goes. Held at every step and at the end:
//
//   - no siren without a time limit - no device was ever switched on without one, by what
//     arrived at it (judge) and by what it then did (the fake's own account);
//   - no output is on beyond the engine's deadline for it;
//   - silence always works: once the devices answer again, a disarm leaves nothing on.
func TestHistoriesThroughTheDevices(t *testing.T) {
	n := 12
	if testing.Short() {
		n = 3
	}
	for seed := 0; seed < n; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) { history(t, int64(seed)) })
	}
}

func history(t *testing.T, seed int64) {
	rng := rand.New(rand.NewSource(seed))
	clk, sys := newSystem(t)
	quiet(sys)
	b := start(t, clk, sys, harness.House())
	b.ready()
	outputs := []string{harness.Siren, harness.Lamp, harness.Relay, harness.Strobe, harness.Player}
	failing := map[string]bool{}
	sys.Fail(func(w fakesys.Write) string {
		if failing[w.Channel()] {
			return "Failure"
		}
		return ""
	})
	sensors := []struct {
		dp      string
		on, off any
	}{
		{harness.Door, 1, 0}, {harness.Window, 1, 0}, {harness.Motion, true, false}, {harness.Tilt, 2, 0},
		{harness.Smoke, 1, 0}, {harness.TamperLoop, true, false}, {harness.Safe, 1, 0},
		{"HmIP-RF/000A0000000002:0/SABOTAGE", true, false}, {"HmIP-RF/000B0000000001:0/UNREACH", true, false},
	}
	checked := 0
	check := func() {
		t.Helper()
		b.layer.Outputs.Settle()
		writes := sys.Writes()
		judge(t, writes[checked:])
		checked = len(writes)
		if u := sys.Unlimited(); len(u) != 0 {
			t.Fatalf("switched on without a time limit: %v", u)
		}
		v := b.view()
		now := clk.Now()
		for _, ch := range outputs {
			d := sys.Doing(ch)
			switch {
			case !isOn(d):
			case d.Forever:
				t.Fatalf("%s is on without an end: %+v", ch, d)
			case d.Until.Sub(now) > model.MaxLightDuration.Std():
				t.Fatalf("%s is on for %s", ch, d.Until.Sub(now))
			case d.Acoustic != "" && !v.Sounding && d.Until.Sub(now) > model.MaxDelay.Std():
				t.Fatalf("%s sounds for another %s and the engine has no alarm sounding", ch, d.Until.Sub(now))
			}
		}
	}
	for step := 0; step < 60; step++ {
		switch r := rng.Intn(20); {
		case r < 3:
			_ = b.eng.Arm("haus", []model.Level{model.LevelPerimeter, model.LevelFull}[rng.Intn(2)], rng.Intn(2) == 0, harness.User)
		case r < 5:
			_ = b.eng.Disarm("haus", harness.User)
		case r < 6:
			_ = b.eng.Silence("haus", harness.User)
		case r < 7:
			_ = b.eng.Acknowledge("haus", harness.User)
		case r < 8:
			_ = b.eng.Panic("haus", harness.Device)
		case r < 12:
			s := sensors[rng.Intn(len(sensors))]
			v := s.on
			if rng.Intn(2) == 0 {
				v = s.off
			}
			sys.Report(s.dp, v)
			time.Sleep(time.Millisecond)
		case r < 13:
			// a key is pressed: a panic sensor, or one of the control devices - the key fob's four
			// keys and the keypad's code
			sys.Report([]string{harness.PanicKey, harness.SilentKey, harness.KeyFull, harness.KeyPerimeter, harness.KeyDisarm, harness.KeyPanic, harness.PadLock, harness.PadUnlock}[rng.Intn(8)], true)
			time.Sleep(time.Millisecond)
		case r < 16:
			b.advance([]time.Duration{300 * time.Millisecond, 3 * time.Second, 31 * time.Second, 181 * time.Second, time.Hour}[rng.Intn(5)])
		case r < 17:
			ch := outputs[rng.Intn(len(outputs))]
			sys.Fail(nil)
			failing[ch] = !failing[ch]
			sys.Fail(func(w fakesys.Write) string {
				if failing[w.Channel()] {
					return "Failure"
				}
				return ""
			})
		case r < 18:
			sys.SetDutyCycle("HmIP-RF", float64(rng.Intn(101)))
		case r < 19:
			iface := []string{"HmIP-RF", "BidCos-RF"}[rng.Intn(2)]
			sys.Stop(iface)
			b.advance(time.Duration(rng.Intn(20)) * time.Second)
			check()
			sys.Start(iface)
		default:
			check()
			b.restart()
		}
		check()
	}
	// the devices answer again, and the house is disarmed: nothing is left on
	sys.Fail(nil)
	sys.SetDutyCycle("HmIP-RF", 0)
	for _, s := range sensors {
		sys.Report(s.dp, s.off)
	}
	// the reports reach the engine in their order, some time later: one that changes something
	// to see, sent last, says when all before it have arrived
	for _, v := range []bool{!b.sensor(harness.Motion).Active, false} {
		sys.Report(harness.Motion, v)
		eventually(t, "the last reports arrived", func() bool { return b.sensor(harness.Motion).Active == v && len(b.view().InterfacesDown) == 0 })
	}
	if err := b.eng.Disarm("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	if err := b.eng.Acknowledge("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	b.advance(3 * time.Minute)
	check()
	for _, ch := range outputs {
		if d := sys.Doing(ch); isOn(d) {
			t.Errorf("after the disarm %s does %+v", ch, d)
		}
	}
}
