// Package model is what an area of the alarm system is made of - its sensors, its outputs, its
// times and switches - and the one file format it is kept in (areas/<key>.yaml).
package model

import (
	"fmt"
	"math"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The limits of the model. A file beyond them is refused.
const (
	// MaxAreas is how many areas a system has at most (decisions D-4).
	MaxAreas = 8
	// MaxSensors and MaxOutputs are per area.
	MaxSensors = 250
	MaxOutputs = 32
	// MaxControls is how many control devices - keys, a keypad's codes - an area has at most.
	MaxControls = 64
	// MaxDelay is the longest exit or entry delay.
	MaxDelay = Duration(300 * time.Second)
	// MinAlarmDuration and MaxAlarmDuration bound the time an acoustic output sounds.
	MinAlarmDuration = Duration(20 * time.Second)
	MaxAlarmDuration = Duration(600 * time.Second)
	// MinLightDuration and MaxLightDuration bound the time the optical outputs stay on when
	// nobody disarms.
	MinLightDuration = Duration(time.Minute)
	MaxLightDuration = Duration(60 * time.Minute)
	// MaxAlarmsPerArming bounds how often the outputs start between an arming and the disarm.
	MaxAlarmsPerArming = 10
	// MaxName is the length of a name in characters.
	MaxName = 80
	// MaxActive is how many values a sensor can name as active; MaxValues how many values an
	// output carries.
	MaxActive = 16
	MaxValues = 16
	// The pre-alarm's times: how long its outputs are on, how long no new one starts after
	// it, within which time a second outdoor sensor makes it an alarm, and how long one sensor
	// must stay active to do so (0: it never does).
	MinPrealarmDuration = Duration(10 * time.Second)
	MaxPrealarmDuration = Duration(30 * time.Minute)
	MaxPrealarmCooldown = Duration(time.Hour)
	MinPrealarmWindow   = Duration(10 * time.Second)
	MaxPrealarmWindow   = Duration(10 * time.Minute)
	MinPrealarmSustain  = Duration(30 * time.Second)
	MaxPrealarmSustain  = Duration(30 * time.Minute)
	// MaxFile is the size of a file the reader takes.
	MaxFile = 256 << 10
)

// The defaults of a new area.
const (
	DefaultExitDelayPerimeter = Duration(0)
	DefaultExitDelayFull      = Duration(30 * time.Second)
	DefaultEntryDelay         = Duration(30 * time.Second)
	DefaultAlarmDuration      = Duration(180 * time.Second)
	DefaultLightDuration      = MaxLightDuration
	DefaultAlarmsPerArming    = 3
	DefaultPrealarmDuration   = Duration(5 * time.Minute)
	DefaultPrealarmCooldown   = Duration(5 * time.Minute)
	DefaultPrealarmWindow     = Duration(2 * time.Minute)
	DefaultPrealarmSustain    = Duration(3 * time.Minute)
)

// WebhookInterface is the interface name of a sensor that is no device of the system but an
// address a camera calls: "Webhook/<id>:1/MOTION". Such a sensor carries its secret (Token).
const WebhookInterface = "Webhook"

// WebhookParam is the parameter of every webhook sensor's datapoint.
const WebhookParam = "MOTION"

// Level is one of the two armed levels.
type Level string

// The levels: Hüllschutz (at home - doors and windows) and Vollschutz (away - all sensors).
const (
	LevelPerimeter Level = "perimeter"
	LevelFull      Level = "full"
)

// Levels lists the levels in the order the files have them.
var Levels = []Level{LevelPerimeter, LevelFull}

// SensorKind says what a sensor is.
type SensorKind string

// The sensor kinds.
const (
	KindDoor   SensorKind = "door"
	KindWindow SensorKind = "window"
	KindMotion SensorKind = "motion"
	KindTamper SensorKind = "tamper"
	KindHazard SensorKind = "hazard"
	KindPanic  SensorKind = "panic"
	// KindOutdoor is a sensor outside the house - an outdoor motion detector, a camera that
	// calls a webhook. It raises no alarm but a pre-alarm (Voralarm), and only while the area
	// is armed at full protection.
	KindOutdoor SensorKind = "outdoor"
)

// SensorKinds lists the kinds.
var SensorKinds = []SensorKind{KindDoor, KindWindow, KindMotion, KindTamper, KindHazard, KindPanic, KindOutdoor}

// AlarmKind says what an alarm is about.
type AlarmKind string

// The alarm kinds, in the order the files list them.
const (
	AlarmIntrusion AlarmKind = "intrusion"
	AlarmTamper    AlarmKind = "tamper"
	AlarmPanic     AlarmKind = "panic"
	AlarmHazard    AlarmKind = "hazard"
)

// AlarmKinds lists the alarm kinds.
var AlarmKinds = []AlarmKind{AlarmIntrusion, AlarmTamper, AlarmPanic, AlarmHazard}

// Alarm answers the kind of alarm a sensor of this kind raises.
func (k SensorKind) Alarm() AlarmKind {
	switch k {
	case KindDoor, KindWindow, KindMotion, KindOutdoor:
		// (an outdoor sensor raises a pre-alarm; the alarm it can become is a burglar alarm)
		return AlarmIntrusion
	case KindTamper:
		return AlarmTamper
	case KindHazard:
		return AlarmHazard
	case KindPanic:
		return AlarmPanic
	}
	return AlarmIntrusion
}

// AlwaysActive says whether sensors of this kind are watched whether the area is armed or not,
// without the file saying so: hazard and panic sensors.
func (k SensorKind) AlwaysActive() bool { return k == KindHazard || k == KindPanic }

// ControlAction says what a press of a control device does.
type ControlAction string

// The actions of a control device: arm at one of the two levels, disarm, or raise a panic alarm.
const (
	ActionArmFull      ControlAction = "arm_full"
	ActionArmPerimeter ControlAction = "arm_perimeter"
	ActionDisarm       ControlAction = "disarm"
	ActionPanic        ControlAction = "panic"
)

// ControlActions lists the actions.
var ControlActions = []ControlAction{ActionArmFull, ActionArmPerimeter, ActionDisarm, ActionPanic}

// OutputType says what an output is.
type OutputType string

// The output types: a siren sounds for the alarm duration and shows its optical signal until
// the disarm (at most the light duration); a light is on until the disarm (at most the light
// duration); a switch is on for the alarm duration and counts as acoustic; a player (an MP3
// player) plays its sound for the alarm duration - or its own, shorter one - and counts as
// acoustic too.
const (
	OutputSiren  OutputType = "siren"
	OutputLight  OutputType = "light"
	OutputSwitch OutputType = "switch"
	OutputPlayer OutputType = "player"
)

// OutputTypes lists the output types.
var OutputTypes = []OutputType{OutputSiren, OutputLight, OutputSwitch, OutputPlayer}

// Acoustic says whether the output type counts as acoustic only: on for the alarm duration at
// most, never at a silent alarm.
func (t OutputType) Acoustic() bool { return t == OutputSwitch || t == OutputPlayer }

// The values of a player: its sound file's number (0 is the device's own sound), its volume
// and its own duration in seconds.
const (
	PlayerSound    = "SOUNDFILE"
	PlayerVolume   = "LEVEL"
	PlayerDuration = "DURATION_VALUE"
	// MaxSound is the highest sound file number a player is given: the device's list has 252
	// files, then "random".
	MaxSound = 253
)

var (
	refIface = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,31}$`)
	refAddr  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}:[0-9]{1,3}$`)
	refParam = regexp.MustCompile(`^[A-Za-z0-9_.]{1,64}$`)
)

