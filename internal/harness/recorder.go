// Package harness is the test bench of the alarm system: a clock moved by hand, outputs that
// record what they are told and reckon what would be on, a store in memory that can lose a
// write, and a World that puts them around an engine and can restart it. The engine's tests
// are built on it; later phases use it for theirs.
package harness

import (
	"fmt"
	"sync"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Sent is a command and when it was sent.
type Sent struct {
	At  time.Time
	Cmd engine.Command
}

// doing is what an output does after the commands it got, the way a device would: on until its
// own time limit, off after a stop.
type doing struct {
	acoustic, optical bool
	until             time.Time
	tone              engine.Tone
	toneUntil         time.Time
}

// Recorder is the outputs of a test: it records every command, reckons what each output would
// be doing, and notes every command that breaks a rule (see Violations).
type Recorder struct {
	mu    sync.Mutex
	now   func() time.Time
	sent  []Sent
	taken int
	state map[string]*doing
	bad   []string
}

// NewRecorder makes a recorder that reads the time from now.
func NewRecorder(now func() time.Time) *Recorder {
	return &Recorder{now: now, state: map[string]*doing{}}
}

// Send takes a command.
func (r *Recorder) Send(c engine.Command) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	r.sent = append(r.sent, Sent{At: now, Cmd: c})
	d := r.state[c.Channel]
	if d == nil {
		d = &doing{}
		r.state[c.Channel] = d
	}
	if c.Area == "" || c.Channel == "" {
		r.bad = append(r.bad, fmt.Sprintf("a command without its area or channel: %+v", c))
	}
	switch c.Op {
	case engine.OpSignal:
		switch {
		case !c.Acoustic && !c.Optical:
			r.bad = append(r.bad, "a signal that switches nothing on: "+c.String())
		case c.For <= 0:
			r.bad = append(r.bad, "a signal without a time limit: "+c.String())
		case c.Acoustic && c.For > model.MaxAlarmDuration.Std():
			r.bad = append(r.bad, "an acoustic signal longer than the longest alarm duration: "+c.String())
		case c.For > model.MaxLightDuration.Std():
			r.bad = append(r.bad, "a signal longer than the longest light duration: "+c.String())
		}
		*d = doing{acoustic: c.Acoustic, optical: c.Optical, until: now.Add(c.For)}
	case engine.OpStop:
		*d = doing{}
	case engine.OpConfirm:
		if c.For <= 0 || c.For > model.MaxDelay.Std() || c.Tone == engine.ToneNone {
			r.bad = append(r.bad, "a confirmation tone without a tone or a time limit: "+c.String())
		}
		if (d.acoustic || d.optical) && d.until.After(now) {
			r.bad = append(r.bad, "a confirmation tone over a running alarm signal: "+c.String())
		}
		*d = doing{tone: c.Tone, toneUntil: now.Add(c.For)}
	default:
		r.bad = append(r.bad, fmt.Sprintf("an unknown operation: %+v", c))
	}
}

// Violations lists the commands that broke a rule: a signal without a time limit or beyond the
// longest one, a signal that switches nothing on, a tone over a running alarm.
func (r *Recorder) Violations() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.bad...)
}

// All answers every command so far.
func (r *Recorder) All() []Sent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Sent(nil), r.sent...)
}

// Take answers the commands since the last Take.
func (r *Recorder) Take() []engine.Command {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []engine.Command
	for _, s := range r.sent[r.taken:] {
		out = append(out, s.Cmd)
	}
	r.taken = len(r.sent)
	return out
}

// On is what an output is doing at the recorder's time.
type On struct {
	Acoustic bool
	Optical  bool
	// Left is the time until the output is off by itself.
	Left time.Duration
}

// Signals answers the outputs that are on at the recorder's time - by the commands they got and
// their own time limits - by channel.
func (r *Recorder) Signals() map[string]On {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	out := map[string]On{}
	for ch, d := range r.state {
		if (d.acoustic || d.optical) && d.until.After(now) {
			out[ch] = On{Acoustic: d.acoustic, Optical: d.optical, Left: d.until.Sub(now)}
		}
	}
	return out
}

// Acoustic says whether an output sounds at the recorder's time.
func (r *Recorder) Acoustic(channel string) bool { return r.Signals()[channel].Acoustic }

// Optical says whether an output's light is on at the recorder's time.
func (r *Recorder) Optical(channel string) bool { return r.Signals()[channel].Optical }

// Tone answers the confirmation tone an output plays at the recorder's time.
func (r *Recorder) Tone(channel string) engine.Tone {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.state[channel]; d != nil && d.toneUntil.After(r.now()) {
		return d.tone
	}
	return engine.ToneNone
}
