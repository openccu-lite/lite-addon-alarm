package device

import (
	"context"
	"encoding/json"
	"errors"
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

// stub is a source the test steers message by message.
type stub struct {
	*system
	mu       sync.Mutex
	ifaces   []litesource.Interface
	entries  []litesource.StateEntry
	events   chan litesource.Message
	streams  int
	onState  func()
	stateErr error
}

func (s *stub) Interfaces(ctx context.Context) ([]litesource.Interface, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ifaces, nil
}

func (s *stub) State(ctx context.Context, f litesource.Filter) (*litesource.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.onState != nil {
		s.onState()
	}
	return &litesource.Snapshot{Entries: s.entries, EventID: "b-1"}, s.stateErr
}

func (s *stub) Events(ctx context.Context, f litesource.Filter, last string) <-chan litesource.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.streams++
	return s.events
}

func (s *stub) Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	switch method {
	case "listBidcosInterfaces":
		return json.RawMessage(`[{"DUTY_CYCLE": 7, "CONNECTED": false}, {"ADDRESS": "x"}, {"DUTY_CYCLE": 12}, {"DUTY_CYCLE": 3, "CONNECTED": true}]`), nil
	case "getParamset":
		return nil, errors.New("rpc -1: Failure")
	}
	return nil, errors.New("unexpected")
}

type lines struct {
	mu   sync.Mutex
	list []string
}

func (l *lines) add(s string) {
	l.mu.Lock()
	l.list = append(l.list, s)
	l.mu.Unlock()
}

func (l *lines) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.list, "\n")
}

func (l *lines) Sensor(dp string, v any) { l.add("sensor " + dp) }
func (l *lines) Control(dp string)       { l.add("control " + dp) }
func (l *lines) Supervision(d string, c engine.Condition, on bool) {
	l.add("device " + d + " " + c.String())
}
func (l *lines) Interface(name string, up bool) {
	l.add("interface " + name + " " + map[bool]string{true: "up", false: "down"}[up])
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("it did not come to pass: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// The corners of the reader that a real stream does not reach on demand.
func TestReaderCorners(t *testing.T) {
	clk := clock.NewFakeClock(harness.Start)
	sys := &system{clock: clk}
	src := &stub{system: sys, events: make(chan litesource.Message, 16),
		ifaces: []litesource.Interface{{Name: "HmIP-RF", Running: true}, {Name: "CUxD", Running: true}}}
	a := model.NewArea("haus", "Haus")
	a.Sensors = []model.Sensor{*sensor("HmIP-RF/CONTACT:1/STATE", model.KindDoor)}
	a.Sensors[0].Always = true
	a.Outputs = testArea().Outputs[:1]
	told := &lines{}
	out := &Outputs{Clock: clk, Lite: sys, Catalog: &Catalog{Lite: sys, Clock: clk}}
	// the defaults for the waits; a second SetAreas before the reader looked is one kick
	r := &Reader{Lite: src, Catalog: out.Catalog, Sink: told, Outputs: out}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	waitFor(t, "the reader waits for areas", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.kick != nil })
	for i := 0; i < 3; i++ {
		r.SetAreas([]*model.Area{a})
	}
	waitFor(t, "the first reading", func() bool { return r.Rounds() == 1 })
	// the duty cycle: the highest of the modules that are connected
	waitFor(t, "the duty cycle", func() bool { d, ok := out.DutyCycle("HmIP-RF"); return ok && d == 12 })
	if _, ok := out.DutyCycle("BidCos-RF"); ok {
		t.Error("a duty cycle of an interface nobody asked")
	}
	// messages about interfaces and devices no area uses change nothing
	src.events <- litesource.Message{Type: "interface", Interface: &litesource.InterfaceChange{Interface: "CUxD", State: "restarted"}}
	src.events <- litesource.Message{Type: "newDevices", Devices: &litesource.DeviceChange{Interface: "CUxD"}}
	src.events <- litesource.Message{Type: "hello", Hello: &litesource.Hello{}}
	src.events <- litesource.Message{Type: "event", Event: &litesource.Event{Interface: "HmIP-RF", Address: "CONTACT:1", Key: "STATE", Value: json.RawMessage(`{`)}}
	src.events <- litesource.Message{Type: "event", Event: &litesource.Event{Interface: "HmIP-RF", Address: "CONTACT:1", Key: "STATE", Value: json.RawMessage(`1`)}}
	waitFor(t, "the event", func() bool { return strings.Count(told.text(), "sensor HmIP-RF/CONTACT:1/STATE") == 1 })
	if r.Rounds() != 1 {
		t.Fatal("read again for an interface no area uses")
	}
	// a stream that ends is a new reading; one that is cut off in the middle tells nothing more
	src.mu.Lock()
	old := src.events
	src.events = make(chan litesource.Message, 16)
	src.onState = func() { cancel() }
	src.mu.Unlock()
	before := told.text()
	close(old)
	<-done
	if told.text() != before {
		t.Errorf("told after the end:\n%s", strings.TrimPrefix(told.text(), before))
	}
	if !truthy(1.0) || truthy(0.0) || truthy("x") || !truthy(true) {
		t.Error("what counts as a press")
	}
	if err := fit(Channel{"X": Param{ID: "X", Type: "BOOL"}}, "X", true, map[string]any{}); err == nil {
		t.Error("a datapoint that cannot be set")
	}
}
