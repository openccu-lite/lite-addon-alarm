package device

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

const (
	tSiren  = "HmIP-RF/SIREN:3"
	tSiren2 = "HmIP-RF/SIREN2:3"
	tOld    = "HmIP-RF/SIRENOLD:3"
	tPlug   = "HmIP-RF/PLUG:3"
	tDimmer = "HmIP-RF/DIMMER:4"
	tSwitch = "BidCos-RF/SWITCH:1"
	tWire   = "BidCos-Wired/WIRE:3"
)

func sirenCall(ch string, acoustic, optical, seconds int) string {
	return fmt.Sprintf(`%s {"ACOUSTIC_ALARM_SELECTION":%d,"DURATION_UNIT":0,"DURATION_VALUE":%d,"OPTICAL_ALARM_SELECTION":%d}`, ch, acoustic, seconds, optical)
}

func sirenStop(ch string) string { return sirenCall(ch, 0, 0, 1) }

func stateCall(ch string, seconds int) string {
	if seconds == 0 {
		return ch + ` {"STATE":false}`
	}
	return fmt.Sprintf(`%s {"ON_TIME":{"double":%d},"STATE":true}`, ch, seconds)
}

// held blocks the line of HmIP-RF with a stop for the plug that is on its way, so the test can
// give several commands before the first of them is picked. The answer releases it.
func (r *rig) held() (release func()) {
	hold := make(chan struct{})
	r.sys.mu.Lock()
	r.sys.hold = hold
	r.sys.mu.Unlock()
	r.out.Send(stop(tPlug))
	return func() {
		r.sys.mu.Lock()
		r.sys.hold = nil
		r.sys.mu.Unlock()
		close(hold)
		r.out.Settle()
	}
}

func since(c call) time.Duration { return c.at.Sub(harness.Start) }

// Stops go first and do not wait; what switches on waits for the gap, alarms before tones.
func TestOutputsOrderAndGap(t *testing.T) {
	r := newRig(t)
	release := r.held()
	r.out.Send(confirm(tOld, engine.ToneArmedFull, 3*time.Second))
	r.out.Send(signal(tSiren, true, true, 180*time.Second))
	r.out.Send(signal(tDimmer, false, true, time.Hour))
	r.out.Send(stop(tSiren2))
	if got := r.out.Waiting(); len(got) != 4 || got[0].Op != engine.OpConfirm || got[3].Op != engine.OpStop {
		t.Fatalf("waiting: %v", got)
	}
	release()
	r.drain(2 * time.Second)
	calls := r.sys.take()
	same(t, "the calls", texts(calls), []string{
		stateCall(tPlug, 0),
		sirenStop(tSiren2),
		sirenCall(tSiren, 1, 1, 179),
		`HmIP-RF/DIMMER:4 {"LEVEL":{"double":0.5},"ON_TIME":{"double":3599}}`,
		sirenCall(tOld, 13, 7, 2),
	})
	for i, want := range []time.Duration{0, 0, 300 * time.Millisecond, 600 * time.Millisecond, 900 * time.Millisecond} {
		if since(calls[i]) != want {
			t.Errorf("call %d went out after %s, want %s", i, since(calls[i]), want)
		}
	}
	// (the two stops go out without a gap between them: which answer is told first is not said)
	results := r.results.take()
	if len(results) >= 2 {
		sort.Strings(results[:2])
	}
	same(t, "the results", results, []string{tPlug + ": ok", tSiren2 + ": ok", tSiren + ": ok", tDimmer + ": ok", tOld + ": ok"})
	if w := r.out.Waiting(); len(w) != 0 {
		t.Errorf("still waiting: %v", w)
	}
}

