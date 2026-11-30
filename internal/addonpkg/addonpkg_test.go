// Package addonpkg tests what the addon ships beside the daemon: the package's files and the
// documents.
package addonpkg

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-alarm/internal/device"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
	"github.com/openccu-lite/lite-addon-alarm/internal/rpciface"
	"github.com/openccu-lite/lite-addon-alarm/internal/watchdog"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile("../../" + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestManifest(t *testing.T) {
	var m struct {
		Format      int               `json:"format"`
		ID          string            `json:"id"`
		Name        string            `json:"name"`
		Description map[string]string `json:"description"`
		Requires    struct {
			Architectures []string `json:"architectures"`
		} `json:"requires"`
		UI struct {
			Icon          string `json:"icon"`
			IconDark      string `json:"icon_dark"`
			SettingsURL   string `json:"settings_url"`
			SessionHeader bool   `json:"session_header"`
		} `json:"ui"`
		Runtime struct {
			Daemon bool     `json:"daemon"`
			Root   bool     `json:"root"`
			Ports  []int    `json:"ports"`
			Caps   []string `json:"capabilities"`
			Scopes []string `json:"api_scopes"`
			RPC    struct {
				Name string `json:"name"`
				Port int    `json:"port"`
			} `json:"rpc_interface"`
			Watchdog int               `json:"watchdog_seconds"`
			Note     map[string]string `json:"note"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal([]byte(read(t, "addon/openccu-lite.json")), &m); err != nil {
		t.Fatal(err)
	}
	if m.Format != 1 || m.ID != "alarm" || m.Name == "" || m.Description["de"] == "" || m.Description["en"] == "" || m.Runtime.Note["de"] == "" || m.Runtime.Note["en"] == "" {
		t.Fatalf("the manifest: %+v", m)
	}
	// confined, no port, no capability: the alarm system needs nothing of the system
	if !m.Runtime.Daemon || m.Runtime.Root || len(m.Runtime.Ports) != 0 || len(m.Runtime.Caps) != 0 {
		t.Fatalf("the runtime: %+v", m.Runtime)
	}
	if strings.Join(m.Requires.Architectures, " ") != "aarch64 x86_64 armv7l" {
		t.Fatalf("architectures: %v", m.Requires.Architectures)
	}
	// the page: behind the system's session, proxied to the daemon's loopback port, which is the
	// one the daemon listens on by default
	if m.UI.SettingsURL != "/addons/alarm/" || !m.UI.SessionHeader || strings.Join(m.Runtime.Scopes, " ") != "rpc:operate rpc:configure meta:read meta:interface" {
		t.Fatalf("the page in the manifest: %+v %v", m.UI, m.Runtime.Scopes)
	}
	// the interface process: the name and the loopback port the code has (below the ports
	// Linux hands out to outgoing connections), and the scope its names need
	// the watchdog time: what the daemon's signs of life are made for - two of them fit into it
	if m.Runtime.Watchdog != watchdog.Seconds || m.Runtime.Watchdog < 10 || m.Runtime.Watchdog > 600 {
		t.Fatalf("the manifest's watchdog_seconds: %d, the code has %d", m.Runtime.Watchdog, watchdog.Seconds)
	}
	if m.Runtime.RPC.Name != rpciface.Interface || m.Runtime.RPC.Port != rpciface.Port || rpciface.Port >= 32768 || rpciface.Port < 1024 {
		t.Fatalf("the interface in the manifest: %+v, the code has %s on %d", m.Runtime.RPC, rpciface.Interface, rpciface.Port)
	}
	proxy := read(t, "addon/alarm/etc/lighttpd.conf")
	port := regexp.MustCompile(`"host" => "127\.0\.0\.1", "port" => (\d+)`).FindStringSubmatch(proxy)
	if port == nil || !strings.Contains(proxy, `"/addons/alarm/" =>`) || !strings.Contains(read(t, "cmd/alarm/main.go"), `fs.Int("port", `+port[1]+`,`) {
		t.Fatalf("the proxy rule and the daemon's port: %v", port)
	}
	if a, b := read(t, "addon/static/lighttpd-error-503.html"), read(t, "addon/alarm/www/lighttpd-error-503.html"); a != b || !strings.Contains(a, "Alarm") {
		t.Error("the 503 page")
	}
	for _, icon := range []string{m.UI.Icon, m.UI.IconDark} {
		if !strings.HasPrefix(read(t, "addon/"+icon), "<svg ") {
			t.Errorf("%s is no SVG", icon)
		}
	}
	// user-facing text says "the system", never "the box"
	if all := read(t, "addon/openccu-lite.json"); strings.Contains(strings.ToLower(all), "box") {
		t.Error(`the manifest says "box"`)
	}
}

func TestScripts(t *testing.T) {
	for _, s := range []string{"addon/update_script", "addon/alarm/rc.d", "scripts/build.sh", "scripts/coverage.sh", "scripts/lint.sh", "scripts/fuzz.sh", "scripts/dev-serve.sh", "scripts/screenshots.sh"} {
		st, err := os.Stat("../../" + s)
		if err != nil || st.Mode()&0o111 == 0 {
			t.Errorf("%s is not executable: %v", s, err)
		}
		if out, err := exec.Command("sh", "-n", "../../"+s).CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", s, err, out)
		}
	}
	// the data survives an update and an uninstall
	for _, s := range []string{"addon/update_script", "addon/alarm/rc.d"} {
		for _, line := range strings.Split(read(t, s), "\n") {
			if strings.Contains(line, "rm ") && strings.Contains(line, "$CONF_DIR/addons/$ADDON") && !strings.Contains(line, "www") {
				t.Errorf("%s removes the data: %s", s, line)
			}
		}
	}
	if rc := read(t, "addon/alarm/rc.d"); !strings.Contains(rc, `"schema":1`) || !strings.Contains(rc, "-conf-dir $CONF_DIR/addons/$ADDON") {
		t.Error("the service script: the status line or the data directory")
	}
	// every fuzz target of the code is in the script that runs them
	fuzz := read(t, "scripts/fuzz.sh")
	for _, f := range []string{"internal/model/fuzz_test.go", "internal/engine/state_test.go", "internal/engine/properties_test.go", "internal/device/fuzz_test.go", "internal/device/walk_test.go", "internal/rpciface/iface_test.go"} {
		for _, m := range regexp.MustCompile(`(?m)^func (Fuzz\w+)\(`).FindAllStringSubmatch(read(t, f), -1) {
			if !strings.Contains(fuzz, ":"+m[1]) {
				t.Errorf("scripts/fuzz.sh does not run %s", m[1])
			}
		}
	}
}

var (
	heading = regexp.MustCompile(`(?m)^#{1,3} `)
	yamlDoc = regexp.MustCompile("(?s)```yaml\n(.*?)```")
	codeish = regexp.MustCompile("`[^`\n]+`")
)

// The documents come in German and English with the same shape, and what they show is true:
// the example is a file the reader takes and the writer writes, every key, state and log event
// they name exists, and every one that exists is named.
func TestDocuments(t *testing.T) {
	pairs := [][2]string{{"docs/de/dateiformat.md", "docs/en/file-format.md"}, {"docs/de/zustandsautomat.md", "docs/en/state-machine.md"}, {"docs/de/geraete.md", "docs/en/devices.md"}, {"README.md", "README.en.md"}}
	for _, p := range pairs {
		de, en := read(t, p[0]), read(t, p[1])
		if a, b := len(heading.FindAllString(de, -1)), len(heading.FindAllString(en, -1)); a != b || a == 0 {
			t.Errorf("%s has %d headings, %s %d", p[0], a, p[1], b)
		}
		if a, b := strings.Count(de, "\n|"), strings.Count(en, "\n|"); a != b {
			t.Errorf("%s has %d table rows, %s %d", p[0], a, p[1], b)
		}
		// the same code words in both
		words := func(s string) map[string]bool {
			m := map[string]bool{}
			for _, w := range codeish.FindAllString(s, -1) {
				m[w] = true
			}
			return m
		}
		dw, ew := words(de), words(en)
		for w := range ew {
			if !dw[w] && !strings.Contains(w, "Interface") && !strings.Contains(w, ".md") {
				t.Errorf("%s lacks %s, which %s has", p[0], w, p[1])
			}
		}
		for _, text := range []string{de, en} {
			if strings.Contains(text, "Skript") || strings.Contains(strings.ToLower(text), "the box") || strings.Contains(text, "die Box") {
				t.Errorf("%s / %s: wording (Script, the system)", p[0], p[1])
			}
		}
	}
	canonical := read(t, "internal/model/testdata/haus.yaml")
	for _, f := range []string{"docs/de/dateiformat.md", "docs/en/file-format.md"} {
		doc := read(t, f)
		m := yamlDoc.FindStringSubmatch(doc)
		if m == nil {
			t.Fatalf("%s has no example", f)
		}
		if m[1] != canonical {
			t.Errorf("%s: the example is not internal/model/testdata/haus.yaml", f)
		}
		a, err := model.DecodeArea(f, "haus", []byte(m[1]))
		if err != nil {
			t.Fatalf("%s: the example is refused: %v", f, err)
		}
		if string(model.EncodeArea(a)) != m[1] {
			t.Errorf("%s: the example is not in the writer's form", f)
		}
		// every key the writer can write is in the document
		full := model.NewArea("k", "K")
		full.Sensors = []model.Sensor{{Datapoint: model.Ref{Interface: "A", Address: "b:1", Param: "C"}, Name: "n", Kind: model.KindDoor, Levels: []model.Level{model.LevelFull}, EntryDelay: true, MayBeOpen: true, Active: []any{1.0}},
			{Datapoint: model.Ref{Interface: "A", Address: "b:2", Param: "C"}, Kind: model.KindPanic, Silent: true}, {Datapoint: model.Ref{Interface: "A", Address: "b:3", Param: "C"}, Kind: model.KindDoor, Always: true},
			{Datapoint: model.Ref{Interface: model.WebhookInterface, Address: "cam:1", Param: model.WebhookParam}, Kind: model.KindOutdoor, Token: strings.Repeat("t", 40), Allow: []string{"10.0.0.0/8"}}}
		full.Outputs = []model.Output{{Channel: "A/c:1", Name: "n", Type: model.OutputSiren, On: []model.AlarmKind{model.AlarmHazard}, NotWhenSilent: true, Confirm: true, Prealarm: true, Values: map[string]any{"X": 1.0}}}
		full.Controls = []model.Control{{Datapoint: model.Ref{Interface: "A", Address: "k:1", Param: "PRESS_SHORT"}, Name: "n", Action: model.ActionDisarm}}
		if err := full.Check(); err != nil {
			t.Fatal(err)
		}
		// the former names of two switches are still read, and the document says so
		for _, former := range []string{"rpc_may_disarm", "programs_may_bypass"} {
			if !strings.Contains(doc, "`"+former+"`") {
				t.Errorf("%s does not say that %s is still read", f, former)
			}
			if _, err := model.DecodeArea(f, "k", []byte("name: K\n"+former+": true\n")); err != nil {
				t.Errorf("%s is not read any more: %v", former, err)
			}
		}
		for _, k := range regexp.MustCompile(`(?m)^[ -]*([a-z_]+):`).FindAllStringSubmatch(string(model.EncodeArea(full)), -1) {
			if !strings.Contains(doc, "`"+k[1]+"`") && !strings.Contains(doc, "."+k[1]+"`") && !strings.Contains(doc, "`"+k[1]+".") {
				t.Errorf("%s does not explain the key %s", f, k[1])
			}
		}
		for _, lists := range [][]string{kinds(model.SensorKinds), kinds(model.AlarmKinds), kinds(model.OutputTypes), kinds(model.Levels), kinds(model.ControlActions)} {
			for _, w := range lists {
				if !strings.Contains(doc, "`"+w+"`") {
					t.Errorf("%s does not name %s", f, w)
				}
			}
		}
	}
	for _, f := range []string{"docs/de/zustandsautomat.md", "docs/en/state-machine.md"} {
		doc := read(t, f)
		for s := engine.StatusDisarmed; s <= engine.StatusTriggered; s++ {
			if !strings.Contains(doc, "`"+s.String()+"`") {
				t.Errorf("%s does not name the state %s", f, s)
			}
		}
		for _, ev := range logEvents(t) {
			if !strings.Contains(doc, "`"+ev+"`") {
				t.Errorf("%s does not explain the log event %s", f, ev)
			}
		}
	}
}

// The document of the devices names what the device layer does, as the code has it: every
// channel type that is a sensor, every datapoint an output is driven with, every tone's entries,
// the defaults and the times.
// The guide's chapter about the interface names every datapoint the area's device has, every
// entry of its lists, the device's type and the interface's name - in both languages.
func TestInterfaceDocuments(t *testing.T) {
	for _, p := range []string{"docs/de/handbuch.md", "docs/en/guide.md"} {
		doc := read(t, p)
		names := append(rpciface.ParamNames(), rpciface.TypeArea)
		names = append(names, rpciface.States...)
		names = append(names, rpciface.ArmTargets...)
		names = append(names, rpciface.ArmLevels...)
		names = append(names, rpciface.AlarmKinds...)
		for _, name := range names {
			if !strings.Contains(doc, "`"+name+"`") {
				t.Errorf("%s does not name %s", p, name)
			}
		}
		if !strings.Contains(doc, "**"+rpciface.Interface+"**") {
			t.Errorf("%s does not name the interface", p)
		}
	}
	// what the datapoints of the interface are called by another addon's rules is in the code once
	if len(rpciface.ParamNames()) != 13 {
		t.Errorf("the device has %d datapoints: the guide's table and this test follow", len(rpciface.ParamNames()))
	}
}

func TestDeviceDocuments(t *testing.T) {
	for _, f := range []string{"docs/de/geraete.md", "docs/en/devices.md"} {
		doc := read(t, f)
		words := device.SensorChannelTypes()
		words = append(words, device.ControlChannelTypes()...)
		words = append(words, "PRESS_SHORT", "PRESS_LOCK", "PRESS_UNLOCK", "PRESS_LONG")
		words = append(words, device.ParamAcoustic, device.ParamOptical, device.ParamDurationUnit, device.ParamDurationValue,
			device.ParamState, device.ParamLevel, device.ParamOnTime, device.AcousticOff, device.OpticalOff, device.DefaultTone, device.DefaultLight,
			device.ParamSoundfile, device.ParamRepetitions, device.PlayerRepetitions, device.RepetitionsEndless, "ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER",
			"SABOTAGE", "ERROR", "ERROR_SABOTAGE", "UNREACH", "LOW_BAT", "LOWBAT", "rpc:operate", "rpc:configure", "reportValueUsage")
		for _, tone := range device.Tones {
			a, o := device.ToneEntries(tone)
			words = append(words, a)
			if o != "" {
				words = append(words, o)
			}
		}
		words = append(words, kinds(model.OutputTypes)...)
		for _, w := range words {
			if !strings.Contains(doc, "`"+w+"`") {
				t.Errorf("%s does not name %s", f, w)
			}
		}
		// the numbers
		comma := func(s string) string {
			if strings.HasPrefix(f, "docs/de/") {
				return strings.Replace(s, ".", ",", 1)
			}
			return s
		}
		for _, n := range []string{
			comma(fmt.Sprintf("%.1f s", device.DefaultGap.Seconds())),
			fmt.Sprintf("%.0f %%", device.DutyCycleLimit),
			fmt.Sprintf("%d %s", int(model.MaxAlarmDuration.Std().Minutes()), map[bool]string{true: "Minuten", false: "minutes"}[strings.HasPrefix(f, "docs/de/")]),
		} {
			if !strings.Contains(doc, n) {
				t.Errorf("%s does not say %q", f, n)
			}
		}
	}
	// the manifest asks for what the device layer uses (and the page's picker: the names), and
	// for nothing more
	var m struct {
		Runtime struct {
			Needs  []string `json:"needs"`
			Scopes []string `json:"api_scopes"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal([]byte(read(t, "addon/openccu-lite.json")), &m); err != nil {
		t.Fatal(err)
	}
	if strings.Join(m.Runtime.Scopes, " ") != "rpc:operate rpc:configure meta:read meta:interface" || strings.Join(m.Runtime.Needs, " ") != "rfd hmipserver" {
		t.Errorf("the manifest's scopes and start order: %+v", m.Runtime)
	}
}

func kinds[T ~string](list []T) []string {
	out := make([]string, len(list))
	for i, k := range list {
		out[i] = string(k)
	}
	return out
}

// logEvents reads the log's events from the engine's source: the constants of LogEvent.
func logEvents(t *testing.T) []string {
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^\tLog\w+\s+LogEvent = "(\w+)"`).FindAllStringSubmatch(read(t, "internal/engine/types.go"), -1) {
		out = append(out, m[1])
	}
	if len(out) < 20 {
		t.Fatalf("only %d log events found in the source", len(out))
	}
	return out
}
