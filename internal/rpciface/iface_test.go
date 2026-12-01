package rpciface

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// rig is the interface on a real engine (the test bench's world), reached as a client reaches
// it: XML-RPC over HTTP. The queue is run by hand (drain), so a test sees one step at a time.
type rig struct {
	t   *testing.T
	w   *harness.World
	s   *Server
	srv *httptest.Server
}

func newRig(t *testing.T, o Options, areas ...*model.Area) *rig {
	t.Helper()
	if len(areas) == 0 {
		areas = []*model.Area{harness.House()}
	}
	w := harness.NewWorld(t, areas...)
	for _, a := range areas {
		w.Quiet(a)
	}
	o.Backend = EngineBackend{Engine: w.Engine}
	s := New(o)
	w.Engine.Subscribe(func(string) { s.Changed() })
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return &rig{t: t, w: w, s: s, srv: srv}
}

// drain runs what is queued.
func (r *rig) drain() {
	for {
		select {
		case f := <-r.s.jobs:
			f()
		default:
			return
		}
	}
}

func (r *rig) call(method string, args ...any) (any, error) {
	r.t.Helper()
	return Call(context.Background(), http.DefaultClient, r.srv.URL, method, args...)
}

func (r *rig) must(method string, args ...any) any {
	r.t.Helper()
	res, err := r.call(method, args...)
	if err != nil {
		r.t.Fatalf("%s%v: %v", method, args, err)
	}
	return res
}

// faultOf holds a call to a fault of a code whose text contains the words.
func (r *rig) faultOf(code int, words string, method string, args ...any) {
	r.t.Helper()
	_, err := r.call(method, args...)
	var f *Fault
	if !errors.As(err, &f) || f.Code != code || !strings.Contains(f.Msg, words) {
		r.t.Fatalf("%s%v: wanted fault %d with %q, got %v", method, args, code, words, err)
	}
}

// client is a subscriber: it records what the interface calls back.
type client struct {
	mu     sync.Mutex
	srv    *httptest.Server
	calls  []string
	events [][]any
	come   []string
	gone   []string
	known  []any
	fail   bool
}

func newClient(t *testing.T, known ...any) *client {
	c := &client{known: known}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		method, args, err := DecodeCall(body)
		c.mu.Lock()
		defer c.mu.Unlock()
		if err != nil || c.fail {
			http.Error(w, "no", http.StatusInternalServerError)
			return
		}
		c.calls = append(c.calls, method)
		var res any = ""
		switch method {
		case "listDevices":
			res = c.known
			if c.known == nil {
				res = []any{}
			}
		case "newDevices":
			for _, d := range args[1].([]any) {
				c.come = append(c.come, d.(map[string]any)["ADDRESS"].(string))
			}
		case "deleteDevices":
			for _, a := range args[1].([]any) {
				c.gone = append(c.gone, a.(string))
			}
		case "system.multicall":
			for _, e := range args[0].([]any) {
				c.events = append(c.events, e.(map[string]any)["params"].([]any)[1:])
			}
		}
		_, _ = w.Write(EncodeResponse(res, nil))
	}))
	t.Cleanup(c.srv.Close)
	return c
}

func (c *client) take() (events [][]any, come, gone []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	events, come, gone = c.events, c.come, c.gone
	c.events, c.come, c.gone = nil, nil, nil
	return
}

// event finds the value an event carried for a datapoint of the house, or nil.
func value(events [][]any, name string) any {
	var out any
	for _, e := range events {
		if e[0] == "area-haus:1" && e[1] == name {
			out = e[2]
		}
	}
	return out
}

func entries(w *harness.World, key string) []string {
	var out []string
	for _, e := range w.Log(key) {
		out = append(out, string(e.Event)+" "+e.Source+" "+e.Detail)
	}
	return out
}

func has(list []string, words string) bool {
	for _, s := range list {
		if strings.Contains(s, words) {
			return true
		}
	}
	return false
}

func TestTheAreaIsADevice(t *testing.T) {
	r := newRig(t, Options{Version: "1.2.3"})
	if v := r.must("getVersion"); v != "1.2.3" {
		t.Fatalf("the version: %v", v)
	}
	if m := r.must("system.listMethods").([]any); len(m) != len(Methods) {
		t.Fatalf("the methods: %v", m)
	}
	if m := r.must("getServiceMessages").([]any); len(m) != 0 {
		t.Fatalf("service messages: %v", m)
	}
	list := r.must("listDevices").([]any)
	if len(list) != 3 {
		t.Fatalf("one device with two channels: %v", list)
	}
	dev, maint, ch := list[0].(map[string]any), list[1].(map[string]any), list[2].(map[string]any)
	if dev["ADDRESS"] != "area-haus" || dev["TYPE"] != TypeArea || dev["INTERFACE"] != Interface || dev["FIRMWARE"] != Firmware || len(dev["CHILDREN"].([]any)) != 2 {
		t.Fatalf("the device: %v", dev)
	}
	if maint["ADDRESS"] != "area-haus:0" || maint["TYPE"] != "MAINTENANCE" || ch["ADDRESS"] != "area-haus:1" || ch["TYPE"] != ChannelArea || ch["PARENT_TYPE"] != TypeArea {
		t.Fatalf("the channels: %v %v", maint, ch)
	}
	for i, addr := range []string{"area-haus", "area-haus:0", "area-haus:1"} {
		if d := r.must("getDeviceDescription", addr).(map[string]any); d["ADDRESS"] != list[i].(map[string]any)["ADDRESS"] {
			t.Fatalf("the description of %s: %v", addr, d)
		}
	}
	// the datapoints, as their descriptions say them
	desc := r.must("getParamsetDescription", "area-haus:1", "VALUES").(map[string]any)
	if len(desc) != len(Params()) {
		t.Fatalf("the descriptions: %v", desc)
	}
	state := desc[ParamState].(map[string]any)
	if state["TYPE"] != "ENUM" || state["OPERATIONS"] != 5 || !reflect.DeepEqual(state["VALUE_LIST"], []any{"DISARMED", "ARMING", "ARMED_PERIMETER", "ARMED_FULL", "ENTRY_DELAY", "TRIGGERED"}) {
		t.Fatalf("STATE: %v", state)
	}
	// (the entries are the engine's statuses, in their order)
	for i, name := range States {
		if engine.Status(i).String() != name {
			t.Fatalf("STATE's entry %d is %s, the engine's status %s", i, name, engine.Status(i))
		}
	}
	if arm := desc[ParamArm].(map[string]any); arm["OPERATIONS"] != 2 || arm["MAX"] != 2 {
		t.Fatalf("ARM: %v", arm)
	}
	if p := desc[ParamPanic].(map[string]any); p["TYPE"] != "ACTION" || p["OPERATIONS"] != 2 {
		t.Fatalf("PANIC: %v", p)
	}
	if d := desc[ParamDelay].(map[string]any); d["UNIT"] != "s" || d["MAX"] != MaxDelay {
		t.Fatalf("DELAY: %v", d)
	}
	if !reflect.DeepEqual(ParamNames()[:2], []string{ParamState, ParamArm}) {
		t.Fatalf("the names: %v", ParamNames())
	}
	// the values of an area at rest: what can be read, and nothing that cannot
	values := r.must("getParamset", "area-haus:1", "VALUES").(map[string]any)
	want := map[string]any{ParamState: 0, ParamArmLevel: 0, ParamAlarm: false, ParamAlarmKind: 0, ParamAlarmSensor: "", ParamReady: true, ParamOpenSensors: 0, ParamDelay: 0, ParamPrealarm: false}
	if !reflect.DeepEqual(values, want) {
		t.Fatalf("the values: %v", values)
	}
	if v := r.must("getValue", "area-haus:1", ParamReady); v != true {
		t.Fatalf("READY: %v", v)
	}
	// the other paramsets, the maintenance channel
	for _, c := range [][]string{{"getParamset", "area-haus:1", "MASTER"}, {"getParamsetDescription", "area-haus:0", "VALUES"}, {"getParamset", "area-haus", "MASTER"}} {
		if m := r.must(c[0], c[1], c[2]).(map[string]any); len(m) != 0 {
			t.Fatalf("%v: %v", c, m)
		}
	}
}

