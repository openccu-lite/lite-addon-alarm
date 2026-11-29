package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// State is what an area remembers across a restart. It is written through at every change:
// changes are rare (a command, a delay ending, an alarm), sensor values are not part of it.
// Times are deadlines on the wall clock, never lengths left.
type State struct {
	Mode Mode `json:"mode"`
	// Level is the armed level; empty while disarmed.
	Level model.Level `json:"level,omitempty"`
	// Deadline is when the running exit or entry delay ends.
	Deadline time.Time `json:"deadline,omitzero"`
	// EntrySensor is the sensor that started the entry delay.
	EntrySensor string `json:"entry_sensor,omitempty"`
	// Bypassed are the sensors left out until the disarm (arm anyway), by datapoint.
	Bypassed []string `json:"bypassed,omitempty"`
	// Waiting are the sensors that were not in order when the area became armed and are
	// watched from the moment they are.
	Waiting []string `json:"waiting,omitempty"`
	// Tripped are the sensors (by datapoint) and the devices' conditions ("device|condition")
	// whose activation was counted and that have not become inactive since: still active after
	// a restart, they are not counted again.
	Tripped []string `json:"tripped,omitempty"`
	// Sounded counts, per alarm kind, how often the outputs started since the arming, the
	// disarm or the acknowledgement.
	Sounded map[model.AlarmKind]int `json:"sounded,omitempty"`
	// Episode is the alarm that is running, Memory the alarm memory.
	Episode *Episode `json:"episode,omitempty"`
	Memory  *Memory  `json:"memory,omitempty"`
	// Pre is what the area knows of its outdoor sensors and its pre-alarm; it is there exactly
	// while the area is armed at full protection.
	Pre *Prealarm `json:"pre,omitempty"`
	// Seq is the sequence number of the last log entry.
	Seq uint64 `json:"seq"`
}

// EpisodeKind is an alarm kind that is part of a running alarm, and whether it is silent.
type EpisodeKind struct {
	Kind   model.AlarmKind `json:"kind"`
	Silent bool            `json:"silent,omitempty"`
}

// Episode is a running alarm: from the activation to the end of the alarm duration (the area
// shows "Alarm" that long, silenced or not), and on while the lights are still on.
type Episode struct {
	Kinds []EpisodeKind `json:"kinds"`
	// Sounding: the acoustic outputs are on until SoundUntil.
	Sounding   bool      `json:"sounding,omitempty"`
	SoundUntil time.Time `json:"sound_until"`
	// Lit: the optical outputs are on until LightUntil (or the disarm).
	Lit        bool      `json:"lit,omitempty"`
	LightUntil time.Time `json:"light_until"`
	// Silenced: stopped by hand; no output starts again for the kinds of this alarm.
	Silenced bool `json:"silenced,omitempty"`
}

// Prealarm is the pre-alarm's side of an area that is armed at full protection: when the
// outdoor sensors begin to count, the pre-alarm that runs or ran last, and what each outdoor
// sensor did.
type Prealarm struct {
	// From is when the outdoor sensors begin to count: a while after the area became armed,
	// so whoever armed it can leave past them.
	From time.Time `json:"from"`
	// Running: the pre-alarm's outputs are on until Until.
	Running bool      `json:"running,omitempty"`
	Until   time.Time `json:"until,omitzero"`
	// Quiet is until when no new pre-alarm starts: the one that ran, and the cooldown after it.
	Quiet time.Time `json:"quiet,omitzero"`
	// Sensor, Datapoint and At say what raised the pre-alarm that runs or ran last.
	Sensor    string    `json:"sensor,omitempty"`
	Datapoint string    `json:"datapoint,omitempty"`
	At        time.Time `json:"at,omitzero"`
	// Seen is what each outdoor sensor did, by datapoint.
	Seen map[string]Seen `json:"seen,omitempty"`
}

// Seen is an outdoor sensor as the pre-alarm knows it.
type Seen struct {
	// Last is when the sensor last became active - what the window between two sensors is
	// measured from; zero once it was counted for an alarm.
	Last time.Time `json:"last,omitzero"`
	// Since is since when the sensor has been active without a break; zero while it is not.
	Since time.Time `json:"since,omitzero"`
	// Hold is until when a webhook's call counts as "active": a webhook has no state, each
	// call holds it active for WebhookHold.
	Hold time.Time `json:"hold,omitzero"`
}

