package device

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Source is the slice of the system's client the reader uses.
type Source interface {
	Interfaces(ctx context.Context) ([]litesource.Interface, error)
	State(ctx context.Context, f litesource.Filter) (*litesource.Snapshot, error)
	Events(ctx context.Context, f litesource.Filter, lastEventID string) <-chan litesource.Message
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
}

// Sink is the engine's side of the reader.
type Sink interface {
	Sensor(datapoint string, value any)
	// Control takes a press of a control device.
	Control(datapoint string)
	Supervision(device string, c engine.Condition, on bool)
	Interface(name string, connected bool)
}

// Reader brings what the devices report into the engine.
//
// At the start, and again whenever values may have been missed - an interface process came
// back, the event stream lost its place, the system restarted - it reads everything anew, in
// this order: the descriptions of the channels, then the devices' conditions (tamper contact,
// reachability, battery), then the sensors' values, and only then it tells the engine that the
// interface is connected. Until a sensor's value has arrived the engine holds it as unknown and
// does not arm over it.
//
// The values come from the system's state store - one read, no radio - and, for what the store
// does not keep, from the interface process where asking costs nothing on air (HmIP, and every
// maintenance channel); a classic sensor on batteries is never asked and stays unknown until
// it reports. After that the event stream brings every change.
//
// A datapoint without a state - a key press - is never read: each press that is reported is
// given to the engine as active and at once as inactive, so each counts. The control devices
// of an area - keys, a keypad's codes - are such datapoints: each reported press is given to
// the engine as a press (Control), and nothing else ever is - not the state store's own
// reading of a key, and no press that happened while nobody listened.
type Reader struct {
	Lite    Source
	Catalog *Catalog
	Sink    Sink
	// Outputs is told when an interface is back (what waited is tried at once) and what the
	// radio modules' duty cycle is; nil for none.
	Outputs *Outputs
	// Retry is how long the reader waits after a reading that failed (10 s when zero); Every is
	// the time between two looks at the interface processes and their duty cycle (a minute).
	Retry time.Duration
	Every time.Duration
	Log   func(format string, args ...any)

	mu     sync.Mutex
	areas  []*model.Area
	kick   chan struct{}
	rounds int
	// said is what the last reading logged, saying is what this one logs: a trouble that lasts
	// - a system that does not answer, an interface that is not running, a sensor that stays
	// unknown - is logged when it begins, not at every reading
	said, saying map[string]bool
}

func (r *Reader) logf(format string, args ...any) {
	if r.Log != nil {
		r.Log(format, args...)
	}
}

// note logs a trouble unless the reading before logged the same.
func (r *Reader) note(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	r.mu.Lock()
	if r.saying == nil {
		r.saying = map[string]bool{}
	}
	known := r.said[msg] || r.saying[msg]
	r.saying[msg] = true
	r.mu.Unlock()
	if !known {
		r.logf("%s", msg)
	}
}

// turn ends a reading's notes: what it did not say again is news the next time.
func (r *Reader) turn() {
	r.mu.Lock()
	r.said, r.saying = r.saying, nil
	r.mu.Unlock()
}

// SetAreas tells the reader the areas whose sensors and devices it reads; it starts over when
// they differ from what it reads now.
func (r *Reader) SetAreas(areas []*model.Area) {
	r.mu.Lock()
	r.areas = nil
	for _, a := range areas {
		r.areas = append(r.areas, a.Clone())
	}
	k := r.kick
	r.mu.Unlock()
	if k != nil {
		select {
		case k <- struct{}{}:
		default:
		}
	}
}

// Rounds counts the readings that were completed: a test's sign of life.
func (r *Reader) Rounds() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rounds
}

// point is a datapoint's place: the interface, the channel's address, the parameter.
type point struct{ iface, address, param string }

func (p point) channel() string { return p.iface + "/" + p.address }
func (p point) String() string  { return p.iface + "/" + p.address + "/" + p.param }

