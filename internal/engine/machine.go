package engine

import (
	"sort"
	"strings"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// sensorRT is what the machine knows about a sensor's value since the start; it is not kept
// across a restart, so a sensor is unknown until its first value arrives.
type sensorRT struct {
	known  bool
	active bool
	// last is when the sensor last became active.
	last time.Time
}

// deviceRT is what a device reported about itself since the start.
type deviceRT struct {
	on    [3]bool
	known [3]bool
}

type runtime struct {
	sensors map[string]*sensorRT
	devices map[string]*deviceRT
	// down holds the interfaces that are not connected.
	down map[string]bool
	// failed holds, per output channel, why its last command failed.
	failed map[string]string
	// presses holds, per control device, when it was last pressed.
	presses map[string]time.Time
	// tests holds, per output channel, until when a test from the page keeps it on. A test is
	// not kept across a restart: the stop every start sends ends it.
	tests map[string]time.Time
	// lost says the state that was kept could not be read at the start.
	lost bool
	// unsavedState and unsavedLog say why the state or the log could not be written last
	// time; empty once a write went through again.
	unsavedState string
	unsavedLog   string
	// refusals holds the refusals written lately, by who gave the command, why and about what:
	// the same refusal again is counted, not written (see refuse). Not kept across a restart: a
	// start writes the next one again.
	refusals map[string]*refusalRT
}

// refusalRT is a refusal that was written, and how often the same came again since.
type refusalRT struct {
	src     Source
	what    string
	sensors []string
	// written is when its last line was written; quiet how long the same refusal is only
	// counted after that.
	written time.Time
	quiet   time.Duration
	// more counts the times it came again since, not written yet; since is the first of them.
	more  int
	since time.Time
}

// The same refusal again - a client of the interface that tries a command the area does not
// take, again and again - is counted, not written: the first is written at once; when it keeps
// coming, the first after RefusalQuiet writes one line that says how often it came, and the
// time doubles with every such line up to RefusalQuietMax. Any other entry of the log, and a
// deadline of the area, write what was counted before them, so the log keeps its order; no
// timer of its own waits for it (a timer waits only for a deadline the area shows). Nothing
// else is folded: an alarm, a panic, an arming each have their line.
const (
	RefusalQuiet    = 10 * time.Minute
	RefusalQuietMax = 2 * time.Hour
	// refusalsKept bounds what is remembered: past it, what was counted is written and the
	// memory starts again.
	refusalsKept = 64
)

// machine is one area: its file, its state, and what it knows since the start. It is not safe
// for use from several goroutines; the Engine holds its lock around every call.
type machine struct {
	cfg *model.Area
	st  State
	rt  runtime

	// what one apply produced
	now  time.Time
	cmds []Command
	log  []Entry
}

// outState is what an output is doing by the machine's reckoning.
type outState struct {
	acoustic bool
	optical  bool
	until    time.Time
}

func (s outState) on() bool { return s.acoustic || s.optical }

func (s outState) same(o outState) bool {
	return s.acoustic == o.acoustic && s.optical == o.optical && s.until.Equal(o.until)
}

func newMachine(cfg *model.Area, st State) *machine {
	return &machine{cfg: cfg, st: st, rt: runtime{
		sensors: map[string]*sensorRT{},
		devices: map[string]*deviceRT{},
		down:    map[string]bool{},
		failed:  map[string]string{},
		presses: map[string]time.Time{},
	}}
}

// result is what an event led to.
type result struct {
	cmds []Command
	log  []Entry
	err  error
}

// apply takes one event at a time and answers what follows from it. The state is changed in
// place; the caller keeps it and sends the commands.
func (m *machine) apply(ev Event, now time.Time) result {
	m.now = now.UTC().Round(0)
	m.cmds, m.log = nil, nil
	m.clamp()
	var err error
	switch ev.Kind {
	case EvArm:
		err = m.arm(ev.Level, ev.Anyway, ev.Source)
	case EvDisarm:
		err = m.disarm(ev.Source)
	case EvSilence:
		err = m.silence(ev.Source)
	case EvAcknowledge:
		err = m.acknowledge(ev.Source)
	case EvPanic:
		err = m.panic(ev.Source)
	case EvSensor:
		m.sensor(ev.Datapoint, ev.Value)
	case EvSupervision:
		m.supervision(ev.Device, ev.Condition, ev.On)
	case EvInterface:
		m.iface(ev.Interface, ev.On)
	case EvOutput:
		m.output(ev.Channel, ev.Err)
	case EvTick:
		m.tick()
	case EvResume:
		m.resume()
	case EvConfig:
		m.config(ev.Config, ev.Source)
	case EvTest:
		err = m.test(ev.Channel, ev.Source)
	case EvControl:
		err = m.control(ev.Datapoint)
	case EvHook:
		m.hook(ev.Datapoint)
	}
	status := m.status(m.now).String()
	for i := range m.log {
		m.log[i].Status = status
	}
	return result{cmds: m.cmds, log: m.log, err: err}
}

// --- what the machine answers with ---

func (m *machine) entry(ev LogEvent, src Source, kind model.AlarmKind, sensors []string, detail string) {
	if ev != LogRefused {
		m.flushRefusals(true)
	}
	m.add(Entry{Event: ev, Kind: kind, Sensors: sensors, Detail: detail}, src)
}

// add numbers an entry and puts it into what this apply writes.
func (m *machine) add(e Entry, src Source) {
	m.st.Seq++
	e.Seq, e.Time = m.st.Seq, m.now
	if src.Kind != SourceNone {
		e.Source = src.String()
	}
	m.log = append(m.log, e)
}

func (m *machine) send(c Command) {
	c.Area = m.cfg.Key
	m.cmds = append(m.cmds, c)
}

// desired answers what every output should be doing by the running alarm; an output that is
// not in the answer is off.
func (m *machine) desired() map[string]outState {
	out := map[string]outState{}
	for ch, until := range m.rt.tests {
		o := m.cfg.Output(ch)
		if o == nil || !m.now.Before(until) {
			delete(m.rt.tests, ch)
			continue
		}
		out[ch] = testState(o, until)
	}
	// a pre-alarm: the outputs that say so, with light - a lamp, a siren's light signal - or,
	// for a switch, on. An alarm that drives the same output has it.
	if p := m.st.Pre; p != nil && p.Running {
		for i := range m.cfg.Outputs {
			o := &m.cfg.Outputs[i]
			if !o.Prealarm {
				continue
			}
			s := outState{until: p.Until}
			switch o.Type {
			case model.OutputSiren, model.OutputLight:
				s.optical = true
			case model.OutputSwitch, model.OutputPlayer:
				s.acoustic = true
			}
			out[o.Channel] = s
		}
	}
	e := m.st.Episode
	if e == nil || e.Silenced {
		return out
	}
	for i := range m.cfg.Outputs {
		o := &m.cfg.Outputs[i]
		loud, any := false, false
		for _, k := range e.Kinds {
			if !o.Reacts(k.Kind) {
				continue
			}
			if !k.Silent {
				loud, any = true, true
			} else if !o.NotWhenSilent {
				any = true
			}
		}
		var s outState
		switch o.Type {
		case model.OutputSiren:
			s.acoustic = loud && e.Sounding
			s.optical = any && e.Lit
		case model.OutputSwitch, model.OutputPlayer:
			s.acoustic = loud && e.Sounding
		case model.OutputLight:
			s.optical = any && e.Lit
		}
		switch {
		case s.acoustic:
			s.until = e.SoundUntil
		case s.optical:
			s.until = e.LightUntil
		}
		if s.on() {
			out[o.Channel] = s
		}
	}
	return out
}

// signal sends what an output should be doing: on for the time that is left, or the stop.
func (m *machine) signal(channel string, s outState) {
	if left := s.until.Sub(m.now); s.on() && left > 0 {
		m.send(Command{Channel: channel, Op: OpSignal, Acoustic: s.acoustic, Optical: s.optical, For: left})
		return
	}
	m.send(Command{Channel: channel, Op: OpStop})
}

// sync commands the outputs whose doing changed since before.
func (m *machine) sync(before map[string]outState) {
	after := m.desired()
	for i := range m.cfg.Outputs {
		ch := m.cfg.Outputs[i].Channel
		if b, a := before[ch], after[ch]; !a.same(b) {
			m.signal(ch, a)
		}
	}
}

// reassert commands every output, whatever it is believed to be doing: after a start and after
// a change of the file.
func (m *machine) reassert() {
	after := m.desired()
	for i := range m.cfg.Outputs {
		m.signal(m.cfg.Outputs[i].Channel, after[m.cfg.Outputs[i].Channel])
	}
}

// stopAll sends the stop to every output, whatever it is believed to be doing. A test ends too,
// and a pre-alarm's outputs.
func (m *machine) stopAll() {
	m.rt.tests = nil
	if p := m.st.Pre; p != nil && p.Running {
		p.Running = false
	}
	for i := range m.cfg.Outputs {
		m.send(Command{Channel: m.cfg.Outputs[i].Channel, Op: OpStop})
	}
}

// confirm lets the sirens that have it play a tone; a siren that is sounding an alarm keeps
// sounding it.
func (m *machine) confirm(t Tone, d time.Duration) {
	busy := m.desired()
	for i := range m.cfg.Outputs {
		o := &m.cfg.Outputs[i]
		if o.Confirm && !busy[o.Channel].on() {
			m.send(Command{Channel: o.Channel, Op: OpConfirm, Tone: t, For: d})
		}
	}
}

// --- what the machine knows ---

func (m *machine) status(now time.Time) Status {
	if e := m.st.Episode; e != nil && now.Before(e.SoundUntil) {
		return StatusTriggered
	}
	switch m.st.Mode {
	case ModeDisarmed:
		return StatusDisarmed
	case ModeExitDelay:
		return StatusArming
	case ModeEntryDelay:
		return StatusEntryDelay
	case ModeArmed:
		if m.st.Level == model.LevelPerimeter {
			return StatusArmedPerimeter
		}
		return StatusArmedFull
	}
	return StatusDisarmed
}

func (m *machine) armed() bool { return m.st.Mode == ModeArmed || m.st.Mode == ModeEntryDelay }

func contains(list []string, s string) bool {
	i := sort.SearchStrings(list, s)
	return i < len(list) && list[i] == s
}

func remove(list []string, s string) []string {
	i := sort.SearchStrings(list, s)
	if i >= len(list) || list[i] != s {
		return list
	}
	if len(list) == 1 {
		return nil
	}
	return append(list[:i:i], list[i+1:]...)
}

func insert(list []string, s string) []string {
	i := sort.SearchStrings(list, s)
	if i < len(list) && list[i] == s {
		return list
	}
	list = append(list, "")
	copy(list[i+1:], list[i:])
	list[i] = s
	return list
}

// watched says whether the sensor's activations and its device's conditions count: it is
// neither bypassed nor waiting to be in order.
func (m *machine) watched(s *model.Sensor) bool {
	dp := s.Datapoint.String()
	return !contains(m.st.Bypassed, dp) && !contains(m.st.Waiting, dp)
}

func (m *machine) label(datapoint string) string {
	if s := m.cfg.Sensor(datapoint); s != nil {
		return s.Label()
	}
	return datapoint
}

func (m *machine) labels(datapoints []string) []string {
	out := make([]string, len(datapoints))
	for i, dp := range datapoints {
		out[i] = m.label(dp)
	}
	return out
}

func (m *machine) cond(device string, c Condition) bool {
	d := m.rt.devices[device]
	return d != nil && d.on[c]
}

// unclean says why a sensor is not in order for the level, or nothing: its interface is not
// connected, its device is unreachable or tampered with, or - for a sensor the level watches -
// its value is unknown or active.
func (m *machine) unclean(s *model.Sensor, level model.Level) Reason {
	// an outdoor sensor is never in the way of an arming: whatever it reports, the house can
	// be armed
	if s.Kind == model.KindOutdoor {
		return ""
	}
	dev := s.Datapoint.Device()
	switch {
	case m.rt.down[s.Datapoint.Interface]:
		return ReasonInterface
	case m.cond(dev, CondUnreachable):
		return ReasonUnreachable
	case m.cond(dev, CondTamper):
		return ReasonTamper
	}
	if s.IsAlways() || !s.InLevel(level) {
		return ""
	}
	rt := m.rt.sensors[s.Datapoint.String()]
	switch {
	case rt == nil || !rt.known:
		return ReasonUnknown
	case rt.active && s.Kind == model.KindTamper:
		return ReasonTamper
	case rt.active:
		return ReasonOpen
	}
	return ""
}

// blockers lists the sensors that keep the area from arming at the level. A sensor that may be
// open does not block by being open, and neither does a motion detector by still reporting
// motion - whoever arms from inside stands in front of one, and a detector holds its report for
// a while: both are watched from the moment they are in order.
func (m *machine) blockers(level model.Level) []Blocker {
	var out []Blocker
	for i := range m.cfg.Sensors {
		s := &m.cfg.Sensors[i]
		r := m.unclean(s, level)
		if r == "" || (r == ReasonOpen && (s.MayBeOpen || s.Kind == model.KindMotion)) {
			continue
		}
		out = append(out, Blocker{Datapoint: s.Datapoint.String(), Label: s.Label(), Reason: r})
	}
	return out
}

// --- the commands ---

// known says whether a command has a source at all. A panic needs no more than that: it can
// only raise an alarm, never take protection away.
func known(src Source) bool {
	switch src.Kind {
	case SourceUser, SourceDevice, SourceRPC:
		return true
	case SourceNone:
	}
	return false
}

// may says whether the source may operate the area: arm, disarm, silence, acknowledge. A person
// on the page and a control device of the area always may; a client of the lite-rpc interface
// only where the area's switch says so.
func (m *machine) may(src Source) bool {
	switch src.Kind {
	case SourceUser, SourceDevice:
		return true
	case SourceRPC:
		return m.cfg.RPCMayArm
	case SourceNone:
	}
	return false
}

// mayBypass says whether the source may arm anyway, over sensors that are not in order: a
// person, who is shown them first, and a control device where the area's switch says so. A
// client of the lite-rpc interface never may.
func (m *machine) mayBypass(src Source) bool {
	switch src.Kind {
	case SourceUser:
		return true
	case SourceDevice:
		return m.cfg.ControlsMayBypass
	case SourceRPC, SourceNone:
	}
	return false
}

// refuse writes a refusal into the log - or counts it, when the same was written lately (see
// RefusalQuiet).
func (m *machine) refuse(src Source, what string, sensors []string) {
	key := src.String() + "\x00" + what + "\x00" + strings.Join(sensors, "\x00")
	r := m.rt.refusals[key]
	if r != nil && m.now.Before(r.written.Add(r.quiet)) {
		if r.more == 0 {
			r.since = m.now
		}
		r.more++
		return
	}
	if r != nil && r.more > 0 {
		// due, and its line not yet written: this one is the last it counts
		r.more++
		m.writeRepeats(r)
		return
	}
	if len(m.rt.refusals) >= refusalsKept {
		m.flushRefusals(true)
	}
	if m.rt.refusals == nil {
		m.rt.refusals = map[string]*refusalRT{}
	}
	m.rt.refusals[key] = &refusalRT{src: src, what: what, sensors: sensors, written: m.now, quiet: RefusalQuiet}
	m.entry(LogRefused, src, "", sensors, what)
}

// writeRepeats writes the line that says how often a refusal came again, and makes the next
// such line wait twice as long.
func (m *machine) writeRepeats(r *refusalRT) {
	m.add(Entry{Event: LogRefused, Sensors: r.sensors, Detail: r.what, Repeated: r.more, Since: r.since}, r.src)
	r.more, r.since, r.written = 0, time.Time{}, m.now
	r.quiet = min(2*r.quiet, RefusalQuietMax)
}

// flushRefusals writes the lines of the refusals that were counted: all of them when all is
// set (another entry follows, or the memory is full - and the memory starts again), otherwise
// those whose time came; a refusal that did not come again for its time is forgotten.
func (m *machine) flushRefusals(all bool) {
	if len(m.rt.refusals) == 0 {
		return
	}
	keys := make([]string, 0, len(m.rt.refusals))
	for k := range m.rt.refusals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := m.rt.refusals[k]
		due := m.due(r.written.Add(r.quiet))
		if r.more > 0 && (all || due) {
			m.writeRepeats(r)
			due = false
		}
		if all || due {
			delete(m.rt.refusals, k)
		}
	}
}

