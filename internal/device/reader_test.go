package device_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/device"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/fakesys"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// told records what the reader gives the engine, in order.
type told struct {
	mu    sync.Mutex
	lines []string
}

func (r *told) add(format string, args ...any) {
	r.mu.Lock()
	r.lines = append(r.lines, fmt.Sprintf(format, args...))
	r.mu.Unlock()
}

func (r *told) Sensor(dp string, value any) { r.add("sensor %s %v", dp, value) }
func (r *told) Control(dp string)           { r.add("control %s", dp) }
func (r *told) Supervision(device string, c engine.Condition, on bool) {
	r.add("device %s %s %v", device, c, on)
}
func (r *told) Interface(name string, connected bool) {
	r.add("interface %s %s", name, map[bool]string{true: "up", false: "down"}[connected])
}

func (r *told) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.lines...)
}

// take answers what was told since the last take.
func (r *told) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.lines
	r.lines = nil
	return out
}

func (r *told) has(line string) bool {
	for _, l := range r.all() {
		if l == line {
			return true
		}
	}
	return false
}

// reading is a reader on a fake system, telling a recorder.
type reading struct {
	t      *testing.T
	clock  *clock.FakeClock
	sys    *fakesys.Server
	reader *device.Reader
	told   *told
	logs   *told
}

func read(t *testing.T, clk *clock.FakeClock, sys *fakesys.Server, areas ...*model.Area) *reading {
	t.Helper()
	lite := litesource.New(sys.URL, nil)
	lite.Reconnect.Min, lite.Reconnect.Max = 5*time.Millisecond, 20*time.Millisecond
	r := &reading{t: t, clock: clk, sys: sys, told: &told{}, logs: &told{}}
	r.reader = &device.Reader{Lite: lite, Catalog: &device.Catalog{Lite: lite, Clock: clk}, Sink: r.told,
		Retry: 10 * time.Millisecond, Every: 30 * time.Millisecond, Log: r.logs.add}
	r.reader.SetAreas(areas)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.reader.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return r
}

// round waits for the n-th reading to be complete.
func (r *reading) round(n int) {
	r.t.Helper()
	eventually(r.t, fmt.Sprintf("reading %d", n), func() bool { return r.reader.Rounds() >= n })
}