// Ref names a datapoint: "Interface/ADDRESS:CHANNEL/PARAMETER".
type Ref struct {
	Interface string
	// Address is the channel's address, "ADDRESS:CHANNEL".
	Address string
	Param   string
}

// String writes the reference the way a file has it.
func (r Ref) String() string { return r.Interface + "/" + r.Address + "/" + r.Param }

// Channel is the reference's channel, "Interface/ADDRESS:CHANNEL".
func (r Ref) Channel() string { return r.Interface + "/" + r.Address }

// Device is the reference's device, "Interface/ADDRESS": what the supervision (tamper contact,
// reachability, battery) is about.
func (r Ref) Device() string { return DeviceOf(r.Channel()) }

// ParseRef reads "Interface/ADDRESS:CHANNEL/PARAMETER".
func ParseRef(s string) (Ref, error) {
	p := strings.Split(s, "/")
	if len(p) != 3 || !refIface.MatchString(p[0]) || !refAddr.MatchString(p[1]) || !refParam.MatchString(p[2]) {
		return Ref{}, fmt.Errorf("%q is not a datapoint (Interface/ADDRESS:CHANNEL/PARAMETER)", s)
	}
	return Ref{Interface: p[0], Address: p[1], Param: p[2]}, nil
}

// ParseChannel checks "Interface/ADDRESS:CHANNEL".
func ParseChannel(s string) error {
	p := strings.Split(s, "/")
	if len(p) != 2 || !refIface.MatchString(p[0]) || !refAddr.MatchString(p[1]) {
		return fmt.Errorf("%q is not a channel (Interface/ADDRESS:CHANNEL)", s)
	}
	return nil
}

// DeviceOf answers the device of a channel: "Interface/ADDRESS" of "Interface/ADDRESS:CHANNEL".
func DeviceOf(channel string) string {
	if i := strings.LastIndex(channel, ":"); i >= 0 {
		return channel[:i]
	}
	return channel
}

// InterfaceOf answers the interface of a channel or a device.
func InterfaceOf(channel string) string {
	if i := strings.Index(channel, "/"); i >= 0 {
		return channel[:i]
	}
	return channel
}

// Duration is a delay or a length as a file has it: "30s", "5min", "1h", "1h30min".
type Duration time.Duration

var durationPart = regexp.MustCompile(`^(?:(\d+)h)?(?:(\d+)min)?(?:(\d+)s)?$`)

// maxDuration is the longest duration a file can say: a year. Nothing in the format comes near
// it. The bound holds for each part - so the sum stays inside what a duration can hold - and for
// the sum, so that what is read can be written and read again ("7000h7000000s" is more than a
// year, and its one writing, "8944h26min40s", has a part that is too large).
const maxDuration = 366 * 24 * time.Hour

