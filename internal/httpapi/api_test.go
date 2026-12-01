package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/device"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/fakesys"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
	"github.com/openccu-lite/lite-addon-alarm/internal/store"
)

const (
	base = "/addons/alarm"
	haus = "haus"
	// a contact, a siren, a plug and a wired switch the fake system has beside the fixture's
	contact = "HmIP-RF/000C0000000001:1"
	siren   = "HmIP-RF/000C0000000002:3"
	plug    = "HmIP-RF/000C0000000003:3"
	wired   = "BidCos-Wired/PEQ0000001:3"
)

// rig is the page's server on a test bench: the engine on a clock the test moves, with
// recording outputs; the device layer against the fake system for the checks; the areas' files
// in a directory.
type rig struct {
	t       *testing.T
	w       *harness.World
	sys     *fakesys.Server
	layer   *device.Layer
	tree    *store.Tree
	h       http.Handler
	srv     *server
	level   string
	commits []string
	mu      sync.Mutex
}

func newRig(t *testing.T, change func(*Options), areas ...*model.Area) *rig {
	t.Helper()
	r := &rig{t: t, level: "administer"}
	r.w = harness.NewWorld(t, areas...)
	for _, a := range areas {
		r.w.Quiet(a)
	}
	r.sys = fakesys.New(r.w.Clock)
	t.Cleanup(r.sys.Close)
	for typ, addr := range map[string]string{"HMIP-SWDO": "000C0000000001", "HmIP-ASIR": "000C0000000002", "HMIP-PSM": "000C0000000003", "HMW-LC-Sw2-DR": "PEQ0000001", "HmIP-BDT": "000C0000000004", "HmIP-KRCA": "000C0000000005", "HmIP-WKP": "000C0000000006", "HM-PB-2-WM55-2": "OEQ0000011", "HmIP-MP3P": "000C0000000007"} {
		r.sys.Add(typ, addr)
	}
	r.sys.Name("HmIP-RF/000C0000000001", "Kontakt Terrasse")
	r.sys.Name(contact, "Terrassentür")
	r.sys.Name("HmIP-RF/000C0000000002", "Sirene Garten")
	lite := litesource.New(r.sys.URL, nil)
	r.layer = device.New(r.w.Clock, lite, nil)
	var err error
	if r.tree, err = store.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, a := range areas {
		if _, _, err := r.tree.SaveArea(a); err != nil {
			t.Fatal(err)
		}
	}
	o := Options{
		BasePath: base + "/", WWW: t.TempDir(), Version: "1.2.3", Started: harness.Start, Engine: r.w.Engine, Areas: areas,
		Devices: r.layer, Catalog: r.layer.Catalog, Files: r.tree, Lister: lite, Now: r.w.Clock.Now,
		Commit: func(paths []string, author, message string) {
			r.mu.Lock()
			r.commits = append(r.commits, author+": "+message+" "+strings.Join(paths, ","))
			r.mu.Unlock()
		},
		// the session the gate would confirm: the test says which level it has
		Wrap: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				if r.level == "none" {
					next.ServeHTTP(w, q)
					return
				}
				next.ServeHTTP(w, addonkit.WithSession(q, &addonkit.SessionInfo{ID: "S", User: "anna", Level: addonkit.LevelOf(r.level, "")}))
			})
		},
	}
	if err := os.WriteFile(filepath.Join(o.WWW, "index.html"), []byte("<html>the page</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(&o)
	}
	r.h, r.srv = build(o)
	return r
}

type answer struct {
	status int
	body   map[string]any
	raw    string
}

func (a answer) code() string { s, _ := a.body["error"].(string); return s }

func (r *rig) do(method, path string, body any) answer {
	r.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			r.t.Fatal(err)
		}
		rd = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, base+path, rd)
	if method != http.MethodGet {
		req.Header.Set("X-CCU-Addon-Request", "1")
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	out := answer{status: rec.Code, raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func (r *rig) want(a answer, status int, code string) answer {
	r.t.Helper()
	if a.status != status || a.code() != code {
		r.t.Fatalf("answered %d %q, want %d %q: %s", a.status, a.code(), status, code, a.raw)
	}
	return a
}

func (r *rig) overview() Overview {
	r.t.Helper()
	var o Overview
	a := r.do("GET", "/api/v1/overview", nil)
	if err := json.Unmarshal([]byte(a.raw), &o); err != nil || a.status != 200 {
		r.t.Fatalf("overview: %d %v %s", a.status, err, a.raw)
	}
	return o
}

func (r *rig) area(key string) AreaView {
	r.t.Helper()
	for _, a := range r.overview().Areas {
		if a.Key == key {
			return a
		}
	}
	r.t.Fatalf("no area %s", key)
	return AreaView{}
}

func TestOverviewAndRights(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Bad = []BadFile{{Path: "areas/x.yaml", Error: "broken"}} }, harness.House())
	o := r.overview()
	if o.Version != "1.2.3" || o.Rights != RightsAdmin || o.User != "anna" || o.MaxAreas != 8 || len(o.Areas) != 1 || len(o.BadFiles) != 1 || !o.Now.Equal(harness.Start) {
		t.Fatalf("overview: %+v", o)
	}
	a := o.Areas[0]
	if a.Key != haus || a.Status != "DISARMED" || a.Level != "" || a.Deadline != nil || a.Alarm != nil || len(a.Sensors) != 11 || len(a.Outputs) != 5 ||
		len(a.Blockers["full"]) != 0 || a.Config.Name != "Haus" || a.Config.ExitDelay.Full != 30 || a.Config.AlarmDuration != 180 || a.Config.LightDuration != 3600 ||
		len(a.Config.Sensors) != 11 || a.Config.Sensors[4].Active[2] != "PRIMARY_ALARM" || a.Config.Outputs[0].Values["ACOUSTIC_ALARM_SELECTION"] != "FREQUENCY_RISING" {
		t.Fatalf("area: %+v", a)
	}
	if len(o.Log) != 1 || o.Log[0].Area != haus || o.Log[0].AreaName != "Haus" || o.Log[0].Event != engine.LogResumed {
		t.Fatalf("log: %+v", o.Log)
	}
	// the addon that sends messages: not there unless the daemon says so
	if o.Notify {
		t.Fatal("notify is installed without anybody saying so")
	}
	if with := newRig(t, func(o *Options) { o.Notify = func() bool { return true } }, harness.House()); !with.overview().Notify {
		t.Fatal("notify is installed and the overview does not say so")
	}
	// what a session may do follows its level; without a session nothing is checked (development)
	for level, rights := range map[string]string{"administer": RightsAdmin, "configure": RightsOperate, "operate": RightsOperate, "read": RightsRead, "": RightsRead, "none": RightsAdmin} {
		r.level = level
		if got := r.overview().Rights; got != rights {
			t.Errorf("level %q has the rights %q, want %q", level, got, rights)
		}
	}
	r.level = "none"
	if u := r.overview().User; u != "page" {
		t.Errorf("without a session the user is %q", u)
	}
	r.level = "read"
	r.want(r.do("POST", "/api/v1/areas/haus/arm", map[string]any{"level": "full"}), 403, "forbidden")
	r.want(r.do("POST", "/api/v1/areas/haus/disarm", nil), 403, "forbidden")
	r.want(r.do("GET", "/api/v1/devices", nil), 403, "forbidden")
	r.want(r.do("GET", "/api/v1/log", nil), 200, "")
	r.level = "operate"
	r.want(r.do("POST", "/api/v1/areas/haus/arm", map[string]any{"level": "perimeter"}), 200, "")
	r.want(r.do("POST", "/api/v1/areas/haus/test", map[string]any{"channel": harness.Siren}), 403, "forbidden")
	r.want(r.do("POST", "/api/v1/areas", map[string]any{"area": map[string]any{"name": "X"}}), 403, "forbidden")
	r.want(r.do("PUT", "/api/v1/areas/haus", map[string]any{"area": map[string]any{"name": "X"}}), 403, "forbidden")
	r.want(r.do("DELETE", "/api/v1/areas/haus", nil), 403, "forbidden")
	// a token names itself
	req := addonkit.WithSession(httptest.NewRequest("GET", "/", nil), &addonkit.SessionInfo{Token: "wall-tablet", Level: addonkit.LevelUser})
	if userOf(req) != "wall-tablet" || rightsOf(req) != RightsOperate {
		t.Errorf("a token: %s %s", userOf(req), rightsOf(req))
	}
	// a write without the kit's header is refused before it is looked at
	plain := httptest.NewRequest("POST", base+"/api/v1/areas/haus/disarm", nil)
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, plain)
	if rec.Code != http.StatusForbidden {
		t.Errorf("a write without the CSRF header: %d", rec.Code)
	}
}

