// Package device is the alarm system's side towards the devices: it reads the sensors' values
// and the devices' conditions from openccu-lite's state store and event stream and gives them to
// the engine, and it turns the engine's commands for the outputs into writes - a siren's tone,
// light and duration in one command, a switch's or light's state with its on-time - which go out
// one after the other with a pause between them.
//
// It is the only package that knows datapoints of devices. Three rules are kept here by
// construction and held by the tests:
//
//   - no write that switches something on leaves the package without a time limit, and none
//     with a longer one than the engine's command said (guard.go is the one way out);
//   - a stop is never dropped and never waits behind anything else: it goes before every other
//     command of its interface, is tried again while the output can still be on, and a command
//     that took a stop's place and is then not sent becomes that stop again;
//   - a sensor whose value the system does not have stays unknown - the engine then does not
//     arm over it - and a value is only ever given in a form the area's file can name.
package device

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
)

// Param is one datapoint of a channel as its description says it.
type Param struct {
	ID string
	// Type: BOOL, ACTION, INTEGER, FLOAT, ENUM, STRING.
	Type string
	// Read: the value can be asked for; Write: it can be set; Event: the device reports it.
	Read  bool
	Write bool
	Event bool
	// Min and Max bound a number; Values are an ENUM's entries by index.
	Min    *float64
	Max    *float64
	Values []string
}

// Channel is the datapoints of one channel (the description of its VALUES paramset), by id.
type Channel map[string]Param

// number reads a description's MIN or MAX when it is a number (an ENUM's may be an entry's name).
func number(raw json.RawMessage) *float64 {
	var f float64
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}

// paramOf is a datapoint as its description says it. (From lite-addon-logic's internal/system,
// commit 5a178ec, with the event bit.)
func paramOf(id string, d litesource.ParamDesc) Param {
	return Param{ID: id, Type: d.Type, Read: d.Operations&1 != 0, Write: d.Operations&2 != 0, Event: d.Operations&4 != 0,
		Min: number(d.Min), Max: number(d.Max), Values: d.ValueList}
}

// channelOf is a channel as its description says it.
func channelOf(set litesource.Paramset) Channel {
	ch := make(Channel, len(set))
	for id, d := range set {
		ch[id] = paramOf(id, d)
	}
	return ch
}

// EventOnly says whether the datapoint has no state: a key press, which is reported when it
// happens and stands for nothing afterwards.
func (p Param) EventOnly() bool { return p.Type == "ACTION" || (!p.Read && p.Event) }

// Index answers the index of an ENUM's entry; an empty name is no entry.
func (p Param) Index(name string) (int, bool) {
	if name == "" {
		return 0, false
	}
	for i, entry := range p.Values {
		if entry == name {
			return i, true
		}
	}
	return 0, false
}

// writable answers a datapoint of the channel that can be set.
func (c Channel) writable(id string) (Param, bool) {
	p, ok := c[id]
	return p, ok && p.Write
}