// ParseDuration reads hours, minutes and seconds, in that order, each optional: "90s", "1h30min".
func ParseDuration(s string) (Duration, error) {
	m := durationPart.FindStringSubmatch(s)
	if m == nil || s == "" {
		return 0, fmt.Errorf("%q is not a duration (like 30s, 5min, 2h or 1h30min)", s)
	}
	var total time.Duration
	for i, unit := range []time.Duration{time.Hour, time.Minute, time.Second} {
		if m[i+1] == "" {
			continue
		}
		n, err := strconv.ParseInt(m[i+1], 10, 64)
		if err != nil || n > int64(maxDuration/unit) {
			return 0, fmt.Errorf("%q is not a duration: a part is too large", s)
		}
		total += time.Duration(n) * unit
	}
	if total > maxDuration {
		return 0, fmt.Errorf("%q is not a duration: it is longer than a year", s)
	}
	return Duration(total), nil
}

// String writes the duration the one way a file has it: whole hours, then minutes, then seconds.
func (d Duration) String() string {
	total := int64(time.Duration(d) / time.Second)
	if total <= 0 {
		return "0s"
	}
	var b strings.Builder
	if h := total / 3600; h > 0 {
		fmt.Fprintf(&b, "%dh", h)
	}
	if m := total % 3600 / 60; m > 0 {
		fmt.Fprintf(&b, "%dmin", m)
	}
	if s := total % 60; s > 0 {
		fmt.Fprintf(&b, "%ds", s)
	}
	return b.String()
}

// Std is the duration as the standard library's.
func (d Duration) Std() time.Duration { return time.Duration(d) }

// ExitDelay holds the exit delay of each level.
type ExitDelay struct {
	Perimeter Duration
	Full      Duration
}

// For answers the exit delay of a level.
func (e ExitDelay) For(l Level) Duration {
	if l == LevelPerimeter {
		return e.Perimeter
	}
	return e.Full
}

// Area is one area (Bereich): a part of the house that is armed and disarmed as one.
type Area struct {
	// Key is the file's name without .yaml: a slug of the name at creation, stable afterwards.
	Key  string
	Name string
	// ExitDelay is the time to leave after arming, per level; 0 arms at once.
	ExitDelay ExitDelay
	// EntryDelay is the time to disarm after a sensor with the entry delay became active.
	EntryDelay Duration
	// AlarmDuration is how long the acoustic outputs sound.
	AlarmDuration Duration
	// LightDuration is how long the optical outputs stay on when nobody disarms.
	LightDuration Duration
	// AlarmsPerArming is how often the outputs start between an arming and the disarm (or the
	// acknowledgement); activations beyond it are logged and kept in the alarm memory only.
	AlarmsPerArming int
	// Silent makes intrusion, tamper and panic alarms silent: nothing acoustic. Hazard alarms
	// (smoke, water) always sound.
	Silent bool
	// UnreachableIsAlarm makes a watched sensor that becomes unreachable while the area is armed
	// a tamper alarm; without it it is a warning and a log entry.
	UnreachableIsAlarm bool
	// RPCMayArm lets clients of the lite-rpc interface arm, disarm, silence and acknowledge.
	// Without it the interface only shows the area (and takes a panic).
	RPCMayArm bool
	// ControlsMayBypass lets a control device arm although sensors are open (they are bypassed
	// and named in the log); without it its arming is refused then.
	ControlsMayBypass bool
	// Prealarm is how the area reacts to its outdoor sensors while it is armed at full
	// protection.
	Prealarm Prealarm
	Sensors  []Sensor
	Outputs  []Output
	Controls []Control
}

// Prealarm is the pre-alarm (Voralarm) of an area: an outdoor sensor that becomes active while
// the area is armed at full protection switches the outputs that say so on for Duration - a
// light inside, as if somebody were at home - and raises no alarm. After it, no new one starts
// for Cooldown. With Escalate it becomes a burglar alarm when a second outdoor sensor becomes
// active within Window of another, or when one stays active for Sustain (0: never by that).
type Prealarm struct {
	Duration Duration
	Cooldown Duration
	Escalate bool
	Window   Duration
	Sustain  Duration
}

// Control is one control device (Bedienteil): a key of a remote or a wall button, or one code of
// a keypad's lock or unlock - a datapoint that reports a press, and what the press does. A
// control device always works: the area's switch for the lite-rpc interface is not about it.
type Control struct {
	Datapoint Ref
	// Name is what the log calls the control device; the datapoint when empty.
	Name   string
	Action ControlAction
}

// Label is the control device's name, or its datapoint when it has none.
func (c *Control) Label() string {
	if c.Name != "" {
		return c.Name
	}
	return c.Datapoint.String()
}

// Sensor is one sensor (Melder): a datapoint and which of its values count as active.
type Sensor struct {
	Datapoint Ref
	// Name is what the log and the refusals call the sensor; the datapoint when empty.
	Name string
	Kind SensorKind
	// Levels are the armed levels the sensor is watched in; none for a sensor that is always
	// active.
	Levels []Level
	// EntryDelay: an activation starts the entry delay instead of the alarm.
	EntryDelay bool
	// Always: watched whether the area is armed or not. Hazard and panic sensors always are.
	Always bool
	// MayBeOpen: the sensor does not block arming while it is active; it is watched from the
	// moment it became inactive.
	MayBeOpen bool
	// Silent makes the alarm of a panic sensor silent.
	Silent bool
	// Active lists the values that count as active (bools, numbers, texts). Empty: true and
	// every number other than 0.
	Active []any
	// Token is the secret of a webhook sensor: who knows it can report motion. Other sensors
	// have none.
	Token string
	// Allow lists the addresses a webhook sensor may be called from: single addresses and
	// ranges ("192.168.1.20", "192.168.1.0/24", "fd00::/8"). Empty: from anywhere.
	Allow []string
}