func (m *machine) arm(level model.Level, anyway bool, src Source) error {
	if level != model.LevelPerimeter && level != model.LevelFull {
		return ErrLevel
	}
	if !m.may(src) {
		m.refuse(src, "arm "+string(level)+": not allowed for this source", nil)
		return ErrNotAllowed
	}
	if m.st.Mode != ModeDisarmed {
		if m.st.Level == level {
			return nil
		}
		m.refuse(src, "arm "+string(level)+": armed at the other level", nil)
		return ErrAlreadyArmed
	}
	blockers := m.blockers(level)
	var bypass []string
	if len(blockers) > 0 {
		names := make([]string, len(blockers))
		for i, b := range blockers {
			names[i] = b.Label
		}
		if !anyway || !m.mayBypass(src) {
			m.refuse(src, "arm "+string(level)+": not ready", names)
			return &NotReadyError{Blockers: blockers, BypassRefused: anyway}
		}
		for _, b := range blockers {
			bypass = insert(bypass, b.Datapoint)
		}
		m.entry(LogBypassed, src, "", names, "")
	}
	m.st.Level = level
	m.st.Bypassed = bypass
	m.st.Waiting = nil
	m.st.Sounded = nil
	m.st.Pre = nil
	if d := m.cfg.ExitDelay.For(level).Std(); d > 0 {
		m.st.Mode = ModeExitDelay
		m.st.Deadline = m.now.Add(d)
		m.entry(LogExitDelay, src, "", nil, string(level))
		tone := ToneExitDelayFull
		if level == model.LevelPerimeter {
			tone = ToneExitDelayPerimeter
		}
		m.confirm(tone, d)
		return nil
	}
	m.becomeArmed(src)
	return nil
}

