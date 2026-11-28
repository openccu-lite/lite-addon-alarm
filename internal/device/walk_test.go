package device

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The channels a walk commands, and whether each is a siren.
var walkChannels = []struct {
	channel string
	siren   bool
	// light: the output is a light (it follows the optical half of a signal)
	light bool
}{
	{tSiren, true, false}, {tOld, true, false}, {tSiren2, true, false},
	{tPlug, false, false}, {tDimmer, false, true}, {tSwitch, false, true}, {"BidCos-RF/DIM:1", false, false},
}

// given is a command as the walk gave it to the outputs.
type given struct {
	at  time.Time
	cmd engine.Command
}

// walkOutputs drives the outputs with whatever the bytes say - commands, time passing, devices
// that fail and come back, a duty cycle that rises and falls - and holds every write that
// leaves to the alarm system's promises, read from the values on the wire:
//
//  1. what switches something on carries a time limit of at least a second (no siren without
//     a time limit);
//  2. and never one that reaches beyond the time the engine's command for that output said -
//     however long the command waited, however often it was tried;
//  3. a write that switches on is only ever the newest command for its channel: after a stop
//     was given, nothing older switches the output on again;
//  4. when the devices answer again, every output whose last command was a stop is off: the
//     stop arrived, or the output's own time limit has passed (silence always works);
//  5. nothing waits for ever.
func walkOutputs(t testing.TB, data []byte) {
	r := newRig(t)
	failing := map[string]bool{}
	r.sys.mu.Lock()
	r.sys.fail = func(ch string, _ map[string]any) error {
		if failing[ch] {
			return errors.New("rpc -1: Failure")
		}
		return nil
	}
	r.sys.mu.Unlock()
	last := map[string]given{}
	var checked int
	check := func() {
		t.Helper()
		r.sys.mu.Lock()
		calls := r.sys.calls[checked:]
		checked = len(r.sys.calls)
		r.sys.mu.Unlock()
		for _, c := range calls {
			on, seconds := c.on()
			if !on {
				continue
			}
			g, ok := last[c.channel]
			switch {
			case seconds < 1:
				t.Fatalf("switched on without a time limit: %s", c)
			case !ok || g.cmd.Op == engine.OpStop:
				t.Fatalf("switched on after its stop was given (or without a command): %s", c)
			case c.at.Add(time.Duration(seconds * float64(time.Second))).After(g.at.Add(g.cmd.For)):
				t.Fatalf("on until %s, and the command of %s said for %s: %s", c.at.Add(time.Duration(seconds*float64(time.Second))).Format("15:04:05.000"), g.at.Format("15:04:05.000"), g.cmd.For, c)
			case c.at.Before(g.at):
				t.Fatalf("a write before its command: %s", c)
			}
		}
	}
	for i := 0; i+1 < len(data); i += 2 {
		op, arg := data[i], data[i+1]
		w := walkChannels[int(arg)%len(walkChannels)]
		var cmd *engine.Command
		switch op % 10 {
		case 0, 1:
			d := []time.Duration{time.Second, 1500 * time.Millisecond, 20 * time.Second, 180 * time.Second, 600 * time.Second}[int(arg/8)%5]
			c := signal(w.channel, !w.light, w.siren || w.light, d)
			cmd = &c
		case 2:
			c := signal(w.channel, false, true, []time.Duration{time.Minute, time.Hour}[int(arg/8)%2])
			if !w.light && !w.siren {
				c = stop(w.channel)
			}
			cmd = &c
		case 3, 4:
			c := stop(w.channel)
			cmd = &c
		case 5:
			if w.siren {
				c := confirm(w.channel, Tones[int(arg/8)%len(Tones)], []time.Duration{3 * time.Second, 30 * time.Second, 300 * time.Second}[int(arg/64)%3])
				cmd = &c
			}
		case 6, 7:
			r.drain([]time.Duration{100 * time.Millisecond, 300 * time.Millisecond, time.Second, 7 * time.Second, 61 * time.Second, 10 * time.Minute}[int(arg)%6])
		case 8:
			r.sys.mu.Lock()
			failing[w.channel] = !failing[w.channel]
			r.sys.mu.Unlock()
		case 9:
			r.out.SetDutyCycle(model.InterfaceOf(w.channel), float64(arg%101), arg%7 != 0)
		}
		if cmd != nil {
			last[cmd.Channel] = given{at: r.clock.Now(), cmd: *cmd}
			r.out.Send(*cmd)
		}
		r.out.Settle()
		check()
	}
	// the devices answer again
	r.sys.mu.Lock()
	for ch := range failing {
		delete(failing, ch)
	}
	r.sys.mu.Unlock()
	for _, iface := range []string{"HmIP-RF", "BidCos-RF"} {
		r.out.Kick(iface)
	}
	r.drain(5 * time.Second)
	check()
	now := r.clock.Now()
	r.sys.mu.Lock()
	for ch, g := range last {
		if g.cmd.Op != engine.OpStop {
			continue
		}
		// what the device does: its last write that arrived
		for i := len(r.sys.calls) - 1; i >= 0; i-- {
			c := r.sys.calls[i]
			if c.channel != ch || c.err != nil {
				continue
			}
			if on, seconds := c.on(); on && c.at.Add(time.Duration(seconds*float64(time.Second))).After(now) {
				r.sys.mu.Unlock()
				t.Fatalf("%s is still on after its stop: %s at %s", ch, c, c.at.Format("15:04:05.000"))
			}
			break
		}
	}
	r.sys.mu.Unlock()
	r.drain(2 * time.Hour)
	check()
	if w := r.out.Waiting(); len(w) != 0 {
		t.Fatalf("still waiting after two hours: %v", w)
	}
}

func TestOutputsWalks(t *testing.T) {
	n := 300
	if testing.Short() {
		n = 40
	}
	for seed := 0; seed < n; seed++ {
		rng := rand.New(rand.NewSource(int64(seed)))
		data := make([]byte, 2*(20+rng.Intn(120)))
		rng.Read(data)
		t.Run(fmt.Sprint(seed), func(t *testing.T) { walkOutputs(t, data) })
	}
}

func FuzzOutputs(f *testing.F) {
	f.Add([]byte{0, 0, 6, 2, 3, 0})
	f.Add([]byte{3, 0, 5, 0, 9, 100, 6, 3})
	f.Add([]byte{0, 3, 8, 3, 6, 4, 3, 3, 8, 3, 6, 3})
	f.Add([]byte{1, 40, 8, 0, 6, 5, 2, 4, 5, 73, 9, 81, 7, 1, 4, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 400 {
			data = data[:400]
		}
		walkOutputs(t, data)
	})
}