// MaxAllow is how many addresses and ranges a webhook sensor's list holds.
const MaxAllow = 16

// ParseAllow reads an entry of a webhook sensor's list: an address is the range of itself.
func ParseAllow(s string) (netip.Prefix, error) {
	if a, err := netip.ParseAddr(s); err == nil && a.Zone() == "" {
		return netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()), nil
	}
	p, err := netip.ParsePrefix(s)
	// (an IPv4 range written as an IPv6 one would never hold the IPv4 address a call comes from)
	if err != nil || p != p.Masked() || p.Addr().Is4In6() || p.Addr().Zone() != "" {
		return netip.Prefix{}, fmt.Errorf("%q is neither an address nor a range (like 192.168.1.20 or 192.168.1.0/24)", s)
	}
	return p, nil
}

// Allows says whether a webhook sensor may be called from the address.
func (s *Sensor) Allows(addr netip.Addr) bool {
	if len(s.Allow) == 0 {
		return true
	}
	addr = addr.Unmap()
	for _, e := range s.Allow {
		if p, err := ParseAllow(e); err == nil && p.Contains(addr) {
			return true
		}
	}
	return false
}

// IsWebhook says whether the sensor is an address a camera calls, not a device's datapoint.
func (s *Sensor) IsWebhook() bool { return s.Datapoint.Interface == WebhookInterface }

// Label is the sensor's name, or its datapoint when it has none.
func (s *Sensor) Label() string {
	if s.Name != "" {
		return s.Name
	}
	return s.Datapoint.String()
}

// IsAlways says whether the sensor is watched in every state of the area.
func (s *Sensor) IsAlways() bool { return s.Always || s.Kind.AlwaysActive() }

// InLevel says whether the sensor is watched at the level.
func (s *Sensor) InLevel(l Level) bool {
	for _, x := range s.Levels {
		if x == l {
			return true
		}
	}
	return false
}

// IsActive says whether a value of the datapoint counts as active. Numbers of every Go type
// are numbers.
func (s *Sensor) IsActive(value any) bool {
	if e, ok := value.(Enum); ok {
		// an entry of a list counts by its number or by its name, whichever the file says
		return s.IsActive(float64(e.Index)) || s.IsActive(e.Name)
	}
	v := Normalize(value)
	if len(s.Active) == 0 {
		switch x := v.(type) {
		case bool:
			return x
		case float64:
			return x != 0
		}
		return false
	}
	for _, a := range s.Active {
		if a == v {
			return true
		}
	}
	return false
}

// Enum is a value of a datapoint that is an entry of a list (a rotary handle's CLOSED, TILTED,
// OPEN; a smoke detector's alarm status): its number and its name. The device layer gives such
// values in this form, so an area's file can say either.
type Enum struct {
	Index int
	Name  string
}

// IsValue says whether a sensor's datapoint can have this value: true or false, a number, a
// text, or an entry of a list.
func IsValue(value any) bool {
	if _, ok := value.(Enum); ok {
		return true
	}
	return Normalize(value) != nil
}

// Normalize makes a value one of the three kinds the model knows: bool, float64 or string;
// anything else becomes nil.
func Normalize(value any) any {
	switch x := value.(type) {
	case bool, string:
		return x
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		return x
	case float32:
		return Normalize(float64(x))
	case int:
		return float64(x)
	case int8:
		return float64(x)
	case int16:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case uint:
		return float64(x)
	case uint8:
		return float64(x)
	case uint16:
		return float64(x)
	case uint32:
		return float64(x)
	case uint64:
		return float64(x)
	}
	return nil
}

// Output is one output (Signalgeber): a channel that sounds or lights at an alarm.
type Output struct {
	// Channel is "Interface/ADDRESS:CHANNEL".
	Channel string
	// Name is what the log calls the output; the channel when empty.
	Name string
	Type OutputType
	// On lists the alarm kinds the output reacts to.
	On []AlarmKind
	// NotWhenSilent keeps the output dark at a silent alarm; without it its optical signal
	// shows (an acoustic one never does).
	NotWhenSilent bool
	// Confirm: a siren plays its own tones at arming, disarming and during the delays.
	Confirm bool
	// Prealarm: the output is on during a pre-alarm - a light for the pre-alarm's duration, a
	// switch for at most the alarm duration, a siren with its light signal only (it never
	// sounds for a pre-alarm).
	Prealarm bool
	// Values are the output's own settings (a siren's tone and light pattern), handed to the
	// device layer as they are.
	Values map[string]any
}

// Label is the output's name, or its channel when it has none.
func (o *Output) Label() string {
	if o.Name != "" {
		return o.Name
	}
	return o.Channel
}