// becomeArmed arms the area now. Whatever is not in order at this moment - a sensor that may be
// open, a door still open at the end of the exit delay - is named in the log and watched from
// the moment it is in order.
func (m *machine) becomeArmed(src Source) {
	m.st.Mode = ModeArmed
	m.st.Deadline = time.Time{}
	m.st.EntrySensor = ""
	var waiting []string
	for i := range m.cfg.Sensors {
		s := &m.cfg.Sensors[i]
		if contains(m.st.Bypassed, s.Datapoint.String()) {
			continue
		}
		if m.unclean(s, m.st.Level) != "" {
			waiting = insert(waiting, s.Datapoint.String())
		}
	}
	m.st.Waiting = waiting
	m.watchOutdoors()
	m.entry(LogArmed, src, "", nil, string(m.st.Level))
	if len(waiting) > 0 {
		m.entry(LogWaiting, Source{}, "", m.labels(waiting), "")
	}
	tone := ToneArmedFull
	if m.st.Level == model.LevelPerimeter {
		tone = ToneArmedPerimeter
	}
	m.confirm(tone, ConfirmTime)
}

func (m *machine) disarm(src Source) error {
	if !m.may(src) {
		m.refuse(src, "disarm: not allowed for this source", nil)
		return ErrNotAllowed
	}
	was := m.st.Mode != ModeDisarmed
	running := m.st.Episode != nil
	m.st.Mode = ModeDisarmed
	m.st.Level = ""
	m.st.Deadline = time.Time{}
	m.st.EntrySensor = ""
	m.st.Bypassed = nil
	m.st.Waiting = nil
	m.st.Sounded = nil
	m.st.Episode = nil
	m.stopAll()
	m.st.Pre = nil
	if was || running {
		m.entry(LogDisarmed, src, "", nil, "")
	}
	if was {
		m.confirm(ToneDisarmed, ConfirmTime)
	}
	return nil
}

