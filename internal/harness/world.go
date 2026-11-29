package harness

import (
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Start is the time every World begins at.
var Start = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// The sources of the tests.
var (
	User   = engine.Source{Kind: engine.SourceUser, Name: "admin"}
	Device = engine.Source{Kind: engine.SourceDevice, Name: "Schlüsselbund"}
	RPC    = engine.Source{Kind: engine.SourceRPC, Name: "hm2mqtt"}
)

// World is an engine with everything around it faked.
type World struct {
	T      testing.TB
	Clock  *clock.FakeClock
	Out    *Recorder
	Store  *MemStore
	Engine *engine.Engine
	Areas  []*model.Area
	// values are the sensors' last values and conditions the devices' last reports, given to
	// the engine again after a restart the way the device layer reads them at its start.
	values     map[string]any
	order      []string
	conditions map[condKey]bool
	condOrder  []condKey
}

type condKey struct {
	device string
	cond   engine.Condition
}

// NewWorld starts an engine with the areas.
func NewWorld(t testing.TB, areas ...*model.Area) *World {
	t.Helper()
	w := &World{T: t, Clock: clock.NewFakeClock(Start), Store: NewMemStore(), Areas: areas,
		values: map[string]any{}, conditions: map[condKey]bool{}}
	w.Out = NewRecorder(w.Clock.Now)
	w.boot()
	return w
}

func (w *World) boot() {
	w.T.Helper()
	e, err := engine.New(w.Clock, w.Store, w.Out, w.Areas)
	if err != nil {
		w.T.Fatalf("starting the engine: %v", err)
	}
	w.Engine = e
}

// Restart ends the engine as a kill does - nothing is told, nothing is written - and starts a
// new one on what the store kept. The sensors' values are not given again; Replay does that.
func (w *World) Restart() {
	w.T.Helper()
	w.Engine.Close()
	w.boot()
}

// Replay gives the engine every sensor's last value and every device's last report, as the
// device layer does after a start.
func (w *World) Replay() {
	for _, k := range w.condOrder {
		w.Engine.Supervision(k.device, k.cond, w.conditions[k])
	}
	for _, dp := range w.order {
		w.Engine.Sensor(dp, w.values[dp])
	}
}

// Sensor gives a sensor's value and remembers it for Replay.
func (w *World) Sensor(datapoint string, value any) {
	if _, known := w.values[datapoint]; !known {
		w.order = append(w.order, datapoint)
	}
	w.values[datapoint] = value
	w.Engine.Sensor(datapoint, value)
}

// Press gives a press of a control device. A press is an event, not a value: it is not given
// again by Replay.
func (w *World) Press(datapoint string) { w.Engine.Control(datapoint) }

// Hook gives a call of a webhook sensor. A call is an event, not a value: it is not given
// again by Replay.
func (w *World) Hook(datapoint string) { w.Engine.Hook(datapoint) }

// Supervision gives a device's report and remembers it for Replay.
func (w *World) Supervision(device string, c engine.Condition, on bool) {
	k := condKey{device, c}
	if _, known := w.conditions[k]; !known {
		w.condOrder = append(w.condOrder, k)
	}
	w.conditions[k] = on
	w.Engine.Supervision(device, c, on)
}

// Advance moves the clock; the timers that come due run.
func (w *World) Advance(d time.Duration) { w.Clock.Advance(d) }

// View answers an area, failing the test when it is not there.
func (w *World) View(key string) engine.View {
	w.T.Helper()
	v, ok := w.Engine.View(key)
	if !ok {
		w.T.Fatalf("no area %q", key)
	}
	return v
}

// Log answers the events of an area's log, oldest first.
func (w *World) Log(key string) []engine.Entry {
	w.T.Helper()
	l, err := w.Engine.Log(key, 0)
	if err != nil {
		w.T.Fatalf("the log of %q: %v", key, err)
	}
	return l
}

// The fixture's addresses.
const (
	Door       = "HmIP-RF/000A0000000001:1/STATE"
	Window     = "HmIP-RF/000A0000000002:1/STATE"
	Motion     = "HmIP-RF/000A0000000003:1/MOTION"
	Tilt       = "HmIP-RF/000A0000000004:1/STATE"
	Smoke      = "HmIP-RF/000A0000000005:1/SMOKE_DETECTOR_ALARM_STATUS"
	PanicKey   = "HmIP-RF/000A0000000006:1/PRESS_LONG"
	SilentKey  = "HmIP-RF/000A0000000006:2/PRESS_LONG"
	TamperLoop = "BidCos-RF/OEQ0000007:1/STATE"
	Safe       = "HmIP-RF/000A0000000008:1/STATE"
	// the outdoor sensors: a motion detector in the garden, and a camera that calls a webhook
	Garden = "HmIP-RF/000A0000000009:1/MOTION"
	Camera = "Webhook/kamera-einfahrt:1/MOTION"
	Siren  = "HmIP-RF/000B0000000001:3"
	Lamp   = "HmIP-RF/000B0000000002:4"
	Relay  = "BidCos-RF/OEQ0000003:1"
	Strobe = "HmIP-RF/000B0000000004:3"
	// an MP3 player (HmIP-MP3P), its first sound channel
	Player = "HmIP-RF/000B0000000005:2"

	// the control devices: the four keys of a key fob, and the first code of a keypad
	KeyFull      = "HmIP-RF/000E0000000001:1/PRESS_SHORT"
	KeyPerimeter = "HmIP-RF/000E0000000001:2/PRESS_SHORT"
	KeyDisarm    = "HmIP-RF/000E0000000001:3/PRESS_SHORT"
	KeyPanic     = "HmIP-RF/000E0000000001:4/PRESS_SHORT"
	PadLock      = "HmIP-RF/000F0000000001:1/PRESS_LOCK"
	PadUnlock    = "HmIP-RF/000F0000000001:2/PRESS_UNLOCK"

	WindowDevice = "HmIP-RF/000A0000000002"
	SirenDevice  = "HmIP-RF/000B0000000001"
	FobDevice    = "HmIP-RF/000E0000000001"
	PadDevice    = "HmIP-RF/000F0000000001"
)

func ref(s string) model.Ref {
	r, err := model.ParseRef(s)
	if err != nil {
		panic(err)
	}
	return r
}

// CameraToken is the secret of the fixture's webhook sensor.
const CameraToken = "0123456789abcdefghijklmnopqrstuvwxyzABCDEF"

// House is the fixture area "haus": one sensor of every kind and with every switch - two of
// them outdoors, a motion detector and a camera's webhook -, one output of every type (the
// lamp in the hall is on at a pre-alarm too), a key fob with a key for every action and a
// keypad's first code. Exit delay 30 s at full protection and none at perimeter, entry delay 30 s,
// alarm duration 180 s, light duration 60 min, three alarms per arming.
func House() *model.Area {
	a := model.NewArea("haus", "Haus")
	both := []model.Level{model.LevelPerimeter, model.LevelFull}
	a.Sensors = []model.Sensor{
		{Datapoint: ref(Door), Name: "Haustür", Kind: model.KindDoor, Levels: both, EntryDelay: true},
		{Datapoint: ref(Window), Name: "Fenster Küche", Kind: model.KindWindow, Levels: both},
		{Datapoint: ref(Motion), Name: "Bewegung Flur", Kind: model.KindMotion, Levels: []model.Level{model.LevelFull}},
		{Datapoint: ref(Tilt), Name: "Fenster Bad", Kind: model.KindWindow, Levels: both, MayBeOpen: true},
		{Datapoint: ref(Smoke), Name: "Rauchmelder Flur", Kind: model.KindHazard, Active: []any{1.0, 3.0, "PRIMARY_ALARM"}},
		{Datapoint: ref(PanicKey), Name: "Paniktaster", Kind: model.KindPanic},
		{Datapoint: ref(SilentKey), Name: "Stiller Taster", Kind: model.KindPanic, Silent: true},
		{Datapoint: ref(TamperLoop), Name: "Sabotagelinie", Kind: model.KindTamper, Levels: both},
		{Datapoint: ref(Safe), Name: "Tresor", Kind: model.KindDoor, Always: true},
		{Datapoint: ref(Garden), Name: "Bewegung Garten", Kind: model.KindOutdoor},
		{Datapoint: ref(Camera), Name: "Kamera Einfahrt", Kind: model.KindOutdoor, Token: CameraToken},
	}
	all := []model.AlarmKind{model.AlarmIntrusion, model.AlarmTamper, model.AlarmPanic, model.AlarmHazard}
	a.Outputs = []model.Output{
		{Channel: Siren, Name: "Sirene Flur", Type: model.OutputSiren, On: all, Confirm: true,
			Values: map[string]any{"ACOUSTIC_ALARM_SELECTION": "FREQUENCY_RISING"}},
		{Channel: Lamp, Name: "Licht Flur", Type: model.OutputLight, On: all, Prealarm: true},
		{Channel: Relay, Name: "Außensirene", Type: model.OutputSwitch, On: []model.AlarmKind{model.AlarmIntrusion, model.AlarmHazard}},
		{Channel: Strobe, Name: "Blitzleuchte", Type: model.OutputSiren, On: []model.AlarmKind{model.AlarmIntrusion, model.AlarmPanic}, NotWhenSilent: true},
		{Channel: Player, Name: "Ansage Flur", Type: model.OutputPlayer, On: []model.AlarmKind{model.AlarmIntrusion, model.AlarmPanic},
			Values: map[string]any{model.PlayerSound: 3.0, model.PlayerVolume: 0.6}},
	}
	a.Controls = []model.Control{
		{Datapoint: ref(KeyFull), Name: "Schlüsselbund Vollschutz", Action: model.ActionArmFull},
		{Datapoint: ref(KeyPerimeter), Name: "Schlüsselbund Hüllschutz", Action: model.ActionArmPerimeter},
		{Datapoint: ref(KeyDisarm), Name: "Schlüsselbund Unscharf", Action: model.ActionDisarm},
		{Datapoint: ref(KeyPanic), Name: "Schlüsselbund Panik", Action: model.ActionPanic},
		{Datapoint: ref(PadLock), Name: "Keypad Code 1", Action: model.ActionArmFull},
		{Datapoint: ref(PadUnlock), Action: model.ActionDisarm},
	}
	if err := a.Check(); err != nil {
		panic(err)
	}
	return a
}

// Quiet gives every sensor of the area its inactive value, as after the device layer read
// them at a start with everything closed. (A webhook has no value.)
func (w *World) Quiet(a *model.Area) {
	for i := range a.Sensors {
		if !a.Sensors[i].IsWebhook() {
			w.Sensor(a.Sensors[i].Datapoint.String(), false)
		}
	}
}