// Reacts says whether the output is listed for the alarm kind.
func (o *Output) Reacts(k AlarmKind) bool {
	for _, x := range o.On {
		if x == k {
			return true
		}
	}
	return false
}

// PrealarmTime is how long a pre-alarm's outputs are on: the pre-alarm's duration, and never
// longer than the area's light duration - no light is on for longer than that.
func (a *Area) PrealarmTime() Duration { return min(a.Prealarm.Duration, a.LightDuration) }

// NewArea makes an area with the defaults.
func NewArea(key, name string) *Area {
	return &Area{
		Key:             key,
		Name:            name,
		ExitDelay:       ExitDelay{Perimeter: DefaultExitDelayPerimeter, Full: DefaultExitDelayFull},
		EntryDelay:      DefaultEntryDelay,
		AlarmDuration:   DefaultAlarmDuration,
		LightDuration:   DefaultLightDuration,
		AlarmsPerArming: DefaultAlarmsPerArming,
		Prealarm:        Prealarm{Duration: DefaultPrealarmDuration, Cooldown: DefaultPrealarmCooldown, Window: DefaultPrealarmWindow, Sustain: DefaultPrealarmSustain},
	}
}

// Sensor answers the sensor of a datapoint, nil when the area has none.
func (a *Area) Sensor(datapoint string) *Sensor {
	for i := range a.Sensors {
		if a.Sensors[i].Datapoint.String() == datapoint {
			return &a.Sensors[i]
		}
	}
	return nil
}

// Output answers the output of a channel, nil when the area has none.
func (a *Area) Output(channel string) *Output {
	for i := range a.Outputs {
		if a.Outputs[i].Channel == channel {
			return &a.Outputs[i]
		}
	}
	return nil
}

// Control answers the control device of a datapoint, nil when the area has none.
func (a *Area) Control(datapoint string) *Control {
	for i := range a.Controls {
		if a.Controls[i].Datapoint.String() == datapoint {
			return &a.Controls[i]
		}
	}
	return nil
}

// Clone copies the area deeply.
func (a *Area) Clone() *Area {
	c := *a
	c.Sensors = make([]Sensor, len(a.Sensors))
	for i, s := range a.Sensors {
		s.Levels = append([]Level(nil), s.Levels...)
		s.Active = append([]any(nil), s.Active...)
		s.Allow = append([]string(nil), s.Allow...)
		c.Sensors[i] = s
	}
	c.Outputs = make([]Output, len(a.Outputs))
	for i, o := range a.Outputs {
		o.On = append([]AlarmKind(nil), o.On...)
		if o.Values != nil {
			v := make(map[string]any, len(o.Values))
			for k, x := range o.Values {
				v[k] = x
			}
			o.Values = v
		}
		c.Outputs[i] = o
	}
	c.Controls = append([]Control(nil), a.Controls...)
	return &c
}

func checkName(what, s string, required bool) error {
	if s == "" {
		if required {
			return fmt.Errorf("%s: a name is needed", what)
		}
		return nil
	}
	if !utf8.ValidString(s) || s != strings.TrimSpace(s) || utf8.RuneCountInString(s) > MaxName {
		return fmt.Errorf("%s: the name must be 1 to %d characters without blanks at its ends", what, MaxName)
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 || r == 0xfeff || r == utf8.RuneError {
			return fmt.Errorf("%s: the name holds a character that is not text", what)
		}
	}
	return nil
}

func checkRange(what string, d, min, max Duration) error {
	if d < min || d > max || time.Duration(d)%time.Second != 0 {
		return fmt.Errorf("%s must be from %s to %s, in whole seconds", what, min, max)
	}
	return nil
}