func (m *machine) silence(src Source) error {
	if !m.may(src) {
		m.refuse(src, "silence: not allowed for this source", nil)
		return ErrNotAllowed
	}
	m.stopAll()
	e := m.st.Episode
	if e == nil || e.Silenced {
		return nil
	}
	e.Sounding, e.Lit, e.Silenced = false, false, true
	if !m.now.Before(e.SoundUntil) {
		m.st.Episode = nil
	}
	m.entry(LogSilenced, src, "", nil, "")
	return nil
}

func (m *machine) acknowledge(src Source) error {
	if !m.may(src) {
		m.refuse(src, "acknowledge: not allowed for this source", nil)
		return ErrNotAllowed
	}
	if m.st.Episode == nil && m.st.Memory == nil {
		return nil
	}
	m.stopAll()
	m.st.Episode = nil
	m.st.Memory = nil
	m.st.Sounded = nil
	m.entry(LogAcknowledged, src, "", nil, "")
	return nil
}

func (m *machine) panic(src Source) error {
	if !known(src) {
		m.refuse(src, "panic: no source", nil)
		return ErrNotAllowed
	}
	m.trigger(model.AlarmPanic, m.cfg.Silent, "panic ("+src.String()+")", "", "")
	return nil
}

// control takes a press of a control device: the command its entry in the area's file names,
// given by the device - which always may. Arming over sensors that are not in order follows
// the area's switch for control devices; the panic alarm carries the device's name like a
// panic sensor's.
func (m *machine) control(datapoint string) error {
	c := m.cfg.Control(datapoint)
	if c == nil {
		return nil
	}
	m.rt.presses[datapoint] = m.now
	src := Source{Kind: SourceDevice, Name: c.Label()}
	switch c.Action {
	case model.ActionArmFull:
		return m.arm(model.LevelFull, true, src)
	case model.ActionArmPerimeter:
		return m.arm(model.LevelPerimeter, true, src)
	case model.ActionDisarm:
		return m.disarm(src)
	case model.ActionPanic:
		m.trigger(model.AlarmPanic, m.cfg.Silent, c.Label(), datapoint, "")
	}
	return nil
}

// test switches one output on for TestTime, so a person can hear and see that it works: only
// from the page, only while the area is disarmed and no alarm is running (a test would take an
// alarm's signal away), and with an entry in the log. The output is off again by its own limit.
func (m *machine) test(channel string, src Source) error {
	o := m.cfg.Output(channel)
	if o == nil {
		return ErrUnknownOutput
	}
	if src.Kind != SourceUser {
		m.refuse(src, "test: not allowed for this source", []string{o.Label()})
		return ErrNotAllowed
	}
	if m.st.Mode != ModeDisarmed || m.st.Episode != nil {
		m.refuse(src, "test: only while disarmed and no alarm is running", []string{o.Label()})
		return ErrNotDisarmed
	}
	if m.rt.tests == nil {
		m.rt.tests = map[string]time.Time{}
	}
	m.rt.tests[channel] = m.now.Add(TestTime)
	m.entry(LogOutputTest, src, "", []string{o.Label()}, "")
	m.signal(channel, testState(o, m.rt.tests[channel]))
	return nil
}

