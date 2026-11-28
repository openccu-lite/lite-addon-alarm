package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Caller is the slice of the system's client the outputs use: one call to an interface process.
type Caller interface {
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
}

// Results is where the outputs say what became of a command: the engine's OutputResult.
type Results interface {
	OutputResult(channel string, err error)
}

// The outputs' times.
const (
	// DefaultGap is the pause before a command that switches something on, on a radio
	// interface: an alarm's burst of commands must not become a burst on air. A stop does not
	// wait for it.
	DefaultGap = 300 * time.Millisecond
	// DefaultTimeout bounds one write.
	DefaultTimeout = 30 * time.Second
	// StopRetryFor is how long a stop that fails is tried again at least; it is tried for as
	// long as the output can still be on by a command of this process.
	StopRetryFor = 2 * time.Minute
	// DutyCycleLimit is the duty cycle (percent) of an interface's radio module from which the
	// confirmation tones are left out: what airtime is left is the alarm's and the stops'.
	DutyCycleLimit = 80.0
)

// retryAfter is the wait before the n-th new attempt: 5 s, doubling to a minute.
func retryAfter(n int) time.Duration {
	d := 5 * time.Second
	for i := 1; i < n && d < time.Minute; i++ {
		d *= 2
	}
	return min(d, time.Minute)
}

// Radio says whether an interface sends by radio (and so has a duty cycle to mind).
func Radio(iface string) bool { return iface == "BidCos-RF" || iface == "HmIP-RF" }

// item is a command that waits.
type item struct {
	cmd engine.Command
	seq uint64
	// until is when the output must be off again by itself (commands that switch on)
	until time.Time
	// stop says a stop that was never sent stands behind this command: when the command is
	// not sent after all, the stop is
	stop bool
	// tries counts the attempts, first is when the first was made, notBefore when the next may be
	tries     int
	first     time.Time
	notBefore time.Time
}

func (it *item) isStop() bool { return it.cmd.Op == engine.OpStop }

// toStop makes the command the stop it stood for.
func (it *item) toStop() {
	it.cmd = engine.Command{Area: it.cmd.Area, Channel: it.cmd.Channel, Op: engine.OpStop}
	it.stop, it.until, it.tries, it.first = false, time.Time{}, 0, time.Time{}
}

// urgent says the command is a stop, or stands for one: it goes first and does not wait.
func (it *item) urgent() bool { return it.isStop() || it.stop }

// rank orders what goes first: stops - and what stands for one -, then alarm signals, then
// confirmation tones.
func (it *item) rank() int {
	if it.stop {
		return 0
	}
	switch it.cmd.Op {
	case engine.OpStop:
		return 0
	case engine.OpSignal:
		return 1
	case engine.OpConfirm:
		return 2
	}
	return 3
}

// line is one interface's commands: at most one waits per channel - the newest, which says
// all there is to say about the channel - and one is on its way.
type line struct {
	name    string
	pending map[string]*item
	busy    bool
	// free is when the next command that switches something on may go (the gap)
	free  time.Time
	timer clock.Timer
	// duty is the radio module's duty cycle in percent, when known
	duty      float64
	dutyKnown bool
}

// Outputs is the engine's Outputs: it takes the commands, never blocking, and sends them to
// the devices one after the other per interface, each awaiting its answer.
//
//   - Per channel only the newest command waits: a command says all there is to say about its
//     output, so a stop followed by a tone is the tone, and an alarm followed by a stop is the
//     stop. A command that took the place of a stop and is then not sent - its time ran out
//     while it waited, the channel refused it, it was left out for the duty cycle - becomes
//     that stop again. The last stop is never dropped.
//   - Stops - and a command that stands for one - go first and do not wait for the gap; then
//     alarm signals; then confirmation tones.
//   - A command that switches on carries the time that is left of its limit when it goes out,
//     not the time it was given: waiting never makes an output stay on longer. With less than
//     a second left it is a stop.
//   - A stop that fails is tried again - after 5 s, 10 s, 20 s, 40 s, then every minute - for
//     two minutes at least and for as long as the output can still be on; an alarm signal that
//     fails is tried again while its time lasts; a confirmation tone is not.
//   - With the radio module's duty cycle at DutyCycleLimit or above, confirmation tones are
//     left out.
type Outputs struct {
	Clock   clock.Clock
	Lite    Caller
	Catalog *Catalog
	// Gap and Timeout replace the defaults when set.
	Gap     time.Duration
	Timeout time.Duration
	Log     func(format string, args ...any)

	mu       sync.Mutex
	idle     *sync.Cond
	results  Results
	outputs  map[string]model.Output
	lines    map[string]*line
	onUntil  map[string]time.Time
	seq      uint64
	inflight int
	closed   bool
}

func (o *Outputs) logf(format string, args ...any) {
	if o.Log != nil {
		o.Log(format, args...)
	}
}

// init makes the maps. The lock is held.
func (o *Outputs) init() {
	if o.lines == nil {
		o.lines = map[string]*line{}
		o.outputs = map[string]model.Output{}
		o.onUntil = map[string]time.Time{}
		o.idle = sync.NewCond(&o.mu)
	}
}