// Check says whether the area is one the engine can run; the reader and the store hold every
// area to it. The lists come back in their canonical order (levels and alarm kinds).
func (a *Area) Check() error {
	if !ValidKey(a.Key) {
		return fmt.Errorf("%q is not a key (lower-case letters, digits and hyphens, at most 48)", a.Key)
	}
	if err := checkName("the area", a.Name, true); err != nil {
		return err
	}
	for _, c := range []struct {
		what     string
		d        Duration
		min, max Duration
	}{
		{"exit_delay.perimeter", a.ExitDelay.Perimeter, 0, MaxDelay},
		{"exit_delay.full", a.ExitDelay.Full, 0, MaxDelay},
		{"entry_delay", a.EntryDelay, 0, MaxDelay},
		{"alarm_duration", a.AlarmDuration, MinAlarmDuration, MaxAlarmDuration},
		{"light_duration", a.LightDuration, MinLightDuration, MaxLightDuration},
	} {
		if err := checkRange(c.what, c.d, c.min, c.max); err != nil {
			return err
		}
	}
	if a.LightDuration < a.AlarmDuration {
		return fmt.Errorf("light_duration must not be shorter than alarm_duration")
	}
	for _, c := range []struct {
		what     string
		d        Duration
		min, max Duration
	}{
		{"prealarm.duration", a.Prealarm.Duration, MinPrealarmDuration, MaxPrealarmDuration},
		{"prealarm.cooldown", a.Prealarm.Cooldown, 0, MaxPrealarmCooldown},
		{"prealarm.window", a.Prealarm.Window, MinPrealarmWindow, MaxPrealarmWindow},
	} {
		if err := checkRange(c.what, c.d, c.min, c.max); err != nil {
			return err
		}
	}
	if a.Prealarm.Sustain != 0 {
		if err := checkRange("prealarm.sustain", a.Prealarm.Sustain, MinPrealarmSustain, MaxPrealarmSustain); err != nil {
			return fmt.Errorf("%v, or 0s for never", err)
		}
	}
	if a.AlarmsPerArming < 1 || a.AlarmsPerArming > MaxAlarmsPerArming {
		return fmt.Errorf("alarms_per_arming must be a whole number from 1 to %d", MaxAlarmsPerArming)
	}
	if len(a.Sensors) > MaxSensors {
		return fmt.Errorf("an area has at most %d sensors", MaxSensors)
	}
	if len(a.Outputs) > MaxOutputs {
		return fmt.Errorf("an area has at most %d outputs", MaxOutputs)
	}
	seen := map[string]bool{}
	for i := range a.Sensors {
		s := &a.Sensors[i]
		what := fmt.Sprintf("sensor %d", i+1)
		if _, err := ParseRef(s.Datapoint.String()); err != nil {
			return fmt.Errorf("%s: %v", what, err)
		}
		what = "sensor " + s.Datapoint.String()
		if seen[s.Datapoint.String()] {
			return fmt.Errorf("%s is there twice", what)
		}
		seen[s.Datapoint.String()] = true
		if err := s.check(what); err != nil {
			return err
		}
	}
	if len(a.Controls) > MaxControls {
		return fmt.Errorf("an area has at most %d control devices", MaxControls)
	}
	sensorChannels := map[string]bool{}
	for i := range a.Sensors {
		sensorChannels[a.Sensors[i].Datapoint.Channel()] = true
	}
	seen = map[string]bool{}
	for i := range a.Controls {
		c := &a.Controls[i]
		what := fmt.Sprintf("control device %d", i+1)
		if _, err := ParseRef(c.Datapoint.String()); err != nil {
			return fmt.Errorf("%s: %v", what, err)
		}
		what = "control device " + c.Datapoint.String()
		if seen[c.Datapoint.String()] {
			return fmt.Errorf("%s is there twice", what)
		}
		seen[c.Datapoint.String()] = true
		if err := c.check(what); err != nil {
			return err
		}
		// one press must not do two things: arm or disarm the area, and raise its panic alarm
		if sensorChannels[c.Datapoint.Channel()] {
			return fmt.Errorf("%s: the channel %s is a sensor of this area; a key is a control device or a sensor, not both", what, c.Datapoint.Channel())
		}
	}
	seen = map[string]bool{}
	for i := range a.Outputs {
		// a switch or a player counts as a sounder and is never on for longer than the alarm
		// duration: at a pre-alarm neither
		if o := &a.Outputs[i]; o.Prealarm && o.Type.Acoustic() && a.Prealarm.Duration > a.AlarmDuration {
			return fmt.Errorf("output %s: a %s is on for the alarm duration at most, so with it as a pre-alarm output prealarm.duration must not be longer than alarm_duration", o.Channel, o.Type)
		}
	}
	for i := range a.Outputs {
		o := &a.Outputs[i]
		what := fmt.Sprintf("output %d", i+1)
		if err := ParseChannel(o.Channel); err != nil {
			return fmt.Errorf("%s: %v", what, err)
		}
		what = "output " + o.Channel
		if seen[o.Channel] {
			return fmt.Errorf("%s is there twice", what)
		}
		seen[o.Channel] = true
		if err := o.check(what); err != nil {
			return err
		}
	}
	return nil
}

