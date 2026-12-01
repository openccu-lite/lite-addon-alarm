package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Engine runs the areas of one system. Its methods may be called from several goroutines.
type Engine struct {
	mu     sync.Mutex
	clk    clock.Clock
	store  Store
	out    Outputs
	areas  map[string]*slot
	subs   []func(key string)
	closed bool
}

// slot is an area in the engine: its machine, the timer for its next deadline, and the state
// as it was last written.
type slot struct {
	m     *machine
	timer clock.Timer
	// gen tells a timer that was replaced from the one that counts
	gen uint64
	// due is when the timer is to come, by the clock that counts time passing (not the wall
	// clock's date: setting the clock does not move it)
	due   time.Time
	saved []byte
}

// New starts the engine with the areas' files and the state that was kept for each: every area
// resumes where it was (see the package's third promise).
func New(clk clock.Clock, store Store, out Outputs, areas []*model.Area) (*Engine, error) {
	if err := model.CheckSet(areas); err != nil {
		return nil, err
	}
	e := &Engine{clk: clk, store: store, out: out, areas: map[string]*slot{}}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, a := range areas {
		if err := a.Check(); err != nil {
			return nil, fmt.Errorf("area %s: %v", a.Key, err)
		}
		e.start(a.Clone())
	}
	return e, nil
}

// start loads an area's state and resumes it. The lock is held.
func (e *Engine) start(a *model.Area) {
	var st State
	data, damaged := e.store.LoadState(a.Key, ValidState)
	lost := damaged
	if data != nil {
		if s, err := DecodeState(data); err == nil {
			st, lost = *s, false
		} else {
			lost = true
		}
	}
	// the log is written before the state: after a cut between the two its numbers are ahead
	if lines, err := e.store.LoadLog(a.Key); err == nil {
		for _, l := range lines {
			var en Entry
			if json.Unmarshal(l, &en) == nil && en.Seq > st.Seq {
				st.Seq = en.Seq
			}
		}
	}
	s := &slot{m: newMachine(a, st), saved: data}
	s.m.rt.lost = lost
	e.areas[a.Key] = s
	e.run(s, Event{Kind: EvResume}, e.clk.Now())
}

// run gives a machine one event and does what follows: the log first, then the state, then the
// outputs - so nothing is left out of an area without the log saying so, and a cut before the
// outputs were told is put right by the next start. The lock is held.
func (e *Engine) run(s *slot, ev Event, now time.Time) error {
	key := s.m.cfg.Key
	res := s.m.apply(ev, now)
	if len(res.log) > 0 {
		lines := make([][]byte, 0, len(res.log))
		for i := range res.log {
			if b, err := json.Marshal(&res.log[i]); err == nil {
				lines = append(lines, b)
			}
		}
		s.m.rt.unsavedLog = ""
		if err := e.store.AppendLog(key, lines); err != nil {
			s.m.rt.unsavedLog = "log: " + err.Error()
		}
	}
	if data := EncodeState(&s.m.st); !bytes.Equal(data, s.saved) {
		s.m.rt.unsavedState = ""
		if err := e.store.SaveState(key, data); err != nil {
			s.m.rt.unsavedState = "state: " + err.Error()
		} else {
			s.saved = data
		}
	}
	for _, c := range res.cmds {
		e.out.Send(c)
	}
	e.arm(s, 0)
	return res.err
}

// arm sets the timer for the machine's next deadline, at least min from now. The lock is held.
func (e *Engine) arm(s *slot, min time.Duration) {
	s.gen++
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	next := s.m.next()
	if next.IsZero() || e.closed {
		return
	}
	now := e.clk.Now()
	d := max(next.Sub(now), min)
	key, gen := s.m.cfg.Key, s.gen
	s.due = now.Add(max(d, 0))
	s.timer = e.clk.AfterFunc(d, func() { e.tick(key, gen, next) })
}

