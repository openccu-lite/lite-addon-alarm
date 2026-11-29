package device_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/device"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The fixture's HmIP keys: the panic keys' long presses, the key fob's four keys, the keypad's
// lock and unlock. The classic sensors and the camera are no HmIP key.
var houseKeys = map[string]int{
	harness.PanicKey: 1, harness.SilentKey: 1,
	harness.KeyFull: 1, harness.KeyPerimeter: 1, harness.KeyDisarm: 1, harness.KeyPanic: 1,
	harness.PadLock: 1, harness.PadUnlock: 1,
}

func strs(m map[model.Ref]int) map[string]int {
	out := map[string]int{}
	for r, n := range m {
		out[r.String()] = n
	}
	return out
}

func TestUsages(t *testing.T) {
	a := harness.House()
	if got := strs(device.Usages([]*model.Area{a})); !reflect.DeepEqual(got, houseKeys) {
		t.Fatalf("usages: %v", got)
	}
	// a key that is a control device of two areas is used twice; a classic key is not told
	b := model.NewArea("garage", "Garage")
	b.Controls = []model.Control{{Datapoint: a.Controls[0].Datapoint, Action: model.ActionArmFull},
		{Datapoint: model.Ref{Interface: "BidCos-RF", Address: "OEQ0000099:1", Param: "PRESS_SHORT"}, Action: model.ActionDisarm}}
	if got := strs(device.Usages([]*model.Area{a, b})); got[harness.KeyFull] != 2 || len(got) != len(houseKeys) {
		t.Fatalf("two areas: %v", got)
	}
	for p, want := range map[string]bool{"PRESS_SHORT": true, "PRESS_LONG": true, "PRESS_LOCK": true, "PRESS_UNLOCK": true, "STATE": false, "MOTION": false} {
		if device.IsKeyParam(p) != want {
			t.Errorf("%s: %v", p, !want)
		}
	}
}

// recorder answers reportValueUsage as the test says and remembers what it was told.
type recorder struct {
	mu     sync.Mutex
	calls  []string
	answer func(address, param string) (json.RawMessage, error)
}

func (r *recorder) Call(_ context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	call := fmt.Sprintf("%s %s %v", iface, method, params)
	r.calls = append(r.calls, call)
	if r.answer != nil {
		return r.answer(params[0].(string), params[1].(string))
	}
	return json.RawMessage("true"), nil
}

func (r *recorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.calls
	r.calls = nil
	return out
}

func TestUsageSync(t *testing.T) {
	rec := &recorder{}
	var said []string
	u := &device.Usage{Lite: rec, Clock: clock.NewFakeClock(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)), Log: func(f string, a ...any) { said = append(said, fmt.Sprintf(f, a...)) }}
	a := harness.House()
	u.SetAreas([]*model.Area{a})
	if !u.Sync(context.Background()) {
		t.Fatal("not all taken")
	}
	calls := rec.take()
	if len(calls) != len(houseKeys) || calls[0] != "HmIP-RF reportValueUsage [000A0000000006:1 PRESS_LONG 1]" {
		t.Fatalf("calls: %v", calls)
	}
	// nothing changed: nothing is said again
	if !u.Sync(context.Background()) || len(rec.take()) != 0 {
		t.Fatal("said again")
	}
	// a control device goes: its count goes to 0, once; the others are not told again
	b := a.Clone()
	b.Controls = b.Controls[1:]
	u.SetAreas([]*model.Area{b})
	u.Sync(context.Background())
	if calls := rec.take(); len(calls) != 1 || calls[0] != "HmIP-RF reportValueUsage [000E0000000001:1 PRESS_SHORT 0]" {
		t.Fatalf("calls after a removal: %v", calls)
	}
	u.Sync(context.Background())
	if calls := rec.take(); len(calls) != 0 {
		t.Fatalf("the 0 again: %v", calls)
	}
	// the process does not take one (false) or the call fails: tried again, said once in the log
	rec.answer = func(address, _ string) (json.RawMessage, error) {
		switch address {
		case "000E0000000001:1":
			return json.RawMessage("false"), nil
		case "000F0000000001:1":
			return nil, errors.New("403 scope")
		}
		return json.RawMessage("true"), nil
	}
	u.SetAreas([]*model.Area{b, harness.House()})
	said = nil
	for i := 0; i < 3; i++ {
		if u.Sync(context.Background()) {
			t.Fatal("all taken")
		}
	}
	joined := strings.Join(said, "\n")
	if strings.Count(joined, "not taken yet") != 1 || strings.Count(joined, "failed: 403 scope") != 1 {
		t.Fatalf("log: %s", joined)
	}
	rec.answer = nil
	if !u.Sync(context.Background()) {
		t.Fatal("not taken once the process answers")
	}
	if !strings.Contains(strings.Join(said, "\n"), "= 2: taken") {
		t.Fatalf("log: %v", said)
	}
}

// Run says the uses at once, again after UsageRetry for what was not taken, and when the files
// change; it ends with its context.
func TestUsageRun(t *testing.T) {
	clk := clock.NewFakeClock(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC))
	var mu sync.Mutex
	took := false
	rec := &recorder{answer: func(string, string) (json.RawMessage, error) {
		mu.Lock()
		defer mu.Unlock()
		return json.RawMessage(fmt.Sprint(took)), nil
	}}
	u := &device.Usage{Lite: rec, Clock: clk}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	u.SetAreas([]*model.Area{harness.House()})
	eventually(t, "the first round", func() bool { return clk.Pending() == 1 })
	if n := len(rec.take()); n != len(houseKeys) {
		t.Fatalf("%d calls", n)
	}
	mu.Lock()
	took = true
	mu.Unlock()
	clk.Advance(device.UsageRetry)
	eventually(t, "the retry", func() bool { rec.mu.Lock(); defer rec.mu.Unlock(); return len(rec.calls) == len(houseKeys) })
	eventually(t, "no timer once all are taken", func() bool { return clk.Pending() == 0 })
	rec.take()
	u.SetAreas(nil)
	eventually(t, "the zeros", func() bool { rec.mu.Lock(); defer rec.mu.Unlock(); return len(rec.calls) == len(houseKeys) })
	// a retry that waits is stopped with the context
	mu.Lock()
	took = false
	mu.Unlock()
	u.SetAreas([]*model.Area{harness.House()})
	eventually(t, "a retry waits", func() bool { return clk.Pending() == 1 })
	cancel()
	<-done
	if clk.Pending() != 0 {
		t.Fatal("the retry outlives the run")
	}
}

// Through the layer, against the fake system: after the start the system knows the house's keys.
func TestUsageThroughTheLayer(t *testing.T) {
	clk, sys := newSystem(t)
	quiet(sys)
	b := start(t, clk, sys, harness.House())
	b.ready()
	eventually(t, "the usages", func() bool { return reflect.DeepEqual(sys.Usage(), houseKeys) })
	// the keypad's unlock goes: its count goes to 0, the system forgets it
	a := harness.House()
	a.Controls = a.Controls[:len(a.Controls)-1]
	b.layer.SetAreas([]*model.Area{a})
	eventually(t, "the key that went", func() bool {
		_, used := sys.Usage()[harness.PadUnlock]
		return !used && len(sys.Usage()) == len(houseKeys)-1
	})
}