// The gap is the radio's: the first command of a line goes at once, a wired interface has none,
// and it can be set.
func TestOutputsGap(t *testing.T) {
	r := newRig(t)
	r.out.Gap = time.Second
	r.out.Send(signal(tSiren, true, false, time.Minute))
	r.out.Send(signal(tPlug, true, false, time.Minute))
	r.out.Send(stop(tWire))
	r.out.Send(signal(tSwitch, false, true, time.Minute))
	r.drain(1500 * time.Millisecond)
	calls := r.sys.take()
	at := map[string]time.Duration{}
	for _, c := range calls {
		at[c.channel] = since(c)
	}
	if len(calls) != 4 || at[tSiren] != 0 || at[tPlug] != time.Second || at[tWire] != 0 || at[tSwitch] != 0 {
		t.Fatalf("calls %v at %v", texts(calls), at)
	}
	if !Radio("HmIP-RF") || !Radio("BidCos-RF") || Radio("BidCos-Wired") || Radio("VirtualDevices") {
		t.Error("which interfaces are radio")
	}
}

// Where nothing waits for a gap - a wired interface - the order is the rank alone: a stop that
// came last goes first.
func TestOutputsStopsFirstWithoutAGap(t *testing.T) {
	r := newRig(t)
	hold := make(chan struct{})
	r.sys.hold = hold
	r.out.Send(stop("BidCos-Wired/TIMED:3"))
	r.out.Send(signal("BidCos-Wired/TIMED:1", true, false, time.Minute))
	r.out.Send(stop("BidCos-Wired/TIMED:2"))
	r.sys.mu.Lock()
	r.sys.hold = nil
	r.sys.mu.Unlock()
	close(hold)
	r.drain(time.Second)
	calls := r.sys.take()
	same(t, "the calls", texts(calls), []string{stateCall("BidCos-Wired/TIMED:3", 0), stateCall("BidCos-Wired/TIMED:2", 0), stateCall("BidCos-Wired/TIMED:1", 60)})
	if since(calls[2]) != 0 {
		t.Errorf("a wired interface made a command wait %s", since(calls[2]))
	}
}

// Per channel the newest command stands for all before it; a stop is folded into the command
// that follows it.
func TestOutputsFold(t *testing.T) {
	r := newRig(t)
	release := r.held()
	r.out.Send(stop(tSiren))
	r.out.Send(confirm(tSiren, engine.ToneDisarmed, 3*time.Second))
	r.out.Send(signal(tSiren2, true, true, time.Minute))
	r.out.Send(stop(tSiren2))
	r.out.Send(signal(tDimmer, false, true, time.Minute))
	r.out.Send(signal(tDimmer, false, true, 2*time.Minute))
	release()
	r.drain(time.Second)
	same(t, "the calls", texts(r.sys.take()), []string{
		stateCall(tPlug, 0),
		sirenCall(tSiren, 11, 5, 3),
		sirenStop(tSiren2),
		`HmIP-RF/DIMMER:4 {"LEVEL":{"double":0.5},"ON_TIME":{"double":119}}`,
	})
}

// With the duty cycle high the tones are left out - and the stop a tone stood for is sent.
func TestOutputsDutyCycle(t *testing.T) {
	r := newRig(t)
	r.out.SetDutyCycle("HmIP-RF", DutyCycleLimit, true)
	var logs []string
	r.out.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	release := r.held()
	r.out.Send(stop(tSiren))
	r.out.Send(confirm(tSiren, engine.ToneDisarmed, 3*time.Second))
	r.out.Send(confirm(tSiren2, engine.ToneDisarmed, 3*time.Second))
	r.out.Send(signal(tOld, true, true, time.Minute))
	release()
	r.drain(time.Second)
	same(t, "the calls at a high duty cycle", texts(r.sys.take()), []string{stateCall(tPlug, 0), sirenStop(tSiren), sirenCall(tOld, 2, 3, 59)})
	if len(logs) != 2 || !strings.Contains(logs[0], "left out") {
		t.Errorf("the log: %q", logs)
	}
	for _, c := range []struct {
		duty  float64
		known bool
	}{{DutyCycleLimit - 1, true}, {100, false}} {
		r.out.SetDutyCycle("HmIP-RF", c.duty, c.known)
		r.out.Send(confirm(tSiren2, engine.ToneDisarmed, 3*time.Second))
		r.drain(time.Second)
		if calls := r.sys.take(); len(calls) != 1 {
			t.Errorf("duty cycle %v (known %v): %v", c.duty, c.known, texts(calls))
		}
	}
}

