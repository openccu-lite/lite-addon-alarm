package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// library is the fake system's collection of descriptions, as the system's cache has them.
var library = func() litesource.ParamsetCache {
	b, err := os.ReadFile("../fakesys/descriptions.json")
	if err != nil {
		panic(err)
	}
	var c litesource.ParamsetCache
	if err := json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	return c
}()

// describe answers a channel's description by "DEVICE TYPE/CHANNEL TYPE" (the newest version
// the library has, or the one named as "DEVICE TYPE/VERSION/CHANNEL TYPE").
func describe(t testing.TB, what string) Channel {
	t.Helper()
	p := strings.Split(what, "/")
	best := ""
	for k := range library {
		q := strings.Split(k, "/")
		if q[1] != p[0] || q[4] != p[len(p)-1] || (len(p) == 3 && q[3] != p[1]) {
			continue
		}
		if k > best {
			best = k
		}
	}
	if best == "" {
		t.Fatalf("no description of %s", what)
	}
	return channelOf(library[best])
}

// The channels of the unit tests, and what each is.
var testChannels = map[string]string{
	"HmIP-RF/SIREN:3":     "HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER",
	"HmIP-RF/SIRENOLD:3":  "HmIP-ASIR/1/ALARM_SWITCH_VIRTUAL_RECEIVER",
	"HmIP-RF/SIREN2:3":    "HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER",
	"HmIP-RF/PLUG:3":      "HMIP-PSM/SWITCH_VIRTUAL_RECEIVER",
	"HmIP-RF/DIMMER:4":    "HmIP-BDT/DIMMER_VIRTUAL_RECEIVER",
	"HmIP-RF/BSL:8":       "HmIP-BSL/DIMMER_VIRTUAL_RECEIVER",
	"HmIP-RF/CONTACT:1":   "HMIP-SWDO/SHUTTER_CONTACT",
	"BidCos-RF/SWITCH:1":  "HM-LC-Sw1-Pl/SWITCH",
	"BidCos-RF/DIM:1":     "HM-LC-Dim1L-Pl/DIMMER",
	"BidCos-RF/LOCK:1":    "HM-Sec-Key/KEYMATIC",
	"BidCos-Wired/WIRE:3": "HMW-LC-Sw2-DR/SWITCH",
	// (no such wired devices: switches with an on-time on an interface that has no gap)
	"BidCos-Wired/TIMED:1": "HM-LC-Sw1-Pl/SWITCH",
	"BidCos-Wired/TIMED:2": "HM-LC-Sw1-Pl/SWITCH",
	"BidCos-Wired/TIMED:3": "HM-LC-Sw1-Pl/SWITCH",
}

// call is one putParamset the fake system got.
type call struct {
	at      time.Time
	channel string
	values  map[string]any
	err     error
}

func (c call) String() string {
	b, _ := json.Marshal(c.values)
	return fmt.Sprintf("%s %s", c.channel, b)
}

// on says whether the write switches something on, and for how many seconds - read from the
// values alone, apart from the code under test.
func (c call) on() (on bool, seconds float64) {
	if a, ok := c.values[ParamAcoustic]; ok {
		seconds = float64(c.values[ParamDurationValue].(int))
		return a.(int) != 0 || c.values[ParamOptical].(int) != 0, seconds
	}
	if s, ok := c.values[ParamState].(bool); ok {
		on = s
	}
	if l, ok := c.values[ParamLevel].(litesource.Double); ok {
		on = l > 0
	}
	if t, ok := c.values[ParamOnTime].(litesource.Double); ok {
		seconds = float64(t)
	}
	return on, seconds
}

// system is a fake of the system for the unit tests: descriptions from the library, and writes
// that are recorded and fail when the test says so.
type system struct {
	mu    sync.Mutex
	clock clock.Clock
	calls []call
	// fail is asked for every write; an error refuses it
	fail func(channel string, values map[string]any) error
	// noDescriptions makes the descriptions unreadable; unknown lists channels the system lacks
	noDescriptions bool
	asked          int
	// hold, when set, is waited for by every write before it answers
	hold chan struct{}
}

func (s *system) ParamsetsFor(ctx context.Context, iface string, addresses []string, paramset string) (map[string]string, litesource.ParamsetCache, map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked++
	if s.noDescriptions {
		return nil, nil, nil, errors.New("http 503 down")
	}
	keys, sets, errs := map[string]string{}, litesource.ParamsetCache{}, map[string]string{}
	for _, a := range addresses {
		what, ok := testChannels[iface+"/"+a]
		if !ok {
			errs[a] = "unknown"
			continue
		}
		p := strings.Split(what, "/")
		for k, set := range library {
			q := strings.Split(k, "/")
			if q[1] == p[0] && q[4] == p[len(p)-1] && (len(p) != 3 || q[3] == p[1]) && k >= keys[a] {
				keys[a] = k
				sets[k] = set
			}
		}
	}
	return keys, sets, errs, nil
}