// testState is what an output does while it is tested: all it can.
func testState(o *model.Output, until time.Time) outState {
	s := outState{until: until}
	switch o.Type {
	case model.OutputSiren:
		s.acoustic, s.optical = true, true
	case model.OutputSwitch, model.OutputPlayer:
		s.acoustic = true
	case model.OutputLight:
		s.optical = true
	}
	return s
}

// --- the alarm ---

// trigger raises an alarm of a kind: into the alarm memory always, and to the outputs unless
// an alarm of this kind is running already or the kind has sounded as often as the area allows.
func (m *machine) trigger(k model.AlarmKind, silent bool, label, datapoint, detail string) {
	act := Activation{Kind: k, Sensor: label, Datapoint: datapoint, At: m.now, Silent: silent}
	switch mem := m.st.Memory; {
	case mem == nil:
		m.st.Memory = &Memory{First: act}
	case len(mem.More) < MaxMemory:
		mem.More = append(mem.More, act)
	default:
		mem.Dropped++
	}
	if silent {
		if detail != "" {
			detail += ", "
		}
		detail += "silent"
	}
	before := m.desired()
	e := m.st.Episode
	open := e != nil && m.now.Before(e.SoundUntil)
	switch {
	case open && e.kind(k) != nil:
		if ek := e.kind(k); ek.Silent && !silent && !e.Silenced {
			ek.Silent = false
		}
		m.entry(LogAlarmMore, Source{}, k, []string{label}, detail)
	case m.st.Sounded[k] >= m.cfg.AlarmsPerArming:
		m.entry(LogNotSounded, Source{}, k, []string{label}, detail)
	default:
		if m.st.Sounded == nil {
			m.st.Sounded = map[model.AlarmKind]int{}
		}
		m.st.Sounded[k]++
		if open && !e.Silenced {
			e.Kinds = append(e.Kinds, EpisodeKind{Kind: k, Silent: silent})
		} else {
			e = &Episode{Kinds: []EpisodeKind{{Kind: k, Silent: silent}}}
			m.st.Episode = e
		}
		e.Sounding, e.Lit, e.Silenced = true, true, false
		e.SoundUntil = m.now.Add(m.cfg.AlarmDuration.Std())
		e.LightUntil = m.now.Add(m.cfg.LightDuration.Std())
		m.entry(LogAlarm, Source{}, k, []string{label}, detail)
	}
	m.sync(before)
}

// endEntryDelay takes the area out of the entry delay because an alarm is raised.
func (m *machine) endEntryDelay() {
	if m.st.Mode == ModeEntryDelay {
		m.st.Mode = ModeArmed
		m.st.Deadline = time.Time{}
		m.st.EntrySensor = ""
	}
}

// --- the pre-alarm ---

// away says whether the outdoor sensors are watched: the area is armed at full protection.
func (m *machine) away() bool { return m.st.Pre != nil }

// grace is how long after the arming the outdoor sensors do not count yet.
func (m *machine) grace() time.Duration {
	return max(PrealarmGrace, m.cfg.ExitDelay.Full.Std())
}

// watchOutdoors begins the watch of the outdoor sensors when the area becomes armed at full
// protection. They count from a while later on - whoever armed the area leaves past them - and
// one that is active at this moment counts once it was inactive.
func (m *machine) watchOutdoors() {
	m.st.Pre = nil
	if m.st.Level != model.LevelFull {
		return
	}
	m.st.Pre = &Prealarm{From: m.now.Add(m.grace())}
	for i := range m.cfg.Sensors {
		s := &m.cfg.Sensors[i]
		if rt := m.rt.sensors[s.Datapoint.String()]; s.Kind == model.KindOutdoor && rt != nil && rt.active {
			m.st.Tripped = insert(m.st.Tripped, s.Datapoint.String())
		}
	}
}

func (m *machine) seen(datapoint string) Seen { return m.st.Pre.Seen[datapoint] }

func (m *machine) setSeen(datapoint string, seen Seen) {
	p := m.st.Pre
	if seen == (Seen{}) {
		delete(p.Seen, datapoint)
		if len(p.Seen) == 0 {
			p.Seen = nil
		}
		return
	}
	if p.Seen == nil {
		p.Seen = map[string]Seen{}
	}
	p.Seen[datapoint] = seen
}

// outdoor takes what an outdoor sensor of a device reports.
func (m *machine) outdoor(s *model.Sensor, active, rising, first bool) {
	if !m.away() {
		return
	}
	dp := s.Datapoint.String()
	if !active {
		if seen := m.seen(dp); !seen.Since.IsZero() {
			seen.Since = time.Time{}
			m.setSeen(dp, seen)
		}
		return
	}
	// active before the outdoor sensors counted, or counted before a restart: not again
	if !rising || m.now.Before(m.st.Pre.From) || (first && contains(m.st.Tripped, dp)) {
		if rising {
			m.st.Tripped = insert(m.st.Tripped, dp)
		}
		return
	}
	m.st.Tripped = insert(m.st.Tripped, dp)
	m.activate(s)
}

// hook takes a call of a webhook sensor: active from now for WebhookHold. A call while it is
// active holds it active for longer and is no new activation.
func (m *machine) hook(datapoint string) {
	s := m.cfg.Sensor(datapoint)
	if s == nil || !s.IsWebhook() {
		return
	}
	rt := m.rt.sensors[datapoint]
	if rt == nil {
		rt = &sensorRT{}
		m.rt.sensors[datapoint] = rt
	}
	// (when it was called last is shown whether the area is armed or not: the walk test of a camera)
	rt.known, rt.last = true, m.now
	if !m.away() || m.now.Before(m.st.Pre.From) {
		return
	}
	seen := m.seen(datapoint)
	hold := m.now.Add(WebhookHold)
	if !seen.Hold.IsZero() {
		// the state is written when the time it holds moves on by a quarter, not at every call
		if hold.Sub(seen.Hold) >= WebhookHold/4 {
			seen.Hold = hold
			m.setSeen(datapoint, seen)
		}
		return
	}
	seen.Hold = hold
	m.setSeen(datapoint, seen)
	m.activate(s)
}