// A command that waits goes out with the time that is left; with less than a second, as a stop.
func TestOutputsTimeLeft(t *testing.T) {
	r := newRig(t)
	release := r.held()
	r.out.Send(signal(tSiren, true, true, 180*time.Second))
	r.out.Send(signal(tDimmer, false, true, 61*time.Second))
	r.out.Send(confirm(tSiren2, engine.ToneExitDelayFull, 30*time.Second))
	r.clock.Advance(60500 * time.Millisecond)
	release()
	r.drain(time.Second)
	same(t, "the calls after a minute's wait", texts(r.sys.take()), []string{
		stateCall(tPlug, 0),
		sirenCall(tSiren, 1, 1, 119),
		`HmIP-RF/DIMMER:4 {"LEVEL":{"double":0}}`,
		sirenStop(tSiren2),
	})
}

// A command without a time limit never switches anything on.
func TestOutputsNoTimeLimit(t *testing.T) {
	r := newRig(t)
	var logs []string
	r.out.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	r.out.Send(signal(tSiren, true, true, 0))
	r.out.Send(confirm(tSiren2, engine.ToneDisarmed, -time.Second))
	r.drain(time.Second)
	same(t, "the calls", texts(r.sys.take()), []string{sirenStop(tSiren), sirenStop(tSiren2)})
	if len(logs) != 2 || !strings.Contains(logs[0], "without a time limit") {
		t.Errorf("the log: %q", logs)
	}
}

// failing makes the writes to a channel fail n times (-1: always).
func (r *rig) failing(channel string, n int) {
	r.sys.mu.Lock()
	defer r.sys.mu.Unlock()
	r.sys.fail = func(ch string, _ map[string]any) error {
		if ch != channel || n == 0 {
			return nil
		}
		if n > 0 {
			n--
		}
		return errors.New("rpc -1: Failure")
	}
}

func times(calls []call) []time.Duration {
	out := make([]time.Duration, len(calls))
	for i, c := range calls {
		out[i] = since(c)
	}
	return out
}

func sameTimes(t *testing.T, what string, got []time.Duration, want ...time.Duration) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: at %v, want %v", what, got, want)
	}
	for i := range got {
		if got[i] != want[i]*time.Second {
			t.Fatalf("%s: at %v, want %v (seconds)", what, got, want)
		}
	}
}

// A stop that fails is tried again: 5 s, 10 s, 20 s, 40 s later, then every minute - for two
// minutes at least.
func TestOutputsStopIsRetried(t *testing.T) {
	r := newRig(t)
	r.failing(tSiren, 3)
	r.out.Send(stop(tSiren))
	r.drain(10 * time.Minute)
	calls := r.sys.take()
	sameTimes(t, "a stop that fails three times", times(calls), 0, 5, 15, 35)
	res := r.results.take()
	if len(res) != 4 || !strings.Contains(res[0], "Failure") || res[3] != tSiren+": ok" {
		t.Errorf("the results: %q", res)
	}

	r = newRig(t)
	r.failing(tSiren, -1)
	r.out.Send(stop(tSiren))
	r.drain(10 * time.Minute)
	sameTimes(t, "a stop that always fails", times(r.sys.take()), 0, 5, 15, 35, 75, 120)
	if w := r.out.Waiting(); len(w) != 0 {
		t.Errorf("still waiting: %v", w)
	}
}