func TestWhatIsRefusedAsACall(t *testing.T) {
	r := newRig(t, Options{})
	r.faultOf(FaultUnknownMethod, "unknown method", "listBidcosInterfaces")
	r.faultOf(FaultUnknownDevice, "unknown device", "getDeviceDescription", "area-garage")
	r.faultOf(FaultUnknownDevice, "unknown channel", "getDeviceDescription", "area-haus:2")
	r.faultOf(FaultInvalidRequest, "takes an address", "getDeviceDescription", 1)
	r.faultOf(FaultInvalidRequest, "takes an address and a paramset", "getParamset", "area-haus:1")
	r.faultOf(FaultUnknownDevice, "unknown device", "getParamset", "nothing:1", "VALUES")
	r.faultOf(FaultUnknownSet, "no paramset", "getParamset", "area-haus:1", "LINK")
	r.faultOf(FaultUnknownSet, "no paramset", "getParamset", "area-haus", "VALUES")
	r.faultOf(FaultInvalidRequest, "takes an address and a datapoint", "getValue", "area-haus:1")
	r.faultOf(FaultUnknownParam, "on channel 1", "getValue", "area-haus:0", ParamState)
	r.faultOf(FaultUnknownDevice, "unknown device", "getValue", "area-nix:1", ParamState)
	r.faultOf(FaultUnknownParam, "no datapoint", "getValue", "area-haus:1", "LEVEL")
	r.faultOf(FaultNotSupported, "cannot be read", "getValue", "area-haus:1", ParamArm)
	r.faultOf(FaultInvalidRequest, "takes an address, a datapoint and a value", "setValue", "area-haus:1", ParamArm)
	r.faultOf(FaultUnknownDevice, "unknown device", "setValue", "area-nix:1", ParamArm, 1)
	r.faultOf(FaultUnknownParam, "no datapoint", "setValue", "area-haus:1", "LEVEL", 1)
	r.faultOf(FaultNotSupported, "cannot be written", "setValue", "area-haus:1", ParamState, 3)
	r.faultOf(FaultUnknownParam, "takes DISARMED, PERIMETER or FULL", "setValue", "area-haus:1", ParamArm, "NIGHT")
	r.faultOf(FaultUnknownParam, "takes DISARMED", "setValue", "area-haus:1", ParamArm, 7)
	r.faultOf(FaultUnknownParam, "takes DISARMED", "setValue", "area-haus:1", ParamArm, 1.5)
	r.faultOf(FaultUnknownParam, "takes DISARMED", "setValue", "area-haus:1", ParamArm, true)
	r.faultOf(FaultInvalidRequest, "takes an address, a paramset and the values", "putParamset", "area-haus:1", "VALUES")
	r.faultOf(FaultUnknownSet, "no writable paramset", "putParamset", "area-haus:1", "MASTER", map[string]any{})
	r.faultOf(FaultUnknownParam, "on channel 1", "putParamset", "area-haus:0", "VALUES", map[string]any{ParamArm: 1})
	r.faultOf(FaultUnknownParam, "no datapoint", "putParamset", "area-haus:1", "VALUES", map[string]any{"LEVEL": 1})
	r.faultOf(FaultInvalidRequest, "one list of calls", "system.multicall", "x")
	// a multicall answers each call; one inside another is refused
	res := r.must("system.multicall", []any{
		map[string]any{"methodName": "getValue", "params": []any{"area-haus:1", ParamState}},
		map[string]any{"methodName": "getValue", "params": []any{"area-haus:1", "LEVEL"}},
		map[string]any{"methodName": "system.multicall", "params": []any{[]any{}}},
	}).([]any)
	if len(res) != 3 || res[0].([]any)[0] != 0 || res[1].(map[string]any)["faultCode"] != FaultUnknownParam || res[2].(map[string]any)["faultCode"] != FaultInvalidRequest {
		t.Fatalf("the multicall: %v", res)
	}
	// what is no call at all
	for _, body := range []string{"", "<nonsense", strings.Repeat("x", MaxBody+1)} {
		res, err := http.Post(r.srv.URL, "text/xml", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if _, err := DecodeResponse(data); err == nil {
			t.Fatalf("an answer to %.20q that is no fault", body)
		}
	}
	res2, _ := http.Get(r.srv.URL)
	if res2.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", res2.StatusCode)
	}
	res2.Body.Close()
}