func (s *Sensor) check(what string) error {
	if err := checkName(what, s.Name, false); err != nil {
		return err
	}
	known := false
	for _, k := range SensorKinds {
		known = known || k == s.Kind
	}
	if !known {
		return fmt.Errorf("%s: kind %q is not one of door, window, motion, tamper, hazard, panic, outdoor", what, s.Kind)
	}
	levels := map[Level]bool{}
	for _, l := range s.Levels {
		if l != LevelPerimeter && l != LevelFull {
			return fmt.Errorf("%s: level %q is not perimeter or full", what, l)
		}
		if levels[l] {
			return fmt.Errorf("%s: level %q is there twice", what, l)
		}
		levels[l] = true
	}
	sort.Slice(s.Levels, func(i, j int) bool { return s.Levels[i] == LevelPerimeter && s.Levels[j] == LevelFull })
	if s.Kind.AlwaysActive() && s.Always {
		// said twice: the kind says it already
		s.Always = false
	}
	if s.Kind == KindOutdoor {
		// an outdoor sensor is watched at full protection, and nothing else can be said of it
		if len(s.Levels) > 0 || s.EntryDelay || s.Always || s.MayBeOpen || s.Silent {
			return fmt.Errorf("%s: an outdoor sensor is watched at full protection only and has no levels and no switches", what)
		}
	}
	switch {
	case s.IsWebhook() && s.Kind != KindOutdoor:
		return fmt.Errorf("%s: a webhook is an outdoor sensor", what)
	case s.IsWebhook() && (s.Datapoint.Param != WebhookParam || !strings.HasSuffix(s.Datapoint.Address, ":1")):
		return fmt.Errorf("%s: a webhook's datapoint is %s/<id>:1/%s", what, WebhookInterface, WebhookParam)
	case s.IsWebhook() && !tokenPattern.MatchString(s.Token):
		return fmt.Errorf("%s: a webhook needs its token: 32 to 64 letters, digits, - and _", what)
	case s.IsWebhook() && len(s.Active) > 0:
		return fmt.Errorf("%s: every call of a webhook counts, active names nothing", what)
	case !s.IsWebhook() && (s.Token != "" || len(s.Allow) > 0):
		return fmt.Errorf("%s: token and allow are for a webhook (a datapoint %s/<id>:1/%s)", what, WebhookInterface, WebhookParam)
	case len(s.Allow) > MaxAllow:
		return fmt.Errorf("%s: at most %d addresses and ranges in allow", what, MaxAllow)
	}
	for i, e := range s.Allow {
		p, err := ParseAllow(e)
		if err != nil {
			return fmt.Errorf("%s: allow: %v", what, err)
		}
		// the one writing of an entry: an address as itself, a range with its length
		s.Allow[i] = p.String()
		if p.IsSingleIP() {
			s.Allow[i] = p.Addr().String()
		}
		for _, other := range s.Allow[:i] {
			if other == s.Allow[i] {
				return fmt.Errorf("%s: allow: %s is there twice", what, other)
			}
		}
	}
	switch {
	case s.Kind == KindOutdoor:
	case s.IsAlways() && len(s.Levels) > 0:
		return fmt.Errorf("%s: a sensor that is always active has no levels", what)
	case !s.IsAlways() && len(s.Levels) == 0:
		return fmt.Errorf("%s: levels are needed (perimeter, full or both), or always: true", what)
	case s.EntryDelay && s.IsAlways():
		return fmt.Errorf("%s: a sensor that is always active cannot have the entry delay", what)
	case s.EntryDelay && s.Kind == KindTamper:
		return fmt.Errorf("%s: a tamper sensor cannot have the entry delay", what)
	case s.MayBeOpen && s.IsAlways():
		return fmt.Errorf("%s: may_be_open is for sensors that are watched while armed only", what)
	case s.MayBeOpen && s.Kind == KindTamper:
		return fmt.Errorf("%s: a tamper sensor cannot have may_be_open", what)
	case s.Silent && s.Kind != KindPanic:
		return fmt.Errorf("%s: silent is for panic sensors (the area's silent switch covers the others)", what)
	}
	if len(s.Active) > MaxActive {
		return fmt.Errorf("%s: at most %d active values", what, MaxActive)
	}
	for i, v := range s.Active {
		n := Normalize(v)
		if n == nil {
			return fmt.Errorf("%s: an active value must be true, false, a number or text", what)
		}
		if t, ok := n.(string); ok {
			if err := checkName(what+": an active value", t, true); err != nil {
				return err
			}
		}
		for _, w := range s.Active[:i] {
			if w == n {
				return fmt.Errorf("%s: the active value %v is there twice", what, n)
			}
		}
		s.Active[i] = n
	}
	return nil
}

func (c *Control) check(what string) error {
	if err := checkName(what, c.Name, false); err != nil {
		return err
	}
	for _, a := range ControlActions {
		if a == c.Action {
			return nil
		}
	}
	return fmt.Errorf("%s: action %q is not one of arm_full, arm_perimeter, disarm, panic", what, c.Action)
}

func (o *Output) check(what string) error {
	if err := checkName(what, o.Name, false); err != nil {
		return err
	}
	switch o.Type {
	case OutputSiren, OutputLight, OutputSwitch, OutputPlayer:
	default:
		return fmt.Errorf("%s: type %q is not one of siren, light, switch, player", what, o.Type)
	}
	if len(o.On) == 0 && !o.Prealarm {
		return fmt.Errorf("%s: on must name at least one of intrusion, tamper, panic, hazard (or prealarm: true)", what)
	}
	rank := map[AlarmKind]int{}
	for i, k := range AlarmKinds {
		rank[k] = i + 1
	}
	seen := map[AlarmKind]bool{}
	for _, k := range o.On {
		if rank[k] == 0 {
			return fmt.Errorf("%s: %q is not one of intrusion, tamper, panic, hazard", what, k)
		}
		if seen[k] {
			return fmt.Errorf("%s: %q is there twice", what, k)
		}
		seen[k] = true
	}
	sort.Slice(o.On, func(i, j int) bool { return rank[o.On[i]] < rank[o.On[j]] })
	if o.Confirm && o.Type != OutputSiren {
		return fmt.Errorf("%s: confirm is for sirens", what)
	}
	if o.NotWhenSilent && o.Type.Acoustic() {
		return fmt.Errorf("%s: a %s counts as acoustic and is never on at a silent alarm; not_when_silent is for sirens and lights", what, o.Type)
	}
	if len(o.Values) > MaxValues {
		return fmt.Errorf("%s: at most %d values", what, MaxValues)
	}
	for k, v := range o.Values {
		if !refParam.MatchString(k) {
			return fmt.Errorf("%s: %q is not a parameter's name", what, k)
		}
		n := Normalize(v)
		if n == nil {
			return fmt.Errorf("%s: the value of %s must be true, false, a number or text", what, k)
		}
		if t, ok := n.(string); ok {
			if err := checkName(what+": the value of "+k, t, true); err != nil {
				return err
			}
		}
		o.Values[k] = n
	}
	if o.Type == OutputPlayer {
		return o.checkPlayer(what)
	}
	return nil
}