// ... and for as long as the output can still be on by a command of this process.
func TestOutputsStopIsRetriedWhileOn(t *testing.T) {
	r := newRig(t)
	r.out.Send(signal(tSiren, true, true, 600*time.Second))
	r.drain(10 * time.Second)
	r.sys.take()
	r.failing(tSiren, -1)
	r.out.Send(stop(tSiren))
	r.drain(20 * time.Minute)
	got := times(r.sys.take())
	sameTimes(t, "a stop while the siren can sound", got, 10, 15, 25, 45, 85, 145, 205, 265, 325, 385, 445, 505, 565, 600)

	// an output that came back takes the stop, and that is the end of it
	r = newRig(t)
	r.out.Send(signal(tSiren, true, true, 600*time.Second))
	r.drain(10 * time.Second)
	r.failing(tSiren, 2)
	r.out.Send(stop(tSiren))
	r.drain(20 * time.Minute)
	calls := r.sys.take()
	if len(calls) != 4 || calls[3].String() != sirenStop(tSiren) || calls[3].err != nil {
		t.Errorf("the calls: %v", texts(calls))
	}
}

// An alarm signal that fails is tried again while its time lasts, with the time that is left.
func TestOutputsSignalIsRetried(t *testing.T) {
	r := newRig(t)
	r.failing(tPlug, 2)
	r.out.Send(signal(tPlug, true, false, 20*time.Second))
	r.drain(time.Minute)
	same(t, "a signal that fails twice", texts(r.sys.take()), []string{stateCall(tPlug, 20), stateCall(tPlug, 15), stateCall(tPlug, 5)})

	r = newRig(t)
	r.failing(tPlug, -1)
	r.out.Send(signal(tPlug, true, false, 20*time.Second))
	r.drain(5 * time.Minute)
	sameTimes(t, "a signal that always fails", times(r.sys.take()), 0, 5, 15)
	if w := r.out.Waiting(); len(w) != 0 {
		t.Errorf("still waiting: %v", w)
	}

	// with a stop behind it, the stop is what remains - and is tried like one
	r = newRig(t)
	release := r.held()
	r.out.Send(stop(tSiren))
	r.out.Send(signal(tSiren, true, true, 20*time.Second))
	r.failing(tSiren, -1)
	release()
	r.drain(5 * time.Minute)
	calls := r.sys.take()
	same(t, "a signal with a stop behind it", texts(calls)[:5], []string{stateCall(tPlug, 0), sirenCall(tSiren, 1, 1, 20), sirenCall(tSiren, 1, 1, 15), sirenCall(tSiren, 1, 1, 5), sirenStop(tSiren)})
	if n := len(calls); n < 8 || calls[n-1].String() != sirenStop(tSiren) {
		t.Errorf("the stop was not tried again: %v", texts(calls))
	}
}

// A confirmation tone that fails is not tried again; the stop it stood for is sent.
func TestOutputsToneIsNotRetried(t *testing.T) {
	r := newRig(t)
	r.failing(tSiren, 1)
	r.out.Send(confirm(tSiren, engine.ToneDisarmed, 3*time.Second))
	r.drain(time.Minute)
	if calls := r.sys.take(); len(calls) != 1 {
		t.Fatalf("a tone that fails: %v", texts(calls))
	}
	release := r.held()
	r.out.Send(stop(tSiren))
	r.out.Send(confirm(tSiren, engine.ToneDisarmed, 3*time.Second))
	r.failing(tSiren, 1)
	release()
	r.drain(time.Minute)
	same(t, "a tone with a stop behind it", texts(r.sys.take()), []string{stateCall(tPlug, 0), sirenCall(tSiren, 11, 5, 3), sirenStop(tSiren)})
}