func (s *system) Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	if method != "putParamset" || len(params) != 3 || params[1] != "VALUES" {
		return nil, fmt.Errorf("an unexpected call: %s %v", method, params)
	}
	s.mu.Lock()
	hold := s.hold
	s.mu.Unlock()
	if hold != nil {
		<-hold
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := call{at: s.clock.Now(), channel: iface + "/" + params[0].(string), values: params[2].(map[string]any)}
	if s.fail != nil {
		c.err = s.fail(c.channel, c.values)
	}
	s.calls = append(s.calls, c)
	return nil, c.err
}

func (s *system) take() []call {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.calls
	s.calls = nil
	return out
}

// results records what the outputs report.
type results struct {
	mu   sync.Mutex
	list []string
}

func (r *results) OutputResult(channel string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.list = append(r.list, channel+": "+err.Error())
		return
	}
	r.list = append(r.list, channel+": ok")
}

func (r *results) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.list
	r.list = nil
	return out
}

// rig is the outputs on a fake system with a clock moved by hand.
type rig struct {
	t       testing.TB
	clock   *clock.FakeClock
	sys     *system
	out     *Outputs
	results *results
}

// The outputs of the unit tests' area.
func testArea() *model.Area {
	a := model.NewArea("haus", "Haus")
	all := []model.AlarmKind{model.AlarmIntrusion, model.AlarmTamper, model.AlarmPanic, model.AlarmHazard}
	a.Outputs = []model.Output{
		{Channel: "HmIP-RF/SIREN:3", Type: model.OutputSiren, On: all, Confirm: true},
		{Channel: "HmIP-RF/SIRENOLD:3", Type: model.OutputSiren, On: all, Confirm: true, Values: map[string]any{ParamAcoustic: "FREQUENCY_FALLING", ParamOptical: 3.0}},
		{Channel: "HmIP-RF/SIREN2:3", Type: model.OutputSiren, On: all, Confirm: true},
		{Channel: "HmIP-RF/PLUG:3", Type: model.OutputSwitch, On: all},
		{Channel: "HmIP-RF/DIMMER:4", Type: model.OutputLight, On: all, Values: map[string]any{ParamLevel: 0.5}},
		{Channel: "BidCos-RF/SWITCH:1", Type: model.OutputLight, On: all},
		{Channel: "BidCos-RF/DIM:1", Type: model.OutputSwitch, On: all},
		{Channel: "BidCos-Wired/WIRE:3", Type: model.OutputSwitch, On: all},
		{Channel: "HmIP-RF/BSL:8", Type: model.OutputLight, On: all},
		{Channel: "BidCos-Wired/TIMED:1", Type: model.OutputSwitch, On: all},
		{Channel: "BidCos-Wired/TIMED:2", Type: model.OutputSwitch, On: all},
		{Channel: "BidCos-Wired/TIMED:3", Type: model.OutputSwitch, On: all},
	}
	if err := a.Check(); err != nil {
		panic(err)
	}
	return a
}

func newRig(t testing.TB) *rig {
	clk := clock.NewFakeClock(harness.Start)
	sys := &system{clock: clk}
	r := &rig{t: t, clock: clk, sys: sys, results: &results{}}
	r.out = &Outputs{Clock: clk, Lite: sys, Catalog: &Catalog{Lite: sys, Clock: clk}, Timeout: 5 * time.Second}
	r.out.SetAreas([]*model.Area{testArea()})
	r.out.Attach(r.results)
	t.Cleanup(func() { r.out.Settle(); r.out.Close() })
	return r
}

// drain lets time pass, d of it, and everything go out that can go out in it: the clock moves
// from timer to timer and stands still while a command is on its way.
func (r *rig) drain(d time.Duration) {
	r.t.Helper()
	r.out.Settle()
	for d > 0 {
		d -= max(r.clock.Step(d), time.Nanosecond)
		r.out.Settle()
	}
}

func signal(ch string, acoustic, optical bool, d time.Duration) engine.Command {
	return engine.Command{Area: "haus", Channel: ch, Op: engine.OpSignal, Acoustic: acoustic, Optical: optical, For: d}
}

func stop(ch string) engine.Command {
	return engine.Command{Area: "haus", Channel: ch, Op: engine.OpStop}
}

func confirm(ch string, tone engine.Tone, d time.Duration) engine.Command {
	return engine.Command{Area: "haus", Channel: ch, Op: engine.OpConfirm, Tone: tone, For: d}
}

// texts writes calls as the tests compare them.
func texts(calls []call) []string {
	out := make([]string, len(calls))
	for i, c := range calls {
		out[i] = c.String()
	}
	return out
}

func same(t testing.TB, what string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s:\n got  %q\n want %q", what, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s, entry %d:\n got  %q\n want %q", what, i, got, want)
		}
	}
}