// checkPlayer holds a player's values to what it takes: a sound file's number, a volume above
// 0, its own duration in whole seconds within the longest an alarm sounds.
func (o *Output) checkPlayer(what string) error {
	for k, v := range o.Values {
		n, isNum := v.(float64)
		switch {
		case k == PlayerSound && (!isNum || n < 0 || n > MaxSound || n != math.Trunc(n)):
			return fmt.Errorf("%s: %s must be a sound file's number from 0 to %d", what, k, MaxSound)
		case k == PlayerVolume && (!isNum || !(n > 0) || n > 1):
			return fmt.Errorf("%s: %s (the volume) must be more than 0 and at most 1", what, k)
		case k == PlayerDuration && (!isNum || n < 1 || n > MaxAlarmDuration.Std().Seconds() || n != math.Trunc(n)):
			return fmt.Errorf("%s: %s must be whole seconds from 1 to %d", what, k, int(MaxAlarmDuration.Std().Seconds()))
		case k != PlayerSound && k != PlayerVolume && k != PlayerDuration:
			return fmt.Errorf("%s: %s is not a value of a player (%s, %s, %s)", what, k, PlayerSound, PlayerVolume, PlayerDuration)
		}
	}
	return nil
}

// CheckSet holds the areas of one system to what no single file can say: at most MaxAreas of
// them, no output in two areas (one area's disarm would stop the other's alarm), and no key
// that is a control device of one area and a sensor of another (one press would arm or disarm
// here and raise a panic alarm there). A key may be a control device of several areas.
func CheckSet(areas []*Area) error {
	if len(areas) > MaxAreas {
		return fmt.Errorf("a system has at most %d areas", MaxAreas)
	}
	owner := map[string]string{}
	keys := map[string]bool{}
	for _, a := range areas {
		if keys[a.Key] {
			return fmt.Errorf("the area %q is there twice", a.Key)
		}
		keys[a.Key] = true
		for i := range a.Outputs {
			ch := a.Outputs[i].Channel
			if other, taken := owner[ch]; taken {
				return fmt.Errorf("the output %s belongs to the area %q and cannot also be one of %q", ch, other, a.Key)
			}
			owner[ch] = a.Key
		}
	}
	// a webhook's token names one datapoint in the whole system, and a datapoint has one token
	tokenOf, pointOf := map[string]string{}, map[string]string{}
	for _, a := range areas {
		for i := range a.Sensors {
			s := &a.Sensors[i]
			if !s.IsWebhook() {
				continue
			}
			dp := s.Datapoint.String()
			if other, known := pointOf[s.Token]; known && other != dp {
				return fmt.Errorf("the webhooks %s and %s have the same token", other, dp)
			}
			if other, known := tokenOf[dp]; known && other != s.Token {
				return fmt.Errorf("the webhook %s has two tokens (it is a sensor of two areas: give it the same in both)", dp)
			}
			pointOf[s.Token], tokenOf[dp] = dp, s.Token
		}
	}
	sensorOf := map[string]string{}
	for _, a := range areas {
		for i := range a.Sensors {
			if ch := a.Sensors[i].Datapoint.Channel(); sensorOf[ch] == "" {
				sensorOf[ch] = a.Key
			}
		}
	}
	for _, a := range areas {
		for i := range a.Controls {
			c := &a.Controls[i]
			if other := sensorOf[c.Datapoint.Channel()]; other != "" {
				return fmt.Errorf("the control device %s of the area %q is on a channel that is a sensor of the area %q; a key is a control device or a sensor, not both", c.Datapoint.String(), a.Key, other)
			}
		}
	}
	return nil
}

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{32,64}$`)

var keyPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,46}[a-z0-9])?$`)

// ValidKey says whether s can be a key: lower-case letters, digits and hyphens, 1 to 48
// characters, no hyphen at either end, no two in a row.
func ValidKey(s string) bool { return keyPattern.MatchString(s) && !strings.Contains(s, "--") }

var slugReplace = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss",
	"é", "e", "è", "e", "ê", "e", "á", "a", "à", "a", "â", "a", "ó", "o", "ò", "o", "ô", "o", "ú", "u", "ù", "u", "û", "u",
	"í", "i", "ì", "i", "î", "i", "ç", "c", "ñ", "n", "å", "a", "ø", "o", "æ", "ae")

// Slug makes a key of a name: "Haus und Garten" becomes "haus-und-garten". Whatever is not a
// letter or a digit becomes one hyphen; a name without any gives "x".
func Slug(name string) string {
	s := slugReplace.Replace(strings.ToLower(name))
	var b strings.Builder
	hyphen := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if hyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			hyphen = false
			b.WriteRune(r)
			continue
		}
		hyphen = true
	}
	out := b.String()
	if len(out) > 48 {
		out = strings.TrimRight(out[:48], "-")
	}
	if out == "" {
		return "x"
	}
	return out
}