// What a channel cannot do is refused once, said, and not sent; the stop behind it is.
func TestOutputsRefused(t *testing.T) {
	r := newRig(t)
	r.out.Send(signal(tWire, true, false, time.Minute))
	r.out.Send(stop("HmIP-RF/NOPE:1"))
	r.out.Send(stop("nowhere"))
	r.drain(5 * time.Minute)
	if calls := r.sys.take(); len(calls) != 0 {
		t.Fatalf("calls: %v", texts(calls))
	}
	res := strings.Join(r.results.take(), "\n")
	for _, want := range []string{tWire + ": the channel has no ON_TIME", "HmIP-RF/NOPE:1: the system has no such channel", `nowhere: "nowhere" is not a channel`} {
		if !strings.Contains(res, want) {
			t.Errorf("the results lack %q:\n%s", want, res)
		}
	}
	hold := make(chan struct{})
	r.sys.hold = hold
	r.out.Send(stop("BidCos-Wired/WIRE:3"))
	r.out.Send(stop(tWire))
	r.out.Send(signal(tWire, true, false, time.Minute))
	r.sys.mu.Lock()
	r.sys.hold = nil
	r.sys.mu.Unlock()
	close(hold)
	r.drain(time.Second)
	same(t, "a refused signal with a stop behind it", texts(r.sys.take()), []string{stateCall(tWire, 0), stateCall(tWire, 0)})
}

// Without the descriptions nothing can be planned: the command waits like one that failed. A
// description that was read once is good enough for a stop.
func TestOutputsDescriptions(t *testing.T) {
	r := newRig(t)
	r.sys.noDescriptions = true
	r.out.Send(stop(tSiren))
	r.drain(4 * time.Second)
	if calls := r.sys.take(); len(calls) != 0 {
		t.Fatalf("calls: %v", texts(calls))
	}
	if res := r.results.take(); len(res) != 1 || !strings.Contains(res[0], "descriptions of HmIP-RF could not be read") {
		t.Fatalf("results: %q", res)
	}
	r.sys.mu.Lock()
	r.sys.noDescriptions = false
	r.sys.mu.Unlock()
	r.drain(2 * time.Second)
	same(t, "the stop, once the description is there", texts(r.sys.take()), []string{sirenStop(tSiren)})
	// asked once per channel while the description is fresh
	asked := r.sys.asked
	r.out.Send(stop(tSiren))
	r.drain(time.Second)
	if r.sys.asked != asked {
		t.Error("a fresh description was asked for again")
	}
	r.clock.Advance(DescriptionAge)
	r.sys.mu.Lock()
	r.sys.noDescriptions = true
	r.sys.mu.Unlock()
	r.sys.take()
	r.out.Send(stop(tSiren))
	r.drain(time.Second)
	same(t, "a stop with a remembered description", texts(r.sys.take()), []string{sirenStop(tSiren)})
	r.out.Catalog.Forget("HmIP-RF")
	r.out.Send(stop(tSiren))
	r.drain(time.Second)
	if calls := r.sys.take(); len(calls) != 0 {
		t.Fatalf("a stop with a forgotten description: %v", texts(calls))
	}
}

// A command that arrives while another for its channel is on its way stands for it when that
// one fails.
func TestOutputsNewerWhileOnTheWay(t *testing.T) {
	r := newRig(t)
	hold := make(chan struct{})
	r.sys.hold = hold
	r.failing(tSiren, 1)
	r.out.Send(stop(tSiren))
	r.out.Send(confirm(tSiren, engine.ToneDisarmed, 3*time.Second))
	r.out.SetDutyCycle("HmIP-RF", 100, true)
	r.sys.mu.Lock()
	r.sys.hold = nil
	r.sys.mu.Unlock()
	close(hold)
	r.drain(time.Second)
	// the stop failed, the tone took its place - and was left out: the stop is sent again
	same(t, "the calls", texts(r.sys.take()), []string{sirenStop(tSiren), sirenStop(tSiren)})

	// a stop that arrives while a signal is on its way and fails: the stop is all that goes
	r = newRig(t)
	hold = make(chan struct{})
	r.sys.hold = hold
	r.failing(tSiren, 1)
	r.out.Send(signal(tSiren, true, true, time.Minute))
	r.out.Send(stop(tSiren))
	r.sys.mu.Lock()
	r.sys.hold = nil
	r.sys.mu.Unlock()
	close(hold)
	r.drain(time.Minute)
	same(t, "the calls", texts(r.sys.take()), []string{sirenCall(tSiren, 1, 1, 60), sirenStop(tSiren)})
}