// Healthy says whether the engine does its work: it answers - nothing holds its lock - and no
// area waits for a timer that should have come more than slack ago. It is what the daemon asks
// before it tells the system's watchdog that it is alive: an engine that hangs is restarted by
// the system, and the restart resumes every area's state.
func (e *Engine) Healthy(slack time.Duration) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.clk.Now()
	for _, k := range e.keys() {
		if s := e.areas[k]; s.timer != nil && now.Sub(s.due) > slack {
			return fmt.Errorf("area %s: a deadline is overdue by %s", k, now.Sub(s.due).Round(time.Second))
		}
	}
	return nil
}

// tick is a timer coming due. The time waited is measured by the clock's timer; when the wall
// clock was set back meanwhile, the deadline still counts as reached.
func (e *Engine) tick(key string, gen uint64, at time.Time) {
	e.mu.Lock()
	s := e.areas[key]
	if s == nil || s.gen != gen || e.closed {
		e.mu.Unlock()
		return
	}
	now := e.clk.Now()
	if now.Before(at) {
		now = at
	}
	e.run(s, Event{Kind: EvTick}, now)
	e.arm(s, respin(s.m.next(), now))
	e.mu.Unlock()
	e.notify(key)
}

// respin answers how long the next timer waits at least after a tick: a deadline that is still
// due after its tick - which no state the machine can be in leads to - is tried again a second
// later, never at once.
func respin(next, now time.Time) time.Duration {
	if !next.IsZero() && !next.After(now) {
		return time.Second
	}
	return 0
}

func (e *Engine) notify(keys ...string) {
	e.mu.Lock()
	subs := append([]func(string){}, e.subs...)
	e.mu.Unlock()
	for _, k := range keys {
		for _, f := range subs {
			f(k)
		}
	}
}

// Subscribe has f called after something happened in an area (its key), outside the engine's
// lock; f may call the engine.
func (e *Engine) Subscribe(f func(key string)) {
	e.mu.Lock()
	e.subs = append(e.subs, f)
	e.mu.Unlock()
}

// Close stops the engine's timers. The outputs are left as they are: each is off by its own
// time limit.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	for _, s := range e.areas {
		e.arm(s, 0)
	}
}

// one gives one area an event.
func (e *Engine) one(key string, ev Event) error {
	e.mu.Lock()
	s := e.areas[key]
	if s == nil || e.closed {
		e.mu.Unlock()
		return ErrUnknownArea
	}
	err := e.run(s, ev, e.clk.Now())
	e.mu.Unlock()
	e.notify(key)
	return err
}

// all gives every area an event, in the order of their keys.
func (e *Engine) all(ev Event) {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	keys := e.keys()
	now := e.clk.Now()
	for _, k := range keys {
		e.run(e.areas[k], ev, now)
	}
	e.mu.Unlock()
	e.notify(keys...)
}