// wanted is what the areas' files ask the reader to read.
type wanted struct {
	// sensors in the files' order, each once; files is what the areas' files say of each
	sensors []point
	files   map[point][]model.Sensor
	// controls are the control devices' datapoints, each once, with what the files say of each
	controls     []point
	controlFiles map[point][]model.Control
	// channels per interface: the sensors', the outputs', the control devices', and the
	// maintenance channel of each device that has one of them
	channels map[string][]string
	sig      string
}

func (r *Reader) wants() wanted {
	r.mu.Lock()
	areas := r.areas
	r.mu.Unlock()
	w := wanted{channels: map[string][]string{}, files: map[point][]model.Sensor{}, controlFiles: map[point][]model.Control{}}
	seenP, seenC := map[point]bool{}, map[string]bool{}
	channel := func(ch string) {
		// (the model holds every channel to Interface/ADDRESS:CH)
		iface, address, _ := splitChannel(ch)
		dev, _, _ := strings.Cut(address, ":")
		for _, a := range []string{address, dev + ":0"} {
			if !seenC[iface+"/"+a] {
				seenC[iface+"/"+a] = true
				w.channels[iface] = append(w.channels[iface], a)
			}
		}
	}
	for _, a := range areas {
		for i := range a.Sensors {
			// (a webhook is no datapoint of the system: it is called, not read)
			if a.Sensors[i].IsWebhook() {
				continue
			}
			dp := a.Sensors[i].Datapoint
			p := point{dp.Interface, dp.Address, dp.Param}
			if !seenP[p] {
				seenP[p] = true
				w.sensors = append(w.sensors, p)
			}
			w.files[p] = append(w.files[p], a.Sensors[i])
			channel(dp.Channel())
		}
		for i := range a.Outputs {
			channel(a.Outputs[i].Channel)
		}
		for i := range a.Controls {
			dp := a.Controls[i].Datapoint
			p := point{dp.Interface, dp.Address, dp.Param}
			if len(w.controlFiles[p]) == 0 {
				w.controls = append(w.controls, p)
			}
			w.controlFiles[p] = append(w.controlFiles[p], a.Controls[i])
			channel(dp.Channel())
		}
	}
	var sig []string
	for _, p := range w.controls {
		sig = append(sig, "control "+p.String())
	}
	for _, p := range w.sensors {
		for _, s := range w.files[p] {
			sig = append(sig, fmt.Sprintf("%s %s %v", p, s.Kind, s.Active))
		}
	}
	for iface, list := range w.channels {
		sort.Strings(list)
		sig = append(sig, iface+"="+strings.Join(list, ","))
	}
	sort.Strings(sig)
	w.sig = strings.Join(sig, " ")
	return w
}

// table is what one reading works with: the wanted datapoints with their descriptions.
type table struct {
	want wanted
	// up are the interfaces whose descriptions could be read
	up map[string]bool
	// sensors are the sensors that have a description; a sensor without one is never given
	sensors map[point]Param
	// controls are the control devices whose datapoint reports presses
	controls map[point]bool
	// sources are the datapoints that speak of a device's conditions
	sources map[point]source
	// said is what each source said last
	said map[point]bool
}

type condition struct {
	device string
	cond   engine.Condition
}

// tell gives the engine a device's condition: on when any of its sources says so.
func (t *table) tell(sink Sink, c condition) {
	on, known := false, false
	for p, s := range t.sources {
		if p.iface+"/"+deviceOf(p.address) != c.device || s.cond != c.cond {
			continue
		}
		if v, ok := t.said[p]; ok {
			known, on = true, on || v
		}
	}
	if known {
		sink.Supervision(c.device, c.cond, on)
	}
}

func deviceOf(address string) string {
	dev, _, _ := strings.Cut(address, ":")
	return dev
}

// decode reads a value of the state store or the stream: true and false, a number, a text.
func decode(raw json.RawMessage) (any, bool) {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil, false
	}
	switch v.(type) {
	case bool, float64, string:
		return v, true
	}
	return nil, false
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	}
	return false
}