// allowed is the fixture area with the switch that lets lite-rpc clients arm and disarm.
func allowed() *model.Area {
	a := harness.House()
	a.RPCMayArm = true
	return a
}

// The commands of a client enter the engine as a lite-rpc client's: it arms - never over
// sensors that are not in order -, disarms, silences and acknowledges only where the area's
// switch allows it; a panic it may always raise. The alarm log names it, and what was refused.
func TestACommandIsALiteRPCClients(t *testing.T) {
	r := newRig(t, Options{})
	c := newClient(t)
	r.must("init", c.srv.URL, "client-1")
	r.drain()
	if _, come, _ := c.take(); len(come) != 3 {
		t.Fatalf("the device was not announced: %v", come)
	}

	// without the area's switch nothing of it: not armed, at neither level, by name or number
	for _, level := range []any{"perimeter", "FULL", 1, 2} {
		r.faultOf(FaultNotSupported, "not allowed for this source", "setValue", "area-haus:1", ParamArm, level)
	}
	if r.w.View("haus").Status != engine.StatusDisarmed {
		t.Fatal("a refused arming armed")
	}
	if !has(entries(r.w, "haus"), "refused rpc:lite-rpc arm perimeter: not allowed for this source") {
		t.Fatalf("the refusal is not in the log: %v", entries(r.w, "haus"))
	}
	r.drain()
	if events, _, _ := c.take(); len(events) != 0 {
		t.Fatalf("events after refused armings: %v", events)
	}
	// a person arms; the client hears of it
	if err := r.w.Engine.Arm("haus", model.LevelPerimeter, false, harness.User); err != nil {
		t.Fatal(err)
	}
	r.drain()
	events, _, _ := c.take()
	if value(events, ParamState) != 2 {
		t.Fatalf("armed at perimeter: %v", events)
	}
	// disarm, silence, acknowledge: not for this source unless the area says so
	r.faultOf(FaultNotSupported, "not allowed for this source", "setValue", "area-haus:1", ParamArm, 0)
	r.faultOf(FaultNotSupported, "not allowed for this source", "setValue", "area-haus:1", ParamSilence, true)
	r.faultOf(FaultNotSupported, "not allowed for this source", "setValue", "area-haus:1", ParamAcknowledge, true)
	if r.w.View("haus").Status != engine.StatusArmedPerimeter {
		t.Fatal("a refused disarm disarmed")
	}
	if !has(entries(r.w, "haus"), "refused rpc:lite-rpc disarm: not allowed for this source") {
		t.Fatalf("the refusal is not in the log: %v", entries(r.w, "haus"))
	}
	r.drain()
	c.take()

	// a panic alarm from the client, switch or no switch: the alarm's datapoints follow
	r.must("setValue", "area-haus:1", ParamPanic, true)
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 5 || value(events, ParamAlarm) != true || value(events, ParamAlarmKind) != 3 {
		t.Fatalf("the panic alarm: %v", events)
	}
	if v := r.must("getParamset", "area-haus:1", "VALUES").(map[string]any); v[ParamAlarm] != true || v[ParamAlarmKind] != 3 || v[ParamState] != 5 {
		t.Fatalf("the values during the alarm: %v", v)
	}
	if n := len(r.w.Out.Violations()); n != 0 {
		t.Fatalf("the outputs' rules: %v", r.w.Out.Violations())
	}

	// with the area's switch the same client silences, disarms, acknowledges - and arms
	if err := r.w.Engine.Put(allowed(), harness.User); err != nil {
		t.Fatal(err)
	}
	r.must("setValue", "area-haus:1", ParamSilence, true)
	r.must("putParamset", "area-haus:1", "VALUES", map[string]any{ParamArm: "DISARMED"})
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 0 || r.w.View("haus").Status != engine.StatusDisarmed {
		t.Fatalf("disarmed: %v", events)
	}
	// the alarm stays in the memory until it is acknowledged
	if v := r.must("getValue", "area-haus:1", ParamAlarm); v != true {
		t.Fatal("the alarm memory went with the disarm")
	}
	r.must("setValue", "area-haus:1", ParamAcknowledge, true)
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamAlarm) != false || value(events, ParamAlarmKind) != 0 {
		t.Fatalf("acknowledged: %v", events)
	}
	if !has(entries(r.w, "haus"), "acknowledged rpc:lite-rpc") {
		t.Fatalf("the log: %v", entries(r.w, "haus"))
	}
	// arm at perimeter (no exit delay): by name, in any case
	r.must("setValue", "area-haus:1", ParamArm, "perimeter")
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 2 || r.w.View("haus").Status != engine.StatusArmedPerimeter {
		t.Fatalf("armed at perimeter: %v, %v", events, r.w.View("haus").Status)
	}
	if !has(entries(r.w, "haus"), "armed rpc:lite-rpc") {
		t.Fatalf("the log does not name the client: %v", entries(r.w, "haus"))
	}
	// the other level is refused (disarm first), as a fault with the engine's words
	r.faultOf(FaultNotSupported, "disarm first", "setValue", "area-haus:1", ParamArm, 2)
}

// A client never arms over a sensor that is not in order: the fault names it, the area stays
// disarmed, and READY and OPEN_SENSORS said so before.
func TestAClientDoesNotArmOverAnOpenSensor(t *testing.T) {
	r := newRig(t, Options{}, allowed())
	c := newClient(t)
	r.must("init", c.srv.URL, "client-1")
	r.drain()
	c.take()
	r.w.Sensor(harness.Window, true)
	r.drain()
	events, _, _ := c.take()
	if value(events, ParamReady) != false || value(events, ParamOpenSensors) != 1 {
		t.Fatalf("the open window: %v", events)
	}
	r.faultOf(FaultNotSupported, "not ready: Fenster Küche (open)", "setValue", "area-haus:1", ParamArm, "FULL")
	if r.w.View("haus").Status != engine.StatusDisarmed {
		t.Fatal("armed over an open window")
	}
	if !has(entries(r.w, "haus"), "refused rpc:lite-rpc arm full: not ready") {
		t.Fatalf("the log: %v", entries(r.w, "haus"))
	}
	r.w.Sensor(harness.Window, false)
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamReady) != true || value(events, ParamOpenSensors) != 0 {
		t.Fatalf("the closed window: %v", events)
	}
}