func TestOverviewWaits(t *testing.T) {
	r := newRig(t, nil, harness.House())
	rev := r.overview().Rev
	// nothing happened: the answer comes when the wait is over, with the same number
	start := time.Now()
	a := r.do("GET", fmt.Sprintf("/api/v1/overview?rev=%d&wait=0.05", rev), nil)
	if got := int64(a.body["rev"].(float64)); got != rev || time.Since(start) < 40*time.Millisecond {
		t.Fatalf("waited %s for rev %d (was %d)", time.Since(start), got, rev)
	}
	// something happens while a page waits: the answer comes at once, with the next number
	done := make(chan answer, 1)
	go func() { done <- r.do("GET", fmt.Sprintf("/api/v1/overview?rev=%d&wait=600", rev), nil) }()
	time.Sleep(20 * time.Millisecond)
	if err := r.w.Engine.Arm(haus, model.LevelPerimeter, false, harness.User); err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-done:
		if got := int64(a.body["rev"].(float64)); got <= rev {
			t.Fatalf("rev %d after %d", got, rev)
		}
		if a.body["areas"].([]any)[0].(map[string]any)["status"] != "ARMED_PERIMETER" {
			t.Fatalf("the answer is not the new state: %s", a.raw)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the page was not told")
	}
	// a number that is behind is answered at once; a page that leaves stops waiting
	if a := r.do("GET", "/api/v1/overview?rev=-1&wait=600", nil); a.status != 200 {
		t.Fatal(a.raw)
	}
	h := &hub{ch: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := h.wait(ctx, 0, time.Hour); got != 0 {
		t.Fatalf("a cancelled wait answered %d", got)
	}
	if got := h.wait(context.Background(), 0, 0); got != 0 {
		t.Fatalf("no wait answered %d", got)
	}
	// the log of the overview is read once for a number, and again for the next
	n := 0
	c := &logCache{}
	read := func() []LogEntry { n++; return nil }
	c.newest(1, read)
	c.newest(1, read)
	c.newest(2, read)
	if n != 2 {
		t.Fatalf("the log was read %d times", n)
	}
}

func TestCommands(t *testing.T) {
	r := newRig(t, nil, harness.House())
	arm := func(body map[string]any) answer { return r.do("POST", "/api/v1/areas/haus/arm", body) }
	// a window is open: the arming is refused and the window named
	r.w.Sensor(harness.Window, true)
	a := r.want(arm(map[string]any{"level": "full"}), 409, "not-ready")
	if b := a.body["blockers"].([]any); len(b) != 1 || b[0].(map[string]any)["label"] != "Fenster Küche" || b[0].(map[string]any)["reason"] != "open" || b[0].(map[string]any)["datapoint"] != harness.Window {
		t.Fatalf("blockers: %s", a.raw)
	}
	if v := r.area(haus); len(v.Blockers["full"]) != 1 || len(v.Blockers["perimeter"]) != 1 {
		t.Fatalf("the overview's blockers: %+v", v.Blockers)
	}
	// "anyway" names the sensors the dialog showed: when others block by now, it is asked again
	r.w.Sensor(harness.Motion, true)
	r.w.Sensor(harness.Motion, false)
	r.w.Sensor(harness.Door, true)
	a = r.want(arm(map[string]any{"level": "full", "anyway": true, "expect": []string{harness.Window}}), 409, "not-ready")
	if len(a.body["blockers"].([]any)) != 2 {
		t.Fatalf("blockers now: %s", a.raw)
	}
	if v := r.area(haus); v.Status != "DISARMED" {
		t.Fatalf("armed over a sensor the dialog did not show: %s", v.Status)
	}
	r.want(arm(map[string]any{"level": "full", "anyway": true, "expect": []string{harness.Door, harness.Window}}), 200, "")
	v := r.area(haus)
	if v.Status != "ARMING" || v.Level != "full" || v.Deadline == nil || v.Delay != 30 {
		t.Fatalf("after arming: %+v", v)
	}
	bypassed := 0
	for _, s := range v.Sensors {
		if s.Bypassed {
			bypassed++
		}
	}
	if bypassed != 2 {
		t.Fatalf("%d sensors bypassed", bypassed)
	}
	if e := r.overview().Log[0]; e.Source != "user:anna" {
		t.Fatalf("the log's source: %+v", e)
	}
	r.want(arm(map[string]any{"level": "perimeter"}), 409, "already-armed")
	r.want(arm(map[string]any{"level": "night"}), 400, "invalid")
	r.want(r.do("POST", "/api/v1/areas/haus/arm", "{not json"), 400, "invalid")
	r.want(r.do("POST", "/api/v1/areas/nowhere/arm", map[string]any{"level": "full"}), 404, "not-found")
	r.want(r.do("POST", "/api/v1/areas/nowhere/arm", map[string]any{"level": "full", "anyway": true}), 404, "not-found")
	r.want(r.do("POST", "/api/v1/areas/nowhere/disarm", nil), 404, "not-found")

	// an alarm, silenced, disarmed, acknowledged
	r.w.Advance(30 * time.Second)
	r.w.Sensor(harness.Motion, true)
	v = r.area(haus)
	if v.Status != "TRIGGERED" || v.Alarm == nil || v.Alarm.First.Sensor != "Bewegung Flur" || v.Alarm.First.Kind != "intrusion" || !v.Sounding || !v.Lit || v.AlarmUntil == nil || v.LightUntil == nil || !v.Outputs[0].Acoustic {
		t.Fatalf("the alarm: %+v", v)
	}
	r.want(r.do("POST", "/api/v1/areas/haus/test", map[string]any{"channel": harness.Siren}), 409, "not-disarmed")
	r.want(r.do("POST", "/api/v1/areas/haus/silence", nil), 200, "")
	if v = r.area(haus); !v.Silenced || v.Sounding || v.Alarm == nil {
		t.Fatalf("silenced: %+v", v)
	}
	r.w.Sensor(harness.Tilt, true)
	r.w.Sensor(harness.Safe, true)
	if v = r.area(haus); len(v.Alarm.More) == 0 {
		t.Fatalf("further activations: %+v", v.Alarm)
	}
	r.want(r.do("POST", "/api/v1/areas/haus/disarm", nil), 200, "")
	if v = r.area(haus); v.Status != "DISARMED" || v.Alarm == nil {
		t.Fatalf("disarmed with the memory: %+v", v)
	}
	r.want(r.do("POST", "/api/v1/areas/haus/acknowledge", nil), 200, "")
	if v = r.area(haus); v.Alarm != nil {
		t.Fatalf("acknowledged: %+v", v.Alarm)
	}

	// the test of an output: five seconds, noted in the log
	r.w.Out.Take()
	a = r.want(r.do("POST", "/api/v1/areas/haus/test", map[string]any{"channel": harness.Siren}), 200, "")
	if a.body["seconds"] != 5.0 {
		t.Fatalf("test: %s", a.raw)
	}
	if cmds := r.w.Out.Take(); len(cmds) != 1 || cmds[0].Op != engine.OpSignal || cmds[0].For != engine.TestTime {
		t.Fatalf("the test sent %v", cmds)
	}
	if v = r.area(haus); !v.Outputs[0].Testing || r.overview().Log[0].Event != engine.LogOutputTest {
		t.Fatalf("the test in the overview: %+v", v.Outputs[0])
	}
	r.want(r.do("POST", "/api/v1/areas/haus/test", map[string]any{"channel": "HmIP-RF/NOSUCH:1"}), 404, "not-found")
	r.want(r.do("POST", "/api/v1/areas/haus/test", "nonsense"), 400, "invalid")

	// refusals the page has no word of its own for
	rec := httptest.NewRecorder()
	refuse(rec, engine.ErrNotAllowed)
	if rec.Code != 403 {
		t.Errorf("not allowed: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	refuse(rec, errors.New("something else"))
	if rec.Code != 500 {
		t.Errorf("anything else: %d", rec.Code)
	}
	if sameStrings([]string{"a"}, []string{"b"}) || !sameStrings([]string{"b", "a"}, []string{"a", "b"}) {
		t.Error("sameStrings")
	}
}

func TestLog(t *testing.T) {
	garage := model.NewArea("garage", "Garage")
	r := newRig(t, nil, harness.House(), garage)
	for i := 0; i < 3; i++ {
		r.w.Advance(time.Second)
		r.want(r.do("POST", "/api/v1/areas/haus/arm", map[string]any{"level": "perimeter"}), 200, "")
		r.want(r.do("POST", "/api/v1/areas/garage/arm", map[string]any{"level": "perimeter"}), 200, "")
		r.want(r.do("POST", "/api/v1/areas/haus/disarm", nil), 200, "")
	}
	entries := func(q string) []any { return r.do("GET", "/api/v1/log"+q, nil).body["entries"].([]any) }
	all := entries("")
	if len(all) != 9 {
		t.Fatalf("%d entries", len(all))
	}
	// the newest first; entries of one area at the same time by their number
	first, second, last := all[0].(map[string]any), all[1].(map[string]any), all[8].(map[string]any)
	if first["area"] != haus || first["event"] != "disarmed" || second["area"] != haus || second["event"] != "armed" || last["event"] != "resumed" || last["area"] != haus {
		t.Fatalf("order: %v %v %v", first, second, last)
	}
	if got := entries("?area=garage"); len(got) != 2 || got[0].(map[string]any)["area_name"] != "Garage" {
		t.Fatalf("garage has %d entries", len(got))
	}
	if got := entries("?limit=2"); len(got) != 2 || got[1].(map[string]any)["event"] != "armed" {
		t.Fatalf("limit: %v", got)
	}
	if got := entries("?area=nowhere"); len(got) != 0 {
		t.Fatalf("an unknown area has %d entries", len(got))
	}
	if o := r.overview(); len(o.Log) != 9 {
		t.Fatalf("the overview carries %d entries", len(o.Log))
	}
}

func body(a *model.Area) map[string]any { return map[string]any{"area": areaJSON(a)} }

func TestAreas(t *testing.T) {
	r := newRig(t, nil, harness.House())
	// a new area: its key from its name, the defaults as the page sent them, a file, a commit
	a := r.want(r.do("POST", "/api/v1/areas", body(model.NewArea("", "Garage und Hof"))), 200, "")
	if key := a.body["area"].(map[string]any)["key"]; key != "garage-und-hof" {
		t.Fatalf("the key: %v", key)
	}
	if v := r.area("garage-und-hof"); v.Status != "DISARMED" || v.Config.EntryDelay != 30 {
		t.Fatalf("the new area: %+v", v)
	}
	file, err := r.tree.Read(store.AreaPath("garage-und-hof"))
	if err != nil || !strings.Contains(string(file), "name: Garage und Hof") {
		t.Fatalf("the file: %v %s", err, file)
	}
	if len(r.commits) != 1 || r.commits[0] != "anna: Created the area Garage und Hof areas/garage-und-hof.yaml" {
		t.Fatalf("commits: %v", r.commits)
	}
	// names are one area's; a second "Garage und Hof!" would get the key with a number
	r.want(r.do("POST", "/api/v1/areas", body(model.NewArea("", "GARAGE und Hof"))), 409, "name-taken")
	if key := r.srv.freeKey("Garage und Hof!"); key != "garage-und-hof-2" {
		t.Fatalf("the next key: %s", key)
	}
	if key := r.srv.freeKey(strings.Repeat("a", 60)); key != strings.Repeat("a", 48) {
		t.Fatalf("a long key: %s", key)
	}
	// what is not an area
	r.want(r.do("POST", "/api/v1/areas", "{"), 400, "invalid")
	r.want(r.do("PUT", "/api/v1/areas/haus", "{"), 400, "invalid")
	r.want(r.do("POST", "/api/v1/areas", body(model.NewArea("", ""))), 400, "invalid")
	bad := areaJSON(model.NewArea("", "Keller"))
	bad.AlarmDuration = 5
	r.want(r.do("POST", "/api/v1/areas", map[string]any{"area": bad}), 400, "invalid")
	bad.AlarmDuration = -1
	r.want(r.do("POST", "/api/v1/areas", map[string]any{"area": bad}), 400, "invalid")
	bad.AlarmDuration = 1 << 40
	r.want(r.do("POST", "/api/v1/areas", map[string]any{"area": bad}), 400, "invalid")
	bad = areaJSON(model.NewArea("", "Keller"))
	bad.Sensors = []SensorJSON{{Datapoint: "nonsense", Kind: "door"}}
	r.want(r.do("POST", "/api/v1/areas", map[string]any{"area": bad}), 400, "invalid")
	r.want(r.do("PUT", "/api/v1/areas/nowhere", body(model.NewArea("nowhere", "Nirgends"))), 404, "not-found")

	// the settings alone change without a question to the system, even when it does not answer
	r.sys.Break(true)
	house := harness.House()
	house.EntryDelay = model.Duration(45 * time.Second)
	house.Silent = true
	house.Sensors[0].Name = "Eingang"
	r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 200, "")
	if v := r.area(haus); v.Config.EntryDelay != 45 || !v.Config.Silent || v.Sensors[0].Label != "Eingang" {
		t.Fatalf("the settings: %+v", v.Config)
	}
	if got := r.commits[len(r.commits)-1]; got != "anna: Changed the area Haus areas/haus.yaml" {
		t.Fatalf("commit: %s", got)
	}
	// the log says who changed the settings
	if log, _ := r.w.Engine.Log(haus, 1); len(log) != 1 || log[0].Event != engine.LogConfig || log[0].Source != "user:anna" {
		t.Fatalf("the log: %+v", log)
	}
	// saved again as it is: nothing changes, nothing is committed
	n := len(r.commits)
	r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 200, "")
	if len(r.commits) != n {
		t.Fatalf("a commit of nothing: %v", r.commits)
	}
	// a new sensor is held to the system's devices: a system that does not answer saves nothing
	ref, _ := model.ParseRef(contact + "/STATE")
	both := []model.Level{model.LevelPerimeter, model.LevelFull}
	house.Sensors = append(house.Sensors, model.Sensor{Datapoint: ref, Name: "Terrassentür", Kind: model.KindDoor, Levels: both, Active: []any{"AUF"}})
	r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 503, "system-unreachable")
	r.sys.Break(false)
	// the device does not have the value the file names: said at the sensor
	a = r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 422, "problems")
	if p := a.body["problems"].([]any); len(p) != 1 || p[0].(map[string]any)["sensor"] != contact+"/STATE" || !strings.Contains(p[0].(map[string]any)["error"].(string), "AUF") {
		t.Fatalf("problems: %s", a.raw)
	}
	if v := r.area(haus); len(v.Sensors) != 11 {
		t.Fatal("a refused save changed the area")
	}
	house.Sensors[11].Active = []any{"OPEN"}
	// an output that cannot be switched on for a time is refused at its channel
	all := []model.AlarmKind{model.AlarmIntrusion}
	house.Outputs = append(house.Outputs, model.Output{Channel: wired, Type: model.OutputSwitch, On: all})
	a = r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 422, "problems")
	if p := a.body["problems"].([]any); len(p) != 1 || p[0].(map[string]any)["output"] != wired {
		t.Fatalf("problems: %s", a.raw)
	}
	house.Outputs[5] = model.Output{Channel: siren, Name: "Sirene Garten", Type: model.OutputSiren, On: all, Values: map[string]any{"ACOUSTIC_ALARM_SELECTION": "FREQUENCY_FALLING"}}
	r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 200, "")
	v := r.area(haus)
	if len(v.Sensors) != 12 || len(v.Outputs) != 6 || v.Sensors[11].SystemName != "Terrassentür" || v.Outputs[5].SystemName != "Sirene Garten" || v.Outputs[5].Label != "Sirene Garten" {
		t.Fatalf("after the save: %+v %+v", v.Sensors[11], v.Outputs[5])
	}
	// the engine commands the new output at once: its stop (the layer knows the output's type by then)
	stopped := false
	for _, c := range r.w.Out.All() {
		stopped = stopped || (c.Cmd.Channel == siren && c.Cmd.Op == engine.OpStop)
	}
	if !stopped {
		t.Fatal("the new output was not stopped")
	}
	// an output is one area's
	other := model.NewArea("garage-und-hof", "Garage und Hof")
	other.Outputs = []model.Output{{Channel: siren, Type: model.OutputSiren, On: all}}
	r.want(r.do("PUT", "/api/v1/areas/garage-und-hof", body(other)), 409, "conflict")
	// at most eight areas
	for i := 3; i <= 8; i++ {
		r.want(r.do("POST", "/api/v1/areas", body(model.NewArea("", fmt.Sprintf("Bereich %d", i)))), 200, "")
	}
	r.want(r.do("POST", "/api/v1/areas", body(model.NewArea("", "Bereich 9"))), 409, "conflict")
	if n := len(r.overview().Areas); n != 8 {
		t.Fatalf("%d areas", n)
	}

	// an area is removed only while it is disarmed: its outputs get the stop, its file goes
	r.want(r.do("POST", "/api/v1/areas/garage-und-hof/arm", map[string]any{"level": "perimeter"}), 200, "")
	r.want(r.do("DELETE", "/api/v1/areas/garage-und-hof", nil), 409, "not-disarmed")
	r.want(r.do("POST", "/api/v1/areas/garage-und-hof/disarm", nil), 200, "")
	r.want(r.do("DELETE", "/api/v1/areas/garage-und-hof", nil), 200, "")
	r.want(r.do("DELETE", "/api/v1/areas/garage-und-hof", nil), 404, "not-found")
	if _, err := r.tree.Read(store.AreaPath("garage-und-hof")); err == nil {
		t.Fatal("the file is still there")
	}
	if got := r.commits[len(r.commits)-1]; got != "anna: Removed the area Garage und Hof areas/garage-und-hof.yaml" {
		t.Fatalf("commit: %s", got)
	}
	if n := len(r.overview().Areas); n != 7 {
		t.Fatalf("%d areas after the removal", n)
	}
	// the files are what a restart reads
	areas, badFiles, err := r.tree.Load()
	if err != nil || len(badFiles) != 0 || len(areas) != 7 {
		t.Fatalf("the tree: %d areas, %v, %v", len(areas), badFiles, err)
	}
}