// SetAreas tells the outputs what the areas' files say about each output (its type, its tone).
// Call it before the engine gets the same files.
func (o *Outputs) SetAreas(areas []*model.Area) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.init()
	o.outputs = map[string]model.Output{}
	for _, a := range areas {
		c := a.Clone()
		for _, out := range c.Outputs {
			o.outputs[out.Channel] = out
		}
	}
}

// Attach names where the results go.
func (o *Outputs) Attach(r Results) {
	o.mu.Lock()
	o.init()
	o.results = r
	o.mu.Unlock()
}

func (o *Outputs) line(iface string) *line {
	l := o.lines[iface]
	if l == nil {
		l = &line{name: iface, pending: map[string]*item{}}
		o.lines[iface] = l
	}
	return l
}

// Send takes a command of the engine. It does not block and does not call the engine.
func (o *Outputs) Send(cmd engine.Command) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.init()
	if o.closed {
		return
	}
	now := o.Clock.Now()
	o.seq++
	it := &item{cmd: cmd, seq: o.seq, notBefore: now}
	if !it.isStop() {
		if cmd.For <= 0 {
			// the engine never sends one; what has no time limit switches nothing on
			o.logf("%s: a command without a time limit is not sent: the output is stopped instead", cmd)
			it.toStop()
		} else {
			it.until = now.Add(cmd.For)
		}
	}
	l := o.line(model.InterfaceOf(cmd.Channel))
	o.put(l, it)
	o.pump(l)
}

// put makes it the command that waits for its channel; a stop that waited there stays behind
// it. The lock is held.
func (o *Outputs) put(l *line, it *item) {
	if old := l.pending[it.cmd.Channel]; old != nil && !it.isStop() {
		it.stop = it.stop || old.isStop() || old.stop
	}
	l.pending[it.cmd.Channel] = it
}

// requeue puts a command that was on its way back - unless a newer one waits for the channel,
// which then stands for it. The lock is held.
func (o *Outputs) requeue(l *line, it *item) {
	if newer := l.pending[it.cmd.Channel]; newer != nil {
		if !newer.isStop() {
			newer.stop = newer.stop || it.isStop() || it.stop
		}
		return
	}
	l.pending[it.cmd.Channel] = it
}

func (o *Outputs) gap() time.Duration {
	if o.Gap > 0 {
		return o.Gap
	}
	return DefaultGap
}

// due is when a command may go: a stop as soon as it is there (or its next attempt is due),
// the others not before the gap is over.
func (l *line) due(it *item) time.Time {
	if !it.urgent() && l.free.After(it.notBefore) {
		return l.free
	}
	return it.notBefore
}

// pump sends the next command of a line when none is on its way, or arms the timer for it.
// The lock is held; nothing here calls out.
func (o *Outputs) pump(l *line) {
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	if l.busy || o.closed {
		return
	}
	now := o.Clock.Now()
	for {
		var next *item
		var wake time.Time
		for _, it := range l.pending {
			at := l.due(it)
			if at.After(now) {
				if wake.IsZero() || at.Before(wake) {
					wake = at
				}
				continue
			}
			if next == nil || it.rank() < next.rank() || (it.rank() == next.rank() && it.seq < next.seq) {
				next = it
			}
		}
		if next == nil {
			if !wake.IsZero() {
				name := l.name
				l.timer = o.Clock.AfterFunc(wake.Sub(now), func() { o.wake(name) })
			}
			return
		}
		delete(l.pending, next.cmd.Channel)
		if !next.isStop() && next.until.Sub(now) < time.Second {
			// its time ran out while it waited: at that time the output is off
			next.toStop()
		}
		if next.cmd.Op == engine.OpConfirm && l.dutyKnown && l.duty >= DutyCycleLimit {
			o.logf("%s: left out, the duty cycle of %s is at %s %%", next.cmd, l.name, short(l.duty))
			if !next.stop {
				continue
			}
			next.toStop()
		}
		if next.tries == 0 {
			next.first = now
		}
		next.tries++
		if !next.isStop() {
			// whatever becomes of the write: from now on the output may be on until then
			if next.until.After(o.onUntil[next.cmd.Channel]) {
				o.onUntil[next.cmd.Channel] = next.until
			}
		}
		l.busy = true
		o.inflight++
		var out *model.Output
		if cfg, ok := o.outputs[next.cmd.Channel]; ok {
			out = &cfg
		}
		go o.exec(l, next, out)
		return
	}
}

func (o *Outputs) wake(iface string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if l := o.lines[iface]; l != nil {
		l.timer = nil
		o.pump(l)
	}
}

// errRefused marks a failure that another attempt cannot mend: the channel is not there, or
// it cannot do what the command asks.
type errRefused struct{ error }