// The delays: STATE and DELAY say when one starts and when it ends, with its whole length and
// not a word in between; the entry delay's end is the alarm with the sensor's name.
func TestTheDelaysAndTheAlarmAsEvents(t *testing.T) {
	r := newRig(t, Options{}, allowed())
	c := newClient(t)
	r.must("init", c.srv.URL, "client-1")
	r.drain()
	c.take()
	r.must("setValue", "area-haus:1", ParamArm, 2)
	r.drain()
	events, _, _ := c.take()
	if value(events, ParamState) != 1 || value(events, ParamDelay) != 30 || value(events, ParamArmLevel) != 2 {
		t.Fatalf("the exit delay: %v", events)
	}
	r.w.Advance(10 * time.Second)
	r.drain()
	if events, _, _ := c.take(); len(events) != 0 {
		t.Fatalf("events during the delay: %v", events)
	}
	r.w.Advance(20 * time.Second)
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 3 || value(events, ParamDelay) != 0 || value(events, ParamArmLevel) != nil {
		t.Fatalf("armed after the exit delay: %v", events)
	}
	// the door: the entry delay, then the alarm
	r.w.Sensor(harness.Door, true)
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 4 || value(events, ParamDelay) != 30 || value(events, ParamAlarm) != nil || value(events, ParamArmLevel) != nil {
		t.Fatalf("the entry delay: %v", events)
	}
	r.w.Advance(30 * time.Second)
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 5 || value(events, ParamDelay) != 0 || value(events, ParamAlarm) != true || value(events, ParamAlarmKind) != 1 || value(events, ParamAlarmSensor) != "Haustür" {
		t.Fatalf("the alarm: %v", events)
	}
	if v := r.must("getValue", "area-haus:1", ParamArmLevel); v != 2 {
		t.Fatalf("ARM_LEVEL during the alarm: %v", v)
	}
	// after the alarm duration the area is armed again; the alarm stays noted
	r.w.Advance(180 * time.Second)
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 3 || value(events, ParamAlarm) != nil {
		t.Fatalf("after the alarm duration: %v", events)
	}
	if v := r.must("getParamset", "area-haus:1", "VALUES").(map[string]any); v[ParamAlarm] != true || v[ParamAlarmSensor] != "Haustür" {
		t.Fatalf("the alarm memory: %v", v)
	}
	if n := r.w.Out.Violations(); len(n) != 0 {
		t.Fatalf("the outputs' rules: %v", n)
	}
}

// Areas come, go and are renamed: the subscribers hear of the devices, the system's metadata of
// the names.
type names struct {
	mu     sync.Mutex
	set    map[string]string
	pushes int
	fail   error
	known  map[string]string
	blind  error
}

func (n *names) Push(_ context.Context, set map[string]string, remove []string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.fail != nil {
		return n.fail
	}
	n.pushes++
	if n.set == nil {
		n.set = map[string]string{}
	}
	for k, v := range set {
		n.set[k] = v
	}
	for _, k := range remove {
		delete(n.set, k)
	}
	return nil
}

func (n *names) Known(context.Context) (map[string]string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.blind != nil {
		return nil, n.blind
	}
	out := map[string]string{}
	for k, v := range n.known {
		out[k] = v
	}
	return out, nil
}

func (n *names) get() (map[string]string, int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := map[string]string{}
	for k, v := range n.set {
		out[k] = v
	}
	return out, n.pushes
}

func TestAreasComeGoAndAreRenamed(t *testing.T) {
	var logged []string
	var mu sync.Mutex
	logf := func(format string, args ...any) {
		mu.Lock()
		logged = append(logged, format)
		mu.Unlock()
	}
	// the metadata holds a name of an area that is gone since the addon last ran
	nm := &names{known: map[string]string{"Alarm.area-keller": "Keller", "Alarm.area-haus": "Haus"}, set: map[string]string{"Alarm.area-keller": "Keller", "Alarm.area-haus": "Haus"}}
	r := newRig(t, Options{Names: nm, Log: logf, Retry: time.Hour})
	c := newClient(t)
	r.must("init", c.srv.URL, "client-1")
	r.s.names()
	r.drain()
	set, _ := nm.get()
	if !reflect.DeepEqual(set, map[string]string{"Alarm.area-haus": "Haus", "Alarm.area-haus:0": "Haus:0", "Alarm.area-haus:1": "Haus"}) {
		t.Fatalf("the names at the start: %v", set)
	}
	c.take()
	// nothing changed: nothing is written
	_, before := nm.get()
	r.s.names()
	if _, after := nm.get(); after != before {
		t.Fatal("names written although none changed")
	}

	// a second area comes
	garage := model.NewArea("garage", "Garage")
	if err := r.w.Engine.Put(garage, harness.User); err != nil {
		t.Fatal(err)
	}
	r.drain()
	events, come, gone := c.take()
	if !reflect.DeepEqual(come, []string{"area-garage", "area-garage:0", "area-garage:1"}) || len(gone) != 0 || len(events) != 0 {
		t.Fatalf("the garage came: %v %v %v", come, gone, events)
	}
	if set, _ := nm.get(); set["Alarm.area-garage"] != "Garage" || set["Alarm.area-garage:1"] != "Garage" {
		t.Fatalf("the garage's name: %v", set)
	}
	if len(r.must("listDevices").([]any)) != 6 {
		t.Fatal("two devices")
	}
	// renamed: the address stays, the name follows; an area without a name is called by its key
	garage = model.NewArea("garage", "Carport")
	if err := r.w.Engine.Put(garage, harness.User); err != nil {
		t.Fatal(err)
	}
	r.drain()
	if _, come, gone := c.take(); len(come)+len(gone) != 0 {
		t.Fatalf("a rename announced devices: %v %v", come, gone)
	}
	if set, _ := nm.get(); set["Alarm.area-garage"] != "Carport" {
		t.Fatalf("the new name: %v", set)
	}
	// it goes
	if err := r.w.Engine.Remove("garage"); err != nil {
		t.Fatal(err)
	}
	r.drain()
	_, come, gone = c.take()
	if !reflect.DeepEqual(gone, []string{"area-garage", "area-garage:0", "area-garage:1"}) || len(come) != 0 {
		t.Fatalf("the garage went: %v %v", come, gone)
	}
	if set, _ := nm.get(); len(set) != 3 {
		t.Fatalf("the names after it went: %v", set)
	}
	r.faultOf(FaultUnknownDevice, "unknown device", "getValue", "area-garage:1", ParamState)

	// the system does not take the names: said once, tried again, said when it worked
	nm.mu.Lock()
	nm.fail = errors.New("503")
	nm.mu.Unlock()
	if err := r.w.Engine.Put(model.NewArea("keller", "Keller"), harness.User); err != nil {
		t.Fatal(err)
	}
	r.drain()
	r.s.names()
	nm.mu.Lock()
	nm.fail = nil
	nm.mu.Unlock()
	r.s.names()
	if set, _ := nm.get(); set["Alarm.area-keller"] != "Keller" {
		t.Fatalf("the names after the retry: %v", set)
	}
	mu.Lock()
	text := strings.Join(logged, "\n")
	mu.Unlock()
	if strings.Count(text, "could not be written") != 1 || strings.Count(text, "the names are written") != 1 {
		t.Fatalf("the log: %s", text)
	}
	r.s.mu.Lock()
	r.s.namesTimer.Stop()
	r.s.mu.Unlock()
}

