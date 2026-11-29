package device_test

import (
	"context"
	"fmt"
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

// The fixture's devices: the house of the harness, each address with a device type whose
// description the fake has.
var houseDevices = [][2]string{
	{"HMIP-SWDO", "000A0000000001"},   // Haustür
	{"HMIP-SWDO", "000A0000000002"},   // Fenster Küche
	{"HmIP-SMI", "000A0000000003"},    // Bewegung Flur
	{"HmIP-SRH", "000A0000000004"},    // Fenster Bad (a rotary handle)
	{"HmIP-SWSD", "000A0000000005"},   // Rauchmelder Flur
	{"HMIP-WRC2", "000A0000000006"},   // the two panic keys
	{"HM-Sec-SC", "OEQ0000007"},       // Sabotagelinie (classic)
	{"HMIP-SWDO", "000A0000000008"},   // Tresor
	{"HmIP-SMI", "000A0000000009"},    // Bewegung Garten (an outdoor sensor; the camera's webhook is no device)
	{"HmIP-ASIR", "000B0000000001"},   // Sirene Flur
	{"HmIP-BDT", "000B0000000002"},    // Licht Flur (a dimmer)
	{"HM-LC-Sw1-Pl", "OEQ0000003"},    // Außensirene (a classic switch)
	{"HmIP-ASIR/1", "000B0000000004"}, // Blitzleuchte (a siren with the older firmware)
	{"HmIP-MP3P", "000B0000000005"},   // Ansage Flur
	{"HmIP-KRCA", "000E0000000001"},   // the key fob: a key for each action
	{"HmIP-WKP", "000F0000000001"},    // the keypad: its first code's lock and unlock
}

// bench is a device layer between an engine and a fake system.
type bench struct {
	t     testing.TB
	clock *clock.FakeClock
	sys   *fakesys.Server
	lite  *litesource.Client
	layer *device.Layer
	store *harness.MemStore
	eng   *engine.Engine
	areas []*model.Area
	stop  context.CancelFunc
	done  chan struct{}

	mu   sync.Mutex
	logs []string
}

func (b *bench) logf(format string, args ...any) {
	b.mu.Lock()
	b.logs = append(b.logs, fmt.Sprintf(format, args...))
	b.mu.Unlock()
}

// newSystem starts a fake system with the house's devices.
func newSystem(t testing.TB) (*clock.FakeClock, *fakesys.Server) {
	clk := clock.NewFakeClock(harness.Start)
	sys := fakesys.New(clk)
	t.Cleanup(sys.Close)
	for _, d := range houseDevices {
		sys.Add(d[0], d[1])
	}
	return clk, sys
}

// quiet puts every sensor of the house into the state store, closed and in order.
func quiet(sys *fakesys.Server) {
	for _, dp := range []string{harness.Door, harness.Window, harness.Tilt, harness.Safe} {
		sys.Set(dp, 0)
	}
	sys.Set(harness.Motion, false)
	sys.Set(harness.Garden, false)
	sys.Set(harness.Smoke, 0)
	sys.Set(harness.TamperLoop, false)
	sys.Set("BidCos-RF/OEQ0000007:1/ERROR", 0)
	for _, d := range houseDevices {
		iface := fakesys.Types[d[0]].Interface
		sys.Set(iface+"/"+d[1]+":0/UNREACH", false)
		if iface == "HmIP-RF" {
			sys.Set(iface+"/"+d[1]+":0/LOW_BAT", false)
		} else {
			sys.Set(iface+"/"+d[1]+":0/LOWBAT", false)
		}
	}
	for _, d := range []string{"000A0000000001", "000A0000000002", "000A0000000003", "000A0000000004", "000A0000000008", "000A0000000009", "000B0000000001", "000B0000000004"} {
		sys.Set("HmIP-RF/"+d+":0/SABOTAGE", false)
	}
}

// start puts a device layer and an engine on a fake system.
func start(t testing.TB, clk *clock.FakeClock, sys *fakesys.Server, areas ...*model.Area) *bench {
	t.Helper()
	b := &bench{t: t, clock: clk, sys: sys, store: harness.NewMemStore(), areas: areas, done: make(chan struct{})}
	b.lite = litesource.New(sys.URL, nil)
	b.lite.Reconnect.Min, b.lite.Reconnect.Max = 5*time.Millisecond, 20*time.Millisecond
	b.boot()
	t.Cleanup(b.close)
	return b
}

func (b *bench) boot() {
	b.t.Helper()
	b.layer = device.New(b.clock, b.lite, b.logf)
	b.layer.Reader.Retry = 10 * time.Millisecond
	b.layer.Reader.Every = 30 * time.Millisecond
	b.layer.SetAreas(b.areas)
	eng, err := engine.New(b.clock, b.store, b.layer, b.areas)
	if err != nil {
		b.t.Fatal(err)
	}
	b.eng = eng
	ctx, cancel := context.WithCancel(context.Background())
	b.stop, b.done = cancel, make(chan struct{})
	done := b.done
	go func() {
		b.layer.Run(ctx, eng)
		close(done)
	}()
}

func (b *bench) close() {
	b.stop()
	<-b.done
	b.layer.Outputs.Settle()
	b.eng.Close()
}

// restart ends the engine and the layer as a kill does and starts new ones on the same store.
func (b *bench) restart() {
	b.t.Helper()
	b.close()
	b.boot()
}

// eventually waits until ok is true.
func eventually(t testing.TB, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("it did not come to pass: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (b *bench) view() engine.View {
	b.t.Helper()
	v, ok := b.eng.View("haus")
	if !ok {
		b.t.Fatal("no area haus")
	}
	return v
}

// ready waits until the area can be armed at full protection.
func (b *bench) ready() {
	b.t.Helper()
	eventually(b.t, "the area is ready", func() bool { return len(b.view().Blockers[model.LevelFull]) == 0 })
}

// settle lets every command that can go out go out: what is on its way arrives, and the clock
// moves over the gaps (never as far as a second).
func (b *bench) settle() {
	b.t.Helper()
	for i := 0; i < 200; i++ {
		b.layer.Outputs.Settle()
		if len(b.layer.Outputs.Waiting()) == 0 {
			return
		}
		b.clock.Step(device.DefaultGap)
	}
	b.layer.Outputs.Settle()
}

// advance lets time pass: the clock moves from timer to timer and stands still while a command
// is on its way.
func (b *bench) advance(d time.Duration) {
	b.t.Helper()
	b.layer.Outputs.Settle()
	for d > 0 {
		d -= max(b.clock.Step(d), time.Nanosecond)
		b.layer.Outputs.Settle()
	}
}

func (b *bench) sensor(dp string) engine.SensorView {
	b.t.Helper()
	for _, s := range b.view().Sensors {
		if s.Datapoint == dp {
			return s
		}
	}
	b.t.Fatalf("no sensor %s", dp)
	return engine.SensorView{}
}

func (b *bench) events() []engine.LogEvent {
	b.t.Helper()
	l, err := b.eng.Log("haus", 0)
	if err != nil {
		b.t.Fatal(err)
	}
	out := make([]engine.LogEvent, len(l))
	for i, e := range l {
		out[i] = e.Event
	}
	return out
}

func has(list []engine.LogEvent, ev engine.LogEvent) bool {
	for _, e := range list {
		if e == ev {
			return true
		}
	}
	return false
}