// Kick has a waiting stop tried at once; Close drops what waits.
func TestOutputsKickAndClose(t *testing.T) {
	r := newRig(t)
	r.out.Kick("HmIP-RF")
	r.failing(tSiren, 1)
	r.out.Send(stop(tSiren))
	r.drain(time.Second)
	r.out.Kick("HmIP-RF")
	r.out.Settle()
	sameTimes(t, "a kicked stop", times(r.sys.take()), 0, 1)

	r.failing(tSiren, -1)
	r.out.Send(stop(tSiren))
	r.drain(time.Second)
	r.sys.take()
	r.out.Close()
	r.out.Send(stop(tSiren2))
	r.drain(time.Minute)
	if calls := r.sys.take(); len(calls) != 0 || len(r.out.Waiting()) != 0 {
		t.Fatalf("after Close: %v", texts(calls))
	}
	r.out.Kick("HmIP-RF")
	// outputs nobody told about results or areas work all the same
	o := &Outputs{Clock: r.clock, Lite: r.sys, Catalog: r.out.Catalog}
	o.Settle()
	o.Send(stop(tSiren2))
	o.Settle()
	same(t, "a stop without an area", texts(r.sys.take()), []string{sirenStop(tSiren2)})
	(&Outputs{}).Close()
	(&Outputs{}).SetDutyCycle("HmIP-RF", 1, true)
	(&Outputs{}).Kick("HmIP-RF")
	(&Outputs{}).Attach(nil)
	if retryAfter(1) != 5*time.Second || retryAfter(4) != 40*time.Second || retryAfter(5) != time.Minute || retryAfter(50) != time.Minute {
		t.Error("the waits between attempts")
	}
	if (&item{cmd: engine.Command{Op: engine.Op(7)}}).rank() != 3 {
		t.Error("the rank of an unknown command")
	}
}

// A signal for an output that no area has (any more) switches nothing on; its stop is planned
// from the description.
func TestOutputsWithoutArea(t *testing.T) {
	r := newRig(t)
	r.out.SetAreas(nil)
	r.out.Send(signal(tSiren, true, true, time.Minute))
	r.out.Send(stop(tPlug))
	r.drain(time.Second)
	same(t, "the calls", texts(r.sys.take()), []string{stateCall(tPlug, 0)})
	a := testArea()
	a.Outputs = a.Outputs[:1]
	r.out.SetAreas([]*model.Area{a})
	r.out.Send(signal(tSiren, true, true, time.Minute))
	r.drain(time.Second)
	same(t, "the calls", texts(r.sys.take()), []string{sirenCall(tSiren, 1, 1, 60)})
}

// A stop works on a channel that could never be switched on for a time: the engine is told
// what the output cannot do, the first time a stop reaches it - which is at every start.
func TestOutputsStopTellsWhatTheOutputCannotDo(t *testing.T) {
	r := newRig(t)
	r.out.Send(stop(tWire))
	r.out.Send(stop("HmIP-RF/BSL:8"))
	r.out.Send(stop(tPlug))
	r.drain(time.Second)
	if calls := r.sys.take(); len(calls) != 3 {
		t.Fatalf("the stops: %v", texts(calls))
	}
	res := strings.Join(r.results.take(), "\n")
	for _, want := range []string{tWire + ": the channel has no ON_TIME", "HmIP-RF/BSL:8: the channel has no ON_TIME", tPlug + ": ok"} {
		if !strings.Contains(res, want) {
			t.Errorf("the results lack %q:\n%s", want, res)
		}
	}
}