// activate counts an outdoor sensor that became active: with another one inside the window -
// where the area says so - it is an alarm, else a pre-alarm.
func (m *machine) activate(s *model.Sensor) {
	dp := s.Datapoint.String()
	pre := m.cfg.Prealarm
	seen := m.seen(dp)
	seen.Last, seen.Since = m.now, m.now
	m.setSeen(dp, seen)
	if pre.Escalate {
		for other, o := range m.st.Pre.Seen {
			if other != dp && !o.Last.IsZero() && m.now.Sub(o.Last) <= pre.Window.Std() {
				m.escalate(s, "a second outdoor sensor within "+pre.Window.String())
				return
			}
		}
	}
	p := m.st.Pre
	if m.now.Before(p.Quiet) {
		// one runs, or the cooldown after it: nothing new
		return
	}
	before := m.desired()
	p.Running = true
	p.Until = m.now.Add(m.cfg.PrealarmTime().Std())
	p.Quiet = p.Until.Add(pre.Cooldown.Std())
	p.Sensor, p.Datapoint, p.At = s.Label(), dp, m.now
	m.entry(LogPrealarm, Source{}, "", []string{s.Label()}, "")
	m.sync(before)
}

// escalate makes a burglar alarm of what the outdoor sensors saw. What was counted for it is
// not counted again: the next alarm needs new activations.
func (m *machine) escalate(s *model.Sensor, why string) {
	for dp, seen := range m.st.Pre.Seen {
		seen.Last, seen.Since = time.Time{}, time.Time{}
		m.setSeen(dp, seen)
	}
	m.entry(LogPrealarmAlarm, Source{}, "", []string{s.Label()}, why)
	m.endEntryDelay()
	m.trigger(model.AlarmIntrusion, m.cfg.Silent, s.Label(), s.Datapoint.String(), "pre-alarm: "+why)
}

// tickPre is the pre-alarm's share of time passing: a webhook's hold ends, a sensor has been
// active for as long as the area takes for an alarm, the pre-alarm's outputs go off.
func (m *machine) tickPre() {
	p := m.st.Pre
	if p == nil {
		return
	}
	dps := make([]string, 0, len(p.Seen))
	for dp := range p.Seen {
		dps = append(dps, dp)
	}
	sort.Strings(dps)
	pre := m.cfg.Prealarm
	for _, dp := range dps {
		seen := m.seen(dp)
		if !seen.Hold.IsZero() && m.due(seen.Hold) {
			seen.Hold, seen.Since = time.Time{}, time.Time{}
			m.setSeen(dp, seen)
		}
		if s := m.cfg.Sensor(dp); s != nil && pre.Escalate && pre.Sustain > 0 && !seen.Since.IsZero() && m.due(seen.Since.Add(pre.Sustain.Std())) {
			m.escalate(s, "active for "+pre.Sustain.String())
		}
	}
	if p.Running && m.due(p.Until) {
		before := m.desired()
		p.Running = false
		m.entry(LogPrealarmEnd, Source{}, "", nil, "")
		m.sync(before)
	}
}

// --- sensors and devices ---

func (m *machine) sensor(datapoint string, value any) {
	s := m.cfg.Sensor(datapoint)
	if s == nil || !model.IsValue(value) {
		return
	}
	rt := m.rt.sensors[datapoint]
	if rt == nil {
		rt = &sensorRT{}
		m.rt.sensors[datapoint] = rt
	}
	// a webhook has no value: it is called (EvHook)
	if s.IsWebhook() {
		return
	}
	active := s.IsActive(value)
	first := !rt.known
	rising := active && (first || !rt.active)
	rt.known, rt.active = true, active
	if !active {
		m.st.Tripped = remove(m.st.Tripped, datapoint)
	}
	// the last activation is a step from inactive to active: a sensor that is active at its
	// first reading - a window open when the system starts - was not seen becoming so
	if rising && !first {
		rt.last = m.now
	}
	if s.Kind == model.KindOutdoor {
		m.outdoor(s, active, rising, first)
		return
	}
	if !rising {
		m.recheck()
		return
	}
	silent := m.cfg.Silent
	switch s.Kind {
	case model.KindHazard:
		silent = false
	case model.KindPanic:
		silent = silent || s.Silent
	case model.KindDoor, model.KindWindow, model.KindMotion, model.KindTamper:
	case model.KindOutdoor:
		// (taken above: an outdoor sensor never gets here)
	}
	if !s.IsAlways() && (!m.armed() || !s.InLevel(m.st.Level) || !m.watched(s)) {
		return
	}
	// the activation counts - once: still active after a restart, it is not counted again
	if first && contains(m.st.Tripped, datapoint) {
		return
	}
	m.st.Tripped = insert(m.st.Tripped, datapoint)
	if s.IsAlways() {
		m.trigger(s.Kind.Alarm(), silent, s.Label(), datapoint, "")
		return
	}
	if s.EntryDelay && m.cfg.EntryDelay > 0 {
		if m.st.Mode == ModeEntryDelay {
			// the delay runs already
			return
		}
		// with the burglar alarm running there is nothing to delay
		if e := m.st.Episode; e == nil || !m.now.Before(e.SoundUntil) || e.kind(model.AlarmIntrusion) == nil {
			d := m.cfg.EntryDelay.Std()
			m.st.Mode = ModeEntryDelay
			m.st.Deadline = m.now.Add(d)
			m.st.EntrySensor = datapoint
			m.entry(LogEntryDelay, Source{}, "", []string{s.Label()}, "")
			m.confirm(ToneEntryDelay, d)
			return
		}
	}
	m.endEntryDelay()
	m.trigger(s.Kind.Alarm(), silent, s.Label(), datapoint, "")
}