// write plans one command and sends it. It is called without the lock. warn says what the
// output's file asks for and its channel cannot do, found at a stop: a stop is planned from the
// description alone and so succeeds on a channel that could never be switched on for a time -
// which the engine, and the page, should know before an alarm finds out.
func (o *Outputs) write(it *item, out *model.Output) (w Write, warn, err error) {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	channel := it.cmd.Channel
	iface, address, ok := splitChannel(channel)
	if !ok {
		return Write{}, nil, errRefused{fmt.Errorf("%q is not a channel", channel)}
	}
	found, unknown, err := o.Catalog.Describe(ctx, []string{channel})
	ch, described := found[channel]
	switch {
	case unknown[channel]:
		return Write{}, nil, errRefused{fmt.Errorf("the system has no such channel")}
	case !described:
		return Write{}, nil, err
	}
	// the time that is left now, as late as it can be read: what the write says is what the
	// output does from the moment it arrives
	w, err = Plan(out, it.cmd, it.until.Sub(o.Clock.Now()), ch)
	if err == nil {
		err = Guard(w, ch)
	}
	if err != nil {
		return Write{}, nil, errRefused{err}
	}
	if it.isStop() && out != nil {
		warn = CheckOutput(out, ch)
	}
	_, err = o.Lite.Call(ctx, iface, "putParamset", address, "VALUES", w.Values)
	return w, warn, err
}

// exec sends one command and says what became of it.
func (o *Outputs) exec(l *line, it *item, out *model.Output) {
	w, warn, err := o.write(it, out)
	o.mu.Lock()
	now := o.Clock.Now()
	channel := it.cmd.Channel
	l.busy = false
	o.inflight--
	if Radio(l.name) {
		l.free = now.Add(o.gap())
	}
	var refused errRefused
	switch {
	case err == nil && w.On:
		o.onUntil[channel] = it.until
	case err == nil:
		delete(o.onUntil, channel)
	case errors.As(err, &refused):
		// another attempt would be refused the same way; the stop behind it can still be done
		if it.stop {
			it.toStop()
			it.notBefore = now
			o.requeue(l, it)
		}
	default:
		o.again(l, it, now)
	}
	if err != nil {
		o.logf("%s: %v", it.cmd, err)
	}
	results := o.results
	o.inflight++ // the result is still to be told
	o.pump(l)
	o.mu.Unlock()
	if err == nil {
		err = warn
	}
	// (without the lock: the engine may give the next command while it takes the result)
	if results != nil {
		results.OutputResult(channel, err)
	}
	o.mu.Lock()
	o.inflight--
	o.idle.Broadcast()
	o.mu.Unlock()
}

// again decides whether a command that failed is tried once more. The lock is held.
func (o *Outputs) again(l *line, it *item, now time.Time) {
	next := now.Add(retryAfter(it.tries))
	switch it.cmd.Op {
	case engine.OpStop:
		horizon := it.first.Add(StopRetryFor)
		if on := o.onUntil[it.cmd.Channel]; on.After(horizon) {
			horizon = on
		}
		if !now.Before(horizon) {
			o.logf("%s: given up after %d attempts", it.cmd, it.tries)
			return
		}
		if next.After(horizon) {
			next = horizon
		}
	case engine.OpSignal:
		if it.until.Sub(next) < time.Second {
			if !it.stop {
				return
			}
			it.toStop()
			next = now
		}
	case engine.OpConfirm:
		if !it.stop {
			return
		}
		it.toStop()
		next = now
	}
	it.notBefore = next
	o.requeue(l, it)
}

// SetDutyCycle tells the outputs the duty cycle of an interface's radio module, in percent;
// known false when the interface does not say.
func (o *Outputs) SetDutyCycle(iface string, percent float64, known bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.init()
	l := o.line(iface)
	l.duty, l.dutyKnown = percent, known
}

// DutyCycle answers the duty cycle the outputs were told for an interface.
func (o *Outputs) DutyCycle(iface string) (percent float64, known bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if l := o.lines[iface]; l != nil {
		return l.duty, l.dutyKnown
	}
	return 0, false
}

// Kick has what waits for an interface tried now: the interface came back.
func (o *Outputs) Kick(iface string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.init()
	l := o.lines[iface]
	if l == nil {
		return
	}
	now := o.Clock.Now()
	for _, it := range l.pending {
		it.notBefore = now
	}
	o.pump(l)
}

// Waiting lists the commands that wait, by channel, in order: a test's and the page's look.
func (o *Outputs) Waiting() []engine.Command {
	o.mu.Lock()
	defer o.mu.Unlock()
	var items []*item
	for _, l := range o.lines {
		for _, it := range l.pending {
			items = append(items, it)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].seq < items[j].seq })
	out := make([]engine.Command, len(items))
	for i, it := range items {
		out[i] = it.cmd
	}
	return out
}

// Settle waits until no command is on its way and every result was told (commands may still
// wait for their time).
func (o *Outputs) Settle() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.init()
	for o.inflight > 0 {
		o.idle.Wait()
	}
}

// Close ends the sending: what waits is dropped. Every output that is on has its own time
// limit and goes off by it.
func (o *Outputs) Close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.init()
	o.closed = true
	for _, l := range o.lines {
		if l.timer != nil {
			l.timer.Stop()
			l.timer = nil
		}
		l.pending = map[string]*item{}
	}
}