// failing stands in for what a save goes through when it does not work.
type failing struct {
	Files
	save, del error
}

func (f failing) SaveArea(a *model.Area) (string, bool, error) {
	if f.save != nil {
		return "", false, f.save
	}
	return f.Files.SaveArea(a)
}

func (f failing) DeleteArea(key string) (string, error) {
	if f.del != nil {
		return "", f.del
	}
	return f.Files.DeleteArea(key)
}

func TestAreasWhenNothingWorks(t *testing.T) {
	// a file that cannot be written or removed is said, and the area stays as it was
	r := newRig(t, func(o *Options) {
		o.Files = failing{Files: o.Files, save: errors.New("disk full"), del: errors.New("read-only")}
		o.Commit = nil
	}, harness.House())
	r.want(r.do("POST", "/api/v1/areas", body(model.NewArea("", "Garage"))), 500, "internal")
	if n := len(r.overview().Areas); n != 1 {
		t.Fatalf("%d areas", n)
	}
	r.want(r.do("DELETE", "/api/v1/areas/haus", nil), 500, "internal")
	// an engine that was closed takes nothing
	r = newRig(t, func(o *Options) { o.Commit = nil }, harness.House())
	r.want(r.do("POST", "/api/v1/areas", body(model.NewArea("", "Garage"))), 200, "")
	r.want(r.do("DELETE", "/api/v1/areas/garage", nil), 200, "")
	r.w.Engine.Close()
	r.want(r.do("POST", "/api/v1/areas", body(model.NewArea("", "Keller"))), 500, "internal")
	r.want(r.do("DELETE", "/api/v1/areas/haus", nil), 500, "internal")
}