// recheck starts watching the waiting sensors that are in order now.
func (m *machine) recheck() {
	if !m.armed() || len(m.st.Waiting) == 0 {
		return
	}
	var still, done []string
	for _, dp := range m.st.Waiting {
		if s := m.cfg.Sensor(dp); s != nil && m.unclean(s, m.st.Level) != "" {
			still = append(still, dp)
			continue
		}
		done = append(done, dp)
	}
	if len(done) == 0 {
		return
	}
	m.st.Waiting = still
	m.entry(LogWatched, Source{}, "", m.labels(done), "")
}

// onDevice names what the area has on a device: its sensors, its outputs and its control
// devices.
func (m *machine) onDevice(device string) (sensors []*model.Sensor, names []string) {
	for i := range m.cfg.Sensors {
		if s := &m.cfg.Sensors[i]; s.Datapoint.Device() == device {
			sensors = append(sensors, s)
			names = append(names, s.Label())
		}
	}
	for i := range m.cfg.Outputs {
		if o := &m.cfg.Outputs[i]; model.DeviceOf(o.Channel) == device {
			names = append(names, o.Label())
		}
	}
	for i := range m.cfg.Controls {
		if c := &m.cfg.Controls[i]; c.Datapoint.Device() == device {
			names = append(names, c.Label())
		}
	}
	return sensors, names
}

func (m *machine) supervision(device string, c Condition, on bool) {
	if c != CondTamper && c != CondUnreachable && c != CondLowBattery {
		return
	}
	sensors, names := m.onDevice(device)
	if len(names) == 0 {
		return
	}
	d := m.rt.devices[device]
	if d == nil {
		d = &deviceRT{}
		m.rt.devices[device] = d
	}
	first := !d.known[c]
	if !first && d.on[c] == on {
		return
	}
	d.known[c], d.on[c] = true, on
	if first && !on {
		return
	}
	var ev LogEvent
	switch c {
	case CondTamper:
		ev = LogTamperEnd
		if on {
			ev = LogTamper
		}
	case CondUnreachable:
		ev = LogReachable
		if on {
			ev = LogUnreachable
		}
	case CondLowBattery:
		ev = LogBatteryOK
		if on {
			ev = LogLowBattery
		}
	}
	m.entry(ev, Source{}, "", names, "")
	key := device + "|" + c.String()
	if !on {
		m.st.Tripped = remove(m.st.Tripped, key)
		m.recheck()
		return
	}
	if c == CondLowBattery || (c == CondUnreachable && !m.cfg.UnreachableIsAlarm) || !m.armed() {
		return
	}
	// only a watched sensor of the device makes its condition an alarm. A control device's
	// never does - it is logged and shown: a key fob leaves the house with its owner, and a
	// keypad that is tampered with blocks itself.
	var hit *model.Sensor
	for _, s := range sensors {
		// (an outdoor sensor's device likewise: it stands in the weather, and in reach)
		if s.Kind != model.KindOutdoor && m.watched(s) {
			hit = s
			break
		}
	}
	if hit == nil || (first && contains(m.st.Tripped, key)) {
		return
	}
	m.st.Tripped = insert(m.st.Tripped, key)
	m.endEntryDelay()
	m.trigger(model.AlarmTamper, m.cfg.Silent, hit.Label(), hit.Datapoint.String(), c.String())
}

func (m *machine) usesInterface(name string) bool {
	for i := range m.cfg.Sensors {
		if m.cfg.Sensors[i].Datapoint.Interface == name {
			return true
		}
	}
	for i := range m.cfg.Outputs {
		if model.InterfaceOf(m.cfg.Outputs[i].Channel) == name {
			return true
		}
	}
	for i := range m.cfg.Controls {
		if m.cfg.Controls[i].Datapoint.Interface == name {
			return true
		}
	}
	return false
}

func (m *machine) iface(name string, connected bool) {
	if !m.usesInterface(name) || m.rt.down[name] == !connected {
		return
	}
	if connected {
		delete(m.rt.down, name)
		m.entry(LogInterfaceUp, Source{}, "", []string{name}, "")
		m.recheck()
		return
	}
	m.rt.down[name] = true
	m.entry(LogInterfaceDown, Source{}, "", []string{name}, "")
}

func (m *machine) output(channel, err string) {
	o := m.cfg.Output(channel)
	if o == nil || m.rt.failed[channel] == err {
		return
	}
	if err == "" {
		delete(m.rt.failed, channel)
		m.entry(LogOutputOK, Source{}, "", []string{o.Label()}, "")
		return
	}
	m.rt.failed[channel] = err
	m.entry(LogOutputFailed, Source{}, "", []string{o.Label()}, err)
}

// --- time ---

func (m *machine) due(t time.Time) bool { return !m.now.Before(t) }

// clamp holds every deadline to what the area's settings allow from now: a clock that was set
// back, or a state from a time the clock was wrong, never makes a delay or an alarm longer
// than its whole length.
func (m *machine) clamp() {
	limit := func(t *time.Time, d time.Duration) {
		if max := m.now.Add(d); t.After(max) {
			*t = max
		}
	}
	for _, r := range m.rt.refusals {
		if r.written.After(m.now) {
			r.written = m.now
		}
	}
	switch m.st.Mode {
	case ModeExitDelay:
		limit(&m.st.Deadline, m.cfg.ExitDelay.For(m.st.Level).Std())
	case ModeEntryDelay:
		limit(&m.st.Deadline, m.cfg.EntryDelay.Std())
	case ModeDisarmed, ModeArmed:
	}
	if e := m.st.Episode; e != nil {
		limit(&e.SoundUntil, m.cfg.AlarmDuration.Std())
		limit(&e.LightUntil, m.cfg.LightDuration.Std())
	}
	if p := m.st.Pre; p != nil {
		pre := m.cfg.Prealarm
		limit(&p.From, m.grace())
		limit(&p.Until, m.cfg.PrealarmTime().Std())
		limit(&p.Quiet, m.cfg.PrealarmTime().Std()+pre.Cooldown.Std())
		for dp, seen := range p.Seen {
			limit(&seen.Hold, WebhookHold)
			limit(&seen.Last, 0)
			limit(&seen.Since, 0)
			p.Seen[dp] = seen
		}
	}
}