func (e *Episode) kind(k model.AlarmKind) *EpisodeKind {
	for i := range e.Kinds {
		if e.Kinds[i].Kind == k {
			return &e.Kinds[i]
		}
	}
	return nil
}

// Activation is one sensor that raised an alarm.
type Activation struct {
	Kind model.AlarmKind `json:"kind"`
	// Sensor is the sensor's name at the time, Datapoint what it is (empty for a panic
	// command and a device's condition).
	Sensor    string    `json:"sensor"`
	Datapoint string    `json:"datapoint,omitempty"`
	At        time.Time `json:"at"`
	Silent    bool      `json:"silent,omitempty"`
}

// MaxMemory is how many further activations the alarm memory lists; beyond it they are counted.
const MaxMemory = 32

// Memory is the alarm memory: the first activation and the ones after it, kept until
// acknowledged.
type Memory struct {
	First   Activation   `json:"first"`
	More    []Activation `json:"more,omitempty"`
	Dropped int          `json:"dropped,omitempty"`
}

func (s *State) clone() State {
	c := *s
	c.Bypassed = append([]string(nil), s.Bypassed...)
	c.Waiting = append([]string(nil), s.Waiting...)
	c.Tripped = append([]string(nil), s.Tripped...)
	if s.Sounded != nil {
		c.Sounded = make(map[model.AlarmKind]int, len(s.Sounded))
		for k, v := range s.Sounded {
			c.Sounded[k] = v
		}
	}
	if s.Episode != nil {
		e := *s.Episode
		e.Kinds = append([]EpisodeKind(nil), s.Episode.Kinds...)
		c.Episode = &e
	}
	if s.Memory != nil {
		m := *s.Memory
		m.More = append([]Activation(nil), s.Memory.More...)
		c.Memory = &m
	}
	if s.Pre != nil {
		p := *s.Pre
		if s.Pre.Seen != nil {
			p.Seen = make(map[string]Seen, len(s.Pre.Seen))
			for k, v := range s.Pre.Seen {
				p.Seen[k] = v
			}
		}
		c.Pre = &p
	}
	return c
}

// The state file: one line that names the format and the checksum of what follows, then the
// state as JSON. A file whose checksum does not hold is not a state.
const stateMagic = "alarm-state 1 sha256:"

// EncodeState writes a state as a state file's bytes.
func EncodeState(s *State) []byte {
	body, err := json.Marshal(s)
	if err != nil {
		// a mode the package does not know: only a bug of this package gets here
		panic("engine: " + err.Error())
	}
	sum := sha256.Sum256(body)
	var b bytes.Buffer
	b.WriteString(stateMagic)
	b.WriteString(hex.EncodeToString(sum[:]))
	b.WriteByte('\n')
	b.Write(body)
	b.WriteByte('\n')
	return b.Bytes()
}

// maxStateFile bounds what the reader takes.
const maxStateFile = 1 << 20

// DecodeState reads a state file's bytes: the checksum must hold and the state must be one the
// machine can be in. What refers to the area's file (sensors that are gone) is put right later,
// against the file.
func DecodeState(data []byte) (*State, error) {
	if len(data) > maxStateFile {
		return nil, errors.New("the state file is too large")
	}
	head, body, found := bytes.Cut(data, []byte("\n"))
	if !found || !bytes.HasPrefix(head, []byte(stateMagic)) {
		return nil, errors.New("not a state file")
	}
	body = bytes.TrimSuffix(body, []byte("\n"))
	sum := sha256.Sum256(body)
	if string(head[len(stateMagic):]) != hex.EncodeToString(sum[:]) {
		return nil, errors.New("the state file's checksum does not hold")
	}
	var s State
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("the state file: %v", err)
	}
	if err := s.check(); err != nil {
		return nil, fmt.Errorf("the state file: %v", err)
	}
	return &s, nil
}

// ValidState says whether the bytes are a state file.
func ValidState(data []byte) bool {
	_, err := DecodeState(data)
	return err == nil
}

func validAlarmKind(k model.AlarmKind) bool {
	for _, x := range model.AlarmKinds {
		if x == k {
			return true
		}
	}
	return false
}

func checkText(s string) error {
	if !utf8.ValidString(s) || len(s) > 512 {
		return errors.New("a text is not one")
	}
	return nil
}