func TestNamesWithoutTheSystemsList(t *testing.T) {
	// the list cannot be read: the names are written all the same, nothing is removed, and the
	// reading is tried again
	var said int
	nm := &names{blind: errors.New("401")}
	r := newRig(t, Options{Names: nm, Retry: 10 * time.Millisecond, Log: func(format string, _ ...any) {
		if strings.Contains(format, "could not be read") {
			said++
		}
	}})
	r.s.names()
	r.s.names()
	if set, _ := nm.get(); len(set) != 3 || said != 1 {
		t.Fatalf("the names: %v, said %d times", set, said)
	}
	// the retry is queued by its timer
	deadline := time.Now().Add(5 * time.Second)
	for len(r.s.jobs) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no retry was queued")
		}
		time.Sleep(5 * time.Millisecond)
	}
	nm.mu.Lock()
	nm.blind = nil
	nm.mu.Unlock()
	r.drain()
	r.s.mu.Lock()
	read := r.s.namesRead
	r.s.mu.Unlock()
	if !read {
		t.Fatal("the list was not read at the retry")
	}
	// a namer that cannot list: the names are simply written
	only := pushOnly{nm: &names{}}
	r2 := newRig(t, Options{Names: only})
	r2.s.names()
	if set, _ := only.nm.get(); len(set) != 3 {
		t.Fatalf("the names: %v", set)
	}
	// and no namer at all
	r3 := newRig(t, Options{})
	r3.s.names()
}

type pushOnly struct{ nm *names }

func (p pushOnly) Push(ctx context.Context, set map[string]string, remove []string) error {
	return p.nm.Push(ctx, set, remove)
}

// The subscribers: init registers and greets as rfd does, an empty id removes, a URL that is not
// this system's is refused; they are kept across a restart; one that does not answer is dropped.
func TestSubscribers(t *testing.T) {
	file := filepath.Join(t.TempDir(), "subscribers.json")
	var logged []string
	var mu sync.Mutex
	o := Options{SubscribersFile: file, Log: func(format string, _ ...any) {
		mu.Lock()
		logged = append(logged, format)
		mu.Unlock()
	}}
	r := newRig(t, o)
	// a client that knows the device already, with the firmware of today: nothing is announced
	knows := newClient(t, map[string]any{"ADDRESS": "area-haus", "FIRMWARE": Firmware}, map[string]any{"ADDRESS": "area-haus:0"}, map[string]any{"ADDRESS": "area-haus:1"},
		map[string]any{"ADDRESS": "area-alt"}, "nonsense", map[string]any{"TYPE": "x"})
	r.must("init", "xmlrpc://"+strings.TrimPrefix(knows.srv.URL, "http://"), "knows")
	r.drain()
	_, come, gone := knows.take()
	if len(come) != 0 || !reflect.DeepEqual(gone, []string{"area-alt"}) {
		t.Fatalf("the client that knows: %v %v", come, gone)
	}
	// one that keeps the device with another firmware: it goes and comes
	old := newClient(t, map[string]any{"ADDRESS": "area-haus", "FIRMWARE": "0.9"}, map[string]any{"ADDRESS": "area-haus:0"}, map[string]any{"ADDRESS": "area-haus:1"})
	r.must("init", old.srv.URL, "old")
	r.drain()
	_, come, gone = old.take()
	if len(come) != 3 || len(gone) != 3 {
		t.Fatalf("the client with the old shape: %v %v", come, gone)
	}
	if subs := r.s.Subscribers(); len(subs) != 2 {
		t.Fatalf("the subscribers: %v", subs)
	}
	// ping: an event of CENTRAL for everyone
	r.must("ping", "abc")
	r.drain()
	knows.mu.Lock()
	pong := knows.events
	knows.events = nil
	knows.mu.Unlock()
	if len(pong) != 1 || pong[0][0] != "CENTRAL" || pong[0][1] != "PONG" || pong[0][2] != "abc" {
		t.Fatalf("the pong: %v", pong)
	}
	// not this system's, not a URL, not http
	r.faultOf(FaultGeneral, "not an http URL on this system", "init", "http://192.0.2.7:2001", "far")
	r.faultOf(FaultGeneral, "not an http URL on this system", "init", "ftp://127.0.0.1/", "ftp")
	r.faultOf(FaultGeneral, "not an http URL on this system", "init", "://", "bad")
	r.faultOf(FaultInvalidRequest, "takes a URL", "init")
	if u, ok := loopback("http://localhost:1234/x"); !ok || u != "http://localhost:1234/x" {
		t.Fatal("localhost is this system")
	}

	// a restart: the file brings them back and they are greeted again
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), `"id":"old"`) {
		t.Fatalf("the file: %s %v", data, err)
	}
	s2 := New(Options{Backend: EngineBackend{Engine: r.w.Engine}, SubscribersFile: file})
	if len(s2.Subscribers()) != 2 || len(s2.jobs) != 2 {
		t.Fatalf("after the restart: %v, %d greetings", s2.Subscribers(), len(s2.jobs))
	}
	// a file that is not readable as a list, or names what is no subscriber, is not followed
	os.WriteFile(file, []byte("{"), 0o644)
	s3 := New(Options{Backend: EngineBackend{Engine: r.w.Engine}, SubscribersFile: file, Log: o.Log})
	os.WriteFile(file, []byte(`[{"url":"http://192.0.2.7/","id":"far"},{"url":"http://127.0.0.1:9/","id":""}]`), 0o644)
	s4 := New(Options{Backend: EngineBackend{Engine: r.w.Engine}, SubscribersFile: file})
	s5 := New(Options{Backend: EngineBackend{Engine: r.w.Engine}, SubscribersFile: filepath.Join(t.TempDir(), "none.json")})
	if len(s3.Subscribers())+len(s4.Subscribers())+len(s5.Subscribers()) != 0 {
		t.Fatal("subscribers from a broken file")
	}

	// an empty id removes; removing what is not there is nothing
	r.must("init", knows.srv.URL, "")
	r.must("init", "http://127.0.0.1:1/", "")
	if subs := r.s.Subscribers(); len(subs) != 1 {
		t.Fatalf("after the removal: %v", subs)
	}
	// one that stops answering is dropped after ten callbacks in a row, and said so
	old.mu.Lock()
	old.fail = true
	old.mu.Unlock()
	for i := 0; i < maxFails; i++ {
		r.must("ping", "x")
		r.drain()
	}
	if subs := r.s.Subscribers(); len(subs) != 0 {
		t.Fatalf("the dead subscriber stayed: %v", subs)
	}
	mu.Lock()
	text := strings.Join(logged, "\n")
	mu.Unlock()
	if !strings.Contains(text, "dropped") || !strings.Contains(text, "not readable") {
		t.Fatalf("the log: %s", text)
	}
	// an answer for a subscriber that registered anew meanwhile does not count against the new one
	fresh := newClient(t)
	r.must("init", fresh.srv.URL, "one")
	r.drain()
	stale := &subscriber{url: fresh.srv.URL, id: "an earlier one"}
	if _, err := r.s.call(stale, "listDevices", "x"); err != nil {
		t.Fatal(err)
	}
	// a file that cannot be written is said, not fatal
	bad := New(Options{Backend: EngineBackend{Engine: r.w.Engine}, SubscribersFile: filepath.Join(file, "x", "y.json"), Log: o.Log})
	if _, f := bad.init([]any{"http://127.0.0.1:9/", "z"}); f != nil {
		t.Fatal(f)
	}
}