func (m *machine) tick() {
	m.flushRefusals(false)
	switch m.st.Mode {
	case ModeExitDelay:
		if m.due(m.st.Deadline) {
			m.becomeArmed(Source{})
		}
	case ModeEntryDelay:
		if m.due(m.st.Deadline) {
			dp := m.st.EntrySensor
			m.endEntryDelay()
			m.trigger(model.AlarmIntrusion, m.cfg.Silent, m.label(dp), dp, "entry delay over")
		}
	case ModeDisarmed, ModeArmed:
	}
	m.tickPre()
	e := m.st.Episode
	if e == nil {
		return
	}
	before := m.desired()
	if e.Sounding && m.due(e.SoundUntil) {
		e.Sounding = false
		m.entry(LogSoundEnd, Source{}, "", nil, "")
	}
	if e.Lit && m.due(e.LightUntil) {
		e.Lit = false
		m.entry(LogLightEnd, Source{}, "", nil, "")
	}
	if !e.Sounding && !e.Lit && m.due(e.SoundUntil) {
		m.st.Episode = nil
	}
	m.sync(before)
}

// next answers the next deadline, the zero time when there is none.
func (m *machine) next() time.Time {
	var t time.Time
	earlier := func(x time.Time) {
		if t.IsZero() || x.Before(t) {
			t = x
		}
	}
	if m.st.Mode == ModeExitDelay || m.st.Mode == ModeEntryDelay {
		earlier(m.st.Deadline)
	}
	if e := m.st.Episode; e != nil {
		if e.Sounding || e.Silenced {
			earlier(e.SoundUntil)
		}
		if e.Lit {
			earlier(e.LightUntil)
		}
	}
	if p := m.st.Pre; p != nil {
		if p.Running {
			earlier(p.Until)
		}
		pre := m.cfg.Prealarm
		for _, seen := range p.Seen {
			if !seen.Hold.IsZero() {
				earlier(seen.Hold)
			}
			if pre.Escalate && pre.Sustain > 0 && !seen.Since.IsZero() {
				earlier(seen.Since.Add(pre.Sustain.Std()))
			}
		}
	}
	// the end of a test is a deadline too: who watches the area is told that it is over
	for _, until := range m.rt.tests {
		if m.now.Before(until) {
			earlier(until)
		}
	}
	return t
}

// resume starts the machine with the state that was kept: what is due ends now, and every
// output is told what it should be doing - for the time that is left, or the stop.
func (m *machine) resume() {
	if m.rt.lost {
		m.entry(LogStateLost, Source{}, "", nil, "")
	}
	m.prune()
	if m.armed() && m.st.Level == model.LevelFull && m.st.Pre == nil {
		// a state from before there were pre-alarms: the outdoor sensors count from now
		m.st.Pre = &Prealarm{From: m.now}
	}
	m.tick()
	m.entry(LogResumed, Source{}, "", nil, m.st.Mode.String())
	// every output is told once: what the tick sent to some of them is part of it
	kept := m.cmds[:0]
	for _, c := range m.cmds {
		if c.Op == OpConfirm {
			kept = append(kept, c)
		}
	}
	m.cmds = kept
	m.reassert()
}

// prune takes out of the state what the area's file no longer has.
func (m *machine) prune() {
	keep := func(list []string) []string {
		var out []string
		for _, dp := range list {
			if m.cfg.Sensor(dp) != nil {
				out = append(out, dp)
			}
		}
		return out
	}
	m.st.Bypassed = keep(m.st.Bypassed)
	m.st.Waiting = keep(m.st.Waiting)
	var tripped []string
	for _, k := range m.st.Tripped {
		device, _, condition := strings.Cut(k, "|")
		if condition {
			if sensors, _ := m.onDevice(device); len(sensors) == 0 {
				continue
			}
		} else if m.cfg.Sensor(k) == nil {
			continue
		}
		tripped = append(tripped, k)
	}
	m.st.Tripped = tripped
	if p := m.st.Pre; p != nil {
		for dp := range p.Seen {
			if s := m.cfg.Sensor(dp); s == nil || s.Kind != model.KindOutdoor {
				delete(p.Seen, dp)
			}
		}
	}
}

func (m *machine) config(cfg *model.Area, src Source) {
	if cfg == nil {
		return
	}
	old := m.cfg
	m.cfg = cfg
	for i := range old.Outputs {
		if ch := old.Outputs[i].Channel; cfg.Output(ch) == nil {
			m.cmds = append(m.cmds, Command{Area: old.Key, Channel: ch, Op: OpStop})
			delete(m.rt.failed, ch)
		}
	}
	for dp := range m.rt.sensors {
		if cfg.Sensor(dp) == nil {
			delete(m.rt.sensors, dp)
		}
	}
	for dp := range m.rt.presses {
		if cfg.Control(dp) == nil {
			delete(m.rt.presses, dp)
		}
	}
	m.prune()
	if m.armed() {
		// a sensor that is new while the area is armed is watched once it is in order
		for i := range cfg.Sensors {
			s := &cfg.Sensors[i]
			if dp := s.Datapoint.String(); old.Sensor(dp) == nil && m.unclean(s, m.st.Level) != "" {
				m.st.Waiting = insert(m.st.Waiting, dp)
			}
		}
	}
	m.clamp()
	m.entry(LogConfig, src, "", nil, "")
	m.reassert()
}