func (a *Activation) check() error {
	if !validAlarmKind(a.Kind) {
		return fmt.Errorf("unknown alarm kind %q", a.Kind)
	}
	if err := checkText(a.Sensor); err != nil {
		return err
	}
	return checkText(a.Datapoint)
}

// check holds a state that was read to what the machine can be in.
func (s *State) check() error {
	switch s.Mode {
	case ModeDisarmed:
		if s.Level != "" || !s.Deadline.IsZero() || s.EntrySensor != "" || len(s.Bypassed) > 0 || len(s.Waiting) > 0 {
			return errors.New("a disarmed area with a level, a deadline or left-out sensors")
		}
	case ModeExitDelay, ModeEntryDelay:
		if s.Deadline.IsZero() {
			return errors.New("a delay without its deadline")
		}
		fallthrough
	case ModeArmed:
		if s.Level != model.LevelPerimeter && s.Level != model.LevelFull {
			return fmt.Errorf("an armed area with the level %q", s.Level)
		}
		if s.Mode == ModeArmed && !s.Deadline.IsZero() {
			return errors.New("an armed area with a deadline")
		}
		if s.Mode != ModeEntryDelay && s.EntrySensor != "" {
			return errors.New("an entry sensor without the entry delay")
		}
	default:
		return fmt.Errorf("unknown mode %d", int(s.Mode))
	}
	if err := checkText(s.EntrySensor); err != nil {
		return err
	}
	for _, list := range [][]string{s.Bypassed, s.Waiting} {
		if len(list) > model.MaxSensors || !sort.StringsAreSorted(list) {
			return errors.New("a list of sensors is too long or not sorted")
		}
		for i, dp := range list {
			if _, err := model.ParseRef(dp); err != nil {
				return err
			}
			if i > 0 && list[i-1] == dp {
				return errors.New("a sensor is listed twice")
			}
		}
	}
	if len(s.Tripped) > 4*model.MaxSensors || !sort.StringsAreSorted(s.Tripped) {
		return errors.New("the list of counted activations is too long or not sorted")
	}
	for i, k := range s.Tripped {
		if err := checkText(k); err != nil || k == "" || (i > 0 && s.Tripped[i-1] == k) {
			return errors.New("the list of counted activations holds what is none")
		}
	}
	for k, n := range s.Sounded {
		if !validAlarmKind(k) || n < 1 || n > model.MaxAlarmsPerArming {
			return errors.New("a count of alarms is out of range")
		}
	}
	if e := s.Episode; e != nil {
		if len(e.Kinds) == 0 || len(e.Kinds) > len(model.AlarmKinds) {
			return errors.New("an alarm without a kind")
		}
		seen := map[model.AlarmKind]bool{}
		for _, k := range e.Kinds {
			if !validAlarmKind(k.Kind) || seen[k.Kind] {
				return fmt.Errorf("an alarm with the kind %q", k.Kind)
			}
			seen[k.Kind] = true
		}
		if e.SoundUntil.IsZero() || e.LightUntil.IsZero() {
			return errors.New("an alarm without its deadlines")
		}
		if e.Silenced == (e.Sounding || e.Lit) {
			return errors.New("an alarm that is neither on nor silenced, or both")
		}
		if s.Memory == nil {
			return errors.New("an alarm without its memory")
		}
	}
	if p := s.Pre; p != nil {
		if (s.Mode != ModeArmed && s.Mode != ModeEntryDelay) || s.Level != model.LevelFull {
			return errors.New("a pre-alarm's state in an area that is not armed at full protection")
		}
		if p.From.IsZero() || (p.Running && p.Until.IsZero()) {
			return errors.New("a pre-alarm without its times")
		}
		if checkText(p.Sensor) != nil || checkText(p.Datapoint) != nil || len(p.Seen) > model.MaxSensors {
			return errors.New("a pre-alarm's state holds what is none")
		}
		for dp := range p.Seen {
			if _, err := model.ParseRef(dp); err != nil {
				return err
			}
		}
	}
	if m := s.Memory; m != nil {
		if err := m.First.check(); err != nil {
			return err
		}
		if len(m.More) > MaxMemory || m.Dropped < 0 {
			return errors.New("the alarm memory is too long")
		}
		for i := range m.More {
			if err := m.More[i].check(); err != nil {
				return err
			}
		}
	}
	return nil
}