func (e *Engine) keys() []string {
	keys := make([]string, 0, len(e.areas))
	for k := range e.areas {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Arm arms an area at a level. When sensors block it, the arming is refused with a
// *NotReadyError that names them; with anyway a person - and a control device where the area
// allows it - arms all the same, and exactly these sensors are bypassed until the disarm. A
// person and a control device always may arm; a client of the lite-rpc interface only where
// the area's switch allows it (ErrNotAllowed otherwise).
func (e *Engine) Arm(key string, level model.Level, anyway bool, src Source) error {
	return e.one(key, Event{Kind: EvArm, Level: level, Anyway: anyway, Source: src})
}

// Disarm disarms an area and stops its outputs. The sources as for Arm.
func (e *Engine) Disarm(key string, src Source) error {
	return e.one(key, Event{Kind: EvDisarm, Source: src})
}

// Silence stops an area's outputs; the alarm stays in the memory, the arming as it is. The
// sources as for Arm.
func (e *Engine) Silence(key string, src Source) error {
	return e.one(key, Event{Kind: EvSilence, Source: src})
}

// Acknowledge clears an area's alarm memory (and stops what still sounds). The sources as for
// Arm.
func (e *Engine) Acknowledge(key string, src Source) error {
	return e.one(key, Event{Kind: EvAcknowledge, Source: src})
}

// Panic raises a panic alarm in an area. Every source may.
func (e *Engine) Panic(key string, src Source) error {
	return e.one(key, Event{Kind: EvPanic, Source: src})
}

// Test switches one output of an area on for TestTime. Only a person on the page may, and only
// while the area is disarmed and no alarm is running (ErrNotAllowed, ErrNotDisarmed otherwise).
func (e *Engine) Test(key, channel string, src Source) error {
	return e.one(key, Event{Kind: EvTest, Channel: channel, Source: src})
}

// Control takes a press of a control device (its datapoint, "Interface/ADDRESS:CHANNEL/
// PARAMETER"): every area that has it as a control device does what its file says the press
// does. What an area refuses - an arming over an open window - is in its log.
func (e *Engine) Control(datapoint string) {
	e.all(Event{Kind: EvControl, Datapoint: datapoint})
}

// Hook takes a call of a webhook sensor (its datapoint, "Webhook/<id>:1/MOTION"): every area
// that has it sees it.
func (e *Engine) Hook(datapoint string) {
	e.all(Event{Kind: EvHook, Datapoint: datapoint})
}

// Sensor takes a datapoint's value ("Interface/ADDRESS:CHANNEL/PARAMETER"); every area that
// has it as a sensor sees it.
func (e *Engine) Sensor(datapoint string, value any) {
	e.all(Event{Kind: EvSensor, Datapoint: datapoint, Value: value})
}

// Supervision takes what a device ("Interface/ADDRESS") reports about itself.
func (e *Engine) Supervision(device string, c Condition, on bool) {
	e.all(Event{Kind: EvSupervision, Device: device, Condition: c, On: on})
}

// Interface takes whether an interface is connected.
func (e *Engine) Interface(name string, connected bool) {
	e.all(Event{Kind: EvInterface, Interface: name, On: connected})
}

// OutputResult takes what became of a command for an output: an error, or nil when the output
// took it.
func (e *Engine) OutputResult(channel string, err error) {
	msg := ""
	if err != nil {
		if msg = err.Error(); msg == "" {
			msg = "failed"
		}
	}
	e.all(Event{Kind: EvOutput, Channel: channel, Err: msg})
}

// Put adds an area or replaces its file; src is who changed it, for the log. A running state is
// kept: sensors that are gone leave it, outputs that are gone are stopped.
func (e *Engine) Put(a *model.Area, src Source) error {
	a = a.Clone()
	if err := a.Check(); err != nil {
		return err
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return ErrUnknownArea
	}
	set := []*model.Area{a}
	for k, s := range e.areas {
		if k != a.Key {
			set = append(set, s.m.cfg)
		}
	}
	if err := model.CheckSet(set); err != nil {
		e.mu.Unlock()
		return err
	}
	if s := e.areas[a.Key]; s != nil {
		e.run(s, Event{Kind: EvConfig, Config: a, Source: src}, e.clk.Now())
	} else {
		e.start(a)
	}
	e.mu.Unlock()
	e.notify(a.Key)
	return nil
}

// Remove takes an area out: its outputs are stopped, its state is removed; its log stays.
func (e *Engine) Remove(key string) error {
	e.mu.Lock()
	s := e.areas[key]
	if s == nil || e.closed {
		e.mu.Unlock()
		return ErrUnknownArea
	}
	s.gen++
	if s.timer != nil {
		s.timer.Stop()
	}
	for i := range s.m.cfg.Outputs {
		e.out.Send(Command{Area: key, Channel: s.m.cfg.Outputs[i].Channel, Op: OpStop})
	}
	delete(e.areas, key)
	err := e.store.RemoveState(key)
	e.mu.Unlock()
	e.notify(key)
	return err
}

// View answers an area as it is now.
func (e *Engine) View(key string) (View, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.areas[key]
	if s == nil {
		return View{}, false
	}
	return s.m.view(e.clk.Now()), true
}

// Views answers every area, in the order of their keys.
func (e *Engine) Views() []View {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []View
	for _, k := range e.keys() {
		out = append(out, e.areas[k].m.view(e.clk.Now()))
	}
	return out
}

// Log answers the newest entries of an area's log, oldest first; limit 0 means all that are
// kept.
func (e *Engine) Log(key string, limit int) ([]Entry, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	lines, err := e.store.LoadLog(key)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, l := range lines {
		var en Entry
		if json.Unmarshal(l, &en) == nil {
			out = append(out, en)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}
