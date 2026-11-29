package fakesys

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
)

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func newFake(t *testing.T) (*clock.FakeClock, *Server, *litesource.Client) {
	clk := clock.NewFakeClock(t0)
	s := New(clk)
	t.Cleanup(s.Close)
	return clk, s, litesource.New(s.URL, nil)
}

func put(t *testing.T, lite *litesource.Client, channel string, values map[string]any) error {
	t.Helper()
	iface, address, _ := strings.Cut(channel, "/")
	_, err := lite.Call(context.Background(), iface, "putParamset", address, "VALUES", values)
	return err
}

// The siren sounds for the duration it was given and stops; it reports what its firmware has.
func TestSiren(t *testing.T) {
	clk, s, lite := newFake(t)
	s.Add("HmIP-ASIR", "SIR1")
	s.Add("HmIP-ASIR/1", "SIR2")
	const siren, old = "HmIP-RF/SIR1:3", "HmIP-RF/SIR2:3"
	on := map[string]any{"ACOUSTIC_ALARM_SELECTION": 1, "OPTICAL_ALARM_SELECTION": 2, "DURATION_UNIT": 0, "DURATION_VALUE": 180}
	for _, ch := range []string{siren, old} {
		if err := put(t, lite, ch, on); err != nil {
			t.Fatal(err)
		}
		if d := s.Doing(ch); d.Acoustic != "FREQUENCY_RISING" || d.Optical != "BLINKING_BOTH_REPEATING" || d.Forever || !d.Until.Equal(t0.Add(180*time.Second)) {
			t.Fatalf("%s does %+v", ch, d)
		}
	}
	state := func(dp string) any {
		snap, err := lite.State(context.Background(), litesource.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range snap.Entries {
			if e.Interface+"/"+e.Address+"/"+e.Key == dp {
				return string(e.Value)
			}
		}
		return nil
	}
	if state(siren+"/ACOUSTIC_ALARM_ACTIVE") != "true" || state(siren+"/OPTICAL_ALARM_ACTIVE") != "true" || state(old+"/STATE") != "true" {
		t.Error("what the sirens report while they sound")
	}
	clk.Advance(179 * time.Second)
	if !s.Doing(siren).active() {
		t.Fatal("the siren stopped early")
	}
	clk.Advance(time.Second)
	if s.Doing(siren).active() || s.Doing(old).active() || state(siren+"/ACOUSTIC_ALARM_ACTIVE") != "false" || state(old+"/STATE") != "false" {
		t.Fatal("the sirens did not stop by themselves")
	}
	// minutes and hours; light alone; the stop
	if err := put(t, lite, siren, map[string]any{"ACOUSTIC_ALARM_SELECTION": 0, "OPTICAL_ALARM_SELECTION": 1, "DURATION_UNIT": 2, "DURATION_VALUE": 1}); err != nil {
		t.Fatal(err)
	}
	if d := s.Doing(siren); d.Acoustic != "" || d.Optical == "" || !d.Until.Equal(clk.Now().Add(time.Hour)) {
		t.Fatalf("the light alone: %+v", d)
	}
	if err := put(t, lite, siren, map[string]any{"ACOUSTIC_ALARM_SELECTION": 0, "OPTICAL_ALARM_SELECTION": 0, "DURATION_UNIT": 0, "DURATION_VALUE": 1}); err != nil {
		t.Fatal(err)
	}
	if s.Doing(siren).active() {
		t.Fatal("the siren did not stop")
	}
	// what it refuses
	for name, v := range map[string]map[string]any{
		"three of four":         {"ACOUSTIC_ALARM_SELECTION": 1, "OPTICAL_ALARM_SELECTION": 2, "DURATION_UNIT": 0},
		"a duration of 0":       {"ACOUSTIC_ALARM_SELECTION": 1, "OPTICAL_ALARM_SELECTION": 2, "DURATION_UNIT": 0, "DURATION_VALUE": 0},
		"an entry beyond":       {"ACOUSTIC_ALARM_SELECTION": 18, "OPTICAL_ALARM_SELECTION": 2, "DURATION_UNIT": 0, "DURATION_VALUE": 5},
		"a name":                {"ACOUSTIC_ALARM_SELECTION": "FREQUENCY_RISING", "OPTICAL_ALARM_SELECTION": 2, "DURATION_UNIT": 0, "DURATION_VALUE": 5},
		"a double for a number": {"ACOUSTIC_ALARM_SELECTION": 1, "OPTICAL_ALARM_SELECTION": 2, "DURATION_UNIT": 0, "DURATION_VALUE": litesource.Double(5)},
		"half a second":         {"ACOUSTIC_ALARM_SELECTION": 1, "OPTICAL_ALARM_SELECTION": 2, "DURATION_UNIT": 0, "DURATION_VALUE": 0.5},
		"a datapoint it lacks":  {"ACOUSTIC_ALARM_SELECTION": 1, "OPTICAL_ALARM_SELECTION": 2, "DURATION_UNIT": 0, "DURATION_VALUE": 5, "ON_TIME": litesource.Double(5)},
		"one it only reports":   {"ACOUSTIC_ALARM_ACTIVE": true},
	} {
		if err := put(t, lite, siren, v); err == nil {
			t.Errorf("the siren took %s", name)
		}
	}
	if u := s.Unlimited(); len(u) != 1 || u[0] != siren {
		t.Errorf("the account of writes without a limit: %v", u)
	}
	if w := s.Writes(); len(w) != 12 || w[11].Fault == "" || w[0].Fault != "" || w[0].Channel() != siren {
		t.Errorf("the writes: %d", len(w))
	}
}

// A switch is on for its on-time - or, without one, until someone switches it off.
func TestSwitchAndDimmer(t *testing.T) {
	clk, s, lite := newFake(t)
	s.Add("HMIP-PSM", "PSM1")
	s.Add("HmIP-BDT", "BDT1")
	s.Add("HmIP-BSL", "BSL1")
	const plug, dimmer = "HmIP-RF/PSM1:3", "HmIP-RF/BDT1:4"
	if err := put(t, lite, plug, map[string]any{"STATE": true, "ON_TIME": litesource.Double(60)}); err != nil {
		t.Fatal(err)
	}
	if err := put(t, lite, dimmer, map[string]any{"LEVEL": litesource.Double(0.5), "ON_TIME": litesource.Double(1.5)}); err != nil {
		t.Fatal(err)
	}
	if d := s.Doing(plug); !d.On || d.Forever || !d.Until.Equal(t0.Add(time.Minute)) {
		t.Fatalf("the plug does %+v", d)
	}
	clk.Advance(1500 * time.Millisecond)
	if s.Doing(dimmer).On || !s.Doing(plug).On {
		t.Fatal("the dimmer's on-time")
	}
	if err := put(t, lite, plug, map[string]any{"STATE": false}); err != nil || s.Doing(plug).On {
		t.Fatal("the plug did not go off")
	}
	// without an on-time it stays on, and the fake remembers
	if err := put(t, lite, plug, map[string]any{"STATE": true}); err != nil || !s.Doing(plug).Forever {
		t.Fatalf("the plug without an on-time: %+v %v", s.Doing(plug), err)
	}
	if err := put(t, lite, dimmer, map[string]any{"LEVEL": litesource.Double(1), "ON_TIME": litesource.Double(0)}); err != nil || !s.Doing(dimmer).Forever {
		t.Fatal("the dimmer with an on-time of 0")
	}
	clk.Advance(24 * time.Hour)
	if u := s.Unlimited(); len(u) != 2 || !s.Doing(plug).On {
		t.Errorf("the account of writes without a limit: %v", u)
	}
	if err := put(t, lite, dimmer, map[string]any{"LEVEL": litesource.Double(0)}); err != nil || s.Doing(dimmer).On {
		t.Fatal("the dimmer did not go off")
	}
	for name, v := range map[string]map[string]any{
		"an integer for a float": {"STATE": true, "ON_TIME": 60},
		"a number for a flag":    {"STATE": 1, "ON_TIME": litesource.Double(60)},
		"a text":                 {"STATE": "on"},
	} {
		if err := put(t, lite, plug, v); err == nil {
			t.Errorf("the plug took %s", name)
		}
	}
	// a write that names neither state nor level does nothing
	if err := put(t, lite, "HmIP-RF/BSL1:8", map[string]any{"DURATION_VALUE": 5}); err != nil {
		t.Error(err)
	}
	if err := put(t, lite, "HmIP-RF/NOPE:1", map[string]any{"STATE": true}); err == nil {
		t.Error("a write to a channel that is not there")
	}
}

// The system's routes: interfaces, the state store, the descriptions, calls.
func TestSystem(t *testing.T) {
	_, s, lite := newFake(t)
	ctx := context.Background()
	dev := s.Add("HMIP-SWDO", "SWDO1")
	s.Add("HM-Sec-SC", "SC1")
	if dev != "HmIP-RF/SWDO1" {
		t.Fatal(dev)
	}
	s.Add("HMIP-SWDO", "SWDO1") // again: the same device
	s.Set("HmIP-RF/SWDO1:1/STATE", 1)
	s.SetRestored("BidCos-RF/SC1:1/STATE", true)
	s.Hide("HmIP-RF/SWDO1:1/HIDDEN", 7)
	s.Hide("HmIP-RF/SWDO1:1/MORE", 8)
	snap, err := lite.State(ctx, litesource.Filter{Interfaces: []string{"BidCos-RF"}, Addresses: []string{"SC1"}, Keys: []string{"STATE"}})
	if err != nil || len(snap.Entries) != 1 || snap.Entries[0].Confirmed || snap.Entries[0].Source != "restored" || snap.EventID != "boot1-0" {
		t.Fatalf("the state: %+v %v", snap, err)
	}
	if snap, _ := lite.State(ctx, litesource.Filter{Addresses: []string{"SWDO1:1"}}); len(snap.Entries) != 1 {
		t.Errorf("the state by channel: %+v", snap.Entries)
	}
	if snap, _ := lite.State(ctx, litesource.Filter{Keys: []string{"NOPE"}}); len(snap.Entries) != 0 {
		t.Errorf("the state by an unknown key: %+v", snap.Entries)
	}
	keys, sets, errs, err := lite.ParamsetsFor(ctx, "HmIP-RF", []string{"SWDO1:1", "SWDO1:0", "NOPE:1"}, "VALUES")
	if err != nil || len(keys) != 2 || errs["NOPE:1"] == "" || sets[keys["SWDO1:1"]]["STATE"].Type != "ENUM" {
		t.Fatalf("the descriptions: %v %v %v", keys, errs, err)
	}
	vals, err := lite.GetParamset(ctx, "HmIP-RF", "SWDO1:1", "VALUES")
	if err != nil || string(vals["STATE"]) != "1" || string(vals["HIDDEN"]) != "7" {
		t.Fatalf("getParamset: %v %v", vals, err)
	}
	for _, c := range [][]any{{"NOPE:1", "VALUES"}, {"SWDO1:1", "MASTER"}, {"SWDO1:1"}} {
		if _, err := lite.Call(ctx, "HmIP-RF", "getParamset", c...); err == nil {
			t.Errorf("getParamset %v", c)
		}
	}
	for _, c := range [][]any{{"SWDO1:1", "MASTER", map[string]any{}}, {"SWDO1:1"}} {
		if _, err := lite.Call(ctx, "HmIP-RF", "putParamset", c...); err == nil {
			t.Errorf("putParamset %v", c)
		}
	}
	if _, err := lite.Call(ctx, "HmIP-RF", "listBidcosInterfaces"); err == nil {
		t.Error("a duty cycle nobody set")
	}
	s.SetDutyCycle("HmIP-RF", 42)
	if raw, err := lite.Call(ctx, "HmIP-RF", "listBidcosInterfaces"); err != nil || !strings.Contains(string(raw), `"DUTY_CYCLE":42`) {
		t.Errorf("the duty cycle: %s %v", raw, err)
	}
	if _, err := lite.Call(ctx, "HmIP-RF", "deleteDevice", "SWDO1"); err == nil {
		t.Error("an unknown method")
	}
	if res, err := http.Post(s.URL+"/api/rpc/v1/json/HmIP-RF", "application/json", bytes.NewReader([]byte("{"))); err != nil || res.StatusCode != 400 {
		t.Errorf("not a call: %v %v", res, err)
	}
	// the stream, through the kit's fake
	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	events := lite.Events(sctx, litesource.Filter{}, snap.EventID)
	next := func() litesource.Message {
		for {
			select {
			case m := <-events:
				if m.Type != "hello" {
					return m
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no message")
			}
		}
	}
	s.Report("HmIP-RF/SWDO1:1/STATE", 0)
	if m := next(); m.Event == nil || m.Event.Key != "STATE" || string(m.Event.Value) != "0" {
		t.Errorf("an event: %+v", m)
	}
	s.Sweep("HmIP-RF/SWDO1:1/STATE", 1)
	if m := next(); m.Type != "state" || string(m.Event.Value) != "1" {
		t.Errorf("a sweep: %+v", m)
	}
	s.Stop("HmIP-RF")
	if m := next(); m.Interface == nil || m.Interface.State != "down" {
		t.Errorf("an interface going down: %+v", m)
	}
	if _, err := lite.Call(ctx, "HmIP-RF", "getParamset", "SWDO1:1", "VALUES"); err == nil {
		t.Error("a call to an interface that is down")
	}
	if _, _, _, err := lite.ParamsetsFor(ctx, "HmIP-RF", []string{"SWDO1:1"}, "VALUES"); err == nil {
		t.Error("descriptions of an interface that is down")
	}
	s.Start("HmIP-RF")
	next()
	s.Blind("HmIP-RF", true)
	if _, _, _, err := lite.ParamsetsFor(ctx, "HmIP-RF", []string{"SWDO1:1"}, "VALUES"); err == nil {
		t.Error("descriptions that cannot be read")
	}
	s.Blind("HmIP-RF", false)
	s.Stop("HmIP-RF")
	next()
	ifs, err := lite.Interfaces(ctx)
	if err != nil || len(ifs) != 3 || ifs[0].Running != true || ifs[1].Name != "HmIP-RF" || ifs[1].Running {
		t.Errorf("the interfaces: %+v %v", ifs, err)
	}
	s.Start("HmIP-RF")
	if m := next(); m.Interface == nil || m.Interface.State != "up" {
		t.Errorf("an interface coming up: %+v", m)
	}
	s.Halt("BidCos-RF")
	if ifs, _ := lite.Interfaces(ctx); ifs[0].Running {
		t.Error("a halted interface runs")
	}
	s.StartQuiet("BidCos-RF")
	s.Announce("HmIP-RF")
	if m := next(); m.Devices == nil {
		t.Errorf("new devices: %+v", m)
	}
	s.Resync("gap")
	if m := next(); m.Resync == nil {
		t.Errorf("a resync: %+v", m)
	}
	s.Reboot("boot2")
	if m := next(); m.Resync == nil || m.Resync.Reason != "boot" {
		t.Errorf("a restart: %+v", m)
	}
	if snap, _ := lite.State(ctx, litesource.Filter{}); snap.EventID != "boot2-0" {
		t.Errorf("the position after a restart: %s", snap.EventID)
	}
	s.Remove("HmIP-RF/SWDO1")
	if _, _, errs, _ := lite.ParamsetsFor(ctx, "HmIP-RF", []string{"SWDO1:1"}, "VALUES"); errs["SWDO1:1"] == "" {
		t.Error("a removed device is still there")
	}
	if s.Doing("HmIP-RF/SWDO1:1").active() {
		t.Error("a removed device does something")
	}
	s.Fail(func(Write) string { return "no" })
	s.Add("HMIP-PSM", "PSM1")
	if err := put(t, lite, "HmIP-RF/PSM1:3", map[string]any{"STATE": false}); err == nil || !strings.Contains(err.Error(), "no") {
		t.Errorf("a write the test refuses: %v", err)
	}
	s.Break(true)
	if _, err := lite.Interfaces(ctx); err == nil {
		t.Error("a broken system answers")
	}
	s.Break(false)
	for _, f := range []func(){func() { s.Add("HM-Nope", "X") }, func() { s.Set("nowhere", 1) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			f()
		}()
	}
	// every device type has its descriptions
	for typ, def := range Types {
		s.Add(typ, "T"+strings.NewReplacer("/", "", "-", "").Replace(typ))
		if len(def.Channels) < 2 {
			t.Errorf("%s has no channels", typ)
		}
	}
}

// The devices as an interface process lists them, their names in the metadata, and the routes
// on a server of their own.
func TestDevicesAndNames(t *testing.T) {
	_, s, lite := newFake(t)
	s.Add("HMIP-SWDO", "CON1")
	s.Add("HM-Sec-SC", "OEQ1")
	s.Name("HmIP-RF/CON1:1", "Haustür")
	devs, err := lite.Devices(context.Background(), "HmIP-RF")
	if err != nil || len(devs) != 3 || devs[0].Address != "CON1" || devs[0].Type != "HMIP-SWDO" || devs[0].Parent != "" || devs[2].Address != "CON1:1" || devs[2].Type != "SHUTTER_CONTACT" || devs[2].Parent != "CON1" {
		t.Fatalf("listDevices: %+v %v", devs, err)
	}
	if classic, _ := lite.Devices(context.Background(), "BidCos-RF"); len(classic) != 3 || classic[0].Type != "HM-Sec-SC" {
		t.Fatalf("the other interface: %+v", classic)
	}
	names, err := lite.Names(context.Background())
	if err != nil || names.Name("HmIP-RF", "CON1:1") != "Haustür" {
		t.Fatalf("names: %v", err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/rpc/v1/interfaces", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "HmIP-RF") {
		t.Fatalf("the handler: %d %s", rec.Code, rec.Body)
	}
}

// The MP3 player plays its file for the duration and is quiet at a volume of 0; endless
// repetitions and a duration of 0 are noted as the faults they would be.
func TestPlayer(t *testing.T) {
	clk, s, lite := newFake(t)
	s.Add("HmIP-MP3P", "MP31")
	const mp3 = "HmIP-RF/MP31:2"
	play := map[string]any{"SOUNDFILE": 3, "LEVEL": litesource.Double(0.5), "REPETITIONS": 14, "DURATION_UNIT": 0, "DURATION_VALUE": 20}
	if err := put(t, lite, mp3, play); err != nil {
		t.Fatal(err)
	}
	if d := s.Doing(mp3); d.Acoustic != "SOUNDFILE_003" || d.Forever || !d.Until.Equal(t0.Add(20*time.Second)) {
		t.Fatalf("the player does %+v", d)
	}
	clk.Advance(20 * time.Second)
	if d := s.Doing(mp3); d.Acoustic != "" {
		t.Fatalf("after its duration: %+v", d)
	}
	if err := put(t, lite, mp3, map[string]any{"LEVEL": litesource.Double(0.5), "DURATION_UNIT": 0, "DURATION_VALUE": 20}); err != nil || s.Doing(mp3).Acoustic != "SOUNDFILE" {
		t.Fatalf("without a file: %+v %v", s.Doing(mp3), err)
	}
	if err := put(t, lite, mp3, map[string]any{"LEVEL": litesource.Double(0), "DURATION_UNIT": 0, "DURATION_VALUE": 1}); err != nil || s.Doing(mp3).Acoustic != "" {
		t.Fatalf("the stop: %+v %v", s.Doing(mp3), err)
	}
	if len(s.Unlimited()) != 0 {
		t.Fatal("unlimited")
	}
	if err := put(t, lite, mp3, map[string]any{"LEVEL": litesource.Double(0.5)}); err == nil {
		t.Error("a volume alone")
	}
	if err := put(t, lite, mp3, map[string]any{"LEVEL": litesource.Double(0.5), "DURATION_UNIT": 0, "DURATION_VALUE": 0}); err == nil {
		t.Error("a duration of 0")
	}
	endless := map[string]any{"SOUNDFILE": 3, "LEVEL": litesource.Double(0.5), "REPETITIONS": 15, "DURATION_UNIT": 0, "DURATION_VALUE": 20}
	if err := put(t, lite, mp3, endless); err != nil || !s.Doing(mp3).Forever {
		t.Fatalf("endless: %+v %v", s.Doing(mp3), err)
	}
	if u := s.Unlimited(); len(u) != 2 {
		t.Errorf("the account of writes without a limit: %v", u)
	}
}

// reportValueUsage: the count of a datapoint is set; 0 forgets it; a device that must be reached
// first answers false; a channel that is none is refused.
func TestReportValueUsage(t *testing.T) {
	_, s, lite := newFake(t)
	s.Add("HmIP-KRCA", "KR1")
	call := func(args ...any) (string, error) {
		raw, err := lite.Call(context.Background(), "HmIP-RF", "reportValueUsage", args...)
		return string(raw), err
	}
	if r, err := call("KR1:1", "PRESS_SHORT", 2); err != nil || r != "true" || s.Usage()["HmIP-RF/KR1:1/PRESS_SHORT"] != 2 {
		t.Fatalf("%s %v %v", r, err, s.Usage())
	}
	if r, err := call("KR1:1", "PRESS_SHORT", 0); err != nil || r != "true" || len(s.Usage()) != 0 {
		t.Fatalf("0: %s %v %v", r, err, s.Usage())
	}
	s.Unreached("HmIP-RF/KR1", true)
	if r, err := call("KR1:2", "PRESS_SHORT", 1); err != nil || r != "false" || len(s.Usage()) != 0 {
		t.Fatalf("unreached: %s %v", r, err)
	}
	if _, err := call("NOPE:1", "PRESS_SHORT", 1); err == nil {
		t.Fatal("a channel that is none")
	}
	if _, err := call("KR1:1", "PRESS_SHORT"); err == nil {
		t.Fatal("without a count")
	}
}