// Run reads until ctx ends.
func (r *Reader) Run(ctx context.Context) {
	r.mu.Lock()
	r.kick = make(chan struct{}, 1)
	kick := r.kick
	r.mu.Unlock()
	retry := r.Retry
	if retry <= 0 {
		retry = 10 * time.Second
	}
	every := r.Every
	if every <= 0 {
		every = time.Minute
	}
	for ctx.Err() == nil {
		want := r.wants()
		if len(want.channels) == 0 {
			select {
			case <-ctx.Done():
			case <-kick:
			}
			continue
		}
		sctx, cancel := context.WithCancel(ctx)
		t, lastID, ok := r.read(sctx, want)
		r.turn()
		if !ok {
			cancel()
			select {
			case <-ctx.Done():
			case <-kick:
			case <-time.After(retry):
			}
			continue
		}
		r.mu.Lock()
		r.rounds++
		r.mu.Unlock()
		r.follow(sctx, t, lastID, kick, every)
		cancel()
	}
}

// interfaces lists the wanted interfaces in order.
func (w wanted) interfaces() []string {
	out := make([]string, 0, len(w.channels))
	for iface := range w.channels {
		out = append(out, iface)
	}
	sort.Strings(out)
	return out
}

// read does one whole reading; ok false when the system could not be read at all.
func (r *Reader) read(ctx context.Context, want wanted) (*table, string, bool) {
	t := &table{want: want, up: map[string]bool{}, sensors: map[point]Param{}, controls: map[point]bool{}, sources: map[point]source{}, said: map[point]bool{}}
	running := map[string]bool{}
	ifs, err := r.Lite.Interfaces(ctx)
	if err != nil {
		r.down(ctx, want, "the system does not answer: %v", err)
		return nil, "", false
	}
	for _, i := range ifs {
		running[i.Name] = i.Running
	}
	// 1. the descriptions
	channels := map[string]Channel{}
	for _, iface := range want.interfaces() {
		if !running[iface] {
			r.note("the interface %s is not running", iface)
			r.Sink.Interface(iface, false)
			continue
		}
		var list []string
		for _, a := range want.channels[iface] {
			list = append(list, iface+"/"+a)
		}
		found, _, err := r.Catalog.Describe(ctx, list)
		if err != nil {
			if ctx.Err() == nil {
				r.note("%v", err)
			}
			r.Sink.Interface(iface, false)
			continue
		}
		t.up[iface] = true
		for ch, d := range found {
			channels[ch] = d
		}
		for _, a := range want.channels[iface] {
			for _, s := range conditionSources(a, channels[iface+"/"+a]) {
				t.sources[point{iface, s.address, s.param}] = s
			}
		}
	}
	// a sensor is only read when its file fits its datapoint: one that names a value the
	// datapoint cannot have would never be active - it stays unknown instead, and is seen
	for _, p := range want.sensors {
		ch, described := channels[p.channel()]
		if !t.up[p.iface] {
			continue
		}
		if !described {
			r.note("the sensor %s stays unknown: the system has no such channel", p)
			continue
		}
		var err error
		for i := range want.files[p] {
			if err = CheckSensor(&want.files[p][i], ch); err != nil {
				break
			}
		}
		if err != nil {
			r.note("the sensor %s stays unknown: %v", p, err)
			continue
		}
		t.sensors[p] = ch[p.param]
	}
	// a control device likewise: one whose datapoint reports no presses is said, and never heard
	for _, p := range want.controls {
		ch, described := channels[p.channel()]
		if !t.up[p.iface] {
			continue
		}
		if !described {
			r.note("the control device %s does nothing: the system has no such channel", p)
			continue
		}
		if err := CheckControl(&want.controlFiles[p][0], ch); err != nil {
			r.note("the control device %s does nothing: %v", p, err)
			continue
		}
		t.controls[p] = true
	}
	// 2. the values the state store has
	filter := t.filter()
	snap, err := r.Lite.State(ctx, litesource.Filter{Interfaces: filter.Interfaces, Addresses: filter.Addresses, Keys: filter.Keys})
	if err != nil {
		r.down(ctx, want, "the values could not be read: %v", err)
		return nil, "", false
	}
	values := map[point]any{}
	for _, e := range snap.Entries {
		if v, ok := decode(e.Value); ok {
			values[point{e.Interface, e.Address, e.Key}] = v
		}
	}
	// ... and what it does not keep, asked from the interface process where that is free
	asked := map[string]map[string]json.RawMessage{}
	lookup := func(p point) (any, bool) {
		if v, ok := values[p]; ok {
			return v, true
		}
		if p.iface == "BidCos-RF" && !strings.HasSuffix(p.address, ":0") {
			return nil, false
		}
		set, done := asked[p.channel()]
		if !done {
			if raw, err := r.Lite.Call(ctx, p.iface, "getParamset", p.address, "VALUES"); err == nil {
				_ = json.Unmarshal(raw, &set)
			}
			asked[p.channel()] = set
		}
		return decode(set[p.param])
	}
	// 3. the conditions first: a sensor's value counts differently on a device that is away
	conds := map[condition]bool{}
	var order []condition
	for _, p := range sortedPoints(t.sources) {
		s := t.sources[p]
		if v, ok := lookup(p); ok {
			if on, ok := s.on(v); ok {
				t.said[p] = on
			}
		}
		c := condition{p.iface + "/" + deviceOf(p.address), s.cond}
		if !conds[c] {
			conds[c] = true
			order = append(order, c)
		}
	}
	for _, c := range order {
		t.tell(r.Sink, c)
	}
	// 4. then the sensors, in the files' order
	for _, p := range want.sensors {
		d, ok := t.sensors[p]
		if !ok {
			continue
		}
		if d.EventOnly() {
			// a key: nothing to read, and not pressed
			r.Sink.Sensor(p.String(), false)
			continue
		}
		if raw, ok := lookup(p); ok {
			if v, ok := Present(d, raw); ok {
				r.Sink.Sensor(p.String(), v)
			}
		}
	}
	if ctx.Err() != nil {
		return nil, "", false
	}
	// 5. and only now the interfaces are connected
	for _, iface := range want.interfaces() {
		if t.up[iface] {
			r.Sink.Interface(iface, true)
			if r.Outputs != nil {
				r.Outputs.Kick(iface)
			}
		}
	}
	return t, snap.EventID, true
}