func TestDevices(t *testing.T) {
	r := newRig(t, nil, harness.House())
	a := r.want(r.do("GET", "/api/v1/devices?lang=en", nil), 200, "")
	devices := a.body["devices"].([]any)
	byAddr := map[string]map[string]any{}
	for _, d := range devices {
		m := d.(map[string]any)
		for _, c := range m["channels"].([]any) {
			ch := c.(map[string]any)
			byAddr[m["interface"].(string)+"/"+ch["address"].(string)] = ch
		}
	}
	// the named ones first
	if first := devices[0].(map[string]any); first["name"] != "Kontakt Terrasse" || first["type"] != "HMIP-SWDO" {
		t.Fatalf("the first device: %v", first)
	}
	c := byAddr[contact]
	p := c["sensors"].([]any)[0].(map[string]any)
	if c["name"] != "Terrassentür" || c["type"] != "SHUTTER_CONTACT" || p["datapoint"] != "STATE" || p["kind"] != "window" || len(p["levels"].([]any)) != 2 || p["active"].([]any)[0] != "OPEN" || c["output"] != nil {
		t.Fatalf("the contact: %v", c)
	}
	s := byAddr[siren]["output"].(map[string]any)
	if s["types"].([]any)[0] != "siren" || len(s["tones"].([]any)) < 5 || len(s["lights"].([]any)) < 3 {
		t.Fatalf("the siren: %v", s)
	}
	if o := byAddr[plug]["output"].(map[string]any); len(o["types"].([]any)) != 2 || o["level"] != nil {
		t.Fatalf("the plug: %v", o)
	}
	if o := byAddr["HmIP-RF/000C0000000004:4"]["output"].(map[string]any); o["level"] != true {
		t.Fatalf("the dimmer: %v", o)
	}
	if o := byAddr[wired]["output"].(map[string]any); len(o["types"].([]any)) != 0 || o["reason"] != ReasonNoOnTime {
		t.Fatalf("the wired switch: %v", o)
	}
	// an MP3 player: its sound channel is a player with its list of files; its light ring has no on-time
	if o := byAddr["HmIP-RF/000C0000000007:2"]["output"].(map[string]any); len(o["types"].([]any)) != 1 || o["types"].([]any)[0] != "player" || o["sounds"] != 256.0 {
		t.Fatalf("the player: %v", o)
	}
	if o := byAddr["HmIP-RF/000C0000000007:6"]["output"].(map[string]any); len(o["types"].([]any)) != 0 || o["reason"] != ReasonNoOnTime {
		t.Fatalf("the light ring: %v", o)
	}
	// a key is a panic sensor, by its long press first; a maintenance channel is nothing
	if k := byAddr["HmIP-RF/000C0000000005:1"]["sensors"].([]any); len(k) != 2 || k[0].(map[string]any)["datapoint"] != "PRESS_LONG" || len(k[0].(map[string]any)["levels"].([]any)) != 0 {
		t.Fatalf("the key: %v", k)
	}
	if _, listed := byAddr["HmIP-RF/000C0000000001:0"]; listed {
		t.Fatal("a maintenance channel is offered")
	}
	// an interface that is not running is named, the others are listed
	r.sys.Halt("BidCos-Wired")
	a = r.want(r.do("GET", "/api/v1/devices", nil), 200, "")
	if down := a.body["interfaces_down"].([]any); len(down) != 1 || down[0] != "BidCos-Wired" {
		t.Fatalf("down: %s", a.raw)
	}
	r.sys.StartQuiet("BidCos-Wired")
	r.sys.Blind("HmIP-RF", true)
	r.layer.Catalog.Forget("HmIP-RF")
	a = r.want(r.do("GET", "/api/v1/devices", nil), 200, "")
	if down := a.body["interfaces_down"].([]any); len(down) != 1 || down[0] != "HmIP-RF" {
		t.Fatalf("down: %s", a.raw)
	}
	r.sys.Break(true)
	r.want(r.do("GET", "/api/v1/devices", nil), 503, "system-unreachable")
	// the names are kept for a minute: a system that stopped answering is not asked for each overview
	if v := r.area(haus); len(v.Sensors) != 11 {
		t.Fatal("no overview without the system")
	}
	// without a system at all
	r = newRig(t, func(o *Options) { o.Lister = nil }, harness.House())
	r.want(r.do("GET", "/api/v1/devices", nil), 503, "system-unreachable")
	if v := r.area(haus); v.Sensors[0].SystemName != "" {
		t.Fatal("a name without a system")
	}
}