func (r *reading) wait(line string) {
	r.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !r.told.has(line) {
		if time.Now().After(deadline) {
			r.t.Fatalf("never told %q; told:\n%s\nlog:\n%s", line, strings.Join(r.told.all(), "\n"), strings.Join(r.logs.all(), "\n"))
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func index(lines []string, line string) int {
	for i, l := range lines {
		if l == line {
			return i
		}
	}
	return -1
}

// At the start everything is read, in this order: the devices' conditions, the sensors' values,
// and then the interfaces are connected.
func TestReaderStart(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	sys.Set(harness.Door, 1)
	sys.Set(harness.Tilt, 1)
	sys.Set(harness.Smoke, 3)
	sys.Set(harness.PanicKey, true) // the store's memory of a press long ago
	sys.Set(harness.KeyFull, true)  // ... and of a control device's: never a press
	sys.Set("HmIP-RF/000A0000000002:0/SABOTAGE", true)
	sys.Set("BidCos-RF/OEQ0000007:1/ERROR", 7)
	sys.Set("BidCos-RF/OEQ0000003:0/LOWBAT", true)
	sys.Set("HmIP-RF/000B0000000001:0/UNREACH", true)
	r := read(t, clk, sys, harness.House())
	r.round(1)
	got := r.told.all()
	want := []string{
		"device BidCos-RF/OEQ0000003 low_battery true",
		"device BidCos-RF/OEQ0000003 unreachable false",
		"device BidCos-RF/OEQ0000007 low_battery false",
		"device BidCos-RF/OEQ0000007 unreachable false",
		"device BidCos-RF/OEQ0000007 tamper true",
		"device HmIP-RF/000A0000000001 low_battery false",
		"device HmIP-RF/000A0000000001 tamper false",
		"device HmIP-RF/000A0000000001 unreachable false",
		"device HmIP-RF/000A0000000002 low_battery false",
		"device HmIP-RF/000A0000000002 tamper true",
		"device HmIP-RF/000A0000000002 unreachable false",
		"device HmIP-RF/000A0000000003 low_battery false",
		"device HmIP-RF/000A0000000003 tamper false",
		"device HmIP-RF/000A0000000003 unreachable false",
		"device HmIP-RF/000A0000000004 low_battery false",
		"device HmIP-RF/000A0000000004 tamper false",
		"device HmIP-RF/000A0000000004 unreachable false",
		"device HmIP-RF/000A0000000005 low_battery false",
		"device HmIP-RF/000A0000000005 unreachable false",
		"device HmIP-RF/000A0000000006 low_battery false",
		"device HmIP-RF/000A0000000006 unreachable false",
		"device HmIP-RF/000A0000000008 low_battery false",
		"device HmIP-RF/000A0000000008 tamper false",
		"device HmIP-RF/000A0000000008 unreachable false",
		// the outdoor motion detector (the camera's webhook is no device, and is not read)
		"device HmIP-RF/000A0000000009 low_battery false",
		"device HmIP-RF/000A0000000009 tamper false",
		"device HmIP-RF/000A0000000009 unreachable false",
		"device HmIP-RF/000B0000000001 low_battery false",
		"device HmIP-RF/000B0000000001 tamper false",
		"device HmIP-RF/000B0000000001 unreachable true",
		"device HmIP-RF/000B0000000002 unreachable false",
		"device HmIP-RF/000B0000000004 low_battery false",
		"device HmIP-RF/000B0000000004 tamper false",
		"device HmIP-RF/000B0000000004 unreachable false",
		"device HmIP-RF/000B0000000005 low_battery false",
		"device HmIP-RF/000B0000000005 unreachable false",
		// the control devices: the key fob's and the keypad's conditions are read like a sensor's
		"device HmIP-RF/000E0000000001 low_battery false",
		"device HmIP-RF/000E0000000001 unreachable false",
		"device HmIP-RF/000F0000000001 low_battery false",
		"device HmIP-RF/000F0000000001 unreachable false",
		"sensor " + harness.Door + " {1 OPEN}",
		"sensor " + harness.Window + " {0 CLOSED}",
		"sensor " + harness.Motion + " false",
		"sensor " + harness.Tilt + " {1 TILTED}",
		"sensor " + harness.Smoke + " {3 SECONDARY_ALARM}",
		"sensor " + harness.PanicKey + " false",
		"sensor " + harness.SilentKey + " false",
		"sensor " + harness.TamperLoop + " false",
		"sensor " + harness.Safe + " {0 CLOSED}",
		"sensor " + harness.Garden + " false",
		"interface BidCos-RF up",
		"interface HmIP-RF up",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("told:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// What the state store does not have: asked from the interface process where that costs
// nothing on air, and left unknown where it would.
func TestReaderMissingValues(t *testing.T) {
	clk, sys := newSystem(t)
	sys.Hide(harness.Door, 1)
	sys.Hide("HmIP-RF/000A0000000001:0/SABOTAGE", true)
	sys.Hide(harness.TamperLoop, true)                  // a classic sensor on batteries: never asked
	sys.Hide("BidCos-RF/OEQ0000007:0/UNREACH", true)    // its maintenance channel: free
	sys.SetRestored(harness.Window, 1)                  // read back from the store's file: the last that is known
	sys.Set(harness.Motion, []int{1})                   // not a value
	sys.Set(harness.Smoke, 9)                           // not an entry of the list
	sys.Set("HmIP-RF/000A0000000002:0/SABOTAGE", "yes") // not a flag
	r := read(t, clk, sys, harness.House())
	r.round(1)
	got := strings.Join(r.told.all(), "\n")
	want := strings.Join([]string{
		"device BidCos-RF/OEQ0000007 unreachable true",
		"device HmIP-RF/000A0000000001 tamper true",
		"sensor " + harness.Door + " {1 OPEN}",
		"sensor " + harness.Window + " {1 OPEN}",
		"sensor " + harness.PanicKey + " false",
		"sensor " + harness.SilentKey + " false",
		"interface BidCos-RF up",
		"interface HmIP-RF up",
	}, "\n")
	if got != want {
		t.Fatalf("told:\n%s\nwant:\n%s", got, want)
	}
}

// What the stream brings.
func TestReaderEvents(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	r := read(t, clk, sys, harness.House())
	r.round(1)
	r.told.take()
	sys.Report(harness.Door, 1)
	sys.Report(harness.Tilt, 2)
	sys.Report(harness.Motion, true)
	sys.Report(harness.TamperLoop, true)
	// a key: each press is active and at once inactive; the store's own reading is no press
	sys.Report(harness.PanicKey, true)
	sys.Sweep(harness.SilentKey, true)
	sys.Report(harness.SilentKey, false)
	sys.Report(harness.PanicKey, true)
	// a control device: each press that is reported is a press, the store's own reading and a
	// "false" are none; the keypad's code likewise; its tamper contact is a condition
	sys.Report(harness.KeyFull, true)
	sys.Sweep(harness.KeyDisarm, true)
	sys.Report(harness.KeyDisarm, false)
	sys.Report(harness.PadUnlock, true)
	sys.Report(harness.KeyFull, true)
	sys.Report("HmIP-RF/000F0000000001:0/SABOTAGE", true)
	// the devices' conditions; a classic device says the same on two channels
	sys.Report("HmIP-RF/000A0000000001:0/SABOTAGE", true)
	sys.Report("BidCos-RF/OEQ0000007:1/ERROR", 7)
	sys.Report("BidCos-RF/OEQ0000007:1/ERROR", 0)
	sys.Report("BidCos-RF/OEQ0000007:1/LOWBAT", true)
	sys.Report("BidCos-RF/OEQ0000007:0/LOWBAT", true)
	sys.Report("BidCos-RF/OEQ0000007:1/LOWBAT", false)
	sys.Report("BidCos-RF/OEQ0000007:0/LOWBAT", false)
	sys.Report("HmIP-RF/000B0000000002:0/UNREACH", true)
	// what is not asked for, and what is no value
	sys.Report("HmIP-RF/000A0000000001:0/RSSI_DEVICE", -60)
	sys.Report("HmIP-RF/000A0000000009:1/STATE", 1)
	sys.Report(harness.Window, []int{1})
	sys.Report(harness.Window, 5)
	sys.Report("HmIP-RF/000A0000000001:0/SABOTAGE", "x")
	sys.Sweep(harness.Window, 1)
	r.wait("sensor " + harness.Window + " {1 OPEN}")
	got := strings.Join(r.told.all(), "\n")
	want := strings.Join([]string{
		"sensor " + harness.Door + " {1 OPEN}",
		"sensor " + harness.Tilt + " {2 OPEN}",
		"sensor " + harness.Motion + " true",
		"sensor " + harness.TamperLoop + " true",
		"sensor " + harness.PanicKey + " true",
		"sensor " + harness.PanicKey + " false",
		"sensor " + harness.PanicKey + " true",
		"sensor " + harness.PanicKey + " false",
		"control " + harness.KeyFull,
		"control " + harness.PadUnlock,
		"control " + harness.KeyFull,
		"device HmIP-RF/000F0000000001 tamper true",
		"device HmIP-RF/000A0000000001 tamper true",
		"device BidCos-RF/OEQ0000007 tamper true",
		"device BidCos-RF/OEQ0000007 tamper false",
		"device BidCos-RF/OEQ0000007 low_battery true",
		"device BidCos-RF/OEQ0000007 low_battery true",
		"device BidCos-RF/OEQ0000007 low_battery true",
		"device BidCos-RF/OEQ0000007 low_battery false",
		"device HmIP-RF/000B0000000002 unreachable true",
		"sensor " + harness.Window + " {1 OPEN}",
	}, "\n")
	if got != want {
		t.Fatalf("told:\n%s\nwant:\n%s", got, want)
	}
}

// An interface process that stops and comes back: everything is read again, and what changed
// meanwhile is there before the interface is connected again.
func TestReaderInterfaceDownAndUp(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	r := read(t, clk, sys, harness.House())
	r.round(1)
	r.told.take()
	sys.Stop("HmIP-RF")
	r.wait("interface HmIP-RF down")
	sys.Set(harness.Window, 1)
	sys.Set("HmIP-RF/000A0000000003:0/SABOTAGE", true)
	r.told.take()
	sys.Start("HmIP-RF")
	r.wait("interface HmIP-RF up")
	got := r.told.all()
	tamper, window, up := index(got, "device HmIP-RF/000A0000000003 tamper true"), index(got, "sensor "+harness.Window+" {1 OPEN}"), index(got, "interface HmIP-RF up")
	if tamper < 0 || window < tamper || up < window {
		t.Fatalf("after the interface came back:\n%s", strings.Join(got, "\n"))
	}
	// the same when nobody says so: the look at the processes finds it
	n := r.reader.Rounds()
	r.told.take()
	sys.Halt("BidCos-RF")
	r.wait("interface BidCos-RF down")
	sys.Set(harness.TamperLoop, true)
	sys.StartQuiet("BidCos-RF")
	r.wait("interface BidCos-RF up")
	if got := r.told.all(); index(got, "sensor "+harness.TamperLoop+" true") < 0 || r.reader.Rounds() <= n {
		t.Fatalf("after the interface came back quietly:\n%s", strings.Join(got, "\n"))
	}
	// an interface whose process says "removed" is down
	r.told.take()
	sys.Push("interface", map[string]any{"interface": "HmIP-RF", "state": "removed"})
	sys.Push("interface", map[string]any{"interface": "CUxD", "state": "down"})
	r.wait("interface HmIP-RF down")
	if r.told.has("interface CUxD down") {
		t.Error("told about an interface no area uses")
	}
}

// An interface that is not there at the start is down; the others are read.
func TestReaderInterfaceMissing(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	sys.Halt("BidCos-RF")
	a := harness.House()
	a.Sensors = append(a.Sensors, model.Sensor{Datapoint: model.Ref{Interface: "CUxD", Address: "CUX0000001:1", Param: "STATE"}, Kind: model.KindDoor, Always: true})
	r := read(t, clk, sys, a)
	r.round(1)
	got := r.told.all()
	for _, want := range []string{"interface BidCos-RF down", "interface CUxD down", "interface HmIP-RF up", "sensor " + harness.Door + " {0 CLOSED}"} {
		if index(got, want) < 0 {
			t.Errorf("not told %q:\n%s", want, strings.Join(got, "\n"))
		}
	}
	if r.told.has("sensor "+harness.TamperLoop+" false") || r.told.has("interface BidCos-RF up") {
		t.Errorf("read from an interface that is down:\n%s", strings.Join(got, "\n"))
	}
	sys.StartQuiet("BidCos-RF")
	r.wait("interface BidCos-RF up")
	r.wait("sensor " + harness.TamperLoop + " false")
}

// An interface whose descriptions cannot be read yet is down, although its process runs; the
// next look finds it.
func TestReaderDescriptionsMissing(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	sys.Blind("BidCos-RF", true)
	r := read(t, clk, sys, harness.House())
	r.round(1)
	if !r.told.has("interface BidCos-RF down") || !r.told.has("interface HmIP-RF up") || r.told.has("sensor "+harness.TamperLoop+" false") {
		t.Fatalf("told:\n%s", strings.Join(r.told.all(), "\n"))
	}
	sys.Blind("BidCos-RF", false)
	r.wait("interface BidCos-RF up")
	r.wait("sensor " + harness.TamperLoop + " false")
	// the areas change while the system does not answer: read as soon as it does
	sys.Break(true)
	r.wait("interface HmIP-RF down")
	r.told.take()
	a := harness.House()
	a.Sensors = a.Sensors[:2]
	a.Outputs = nil
	r.reader.SetAreas([]*model.Area{a})
	sys.Break(false)
	r.wait("interface HmIP-RF up")
	r.wait("sensor " + harness.Window + " {0 CLOSED}")
}

// The stream lost its place, or the system restarted: everything is read again.
func TestReaderResync(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	r := read(t, clk, sys, harness.House())
	r.round(1)
	eventually(t, "the stream is open", func() bool { return sys.Lite.Streams() == 1 })
	sys.Set(harness.Door, 1)
	sys.Resync("gap")
	r.round(2)
	r.wait("sensor " + harness.Door + " {1 OPEN}")
	sys.Set(harness.Door, 0)
	r.told.take()
	sys.Reboot("boot2")
	r.wait("sensor " + harness.Door + " {0 CLOSED}")
	if !r.logs.has("the event stream lost its place (gap): reading everything again") {
		t.Errorf("the log: %q", r.logs.all())
	}
}

// A system that does not answer: every interface is down until it does.
func TestReaderSystemDown(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	sys.Break(true)
	r := read(t, clk, sys, harness.House())
	r.wait("interface HmIP-RF down")
	r.wait("interface BidCos-RF down")
	if r.reader.Rounds() != 0 {
		t.Fatal("a reading without a system")
	}
	time.Sleep(60 * time.Millisecond) // several attempts
	sys.Break(false)
	r.round(1)
	r.wait("interface HmIP-RF up")
	// a trouble that lasts is logged when it begins, not at every attempt
	if logs := r.logs.all(); len(logs) != 1 || logs[0] != "the system does not answer: http 500 internal" {
		t.Errorf("the log of a system that did not answer for a while: %q", logs)
	}
	// ... and when it stops answering later, the look at the processes says so
	r.told.take()
	sys.Break(true)
	r.wait("interface HmIP-RF down")
	time.Sleep(60 * time.Millisecond)
	sys.Break(false)
	r.wait("interface HmIP-RF up")
	// (one line for each outage; one more when the system stopped answering in the middle of a
	// reading, which then fails at another question)
	if logs := r.logs.all(); len(logs) < 2 || len(logs) > 4 {
		t.Errorf("the log of two outages: %q", logs)
	}
}

// A sensor whose channel the system does not have stays unknown, until the device is there.
func TestReaderDeviceAppears(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	sys.Remove("HmIP-RF/000A0000000001")
	a := harness.House()
	a.Sensors = append(a.Sensors, model.Sensor{Datapoint: model.Ref{Interface: "HmIP-RF", Address: "000A0000000002:1", Param: "OPEN"}, Kind: model.KindDoor, Always: true})
	r := read(t, clk, sys, a)
	r.round(1)
	if r.told.has("sensor " + harness.Door + " {0 CLOSED}") {
		t.Fatal("a value of a sensor without a description")
	}
	for _, want := range []string{"the sensor " + harness.Door + " stays unknown: the system has no such channel", "the sensor HmIP-RF/000A0000000002:1/OPEN stays unknown: the channel has no datapoint OPEN"} {
		if !r.logs.has(want) {
			t.Errorf("the log lacks %q: %q", want, r.logs.all())
		}
	}
	sys.Add("HMIP-SWDO", "000A0000000001")
	sys.Announce("CUxD")
	sys.Announce("HmIP-RF")
	r.wait("sensor " + harness.Door + " {0 CLOSED}")
}

// A sensor whose file names a value its datapoint cannot have would never be active: it stays
// unknown - in every area that has the datapoint - until the file is put right.
func TestReaderSensorThatDoesNotFit(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	a := harness.House()
	a.Sensors[0].Active = []any{"OFFEN"}
	a.Outputs = nil
	other := model.NewArea("garage", "Garage")
	other.Sensors = harness.House().Sensors[:2]
	r := read(t, clk, sys, a, other)
	r.round(1)
	if r.told.has("sensor " + harness.Door + " {0 CLOSED}") {
		t.Fatal("a value of a sensor whose file does not fit")
	}
	if want := "the sensor " + harness.Door + ` stays unknown: active: STATE has no entry "OFFEN" (it has CLOSED, OPEN)`; !r.logs.has(want) {
		t.Errorf("the log lacks %q: %q", want, r.logs.all())
	}
	sys.Report(harness.Door, 1)
	sys.Report(harness.Window, 1)
	r.wait("sensor " + harness.Window + " {1 OPEN}")
	if r.told.has("sensor " + harness.Door + " {1 OPEN}") {
		t.Fatal("an event of a sensor whose file does not fit")
	}
	a = harness.House()
	a.Sensors[0].Active = []any{"OPEN"}
	a.Outputs = nil
	r.reader.SetAreas([]*model.Area{a, other})
	r.wait("sensor " + harness.Door + " {1 OPEN}")
}

// A control device whose datapoint reports no presses - a long press, a channel the system does
// not have - does nothing: said once, and never a press. The others of the file work.
func TestReaderControlThatDoesNotFit(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	a := model.NewArea("haus", "Haus")
	long := "HmIP-RF/000E0000000001:1/PRESS_LONG"
	gone := "HmIP-RF/000E0000000099:1/PRESS_SHORT"
	for _, dp := range []string{long, gone, harness.KeyDisarm} {
		ref, _ := model.ParseRef(dp)
		a.Controls = append(a.Controls, model.Control{Datapoint: ref, Action: model.ActionDisarm})
	}
	// the same key in a second area: one press, told once
	other := model.NewArea("garage", "Garage")
	other.Controls = a.Controls[2:]
	r := read(t, clk, sys, a, other)
	r.round(1)
	for _, want := range []string{
		"the control device " + long + " does nothing: PRESS_LONG is not a press a control device takes: a key's short press (PRESS_SHORT) or a keypad's PRESS_LOCK and PRESS_UNLOCK",
		"the control device " + gone + " does nothing: the system has no such channel",
	} {
		if !r.logs.has(want) {
			t.Errorf("the log lacks %q: %q", want, r.logs.all())
		}
	}
	r.told.take()
	sys.Report(long, true)
	sys.Report(gone, true)
	sys.Report(harness.KeyDisarm, true)
	r.wait("control " + harness.KeyDisarm)
	if got := strings.Join(r.told.all(), "\n"); strings.Contains(got, long) || strings.Contains(got, gone) || strings.Count(got, "control ") != 1 {
		t.Fatalf("told:\n%s", got)
	}
	// the file is put right: the reader starts over and hears the key
	ref, _ := model.ParseRef(harness.KeyFull)
	a = a.Clone()
	a.Controls = []model.Control{{Datapoint: ref, Action: model.ActionArmFull}}
	r.reader.SetAreas([]*model.Area{a})
	r.round(2)
	sys.Report(harness.KeyFull, true)
	r.wait("control " + harness.KeyFull)
}

// The reader reads what the areas' files ask for, and starts over when they change.
func TestReaderAreas(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	r := read(t, clk, sys)
	time.Sleep(20 * time.Millisecond)
	if r.reader.Rounds() != 0 || len(r.told.all()) != 0 {
		t.Fatal("a reading without areas")
	}
	small := model.NewArea("haus", "Haus")
	small.Sensors = harness.House().Sensors[:1]
	r.reader.SetAreas([]*model.Area{small})
	r.round(1)
	if got := r.told.all(); len(got) != 5 || got[3] != "sensor "+harness.Door+" {0 CLOSED}" {
		t.Fatalf("told: %q", got)
	}
	// the same again: nothing new to read
	r.reader.SetAreas([]*model.Area{small})
	time.Sleep(50 * time.Millisecond)
	if r.reader.Rounds() != 1 {
		t.Fatal("read again for the same areas")
	}
	r.reader.SetAreas([]*model.Area{harness.House()})
	r.round(2)
	r.wait("sensor " + harness.Safe + " {0 CLOSED}")
	r.reader.SetAreas(nil)
	eventually(t, "the stream is closed", func() bool { return sys.Lite.Streams() == 0 })
	sys.Report(harness.Door, 1)
	time.Sleep(50 * time.Millisecond)
	if r.told.has("sensor " + harness.Door + " {1 OPEN}") {
		t.Fatal("still reading after the areas are gone")
	}
}