// The queue never blocks the engine: beyond its length events are dropped and counted; Run
// delivers in order and ends with its context.
func TestTheQueue(t *testing.T) {
	var said int
	r := newRig(t, Options{Queue: 2, Log: func(format string, _ ...any) {
		if strings.Contains(format, "queue is full") {
			said++
		}
	}})
	for i := 0; i < 150; i++ {
		r.s.Changed()
	}
	if r.s.Dropped() != 148 || said != 2 {
		t.Fatalf("dropped %d, said %d times", r.s.Dropped(), said)
	}
	r.drain()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	nm := &names{blind: errors.New("x")}
	r.s.o.Names = nm
	r.s.o.Retry = time.Hour
	go func() {
		r.s.Run(ctx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if set, _ := nm.get(); len(set) == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Run did not write the names")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	// defaults
	s := New(Options{Backend: EngineBackend{Engine: r.w.Engine}})
	if cap(s.jobs) != 1024 || s.o.Retry != time.Minute || s.o.Client == nil {
		t.Fatalf("the defaults: %d %v", cap(s.jobs), s.o.Retry)
	}
	s.logf("nobody listens")
}

// What the engine's refusals are as faults, and an area that goes between a look and a call.
type flaky struct {
	areas []Area
	err   error
}

func (f *flaky) Areas() []Area                 { return f.areas }
func (f *flaky) Arm(string, model.Level) error { return f.err }
func (f *flaky) Disarm(string) error           { return f.err }
func (f *flaky) Silence(string) error          { return f.err }
func (f *flaky) Acknowledge(string) error      { return f.err }
func (f *flaky) Panic(string) error            { return f.err }

func TestRefusalsAndAnAreaThatWent(t *testing.T) {
	if refusal(nil) != nil {
		t.Fatal("no error is no refusal")
	}
	var ref *Refusal
	if err := refusal(engine.ErrUnknownArea); !errors.As(err, &ref) || ref.Code != FaultUnknownDevice || ref.Error() != "no such area" {
		t.Fatalf("an unknown area: %v", err)
	}
	if err := refusal(&engine.NotReadyError{Blockers: []engine.Blocker{{Label: "Tür", Reason: "open"}}}); !errors.As(err, &ref) || ref.Code != FaultNotSupported {
		t.Fatalf("not ready: %v", err)
	}
	other := errors.New("the disk is full")
	if refusal(other) != other {
		t.Fatal("another error is handed on")
	}
	b := &flaky{areas: []Area{{Key: "haus", Name: "Haus"}, {Key: "Not A Key"}, {Key: "ohne"}}}
	s := New(Options{Backend: b})
	if len(s.devices) != 2 || s.devices["area-ohne"].name != "ohne" {
		t.Fatalf("the devices: %v", s.devices)
	}
	d := s.devices["area-haus"]
	// the area is gone when the value is read
	b.areas = nil
	if _, f := s.read(d, ParamState); f == nil || f.Code != FaultUnknownDevice {
		t.Fatalf("a read of an area that went: %v", f)
	}
	// an error that is no refusal is a general fault with what was written
	b.err = other
	if f := s.write(d, ParamPanic, true); f == nil || f.Code != FaultGeneral || !strings.Contains(f.Msg, "PANIC of area-haus: the disk is full") {
		t.Fatalf("a write that failed: %v", f)
	}
	b.err = nil
	for _, name := range []string{ParamSilence, ParamAcknowledge, ParamPanic} {
		if f := s.write(d, name, true); f != nil {
			t.Fatalf("%s: %v", name, f)
		}
	}
	// ARM by index as a number of either kind, and as a number in a text
	for x, want := range map[any]model.Level{0: "", 1.0: model.LevelPerimeter, "2": model.LevelFull, " Full ": model.LevelFull} {
		if got, ok := armTarget(x); !ok || got != want {
			t.Fatalf("ARM %v: %v %v", x, got, ok)
		}
	}
	// an alarm of a kind the list does not have reads as none
	if alarmKindIndex("something new") != 0 || alarmKindIndex(model.AlarmHazard) != 4 {
		t.Fatal("the alarm kinds")
	}
	// every alarm kind of the model has its entry
	for _, k := range []model.AlarmKind{model.AlarmIntrusion, model.AlarmTamper, model.AlarmPanic, model.AlarmHazard} {
		if alarmKindIndex(k) == 0 {
			t.Fatalf("ALARM_KIND has no entry for %s", k)
		}
	}
}

// The names' route: the addon's own interface in the system's metadata.
func TestMetaNames(t *testing.T) {
	var got struct {
		Set    map[string]map[string]string `json:"set"`
		Delete []string                     `json:"delete"`
	}
	status := http.StatusOK
	objects := `{"objects":{"Alarm.area-haus":{"name":"Haus"},"BidCos-RF.ABC0000001":{"name":"Tür"}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/meta/v1/objects" {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, objects)
			return
		}
		if r.URL.Path != "/api/meta/v1/interfaces/Alarm/objects:bulk" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "where", http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.NewDecoder(bytes.NewReader(body)).Decode(&got)
		if status != http.StatusOK {
			http.Error(w, "not now", status)
		}
	}))
	defer srv.Close()
	m := MetaNames{Client: srv.Client(), Base: srv.URL + "/"}
	ctx := context.Background()
	if err := m.Push(ctx, map[string]string{"Alarm.area-haus": "Haus"}, []string{"Alarm.area-alt"}); err != nil {
		t.Fatal(err)
	}
	if got.Set["Alarm.area-haus"]["name"] != "Haus" || !reflect.DeepEqual(got.Delete, []string{"Alarm.area-alt"}) {
		t.Fatalf("what was sent: %+v", got)
	}
	known, err := m.Known(ctx)
	if err != nil || !reflect.DeepEqual(known, map[string]string{"Alarm.area-haus": "Haus"}) {
		t.Fatalf("the known names: %v %v", known, err)
	}
	status = http.StatusNotModified
	if err := m.Push(ctx, nil, nil); err != nil {
		t.Fatalf("304 is fine: %v", err)
	}
	status = http.StatusServiceUnavailable
	if err := m.Push(ctx, nil, nil); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("a refusal: %v", err)
	}
	if _, err := m.Known(ctx); err == nil {
		t.Fatal("a list that was refused")
	}
	status = http.StatusOK
	objects = "{"
	if _, err := m.Known(ctx); err == nil || !strings.Contains(err.Error(), "not readable") {
		t.Fatalf("a list that is not one: %v", err)
	}
	// a system that is not there, an address that is none
	gone := MetaNames{Client: &http.Client{Timeout: time.Second}, Base: "http://127.0.0.1:1"}
	if gone.Push(ctx, nil, nil) == nil {
		t.Fatal("pushed to nobody")
	}
	if _, err := gone.Known(ctx); err == nil {
		t.Fatal("read from nobody")
	}
	bad := MetaNames{Client: http.DefaultClient, Base: "http://[::1"}
	if bad.Push(ctx, nil, nil) == nil {
		t.Fatal("a base that is no URL")
	}
	if _, err := bad.Known(ctx); err == nil {
		t.Fatal("a base that is no URL")
	}
}

// The codec: every value there and back, and what is not XML-RPC.
func TestXMLRPC(t *testing.T) {
	in := []any{"text <&>", 7, -3, 1.5, true, false, []any{"a", 1}, map[string]any{"k": "v", "n": 2}, ""}
	method, args, err := DecodeCall(EncodeCall("m", in...))
	if err != nil || method != "m" || !reflect.DeepEqual(args, in) {
		t.Fatalf("there and back: %v %v %v", method, args, err)
	}
	// what the codec has no element for goes as its text; nothing is a text without content
	_, args, err = DecodeCall(EncodeCall("m", []string{"a"}, int64(5), nil, time.Second, 0.0/zero()))
	if err != nil || !reflect.DeepEqual(args, []any{[]any{"a"}, "5", "", "1s", 0.0}) {
		t.Fatalf("the other kinds: %#v %v", args, err)
	}
	res, err := DecodeResponse(EncodeResponse(map[string]any{"a": []any{1, "x"}}, nil))
	if err != nil || !reflect.DeepEqual(res, map[string]any{"a": []any{1, "x"}}) {
		t.Fatalf("an answer: %v %v", res, err)
	}
	var f *Fault
	if _, err := DecodeResponse(EncodeResponse(nil, fault(-5, "no %s", "x"))); !errors.As(err, &f) || f.Code != -5 || f.Error() != "no x" {
		t.Fatalf("a fault: %v", err)
	}
	for _, bad := range []string{"", "<a/>", "<methodCall><methodName>m</methodName><params><param><value><int>x</int></value></param></params></methodCall>",
		"<methodCall><params/></methodCall>", "<methodResponse/>", "<methodResponse><params><param><value><double>x</double></value></param></params></methodResponse>",
		"<methodCall><methodName>m</methodName><params><param><value><boolean>2</boolean></value></param></params></methodCall>",
		`<?xml version="1.0" encoding="EBCDIC"?><methodCall><methodName>m</methodName></methodCall>`} {
		_, _, err1 := DecodeCall([]byte(bad))
		_, err2 := DecodeResponse([]byte(bad))
		if err1 == nil && err2 == nil {
			t.Fatalf("%q was read", bad)
		}
	}
	// the encodings the interface processes' clients send
	for _, enc := range []string{"ISO-8859-1", "utf-8", "US-ASCII"} {
		body := `<?xml version="1.0" encoding="` + enc + `"?><methodCall><methodName>ping</methodName><params><param><value>x</value></param><param><value><i4>4</i4></value></param></params></methodCall>`
		if m, a, err := DecodeCall([]byte(body)); err != nil || m != "ping" || a[0] != "x" || a[1] != 4 {
			t.Fatalf("%s: %v %v %v", enc, m, a, err)
		}
	}
	// a value nested too deep is refused, not followed
	deep := strings.Repeat("<value><array><data>", 80) + strings.Repeat("</data></array></value>", 80)
	if _, _, err := DecodeCall([]byte("<methodCall><methodName>m</methodName><params><param>" + deep + "</param></params></methodCall>")); err == nil {
		t.Fatal("a value 80 deep was read")
	}
	// Call: a server that is not one
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusBadGateway) }))
	defer srv.Close()
	if _, err := Call(context.Background(), srv.Client(), srv.URL, "m"); err == nil {
		t.Fatal("a 502 as an answer")
	}
	if _, err := Call(context.Background(), http.DefaultClient, "http://[::1", "m"); err == nil {
		t.Fatal("no URL")
	}
	if _, err := Call(context.Background(), &http.Client{Timeout: time.Second}, "http://127.0.0.1:1", "m"); err == nil {
		t.Fatal("nobody there")
	}
	if !sort.StringsAreSorted(Methods) {
		t.Fatal("the methods are listed in order")
	}
}

// zero is 0 the compiler does not divide by.
func zero() float64 { return 0 }

func FuzzDecodeCall(f *testing.F) {
	f.Add(EncodeCall("setValue", "area-haus:1", "ARM", 2))
	f.Add(EncodeCall("system.multicall", []any{map[string]any{"methodName": "getValue", "params": []any{"area-haus:1", "STATE"}}}))
	f.Add(EncodeCall("putParamset", "area-haus:1", "VALUES", map[string]any{"PANIC": true}))
	w := harness.NewWorld(f, harness.House())
	s := New(Options{Backend: EngineBackend{Engine: w.Engine}})
	f.Fuzz(func(t *testing.T, data []byte) {
		method, args, err := DecodeCall(data)
		if err != nil || method == "init" {
			return
		}
		res, flt := s.dispatch(method, args, 0)
		if _, err := DecodeResponse(EncodeResponse(res, flt)); err != nil && flt == nil {
			t.Fatalf("an answer that cannot be read: %v", err)
		}
		// whatever a client writes: no output is ever switched on without a time limit
		if v := w.Out.Violations(); len(v) != 0 {
			t.Fatalf("%s%v broke the outputs' rules: %v", method, args, v)
		}
	})
}

// PREALARM is true while a pre-alarm's outputs are on: an event at its start and one at its end.
func TestThePrealarmAsAnEvent(t *testing.T) {
	r := newRig(t, Options{}, allowed())
	c := newClient(t)
	r.must("init", c.srv.URL, "client-1")
	r.drain()
	c.take()
	if err := r.w.Engine.Arm("haus", model.LevelFull, false, harness.User); err != nil {
		t.Fatal(err)
	}
	r.w.Advance(time.Hour)
	r.drain()
	c.take()
	r.w.Hook(harness.Camera)
	r.drain()
	events, _, _ := c.take()
	if value(events, ParamPrealarm) != true || value(events, ParamState) != nil {
		t.Fatalf("the pre-alarm: %v", events)
	}
	r.w.Advance(r.w.Areas[0].PrealarmTime().Std())
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamPrealarm) != false {
		t.Fatalf("the pre-alarm's end: %v", events)
	}
}

// ARM_LEVEL says which level is being armed while STATE says ARMING, whoever armed; the armed
// level after the exit delay, and 0 when disarmed - an event at each change, none in between.
func TestTheArmLevel(t *testing.T) {
	r := newRig(t, Options{}, allowed())
	c := newClient(t)
	r.must("init", c.srv.URL, "client-1")
	r.drain()
	c.take()
	// armed on the page: the client learns the level from ARM_LEVEL
	if err := r.w.Engine.Arm("haus", model.LevelFull, false, harness.User); err != nil {
		t.Fatal(err)
	}
	r.drain()
	events, _, _ := c.take()
	if value(events, ParamState) != 1 || value(events, ParamArmLevel) != 2 {
		t.Fatalf("arming at full protection: %v", events)
	}
	if v := r.must("getValue", "area-haus:1", ParamArmLevel); v != 2 {
		t.Fatalf("ARM_LEVEL read during the exit delay: %v", v)
	}
	// disarmed during the exit delay
	if err := r.w.Engine.Disarm("haus", harness.User); err != nil {
		t.Fatal(err)
	}
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 0 || value(events, ParamArmLevel) != 0 {
		t.Fatalf("disarmed in the exit delay: %v", events)
	}
	// perimeter, over the interface
	r.must("setValue", "area-haus:1", ParamArm, "PERIMETER")
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 2 || value(events, ParamArmLevel) != 1 {
		t.Fatalf("armed at perimeter: %v", events)
	}
	r.must("setValue", "area-haus:1", ParamArm, 0)
	r.drain()
	events, _, _ = c.take()
	if value(events, ParamState) != 0 || value(events, ParamArmLevel) != 0 {
		t.Fatalf("disarmed: %v", events)
	}
	desc := r.must("getParamsetDescription", "area-haus:1", "VALUES").(map[string]any)
	if d := desc[ParamArmLevel].(map[string]any); d["TYPE"] != "ENUM" || d["OPERATIONS"] != 5 || d["MAX"] != 2 || !reflect.DeepEqual(d["VALUE_LIST"], []any{"NONE", "PERIMETER", "FULL"}) {
		t.Fatalf("ARM_LEVEL: %v", d)
	}
}

// ARM_LEVEL's numbers are ARM's, whatever the view says.
func TestArmLevelIndex(t *testing.T) {
	for _, c := range []struct {
		mode  engine.Mode
		level model.Level
		want  int
	}{
		{engine.ModeDisarmed, "", 0},
		{engine.ModeDisarmed, model.LevelFull, 0},
		{engine.ModeExitDelay, model.LevelPerimeter, 1},
		{engine.ModeExitDelay, model.LevelFull, 2},
		{engine.ModeArmed, model.LevelPerimeter, 1},
		{engine.ModeEntryDelay, model.LevelFull, 2},
		{engine.ModeArmed, "", 0},
	} {
		if got := armLevelIndex(engine.View{Mode: c.mode, Level: c.level}); got != c.want {
			t.Errorf("%v %q: %d, want %d", c.mode, c.level, got, c.want)
		}
		if l, ok := armTarget(c.want); !ok || (c.want != 0 && l != c.level) {
			t.Errorf("ARM %d is not %q", c.want, c.level)
		}
	}
}