func TestNames(t *testing.T) {
	r := newRig(t, nil, harness.House())
	lite := litesource.New(r.sys.URL, nil)
	c := &nameCache{}
	now := harness.Start
	if n := c.get(context.Background(), lite, now); n(contact) != "Terrassentür" || n("HmIP-RF/000C0000000001:0") != "Kontakt Terrasse" || n("HmIP-RF/NOSUCH:1") != "" {
		t.Fatal("names")
	}
	// kept for a minute, then asked again; what was known stays when the system does not answer
	r.sys.Name(contact, "Neu")
	if n := c.get(context.Background(), lite, now.Add(NamesAge-time.Second)); n(contact) != "Terrassentür" {
		t.Fatal("asked again within the minute")
	}
	if n := c.get(context.Background(), lite, now.Add(NamesAge)); n(contact) != "Neu" {
		t.Fatal("not asked again after the minute")
	}
	r.sys.Break(true)
	if n := c.get(context.Background(), lite, now.Add(3*NamesAge)); n(contact) != "Neu" {
		t.Fatal("the names were forgotten")
	}
}

func TestPageAndGuide(t *testing.T) {
	r := newRig(t, nil)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}
	if rec := get(base + "/"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "the page") {
		t.Fatalf("the page: %d %s", rec.Code, rec.Body)
	}
	a := r.want(r.do("GET", "/api/v1/health", nil), 200, "")
	if a.body["ok"] != true || a.body["version"] != "1.2.3" || a.body["started"] != "2026-11-28T12:00:00Z" {
		t.Fatalf("health: %s", a.raw)
	}
	if o := r.overview(); len(o.Areas) != 0 || len(o.Log) != 0 || len(o.BadFiles) != 0 {
		t.Fatalf("an empty system: %+v", o)
	}
	r.want(r.do("GET", "/api/v1/nonsense", nil), 404, "not-found")
	for _, lang := range []string{"de", "en"} {
		rec := get(base + "/docs/" + lang + "/")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `<html lang="`+lang+`">`) || !strings.Contains(rec.Body.String(), `id="dashboard"`) {
			t.Fatalf("the guide in %s: %d", lang, rec.Code)
		}
	}
	if rec := get(base + "/docs/fr/"); rec.Code != 404 {
		t.Fatalf("a guide in French: %d", rec.Code)
	}
	if rec := get(base + "/docs/screenshots/de/dashboard.png"); rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("a picture: %d", rec.Code)
	}
	if rec := get(base + "/docs/screenshots/de/nonsense.png"); rec.Code != 404 {
		t.Fatalf("a picture there is none of: %d", rec.Code)
	}
	// a path that is not clean is refused before anything looks at it
	req := httptest.NewRequest("GET", base+"/api/v1/health", nil)
	req.URL.Path = base + "/api/../../etc/passwd"
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	if rec.Code == 200 || strings.Contains(rec.Body.String(), "root:") {
		t.Fatalf("a dot segment: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })).ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("the guard let a dot segment through: %d", rec.Code)
	}
	// every route is listed, each once
	seen := map[string]bool{}
	for _, route := range Routes {
		if seen[route] {
			t.Errorf("route %s twice", route)
		}
		seen[route] = true
	}
	if len(Routes) != 12 {
		t.Errorf("%d routes: %v", len(Routes), Routes)
	}
	// a server without an engine has the health route only (and the page)
	h := New(Options{BasePath: base, WWW: t.TempDir()})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", base+"/api/v1/overview", nil))
	if rec.Code != 404 || len(Routes) != 1 {
		t.Fatalf("without an engine: %d, %v", rec.Code, Routes)
	}
}