func sortedPoints(m map[point]source) []point {
	out := make([]point, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

// down tells the engine that nothing can be read.
func (r *Reader) down(ctx context.Context, want wanted, format string, err error) {
	if ctx.Err() != nil {
		return
	}
	r.note(format, err)
	for _, iface := range want.interfaces() {
		r.Sink.Interface(iface, false)
	}
}

// filter narrows the store's read and the stream to the wanted devices and parameters.
func (t *table) filter() litesource.Filter {
	ifaces, addrs, keys := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for iface := range t.want.channels {
		ifaces[iface] = true
	}
	for p := range t.sensors {
		addrs[deviceOf(p.address)], keys[p.param] = true, true
	}
	for p := range t.sources {
		addrs[deviceOf(p.address)], keys[p.param] = true, true
	}
	for p := range t.controls {
		addrs[deviceOf(p.address)], keys[p.param] = true, true
	}
	list := func(m map[string]bool) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	return litesource.Filter{Interfaces: list(ifaces), Addresses: list(addrs), Keys: list(keys),
		Types: []string{"event", "state", "resync", "interface", "newDevices", "deleteDevices", "readdedDevice", "replaceDevice", "updateDevice"}}
}

// follow gives the engine what the stream brings until something asks for a new reading.
func (r *Reader) follow(ctx context.Context, t *table, lastID string, kick <-chan struct{}, every time.Duration) {
	events := r.Lite.Events(ctx, t.filter(), lastID)
	// (an interface that could not be read is found running again by a later look, not this one)
	if answered, _ := r.status(ctx, t); !answered {
		return
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-kick:
			if r.wants().sig != t.want.sig {
				return
			}
		case <-tick.C:
			if answered, fresh := r.status(ctx, t); !answered || !fresh {
				return
			}
		case m, open := <-events:
			if !open {
				return
			}
			switch {
			case m.Resync != nil:
				r.logf("the event stream lost its place (%s): reading everything again", m.Resync.Reason)
				return
			case m.Interface != nil:
				if _, mine := t.want.channels[m.Interface.Interface]; !mine {
					continue
				}
				switch m.Interface.State {
				case "down", "removed":
					r.Sink.Interface(m.Interface.Interface, false)
					delete(t.up, m.Interface.Interface)
				default:
					// up, restarted, added: its devices may have changed, its values were missed
					r.Catalog.Forget(m.Interface.Interface)
					return
				}
			case m.Devices != nil:
				// a device came or went: a sensor that had no description may have one now
				if _, mine := t.want.channels[m.Devices.Interface]; mine {
					r.Catalog.Forget(m.Devices.Interface)
					return
				}
			case m.Event != nil:
				r.event(t, m)
			}
		}
	}
}

// event gives the engine one report of the stream.
func (r *Reader) event(t *table, m litesource.Message) {
	p := point{m.Event.Interface, m.Event.Address, m.Event.Key}
	raw, ok := decode(m.Event.Value)
	if !ok {
		return
	}
	if s, is := t.sources[p]; is {
		if on, ok := s.on(raw); ok {
			t.said[p] = on
			t.tell(r.Sink, condition{p.iface + "/" + deviceOf(p.address), s.cond})
		}
	}
	if t.controls[p] {
		// only what happened counts: the store's own reading of a key is not a press
		if m.Type == "event" && truthy(raw) {
			r.Sink.Control(p.String())
		}
		return
	}
	d, is := t.sensors[p]
	if !is {
		return
	}
	if d.EventOnly() {
		// only what happened counts: the store's own reading of a key is not a press
		if m.Type == "event" && truthy(raw) {
			r.Sink.Sensor(p.String(), true)
			r.Sink.Sensor(p.String(), false)
		}
		return
	}
	if v, ok := Present(d, raw); ok {
		r.Sink.Sensor(p.String(), v)
	}
}

// bidcosInterface is an entry of listBidcosInterfaces: a radio module or gateway.
type bidcosInterface struct {
	DutyCycle *float64 `json:"DUTY_CYCLE"`
	Connected *bool    `json:"CONNECTED"`
}

// status looks at the interface processes: one that was read and is not running any more is
// told to the engine, one that is running and was not read asks for a new reading (fresh is
// false); a system that does not answer has every interface down and asks for one too
// (answered is false).
// The radio modules' duty cycle goes to the outputs. Neither has an event that could be
// relied on alone, so this is the one place where the reader polls; the calls are answered
// from the processes' memory and send nothing over the radio.
func (r *Reader) status(ctx context.Context, t *table) (answered, fresh bool) {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ifs, err := r.Lite.Interfaces(cctx)
	if err != nil {
		r.down(ctx, t.want, "the system does not answer: %v", err)
		return false, false
	}
	fresh = true
	for _, i := range ifs {
		if _, mine := t.want.channels[i.Name]; !mine {
			continue
		}
		switch {
		case !i.Running && t.up[i.Name]:
			r.logf("the interface %s is not running any more", i.Name)
			r.Sink.Interface(i.Name, false)
			delete(t.up, i.Name)
		case i.Running && !t.up[i.Name]:
			fresh = false
		}
		if r.Outputs == nil || !i.Running || !Radio(i.Name) {
			continue
		}
		duty, known := 0.0, false
		if raw, err := r.Lite.Call(cctx, i.Name, "listBidcosInterfaces"); err == nil {
			var list []bidcosInterface
			_ = json.Unmarshal(raw, &list)
			for _, b := range list {
				// (a gateway that is not connected reports the duty cycle it had)
				if b.DutyCycle == nil || (b.Connected != nil && !*b.Connected) {
					continue
				}
				duty, known = max(duty, *b.DutyCycle), true
			}
		}
		r.Outputs.SetDutyCycle(i.Name, duty, known)
	}
	return true, fresh
}
