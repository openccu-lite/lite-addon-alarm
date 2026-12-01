// Package engine is the alarm system's state machine: one small machine per area that takes
// commands (arm, disarm, silence, acknowledge, panic), what the sensors and their devices
// report, and the passing of time, and answers with commands for the outputs, entries for the
// alarm log and the state to keep.
//
// The package does no device I/O. Sensor values and supervision reports come in through the
// Engine's methods, output commands go out through the Outputs interface, and the state and the
// log are kept through the Store interface; the tests give fakes for all three and a clock they
// move by hand.
//
// Three promises are kept by construction and held by the tests in every state:
//
//   - every command that switches an output on carries a time limit (no siren without one);
//   - silence and disarm always send the stop to every output, whatever the engine believes the
//     outputs are doing;
//   - a restart resumes the state that was kept: a delay whose time passed while the system was
//     down ends at once, a running alarm's outputs are commanded again for the time that is left,
//     and never for longer than the area's settings say.
package engine

import (
	"fmt"
	"strings"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Mode is where an area's arming stands. An alarm is not a mode: it runs beside it (Episode),
// so a smoke alarm in a disarmed area and a burglar alarm in an armed one are the same thing.
type Mode int

// The modes.
const (
	// ModeDisarmed: Unscharf.
	ModeDisarmed Mode = iota
	// ModeExitDelay: Ausgangsverzögerung - armed once the delay is over.
	ModeExitDelay
	// ModeArmed: Hüllschutz or Vollschutz, by the level.
	ModeArmed
	// ModeEntryDelay: Eingangsverzögerung - an alarm unless disarmed before the delay is over.
	ModeEntryDelay
)

var modeNames = map[Mode]string{ModeDisarmed: "disarmed", ModeExitDelay: "exit_delay", ModeArmed: "armed", ModeEntryDelay: "entry_delay"}

func (m Mode) String() string {
	if s, ok := modeNames[m]; ok {
		return s
	}
	return fmt.Sprintf("mode(%d)", int(m))
}

// MarshalText writes the mode's name.
func (m Mode) MarshalText() ([]byte, error) {
	s, ok := modeNames[m]
	if !ok {
		return nil, fmt.Errorf("unknown mode %d", int(m))
	}
	return []byte(s), nil
}

// UnmarshalText reads the mode's name.
func (m *Mode) UnmarshalText(b []byte) error {
	for k, s := range modeNames {
		if s == string(b) {
			*m = k
			return nil
		}
	}
	return fmt.Errorf("unknown mode %q", b)
}

// Status is the one word an area shows: the mode and the level, or the alarm while one sounds.
// The names are the ones Home Assistant's alarm_control_panel maps one to one.
type Status int

// The statuses.
const (
	StatusDisarmed Status = iota
	StatusArming
	StatusArmedPerimeter
	StatusArmedFull
	StatusEntryDelay
	StatusTriggered
)

func (s Status) String() string {
	switch s {
	case StatusDisarmed:
		return "DISARMED"
	case StatusArming:
		return "ARMING"
	case StatusArmedPerimeter:
		return "ARMED_PERIMETER"
	case StatusArmedFull:
		return "ARMED_FULL"
	case StatusEntryDelay:
		return "ENTRY_DELAY"
	case StatusTriggered:
		return "TRIGGERED"
	}
	return fmt.Sprintf("status(%d)", int(s))
}

// SourceKind says who gave a command.
type SourceKind int

// The sources. The zero value is none: a command without a source is refused.
const (
	SourceNone SourceKind = iota
	// SourceUser is a person on the addon's page, logged in to the system.
	SourceUser
	// SourceDevice is a control device of the area: a key of a remote or a wall button, a code
	// of a keypad. It always may arm and disarm.
	SourceDevice
	// SourceRPC is a client of the lite-rpc interface - a program, Node-RED, Home Assistant, a
	// bridge: the system does not say which. It arms, disarms, silences and acknowledges only
	// where the area's switch allows it.
	SourceRPC
)

func (k SourceKind) String() string {
	switch k {
	case SourceNone:
		return "none"
	case SourceUser:
		return "user"
	case SourceDevice:
		return "device"
	case SourceRPC:
		return "rpc"
	}
	return fmt.Sprintf("source(%d)", int(k))
}

// Source is who gave a command: the kind decides what is allowed, the name goes into the log.
type Source struct {
	Kind SourceKind
	Name string
}

func (s Source) String() string {
	if s.Name == "" {
		return s.Kind.String()
	}
	return s.Kind.String() + ":" + s.Name
}

// Condition is what a device reports about itself.
type Condition int

// The conditions.
const (
	// CondTamper is the tamper contact (SABOTAGE, classic ERROR).
	CondTamper Condition = iota
	// CondUnreachable is UNREACH.
	CondUnreachable
	// CondLowBattery is LOW_BAT.
	CondLowBattery
)

func (c Condition) String() string {
	switch c {
	case CondTamper:
		return "tamper"
	case CondUnreachable:
		return "unreachable"
	case CondLowBattery:
		return "low_battery"
	}
	return fmt.Sprintf("condition(%d)", int(c))
}

// EventKind is what happened.
type EventKind int

// The events the machine takes.
const (
	// EvArm: the command to arm at a level, with or without "anyway".
	EvArm EventKind = iota
	// EvDisarm, EvSilence, EvAcknowledge, EvPanic: the other commands.
	EvDisarm
	EvSilence
	EvAcknowledge
	EvPanic
	// EvSensor: a sensor's datapoint has a value.
	EvSensor
	// EvSupervision: a device reports a condition on or off.
	EvSupervision
	// EvInterface: an interface is connected or not.
	EvInterface
	// EvOutput: the device layer reports that a command for an output failed, or that the
	// output answers again.
	EvOutput
	// EvTick: a deadline is due.
	EvTick
	// EvResume: the engine starts with the state that was kept.
	EvResume
	// EvConfig: the area's file changed.
	EvConfig
	// EvTest: a person tests an output from the page.
	EvTest
	// EvControl: a control device of the area reports a press.
	EvControl
	// EvHook: a webhook sensor of the area was called.
	EvHook
)

// EventKinds lists the kinds.
var EventKinds = []EventKind{EvArm, EvDisarm, EvSilence, EvAcknowledge, EvPanic, EvSensor, EvSupervision, EvInterface, EvOutput, EvTick, EvResume, EvConfig, EvTest, EvControl, EvHook}

func (k EventKind) String() string {
	switch k {
	case EvArm:
		return "arm"
	case EvDisarm:
		return "disarm"
	case EvSilence:
		return "silence"
	case EvAcknowledge:
		return "acknowledge"
	case EvPanic:
		return "panic"
	case EvSensor:
		return "sensor"
	case EvSupervision:
		return "supervision"
	case EvInterface:
		return "interface"
	case EvOutput:
		return "output"
	case EvTick:
		return "tick"
	case EvResume:
		return "resume"
	case EvConfig:
		return "config"
	case EvTest:
		return "test"
	case EvControl:
		return "control"
	case EvHook:
		return "hook"
	}
	return fmt.Sprintf("event(%d)", int(k))
}

// Event is one thing the machine takes; which fields count depends on the kind.
type Event struct {
	Kind EventKind
	// Source, Level and Anyway belong to the commands.
	Source Source
	Level  model.Level
	Anyway bool
	// Datapoint and Value belong to EvSensor; Datapoint also to EvControl and EvHook.
	Datapoint string
	Value     any
	// Device ("Interface/ADDRESS"), Condition and On belong to EvSupervision.
	Device    string
	Condition Condition
	On        bool
	// Interface and On belong to EvInterface (On: connected).
	Interface string
	// Channel and Err belong to EvOutput (Err empty: the output answers again); Channel also to
	// EvTest.
	Channel string
	Err     string
	// Config belongs to EvConfig.
	Config *model.Area
}

// Op is what an output is told.
type Op int

// The operations.
const (
	// OpSignal switches an output on, acoustically, optically or both, for a time.
	OpSignal Op = iota
	// OpStop switches an output off.
	OpStop
	// OpConfirm lets a siren play one of its own tones.
	OpConfirm
)

func (o Op) String() string {
	switch o {
	case OpSignal:
		return "signal"
	case OpStop:
		return "stop"
	case OpConfirm:
		return "confirm"
	}
	return fmt.Sprintf("op(%d)", int(o))
}

// Tone is one of a siren's own confirmation tones.
type Tone int

// The tones; the device layer maps them to the siren's list (DISARMED, INTERNALLY_ARMED,
// EXTERNALLY_ARMED, DELAYED_INTERNALLY_ARMED, DELAYED_EXTERNALLY_ARMED).
const (
	ToneNone Tone = iota
	ToneDisarmed
	ToneArmedPerimeter
	ToneArmedFull
	ToneExitDelayPerimeter
	ToneExitDelayFull
	ToneEntryDelay
)

func (t Tone) String() string {
	switch t {
	case ToneNone:
		return "none"
	case ToneDisarmed:
		return "disarmed"
	case ToneArmedPerimeter:
		return "armed_perimeter"
	case ToneArmedFull:
		return "armed_full"
	case ToneExitDelayPerimeter:
		return "exit_delay_perimeter"
	case ToneExitDelayFull:
		return "exit_delay_full"
	case ToneEntryDelay:
		return "entry_delay"
	}
	return fmt.Sprintf("tone(%d)", int(t))
}

// WebhookHold is how long a webhook sensor counts as active after a call: a webhook has no
// state, and a camera that still sees somebody calls again.
const WebhookHold = 60 * time.Second

// PrealarmGrace is how long after an area became armed at full protection its outdoor sensors
// do not count yet, at least: whoever armed it leaves past them. The area's exit delay at full
// protection is taken when it is longer.
const PrealarmGrace = 60 * time.Second

// TestTime is how long an output is on when a person tests it from the page.
const TestTime = 5 * time.Second

// ConfirmTime is the time limit a confirmation tone that marks a moment carries (the tones of
// the delays carry the delay's length).
const ConfirmTime = 3 * time.Second

// Command is one command for an output. A command that switches something on (OpSignal,
// OpConfirm) always carries For, the time after which the output is off again by itself.
type Command struct {
	Area    string
	Channel string
	Op      Op
	// Acoustic and Optical say what an OpSignal switches on; what is false is off.
	Acoustic bool
	Optical  bool
	Tone     Tone
	For      time.Duration
}

func (c Command) String() string {
	switch c.Op {
	case OpSignal:
		var what []string
		if c.Acoustic {
			what = append(what, "acoustic")
		}
		if c.Optical {
			what = append(what, "optical")
		}
		return fmt.Sprintf("%s signal %s for %s", c.Channel, strings.Join(what, "+"), model.Duration(c.For))
	case OpStop:
		return c.Channel + " stop"
	case OpConfirm:
		return fmt.Sprintf("%s confirm %s for %s", c.Channel, c.Tone, model.Duration(c.For))
	}
	return c.Channel + " " + c.Op.String()
}

// Outputs is where the engine's commands go: the device layer. Send must not block and must
// not call the engine back before it returns; a failure is reported later through
// Engine.OutputResult.
type Outputs interface {
	Send(cmd Command)
}

// Store keeps an area's state and its log. SaveState must be atomic and durable: after it
// returns, a power cut leaves this state or - when the newest file is damaged - the one before.
type Store interface {
	// LoadState answers the newest state that valid takes; nil when there is none. damaged
	// says a file was there and was not taken.
	LoadState(key string, valid func([]byte) bool) (data []byte, damaged bool)
	SaveState(key string, data []byte) error
	RemoveState(key string) error
	// AppendLog adds lines to the area's log; LoadLog answers the lines kept, oldest first.
	AppendLog(key string, lines [][]byte) error
	LoadLog(key string) ([][]byte, error)
}

// LogEvent names what a log entry is about.
type LogEvent string

// The log's events.
const (
	LogExitDelay     LogEvent = "exit_delay"
	LogArmed         LogEvent = "armed"
	LogDisarmed      LogEvent = "disarmed"
	LogRefused       LogEvent = "refused"
	LogBypassed      LogEvent = "bypassed"
	LogWaiting       LogEvent = "waiting"
	LogWatched       LogEvent = "watched"
	LogEntryDelay    LogEvent = "entry_delay"
	LogAlarm         LogEvent = "alarm"
	LogAlarmMore     LogEvent = "alarm_more"
	LogNotSounded    LogEvent = "alarm_not_sounded"
	LogSoundEnd      LogEvent = "alarm_duration_over"
	LogLightEnd      LogEvent = "light_duration_over"
	LogSilenced      LogEvent = "silenced"
	LogAcknowledged  LogEvent = "acknowledged"
	LogTamper        LogEvent = "tamper"
	LogTamperEnd     LogEvent = "tamper_end"
	LogUnreachable   LogEvent = "unreachable"
	LogReachable     LogEvent = "reachable"
	LogLowBattery    LogEvent = "low_battery"
	LogBatteryOK     LogEvent = "battery_ok"
	LogInterfaceDown LogEvent = "interface_down"
	LogInterfaceUp   LogEvent = "interface_up"
	LogOutputFailed  LogEvent = "output_failed"
	LogOutputOK      LogEvent = "output_ok"
	LogOutputTest    LogEvent = "output_test"
	LogPrealarm      LogEvent = "prealarm"
	LogPrealarmEnd   LogEvent = "prealarm_over"
	LogPrealarmAlarm LogEvent = "prealarm_escalated"
	LogResumed       LogEvent = "resumed"
	LogStateLost     LogEvent = "state_lost"
	LogConfig        LogEvent = "config_changed"
)

// Entry is one line of the alarm log.
type Entry struct {
	Seq   uint64    `json:"seq"`
	Time  time.Time `json:"time"`
	Event LogEvent  `json:"event"`
	// Status is the area's status after the event.
	Status string `json:"status"`
	// Source is who gave the command, for a command.
	Source string `json:"source,omitempty"`
	// Kind is the alarm's kind, for an alarm.
	Kind model.AlarmKind `json:"kind,omitempty"`
	// Sensors names the sensors (or the device, the output) the entry is about.
	Sensors []string `json:"sensors,omitempty"`
	// Detail says more: why something was refused, what failed.
	Detail string `json:"detail,omitempty"`
	// Repeated, for a refusal, says that the same refusal - the same source, reason and
	// sensors - came that many times more since Since, not written one by one (see RefusalQuiet).
	Repeated int       `json:"repeated,omitempty"`
	Since    time.Time `json:"since,omitzero"`
}

// Reason says why a sensor blocks arming.
type Reason string

// The reasons.
const (
	ReasonOpen        Reason = "open"
	ReasonUnknown     Reason = "unknown"
	ReasonTamper      Reason = "tamper"
	ReasonUnreachable Reason = "unreachable"
	ReasonInterface   Reason = "interface"
)

// Blocker is a sensor that keeps an area from arming, and why.
type Blocker struct {
	Datapoint string
	Label     string
	Reason    Reason
}

// NotReadyError refuses an arming: the sensors that block it, by name.
type NotReadyError struct {
	Blockers []Blocker
	// BypassRefused says "anyway" was asked for and the source may not bypass.
	BypassRefused bool
}

func (e *NotReadyError) Error() string {
	names := make([]string, len(e.Blockers))
	for i, b := range e.Blockers {
		names[i] = fmt.Sprintf("%s (%s)", b.Label, b.Reason)
	}
	msg := "not ready: " + strings.Join(names, ", ")
	if e.BypassRefused {
		msg += "; this source may not arm anyway"
	}
	return msg
}

// Error is a refusal without more to say.
type Error string

func (e Error) Error() string { return string(e) }

// The refusals.
const (
	// ErrNotAllowed: the source may not give this command.
	ErrNotAllowed Error = "not allowed for this source"
	// ErrAlreadyArmed: the area is armed at the other level; disarm first.
	ErrAlreadyArmed Error = "the area is armed at another level: disarm first"
	// ErrLevel: not a level.
	ErrLevel Error = "the level must be perimeter or full"
	// ErrUnknownArea: no such area.
	ErrUnknownArea Error = "no such area"
	// ErrUnknownOutput: the area has no such output.
	ErrUnknownOutput Error = "the area has no such output"
	// ErrNotDisarmed: an output is tested only while the area is disarmed and no alarm runs.
	ErrNotDisarmed Error = "an output is tested only while the area is disarmed and no alarm is running"
)