func TestWire(t *testing.T) {
	// an area goes to the page and comes back the same
	a := harness.House()
	a.RPCMayArm, a.ControlsMayBypass, a.UnreachableIsAlarm = true, true, true
	j := areaJSON(a)
	data, _ := json.Marshal(j)
	var back AreaJSON
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	b, err := back.toArea(a.Key)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Check(); err != nil {
		t.Fatal(err)
	}
	if string(model.EncodeArea(a)) != string(model.EncodeArea(b)) {
		t.Fatalf("the area changed on its way:\n%s\n%s", model.EncodeArea(a), model.EncodeArea(b))
	}
	// what changed in a file: nothing, a name alone (nothing for the devices), a switch, a new one
	if p := changed(a, b); len(p.Sensors)+len(p.Outputs) != 0 {
		t.Fatalf("nothing changed: %+v", p)
	}
	b.Sensors[0].Name, b.Outputs[0].Name = "Anders", "Anders"
	if p := changed(a, b); len(p.Sensors)+len(p.Outputs) != 0 {
		t.Fatalf("a name: %+v", p)
	}
	b.Sensors[1].EntryDelay = true
	b.Outputs[1].NotWhenSilent = true
	if p := changed(a, b); len(p.Sensors) != 1 || len(p.Outputs) != 1 || p.Sensors[0].Datapoint.String() != harness.Window || p.Outputs[0].Channel != harness.Lamp {
		t.Fatalf("a switch: %+v", p)
	}
	// an area sent without its pre-alarm settings (a client of before them) gets the defaults
	var bare AreaJSON
	if err := json.Unmarshal([]byte(`{"name":"N","exit_delay":{"perimeter":0,"full":30},"entry_delay":30,"alarm_duration":180,"light_duration":3600,"alarms_per_arming":3}`), &bare); err != nil {
		t.Fatal(err)
	}
	if n, err := bare.toArea("n"); err != nil || n.Prealarm != model.NewArea("n", "N").Prealarm || n.Check() != nil {
		t.Fatalf("without pre-alarm settings: %+v %v", n, err)
	}
	if p := changed(nil, b); len(p.Sensors) != 11 || len(p.Outputs) != 5 || len(p.Controls) != 6 {
		t.Fatalf("a new area: %+v", p)
	}
	// a control device: only one that is new is asked about - what its press does is not the
	// devices' to say
	b.Controls[0].Action, b.Controls[0].Name = model.ActionPanic, "Anders"
	b.Controls = append(b.Controls, model.Control{Datapoint: model.Ref{Interface: "HmIP-RF", Address: "K:9", Param: "PRESS_SHORT"}, Action: model.ActionDisarm})
	if p := changed(a, b); len(p.Controls) != 1 || p.Controls[0].Datapoint.Address != "K:9" {
		t.Fatalf("a new control device: %+v", p.Controls)
	}
	if _, err := (&AreaJSON{Controls: []ControlJSON{{Datapoint: "nope", Action: "disarm"}}}).toArea("k"); err == nil || !strings.Contains(err.Error(), "control device 1") {
		t.Fatalf("a control device without a datapoint: %v", err)
	}
	// log entries of several areas
	t0 := harness.Start
	list := []LogEntry{
		{Area: "b", Entry: engine.Entry{Seq: 1, Time: t0}}, {Area: "a", Entry: engine.Entry{Seq: 1, Time: t0}},
		{Area: "a", Entry: engine.Entry{Seq: 2, Time: t0}}, {Area: "b", Entry: engine.Entry{Seq: 2, Time: t0.Add(time.Second)}},
	}
	newestFirst(list)
	got := ""
	for _, e := range list {
		got += fmt.Sprintf("%s%d ", e.Area, e.Seq)
	}
	if got != "b2 a2 a1 b1 " {
		t.Fatalf("order: %s", got)
	}
}

