package model

import (
	"net/netip"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func read(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The file of record: it reads, and the writer writes it byte for byte.
func TestCanonicalFile(t *testing.T) {
	data := read(t, "haus.yaml")
	a, err := DecodeArea("areas/haus.yaml", "haus", data)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(EncodeArea(a)); got != string(data) {
		t.Fatalf("the writer differs from the file:\n%s", got)
	}
	if a.Key != "haus" || a.Name != "Haus" || len(a.Sensors) != 8 || len(a.Outputs) != 4 || len(a.Controls) != 6 {
		t.Fatalf("the area: %+v", a)
	}
	door := a.Sensor("HmIP-RF/0000DA498D1234:1/STATE")
	if door == nil || !door.EntryDelay || door.Label() != "Haustür" || !door.InLevel(LevelFull) || !door.InLevel(LevelPerimeter) || door.IsAlways() {
		t.Fatalf("the door: %+v", door)
	}
	if m := a.Sensor("HmIP-RF/000BD569A41234:1/MOTION"); m.InLevel(LevelPerimeter) || !m.InLevel(LevelFull) {
		t.Fatalf("the motion detector: %+v", m)
	}
	if p := a.Sensor("HmIP-RF/0002DA498C1234:1/PRESS_LONG"); !p.IsAlways() || p.Always || !p.Silent || p.Label() != "HmIP-RF/0002DA498C1234:1/PRESS_LONG" {
		t.Fatalf("the panic key: %+v", p)
	}
	if a.Sensor("nobody") != nil || a.Output("nobody") != nil {
		t.Fatal("found what is not there")
	}
	siren := a.Output("HmIP-RF/00245A498E1234:3")
	if !siren.Confirm || !siren.Reacts(AlarmHazard) || siren.Values["ACOUSTIC_ALARM_SELECTION"] != "FREQUENCY_RISING" || siren.Label() != "Sirene Flur" {
		t.Fatalf("the siren: %+v", siren)
	}
	if sw := a.Output("BidCos-RF/OEQ7654321:1"); sw.Reacts(AlarmHazard) || sw.Label() != "BidCos-RF/OEQ7654321:1" {
		t.Fatalf("the switch: %+v", sw)
	}
	fob := a.Control("HmIP-RF/000B5D898B1234:1/PRESS_SHORT")
	if fob == nil || fob.Action != ActionArmFull || fob.Label() != "Schlüsselbund Vollschutz" || a.Control("nobody") != nil {
		t.Fatalf("the key fob: %+v", fob)
	}
	if k := a.Control("BidCos-RF/OEQ2345678:4/PRESS_SHORT"); k.Action != ActionPanic || k.Label() != "BidCos-RF/OEQ2345678:4/PRESS_SHORT" {
		t.Fatalf("the panic key: %+v", k)
	}
	// the outdoor sensors: a motion detector, and a camera's webhook with its token and the
	// addresses it may be called from; the lamp in the hall is a pre-alarm output
	cam := a.Sensor("Webhook/kamera-einfahrt:1/MOTION")
	if cam == nil || !cam.IsWebhook() || cam.Kind != KindOutdoor || len(cam.Token) != 40 || len(cam.Allow) != 2 || cam.IsAlways() || cam.InLevel(LevelFull) {
		t.Fatalf("the camera: %+v", cam)
	}
	for addr, want := range map[string]bool{"192.168.1.20": true, "192.168.1.21": false, "192.168.30.7": true, "::ffff:192.168.30.7": true, "10.0.0.1": false, "fe80::1": false} {
		if got := cam.Allows(netip.MustParseAddr(addr)); got != want {
			t.Errorf("the camera called from %s: %v", addr, got)
		}
	}
	garden := a.Sensor("HmIP-RF/00091F29A51234:1/MOTION")
	if garden.IsWebhook() || garden.Kind != KindOutdoor || !garden.Allows(netip.MustParseAddr("10.0.0.1")) {
		t.Fatalf("the garden's detector: %+v", garden)
	}
	if !a.Outputs[1].Prealarm || a.Outputs[0].Prealarm || a.Prealarm != (Prealarm{Duration: DefaultPrealarmDuration, Cooldown: DefaultPrealarmCooldown, Window: DefaultPrealarmWindow, Sustain: DefaultPrealarmSustain}) || a.PrealarmTime() != DefaultPrealarmDuration {
		t.Fatalf("the pre-alarm: %+v", a.Prealarm)
	}
	// a clone is its own
	c := a.Clone()
	if !reflect.DeepEqual(a, c) {
		t.Fatal("the clone differs")
	}
	c.Sensors[0].Levels[0] = LevelFull
	c.Outputs[0].Values["X"] = 1.0
	c.Outputs[0].On[0] = AlarmHazard
	c.Sensors[2].Active[0] = 9.0
	c.Controls[0].Action = ActionDisarm
	c.Sensors[7].Allow[0] = "10.0.0.1"
	if a.Sensors[7].Allow[0] != "192.168.1.20" {
		t.Fatal("the clone shares a webhook's addresses with the area")
	}
	if reflect.DeepEqual(a, c) || a.Outputs[0].Values["X"] != nil || a.Sensors[0].Levels[0] != LevelPerimeter || a.Controls[0].Action != ActionArmFull {
		t.Fatal("the clone shares with the area")
	}
}

func TestDefaultsAndOrder(t *testing.T) {
	// only the name: everything else is the default, and the writer says all of it
	a, err := DecodeArea("f", "garage", []byte("name: Garage\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, NewArea("garage", "Garage")) {
		t.Fatalf("the defaults: %+v", a)
	}
	want := "name: Garage\nexit_delay:\n  perimeter: 0s\n  full: 30s\nentry_delay: 30s\nalarm_duration: 3min\nlight_duration: 1h\nalarms_per_arming: 3\n" +
		"silent: false\nunreachable_is_alarm: false\nrpc_may_arm: false\ncontrols_may_bypass: false\nprealarm:\n  duration: 5min\n  cooldown: 5min\n  escalate: false\n  window: 2min\n  sustain: 3min\nsensors: []\noutputs: []\ncontrols: []\n"
	if got := string(EncodeArea(a)); got != want {
		t.Fatalf("the writer:\n%s", got)
	}
	// levels and alarm kinds in any order, a hazard sensor that says always, names that need quotes
	src := `name: "yes"
exit_delay:
  full: 1min30s
alarm_duration: 20s
light_duration: 1min
alarms_per_arming: 10
silent: true
unreachable_is_alarm: true
rpc_may_arm: true
controls_may_bypass: true
prealarm:
  sustain: 0s
  escalate: true
  duration: 20s
sensors:
  - datapoint: A/b:1/C
    name: "- x"
    kind: hazard
    always: true
    active:
      - "- y"
      - "true"
      - true
      - 1.5
  - datapoint: A/b:2/C
    kind: door
    levels:
      - full
      - perimeter
outputs:
  - channel: A/c:1
    type: siren
    on:
      - hazard
      - intrusion
    values:
      B: 2
      A: "no"
      C: true
controls:
  - datapoint: A/k:1/PRESS_SHORT
    name: "no"
    action: disarm
`
	a, err = DecodeArea("f", "x", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if !a.Prealarm.Escalate || a.Prealarm.Sustain != 0 || a.Prealarm.Duration != Duration(20*time.Second) || a.Prealarm.Window != DefaultPrealarmWindow || a.PrealarmTime() != Duration(20*time.Second) {
		t.Fatalf("the pre-alarm: %+v", a.Prealarm)
	}
	if a.Sensors[0].Always || !a.Sensors[0].IsAlways() || a.Sensors[1].Levels[0] != LevelPerimeter || a.Outputs[0].On[0] != AlarmIntrusion || a.ExitDelay.For(LevelFull) != Duration(90*time.Second) || a.ExitDelay.For(LevelPerimeter) != 0 {
		t.Fatalf("the area: %+v", a)
	}
	out := EncodeArea(a)
	b, err := DecodeArea("f", "x", out)
	if err != nil {
		t.Fatalf("the writer's own file is refused: %v\n%s", err, out)
	}
	if !reflect.DeepEqual(a, b) || string(EncodeArea(b)) != string(out) {
		t.Fatalf("the round trip differs:\n%s", out)
	}
	for _, s := range []string{`name: "yes"`, `name: "- x"`, `- "- y"`, `- "true"`, "- true", "- 1.5", "A: \"no\"\n      B: 2\n      C: true"} {
		if !strings.Contains(string(out), s) {
			t.Errorf("the writer lacks %q:\n%s", s, out)
		}
	}
}

// A file from before the control devices: the two switches under their former names are read
// as the ones of today - "clients may disarm" as "clients may arm and disarm", "programs may
// arm anyway" as "control devices may arm anyway" - and the writer says the names of today.
func TestTheFormerFormat(t *testing.T) {
	data := read(t, "haus-before-controls.yaml")
	a, err := DecodeArea("areas/haus.yaml", "haus", data)
	if err != nil {
		t.Fatal(err)
	}
	if !a.RPCMayArm || !a.ControlsMayBypass || len(a.Controls) != 0 || len(a.Sensors) != 6 || len(a.Outputs) != 3 {
		t.Fatalf("the area: %+v", a)
	}
	out := string(EncodeArea(a))
	for _, want := range []string{"\nrpc_may_arm: true\n", "\ncontrols_may_bypass: true\n", "\ncontrols: []\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("the writer lacks %q:\n%s", want, out)
		}
	}
	for _, former := range []string{"rpc_may_disarm", "programs_may_bypass"} {
		if strings.Contains(out, former) {
			t.Errorf("the writer still says %s", former)
		}
	}
	b, err := DecodeArea("areas/haus.yaml", "haus", []byte(out))
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("the writer's file reads as another area: %v", err)
	}
	// off stays off, and a file without either switch has both off
	for _, src := range []string{"name: a\nrpc_may_disarm: false\nprograms_may_bypass: false\n", "name: a\n"} {
		if a, err := DecodeArea("f", "a", []byte(src)); err != nil || a.RPCMayArm || a.ControlsMayBypass {
			t.Fatalf("%q: %+v, %v", src, a, err)
		}
	}
	// each of the two alone
	if a, err := DecodeArea("f", "a", []byte("name: a\nrpc_may_disarm: true\n")); err != nil || !a.RPCMayArm || a.ControlsMayBypass {
		t.Fatalf("rpc_may_disarm alone: %+v, %v", a, err)
	}
	if a, err := DecodeArea("f", "a", []byte("name: a\nprograms_may_bypass: true\n")); err != nil || a.RPCMayArm || !a.ControlsMayBypass {
		t.Fatalf("programs_may_bypass alone: %+v, %v", a, err)
	}
}

func TestIsActive(t *testing.T) {
	s := &Sensor{}
	for v, want := range map[any]bool{true: true, false: false, 0: false, 1: true, 2.0: true, int64(0): false, uint8(3): true, "OPEN": false, "": false} {
		if got := s.IsActive(v); got != want {
			t.Errorf("default: %v (%T) active=%v", v, v, got)
		}
	}
	if s.IsActive(nil) || s.IsActive([]int{1}) {
		t.Error("what is no value is active")
	}
	s.Active = []any{2.0, "OPEN", false}
	for v, want := range map[any]bool{true: false, false: true, 1: false, 2: true, int32(2): true, float32(2): true, "OPEN": true, "open": false} {
		if got := s.IsActive(v); got != want {
			t.Errorf("listed: %v (%T) active=%v", v, v, got)
		}
	}
	// an entry of a list counts by its number or by its name
	for v, want := range map[Enum]bool{{2, "X"}: true, {5, "OPEN"}: true, {0, "CLOSED"}: false, {1, ""}: false} {
		if got := s.IsActive(v); got != want {
			t.Errorf("listed: %+v active=%v", v, got)
		}
	}
	if (&Sensor{}).IsActive(Enum{0, "OPEN"}) || !(&Sensor{}).IsActive(Enum{1, "CLOSED"}) {
		t.Error("without a list every entry but the first is active")
	}
	if !IsValue(Enum{}) || !IsValue(1) || !IsValue("x") || !IsValue(false) || IsValue(nil) || IsValue([]int{1}) || Normalize(Enum{}) != nil {
		t.Error("what a value is")
	}
	for _, v := range []any{int(1), int8(1), int16(1), int32(1), int64(1), uint(1), uint8(1), uint16(1), uint32(1), uint64(1), float32(1), float64(1)} {
		if Normalize(v) != 1.0 {
			t.Errorf("%T is not a number", v)
		}
	}
	nan := 0.0
	if Normalize(nan/nan) != nil || Normalize(struct{}{}) != nil {
		t.Error("what is no value is one")
	}
}

func TestKinds(t *testing.T) {
	want := map[SensorKind]AlarmKind{KindOutdoor: AlarmIntrusion, KindDoor: AlarmIntrusion, KindWindow: AlarmIntrusion, KindMotion: AlarmIntrusion, KindTamper: AlarmTamper, KindHazard: AlarmHazard, KindPanic: AlarmPanic, "x": AlarmIntrusion}
	for k, a := range want {
		if k.Alarm() != a {
			t.Errorf("%s raises %s", k, k.Alarm())
		}
	}
	if len(SensorKinds) != 7 || len(AlarmKinds) != 4 || len(OutputTypes) != 4 || len(Levels) != 2 {
		t.Error("the lists")
	}
}

func TestRefsAndDurations(t *testing.T) {
	r, err := ParseRef("HmIP-RF/000A:1/STATE")
	if err != nil || r.Channel() != "HmIP-RF/000A:1" || r.Device() != "HmIP-RF/000A" || r.String() != "HmIP-RF/000A:1/STATE" {
		t.Fatalf("%+v %v", r, err)
	}
	for _, bad := range []string{"", "a/b/c", "HmIP-RF/000A/STATE", "HmIP-RF/000A:1", "1x/000A:1/STATE", "HmIP-RF/000A:1/ST ATE", "a/b:1/c/d"} {
		if _, err := ParseRef(bad); err == nil {
			t.Errorf("%q is a datapoint", bad)
		}
	}
	if ParseChannel("HmIP-RF/000A:1") != nil || ParseChannel("HmIP-RF/000A") == nil || ParseChannel("x") == nil {
		t.Error("channels")
	}
	if DeviceOf("x") != "x" || InterfaceOf("x") != "x" || InterfaceOf("HmIP-RF/000A:1") != "HmIP-RF" {
		t.Error("parts")
	}
	for s, want := range map[string]time.Duration{"0s": 0, "30s": 30 * time.Second, "5min": 5 * time.Minute, "1h30min": 90 * time.Minute, "1h1min1s": 3661 * time.Second, "90s": 90 * time.Second, "8784h": 8784 * time.Hour} {
		d, err := ParseDuration(s)
		if err != nil || d.Std() != want {
			t.Errorf("%s: %v %v", s, d, err)
		}
	}
	for _, bad := range []string{"", "30", "30sec", "1min1h", "-5s", "1.5h", "99999999999999999999s", "9999999999s", "7000000h", "8785h", "527041min", "7000h7000000s", "8784h1s", "8783h60min1s"} {
		if _, err := ParseDuration(bad); err == nil {
			t.Errorf("%q is a duration", bad)
		}
	}
	for d, want := range map[time.Duration]string{0: "0s", -time.Second: "0s", 90 * time.Second: "1min30s", time.Hour: "1h", 3661 * time.Second: "1h1min1s"} {
		if got := Duration(d).String(); got != want {
			t.Errorf("%v writes %s", d, got)
		}
	}
}

func TestKeysAndSlugs(t *testing.T) {
	for _, ok := range []string{"haus", "a", "haus-2", strings.Repeat("a", 48)} {
		if !ValidKey(ok) {
			t.Errorf("%q is no key", ok)
		}
	}
	for _, bad := range []string{"", "Haus", "-a", "a-", "a--b", "a b", "ä", strings.Repeat("a", 49), "../x"} {
		if ValidKey(bad) {
			t.Errorf("%q is a key", bad)
		}
	}
	for name, want := range map[string]string{"Haus und Garten": "haus-und-garten", "Übergröße": "uebergroesse", "  ": "x", "Café #2!": "cafe-2", strings.Repeat("ab ", 30): strings.TrimRight(strings.Repeat("ab-", 16), "-")} {
		if got := Slug(name); got != want || !ValidKey(got) {
			t.Errorf("%q becomes %q", name, got)
		}
	}
}

func TestCheckSet(t *testing.T) {
	var set []*Area
	for i := 0; i < MaxAreas; i++ {
		set = append(set, NewArea(Slug("a "+string(rune('a'+i))), "A"))
	}
	if err := CheckSet(set); err != nil {
		t.Fatal(err)
	}
	if err := CheckSet(append(set, NewArea("nine", "Nine"))); err == nil || !strings.Contains(err.Error(), "at most 8 areas") {
		t.Fatalf("nine areas: %v", err)
	}
	if err := CheckSet([]*Area{set[0], set[0]}); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Fatalf("an area twice: %v", err)
	}
	out := Output{Channel: "A/b:1", Type: OutputLight, On: []AlarmKind{AlarmHazard}}
	set[0].Outputs, set[1].Outputs = []Output{out}, []Output{out}
	if err := CheckSet(set); err == nil || !strings.Contains(err.Error(), "belongs to the area") {
		t.Fatalf("an output in two areas: %v", err)
	}
	// a key may be a control device of several areas - one press arms the house and the garage -
	// but not a control device here and a sensor there, whichever of its presses each names
	set[1].Outputs = nil
	// a webhook's token is one sensor's in the whole system, and a webhook that two areas have
	// has one token
	hook := func(id, token string) Sensor {
		return Sensor{Datapoint: Ref{WebhookInterface, id + ":1", WebhookParam}, Kind: KindOutdoor, Token: strings.Repeat(token, 32)}
	}
	set[3].Sensors, set[4].Sensors = []Sensor{hook("cam", "a")}, []Sensor{hook("cam", "a"), hook("hof", "b")}
	if err := CheckSet(set); err != nil {
		t.Fatalf("a webhook of two areas: %v", err)
	}
	set[5].Sensors = []Sensor{hook("garten", "b")}
	if err := CheckSet(set); err == nil || !strings.Contains(err.Error(), "the webhooks Webhook/hof:1/MOTION and Webhook/garten:1/MOTION have the same token") {
		t.Fatalf("one token, two webhooks: %v", err)
	}
	set[5].Sensors = []Sensor{hook("cam", "c")}
	if err := CheckSet(set); err == nil || !strings.Contains(err.Error(), "the webhook Webhook/cam:1/MOTION has two tokens") {
		t.Fatalf("one webhook, two tokens: %v", err)
	}
	set[3].Sensors, set[4].Sensors, set[5].Sensors = nil, nil, nil
	key := Control{Datapoint: Ref{"A", "k:1", "PRESS_SHORT"}, Action: ActionArmFull}
	set[0].Controls, set[1].Controls = []Control{key}, []Control{key}
	if err := CheckSet(set); err != nil {
		t.Fatalf("a key in two areas: %v", err)
	}
	set[2].Sensors = []Sensor{{Datapoint: Ref{"A", "k:1", "PRESS_LONG"}, Kind: KindPanic}}
	if err := CheckSet(set); err == nil || !strings.Contains(err.Error(), `the control device A/k:1/PRESS_SHORT of the area "a-a" is on a channel that is a sensor of the area "a-c"`) {
		t.Fatalf("a key that is a control device and a sensor: %v", err)
	}
}

// Texts that need quotes are written so that they read back: quotes, backslashes, words YAML
// takes for something else, numbers, blanks at the ends of an active value's neighbours.
func TestQuoting(t *testing.T) {
	a := NewArea("k", `He said "hi" \ there: #1`)
	a.Sensors = []Sensor{{Datapoint: Ref{"A", "b:1", "C"}, Kind: KindPanic, Name: "null", Active: []any{"12", "on", "a: b", "é", "#x"}}}
	a.Outputs = []Output{{Channel: "A/c:1", Type: OutputLight, On: []AlarmKind{AlarmPanic}, Values: map[string]any{"A": "1e3", "B": "~", "C": 0.25, "D": 1e20, "E": false}}}
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	out := EncodeArea(a)
	b, err := DecodeArea("f", "k", out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("the round trip differs:\n%s", out)
	}
	for _, want := range []string{`name: "He said \"hi\" \\ there: #1"`, `name: "null"`, `- "12"`, `- "on"`, `- "a: b"`, "- é", `- "#x"`, `A: "1e3"`, `B: "~"`, "C: 0.25", "D: 1e+20", "E: false"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("the writer lacks %s:\n%s", want, out)
		}
	}
	// what cannot be a name is escaped all the same, should the writer ever be handed it
	for in, want := range map[string]string{"a\nb": `"a\nb"`, "a\tb": `"a\tb"`, "a\rb": `"a\rb"`, "a\x01b": `"a\x01b"`, "a\u2028b": `"a\u2028b"`, "": `""`} {
		if got := str(in); got != want {
			t.Errorf("%q is written %s", in, got)
		}
	}
	if scalar(struct{}{}) != `"{}"` {
		t.Error("a value that is none")
	}
}