func short(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// Fit says whether a datapoint takes a value, and answers the value in the form the description
// asks for: the index of an ENUM's entry for its name, a whole number for an INTEGER, a marked
// double for a FLOAT (the interface processes refuse an integer for a FLOAT), true and false
// for a BOOL. What it refuses: a value of the wrong kind, a number
// outside the datapoint's limits, an entry the list does not have. (From lite-addon-logic's
// internal/system/fit.go, commit 5a178ec; stricter: true is not 1 here.)
func (p Param) Fit(value any) (any, error) {
	num, isNum := value.(float64)
	b, isBool := value.(bool)
	text, isText := value.(string)
	if isNum && (math.IsNaN(num) || math.IsInf(num, 0)) {
		return nil, fmt.Errorf("%s: not a number", p.ID)
	}
	within := func() error {
		if (p.Min != nil && num < *p.Min) || (p.Max != nil && num > *p.Max) {
			lo, hi := "…", "…"
			if p.Min != nil {
				lo = short(*p.Min)
			}
			if p.Max != nil {
				hi = short(*p.Max)
			}
			return fmt.Errorf("%s: %s is outside %s to %s", p.ID, short(num), lo, hi)
		}
		return nil
	}
	switch p.Type {
	case "BOOL", "ACTION":
		switch {
		case isBool:
			return b, nil
		case isNum && (num == 0 || num == 1):
			return num == 1, nil
		}
		return nil, fmt.Errorf("%s takes true or false", p.ID)
	case "FLOAT":
		if !isNum {
			return nil, fmt.Errorf("%s takes a number", p.ID)
		}
		if err := within(); err != nil {
			return nil, err
		}
		return litesource.Double(num), nil
	case "INTEGER":
		if !isNum {
			return nil, fmt.Errorf("%s takes a whole number", p.ID)
		}
		num = math.Round(num)
		if err := within(); err != nil {
			return nil, err
		}
		if math.Abs(num) > 1<<31 {
			return nil, fmt.Errorf("%s: %s is too large", p.ID, short(num))
		}
		return int(num), nil
	case "ENUM":
		if isText {
			if i, ok := p.Index(text); ok {
				return i, nil
			}
			return nil, fmt.Errorf("%s has no entry %q", p.ID, text)
		}
		if !isNum {
			return nil, fmt.Errorf("%s takes one of its entries", p.ID)
		}
		num = math.Round(num)
		if num < 0 || num >= float64(len(p.Values)) || p.Values[int(num)] == "" {
			return nil, fmt.Errorf("%s has no entry number %s", p.ID, short(num))
		}
		return int(num), nil
	}
	return nil, fmt.Errorf("%s: a datapoint of type %q cannot be set here", p.ID, p.Type)
}

// Describer is the slice of the system's client the catalogue uses: the descriptions of the
// VALUES paramsets of channels, each once by its key.
type Describer interface {
	ParamsetsFor(ctx context.Context, iface string, addresses []string, paramset string) (keys map[string]string, sets litesource.ParamsetCache, errs map[string]string, err error)
}

// DescriptionAge is how long the catalogue takes a description as the channel's: a device
// whose firmware was updated has its new datapoints after that at the latest.
const DescriptionAge = 10 * time.Minute

// Catalog answers the descriptions of channels. The system keeps them itself; the catalogue
// remembers what it was told for DescriptionAge, so a burst of commands asks once.
type Catalog struct {
	Lite  Describer
	Clock clock.Clock

	mu    sync.Mutex
	known map[string]described
}

type described struct {
	ch Channel
	at time.Time
}

// splitChannel takes "Interface/ADDRESS:CH" apart.
func splitChannel(channel string) (iface, address string, ok bool) {
	iface, address, ok = strings.Cut(channel, "/")
	return iface, address, ok && iface != "" && address != ""
}

// Describe answers the descriptions of the channels, each "Interface/ADDRESS:CH". unknown names
// the channels the system does not have (a device that was removed, a mistyped address); err
// says an interface could not be asked - its channels are then in neither answer, unless a
// description that is not too old is remembered.
func (c *Catalog) Describe(ctx context.Context, channels []string) (found map[string]Channel, unknown map[string]bool, err error) {
	found, unknown = map[string]Channel{}, map[string]bool{}
	now := c.Clock.Now()
	ask := map[string][]string{}
	c.mu.Lock()
	for _, ch := range channels {
		if _, done := found[ch]; done || unknown[ch] {
			continue
		}
		if d, ok := c.known[ch]; ok && now.Sub(d.at) < DescriptionAge && !now.Before(d.at) {
			found[ch] = d.ch
			continue
		}
		iface, addr, ok := splitChannel(ch)
		if !ok {
			unknown[ch] = true
			continue
		}
		ask[iface] = append(ask[iface], addr)
	}
	c.mu.Unlock()
	ifaces := make([]string, 0, len(ask))
	for iface := range ask {
		ifaces = append(ifaces, iface)
	}
	sort.Strings(ifaces)
	for _, iface := range ifaces {
		keys, sets, _, e := c.Lite.ParamsetsFor(ctx, iface, ask[iface], "VALUES")
		if e != nil {
			if err == nil {
				err = fmt.Errorf("the descriptions of %s could not be read: %w", iface, e)
			}
			// what is remembered is better than nothing: a stop must not wait for a description
			c.mu.Lock()
			for _, addr := range ask[iface] {
				if d, ok := c.known[iface+"/"+addr]; ok {
					found[iface+"/"+addr] = d.ch
				}
			}
			c.mu.Unlock()
			continue
		}
		c.mu.Lock()
		if c.known == nil {
			c.known = map[string]described{}
		}
		for _, addr := range ask[iface] {
			ch := iface + "/" + addr
			set, ok := sets[keys[addr]]
			if !ok || len(set) == 0 {
				unknown[ch] = true
				delete(c.known, ch)
				continue
			}
			d := described{ch: channelOf(set), at: now}
			c.known[ch] = d
			found[ch] = d.ch
		}
		c.mu.Unlock()
	}
	return found, unknown, err
}

// Forget drops what is remembered, so the next question is asked anew (an interface came back:
// its devices may have changed).
func (c *Catalog) Forget(iface string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for ch := range c.known {
		if strings.HasPrefix(ch, iface+"/") {
			delete(c.known, ch)
		}
	}
}