// The control devices of an area through the page's API: the picker offers keys and a keypad's
// codes, a save holds them to the system's devices, a key is never a control device and a
// sensor at once, and the overview says when each was pressed.
func TestControlDevices(t *testing.T) {
	house := model.NewArea(haus, "Haus")
	r := newRig(t, nil, house)
	// the picker: a key's short press, a keypad's codes with what the press does
	a := r.want(r.do("GET", "/api/v1/devices?lang=en", nil), 200, "")
	byAddr := map[string]map[string]any{}
	for _, d := range a.body["devices"].([]any) {
		m := d.(map[string]any)
		for _, c := range m["channels"].([]any) {
			ch := c.(map[string]any)
			byAddr[m["interface"].(string)+"/"+ch["address"].(string)] = ch
		}
	}
	key := byAddr["HmIP-RF/000C0000000005:1"]
	if c := key["controls"].([]any); len(c) != 1 || c[0].(map[string]any)["datapoint"] != "PRESS_SHORT" || c[0].(map[string]any)["action"] != nil || c[0].(map[string]any)["code"] != nil {
		t.Fatalf("the key: %v", key)
	}
	if c := byAddr["BidCos-RF/OEQ0000011:2"]["controls"].([]any); len(c) != 1 || c[0].(map[string]any)["datapoint"] != "PRESS_SHORT" {
		t.Fatalf("the classic wall button: %v", c)
	}
	lock, unlock := byAddr["HmIP-RF/000C0000000006:3"], byAddr["HmIP-RF/000C0000000006:4"]
	if c := lock["controls"].([]any)[0].(map[string]any); lock["type"] != "ACCESS_TRANSCEIVER" || c["datapoint"] != "PRESS_LOCK" || c["action"] != "arm_full" || c["code"] != 2.0 || lock["sensors"] != nil || lock["output"] != nil {
		t.Fatalf("the keypad's lock: %v", lock)
	}
	if c := unlock["controls"].([]any)[0].(map[string]any); c["datapoint"] != "PRESS_UNLOCK" || c["action"] != "disarm" || c["code"] != 2.0 {
		t.Fatalf("the keypad's unlock: %v", unlock)
	}
	if byAddr[contact]["controls"] != nil || byAddr[siren]["controls"] != nil {
		t.Fatal("a contact or a siren offered as a control device")
	}

	ref := func(dp string) model.Ref {
		x, err := model.ParseRef(dp)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	// saved: a key for each action and the keypad's second code
	const fob, pad = "HmIP-RF/000C0000000005", "HmIP-RF/000C0000000006"
	house.Controls = []model.Control{
		{Datapoint: ref(fob + ":1/PRESS_SHORT"), Name: "Taste Vollschutz", Action: model.ActionArmFull},
		{Datapoint: ref(fob + ":3/PRESS_SHORT"), Action: model.ActionDisarm},
		{Datapoint: ref(pad + ":3/PRESS_LOCK"), Name: "Keypad Anna", Action: model.ActionArmPerimeter},
		{Datapoint: ref(pad + ":4/PRESS_UNLOCK"), Name: "Keypad Anna", Action: model.ActionDisarm},
	}
	r.sys.Name(fob+":1", "Schlüsselbund Taste 1")
	r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 200, "")
	v := r.area(haus)
	if len(v.Controls) != 4 || len(v.Config.Controls) != 4 {
		t.Fatalf("the control devices: %+v", v.Controls)
	}
	if c := v.Controls[0]; c.Label != "Taste Vollschutz" || c.Action != "arm_full" || c.SystemName != "Schlüsselbund Taste 1" || c.LastPress != nil || c.Datapoint != fob+":1/PRESS_SHORT" {
		t.Fatalf("the key: %+v", c)
	}
	if c := v.Config.Controls[2]; c.Name != "Keypad Anna" || c.Action != "arm_perimeter" || c.Datapoint != pad+":3/PRESS_LOCK" {
		t.Fatalf("the keypad's code in the file: %+v", c)
	}
	if got := r.commits[len(r.commits)-1]; got != "anna: Changed the area Haus areas/haus.yaml" {
		t.Fatalf("commit: %s", got)
	}
	data, err := r.tree.Read(store.AreaPath(haus))
	if err != nil || !strings.Contains(string(data), "controls:\n  - datapoint: "+fob+":1/PRESS_SHORT\n    name: Taste Vollschutz\n    action: arm_full\n") {
		t.Fatalf("the file: %v\n%s", err, data)
	}
	// a press: the overview says when
	r.w.Press(fob + ":1/PRESS_SHORT")
	if v := r.area(haus); v.Status != "ARMING" || v.Controls[0].LastPress == nil {
		t.Fatalf("after the press: %s %+v", v.Status, v.Controls[0])
	}
	r.w.Press(pad + ":4/PRESS_UNLOCK")
	if v := r.area(haus); v.Status != "DISARMED" {
		t.Fatalf("after the keypad's unlock: %s", v.Status)
	}
	// the device's battery shows on its control devices
	r.w.Supervision(fob, engine.CondLowBattery, true)
	if v := r.area(haus); !v.Controls[0].LowBattery || !v.Controls[1].LowBattery || v.Controls[2].LowBattery {
		t.Fatalf("the battery: %+v", v.Controls)
	}

	// what is refused. A long press and a channel that is no key: said at the control device
	bad := house.Clone()
	bad.Controls = append(bad.Controls,
		model.Control{Datapoint: ref(fob + ":2/PRESS_LONG"), Action: model.ActionPanic},
		model.Control{Datapoint: ref(contact + "/STATE"), Action: model.ActionDisarm},
		model.Control{Datapoint: ref("HmIP-RF/000C0000000099:1/PRESS_SHORT"), Action: model.ActionDisarm})
	a = r.want(r.do("PUT", "/api/v1/areas/haus", body(bad)), 422, "problems")
	p := a.body["problems"].([]any)
	if len(p) != 3 || p[0].(map[string]any)["control"] != fob+":2/PRESS_LONG" || !strings.Contains(p[0].(map[string]any)["error"].(string), "PRESS_LONG is not a press a control device takes") ||
		!strings.Contains(p[1].(map[string]any)["error"].(string), "STATE is no key press") || p[2].(map[string]any)["error"] != "the system has no such channel" {
		t.Fatalf("problems: %s", a.raw)
	}
	// an action that is none, a control device twice
	bad = house.Clone()
	bad.Controls[0].Action = "open"
	a = r.want(r.do("PUT", "/api/v1/areas/haus", body(bad)), 400, "invalid")
	if !strings.Contains(a.raw, "is not one of arm_full, arm_perimeter, disarm, panic") {
		t.Fatalf("an action that is none: %s", a.raw)
	}
	bad = house.Clone()
	bad.Controls = append(bad.Controls, bad.Controls[1])
	r.want(r.do("PUT", "/api/v1/areas/haus", body(bad)), 400, "invalid")
	// a key that is a control device is no panic sensor of the same area - by neither of its presses
	for _, param := range []string{"PRESS_LONG", "PRESS_SHORT"} {
		bad = house.Clone()
		bad.Sensors = []model.Sensor{{Datapoint: ref(fob + ":1/" + param), Kind: model.KindPanic}}
		a = r.want(r.do("PUT", "/api/v1/areas/haus", body(bad)), 400, "invalid")
		if !strings.Contains(a.raw, "a key is a control device or a sensor, not both") {
			t.Fatalf("a key as both (%s): %s", param, a.raw)
		}
	}
	// ... nor of another area
	other := model.NewArea("garage", "Garage")
	other.Sensors = []model.Sensor{{Datapoint: ref(fob + ":1/PRESS_LONG"), Kind: model.KindPanic}}
	a = r.want(r.do("POST", "/api/v1/areas", body(other)), 409, "conflict")
	if !strings.Contains(a.raw, `of the area \"haus\" is on a channel that is a sensor of the area \"garage\"`) {
		t.Fatalf("a key as both, in two areas: %s", a.raw)
	}
	// the other way round: the garage has the panic key first, the house may not take it
	other.Sensors[0].Datapoint = ref(fob + ":2/PRESS_LONG")
	r.want(r.do("POST", "/api/v1/areas", body(other)), 200, "")
	bad = house.Clone()
	bad.Controls = append(bad.Controls, model.Control{Datapoint: ref(fob + ":2/PRESS_SHORT"), Action: model.ActionPanic})
	r.want(r.do("PUT", "/api/v1/areas/haus", body(bad)), 409, "conflict")
	// the same key as a control device of both areas is fine: one press, two areas
	other.Sensors = nil
	other.Controls = []model.Control{{Datapoint: ref(fob + ":1/PRESS_SHORT"), Action: model.ActionArmPerimeter}}
	r.want(r.do("PUT", "/api/v1/areas/garage", body(other)), 200, "")
	if v := r.area(haus); len(v.Controls) != 4 {
		t.Fatalf("a refused save changed the area: %+v", v.Controls)
	}
	// reading and operating logins change no control device
	r.level = "operate"
	r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 403, "forbidden")
	r.level = "administer"
	// removed: the press does nothing any more
	house.Controls = house.Controls[1:]
	r.want(r.do("PUT", "/api/v1/areas/haus", body(house)), 200, "")
	r.w.Press(fob + ":1/PRESS_SHORT")
	if v := r.area(haus); v.Status != "DISARMED" || len(v.Controls) != 3 {
		t.Fatalf("after the removal: %s %+v", v.Status, v.Controls)
	}
	if v := r.area("garage"); v.Status != "ARMED_PERIMETER" {
		t.Fatalf("the garage's key: %s", v.Status)
	}
}

// A key is no output: the system's virtual keys carry a LEVEL of their own, and a list of fifty
// of them that "cannot be switched on for a time" hides the channels that can.
func TestAKeyIsNoOutput(t *testing.T) {
	action := device.Param{Type: "ACTION", Write: true, Event: true}
	level := device.Param{Type: "FLOAT", Write: true}
	key := device.Channel{"PRESS_SHORT": action, "PRESS_LONG": action, "LEVEL": level}
	if c := outputChoice(key); c != nil {
		t.Fatalf("a virtual key as an output: %+v", c)
	}
	// the same LEVEL without the key presses is a dimmer that takes no on-time: listed, with the reason
	if c := outputChoice(device.Channel{"LEVEL": level}); c == nil || c.Reason != ReasonNoOnTime || !c.Level {
		t.Fatalf("a dimmer without an on-time: %+v", c)
	}
	// a datapoint that only carries the name is no key press
	if c := outputChoice(device.Channel{"PRESS_SHORT": device.Param{Type: "BOOL"}, "LEVEL": level}); c == nil {
		t.Fatal("a channel with a PRESS_SHORT that is no action")
	}
}
