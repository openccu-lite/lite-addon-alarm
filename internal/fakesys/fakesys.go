// Package fakesys is the slice of openccu-lite the alarm system talks to, for the tests: lite-rpc
// with its state store, its paramset descriptions and its event stream (the kit's fake), and
// behind it devices that behave - a siren that sounds for the duration it was given and stops,
// a switch that goes off after its on-time, contacts, detectors and keys that report.
//
// The descriptions (descriptions.json) are the devices' own, as the interface processes answer
// them: taken from the paramset collection of node-red-contrib-ccu (MIT), a few device types
// of each kind; the keypad HmIP-WKP's from pydevccu's collection (MIT). The keypad has two
// shapes of the channel type ACCESS_TRANSCEIVER - a code's lock and its unlock - which the
// file keeps apart by a mark after the type ("#UNLOCK") that no answer of the fake carries. No siren stands in the lab; what the alarm system sends a siren is proven
// against these descriptions and this fake.
package fakesys

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource/fakelite"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
)

//go:embed descriptions.json
var descriptions []byte

// desc is one parameter's description, as far as the fake's devices read it.
type desc struct {
	Type       string   `json:"TYPE"`
	Operations int      `json:"OPERATIONS"`
	ValueList  []string `json:"VALUE_LIST"`
}

// Type is a device type the fake knows: its firmware and version (the description's key) and
// which channel is of which type.
type Type struct {
	Interface string
	Firmware  string
	Version   string
	Channels  map[int]string
}

// Types are the device types of descriptions.json with the channels the tests use.
var Types = map[string]Type{
	// sirens: the older firmware reports STATE, the newer ACOUSTIC_ALARM_ACTIVE and OPTICAL_ALARM_ACTIVE
	"HmIP-ASIR":   {"HmIP-RF", "1.2.16", "2", map[int]string{0: "MAINTENANCE", 3: "ALARM_SWITCH_VIRTUAL_RECEIVER"}},
	"HmIP-ASIR/1": {"HmIP-RF", "1.2.16", "1", map[int]string{0: "MAINTENANCE", 3: "ALARM_SWITCH_VIRTUAL_RECEIVER"}},
	// sensors
	"HMIP-SWDO": {"HmIP-RF", "1.18.10", "3", map[int]string{0: "MAINTENANCE", 1: "SHUTTER_CONTACT"}},
	"HmIP-SRH":  {"HmIP-RF", "1.2.12", "2", map[int]string{0: "MAINTENANCE", 1: "ROTARY_HANDLE_TRANSCEIVER"}},
	"HmIP-SMI":  {"HmIP-RF", "1.2.2", "2", map[int]string{0: "MAINTENANCE", 1: "MOTIONDETECTOR_TRANSCEIVER"}},
	"HmIP-SPI":  {"HmIP-RF", "1.2.4", "2", map[int]string{0: "MAINTENANCE", 1: "PRESENCEDETECTOR_TRANSCEIVER"}},
	"HmIP-SWSD": {"HmIP-RF", "1.0.12", "1", map[int]string{0: "MAINTENANCE", 1: "SMOKE_DETECTOR"}},
	"HmIP-SWD":  {"HmIP-RF", "1.0.2", "1", map[int]string{0: "MAINTENANCE", 1: "WATER_DETECTION_TRANSMITTER"}},
	"HMIP-WRC2": {"HmIP-RF", "1.18.2", "2", map[int]string{0: "MAINTENANCE", 1: "KEY_TRANSCEIVER", 2: "KEY_TRANSCEIVER"}},
	"HmIP-KRCA": {"HmIP-RF", "1.4.1", "1", map[int]string{0: "MAINTENANCE", 1: "KEY_TRANSCEIVER", 2: "KEY_TRANSCEIVER", 3: "KEY_TRANSCEIVER", 4: "KEY_TRANSCEIVER"}},
	// the keypad: channels 1 and 2 are the first code's lock and unlock, 3 and 4 the second's
	"HmIP-WKP": {"HmIP-RF", "1.0.8", "2", map[int]string{0: "MAINTENANCE", 1: "ACCESS_TRANSCEIVER", 2: "ACCESS_TRANSCEIVER#UNLOCK", 3: "ACCESS_TRANSCEIVER", 4: "ACCESS_TRANSCEIVER#UNLOCK"}},
	// actuators
	"HMIP-PSM":  {"HmIP-RF", "2.22.8", "7", map[int]string{0: "MAINTENANCE", 2: "SWITCH_TRANSMITTER", 3: "SWITCH_VIRTUAL_RECEIVER"}},
	"HmIP-BDT":  {"HmIP-RF", "1.4.8", "2", map[int]string{0: "MAINTENANCE", 3: "DIMMER_TRANSMITTER", 4: "DIMMER_VIRTUAL_RECEIVER"}},
	"HmIP-BSL":  {"HmIP-RF", "2.0.2", "2", map[int]string{0: "MAINTENANCE", 4: "SWITCH_VIRTUAL_RECEIVER", 8: "DIMMER_VIRTUAL_RECEIVER"}},
	"HmIP-MP3P": {"HmIP-RF", "1.0.26", "1", map[int]string{0: "MAINTENANCE", 2: "ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER", 6: "DIMMER_VIRTUAL_RECEIVER"}},
	// the classic ones
	"HM-Sec-SC":      {"BidCos-RF", "2.1", "16", map[int]string{0: "MAINTENANCE", 1: "SHUTTER_CONTACT"}},
	"HM-Sec-SCo":     {"BidCos-RF", "1.0", "3", map[int]string{0: "MAINTENANCE", 1: "SHUTTER_CONTACT"}},
	"HM-Sec-RHS":     {"BidCos-RF", "2.4", "14", map[int]string{0: "MAINTENANCE", 1: "ROTARY_HANDLE_SENSOR"}},
	"HM-Sec-MDIR":    {"BidCos-RF", "1.6", "13", map[int]string{0: "MAINTENANCE", 1: "MOTION_DETECTOR"}},
	"HM-Sec-SD":      {"BidCos-RF", "1.1", "10", map[int]string{0: "MAINTENANCE", 1: "SMOKE_DETECTOR"}},
	"HM-Sec-WDS":     {"BidCos-RF", "1.1", "6", map[int]string{0: "MAINTENANCE", 1: "WATERDETECTIONSENSOR"}},
	"HM-PB-2-WM55-2": {"BidCos-RF", "1.4", "8", map[int]string{0: "MAINTENANCE", 1: "KEY", 2: "KEY"}},
	"HM-LC-Sw1-Pl":   {"BidCos-RF", "1.9", "1", map[int]string{0: "MAINTENANCE", 1: "SWITCH"}},
	"HM-LC-Dim1L-Pl": {"BidCos-RF", "1.7", "15", map[int]string{0: "MAINTENANCE", 1: "DIMMER"}},
	"HM-Sec-SFA-SM":  {"BidCos-RF", "1.0", "12", map[int]string{0: "MAINTENANCE", 1: "ALARMACTUATOR"}},
	"HM-Sec-Key":     {"BidCos-RF", "2.5", "7", map[int]string{0: "MAINTENANCE", 1: "KEYMATIC"}},
	// wired: a switch without an on-time
	"HMW-LC-Sw2-DR": {"BidCos-Wired", "3.06", "12", map[int]string{0: "MAINTENANCE", 1: "KEY", 2: "KEY", 3: "SWITCH", 4: "SWITCH"}},
}

// Write is one putParamset on VALUES the addon sent.
type Write struct {
	At        time.Time
	Interface string
	// Address is the channel's, "ADDRESS:CH".
	Address string
	Values  map[string]any
	// Doubles names the values that came marked as doubles.
	Doubles map[string]bool
	// Fault is what the device answered when it refused.
	Fault string
}

// Channel is "Interface/ADDRESS:CH" of a write.
func (w Write) Channel() string { return w.Interface + "/" + w.Address }

// Doing is what an output of the fake does.
type Doing struct {
	// Acoustic and Optical are a siren's entries ("" for none); On is a switch's or light's.
	Acoustic string
	Optical  string
	On       bool
	// Until is when it goes off by itself; Forever says it does not.
	Until   time.Time
	Forever bool
}

func (d Doing) active() bool { return d.Acoustic != "" || d.Optical != "" || d.On }

type channel struct {
	iface   string
	address string
	key     string
	desc    map[string]desc
	doing   Doing
	timer   clock.Timer
}

// Server is the fake system.
type Server struct {
	// Lite is the kit's fake, which serves the event stream (send through Push, Resync, Reboot).
	Lite  *fakelite.Server
	URL   string
	clock clock.Clock
	http  *httptest.Server

	mu       sync.Mutex
	sets     map[string]map[string]desc
	raw      map[string]json.RawMessage
	channels map[string]*channel
	order    []string
	state    map[string]map[string]any
	keys     []string
	hidden   map[string]map[string]any
	writes   []Write
	eventID  string
	duty     map[string]*float64
	stopped  map[string]bool
	ifaces   []string
	blind    map[string]bool
	fail     func(Write) string
	broken   bool
	// ever notes an output that was ever switched on without a time limit
	ever []string
	// usage is what reportValueUsage set, by "Interface/ADDRESS:CH/PARAM"; unreached answers
	// it false for a device (it must be reached first)
	usage     map[string]int
	unreached map[string]bool
}

// New starts a fake system on a clock: the devices' own time limits run on it.
func New(clk clock.Clock) *Server {
	s := &Server{Lite: fakelite.New(), clock: clk, sets: map[string]map[string]desc{}, raw: map[string]json.RawMessage{},
		channels: map[string]*channel{}, state: map[string]map[string]any{}, hidden: map[string]map[string]any{}, duty: map[string]*float64{}, stopped: map[string]bool{}, blind: map[string]bool{},
		ifaces: []string{"BidCos-RF", "HmIP-RF", "BidCos-Wired"}, eventID: "boot1-0"}
	if err := json.Unmarshal(descriptions, &s.raw); err != nil {
		panic(err)
	}
	for k, v := range s.raw {
		var set map[string]desc
		if err := json.Unmarshal(v, &set); err != nil {
			panic(err)
		}
		s.sets[k] = set
	}
	s.Lite.Interfaces = s.ifaces
	s.http = httptest.NewServer(s.handler())
	s.URL = s.http.URL
	return s
}

// Close stops the fake.
func (s *Server) Close() {
	s.http.Close()
	s.Lite.Close()
}

// Add puts a device of a known type (Types) on its interface and answers "Interface/ADDRESS".
func (s *Server) Add(typ, address string) string {
	t, ok := Types[typ]
	if !ok {
		panic("fakesys: no device type " + typ)
	}
	name, _, _ := strings.Cut(typ, "/")
	s.mu.Lock()
	defer s.mu.Unlock()
	for index, chType := range t.Channels {
		key := strings.Join([]string{t.Interface, name, t.Firmware, t.Version, chType, "VALUES"}, "/")
		if s.sets[key] == nil {
			panic("fakesys: no description " + key)
		}
		id := fmt.Sprintf("%s/%s:%d", t.Interface, address, index)
		if s.channels[id] == nil {
			s.order = append(s.order, id)
		}
		s.channels[id] = &channel{iface: t.Interface, address: fmt.Sprintf("%s:%d", address, index), key: key, desc: s.sets[key]}
	}
	sort.Strings(s.order)
	return t.Interface + "/" + address
}

// Remove takes a device away, as deleting it does.
func (s *Server) Remove(device string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var kept []string
	for _, id := range s.order {
		if strings.HasPrefix(id, device+":") {
			delete(s.channels, id)
			continue
		}
		kept = append(kept, id)
	}
	s.order = kept
}

// Name gives a device or a channel ("Interface/ADDRESS" or "Interface/ADDRESS:CH") its name in
// the system's metadata.
func (s *Server) Name(ref, name string) {
	iface, address, _ := strings.Cut(ref, "/")
	s.Lite.SetName(iface+"."+address, name)
}

// Set puts a value into the state store without an event: what the store has when the addon
// starts. datapoint is "Interface/ADDRESS:CH/PARAMETER".
func (s *Server) Set(datapoint string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.set(datapoint, value, true)
}

// SetRestored is Set of a value the store read back from its file after a restart and that
// no report has confirmed since.
func (s *Server) SetRestored(datapoint string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.set(datapoint, value, false)
}

func split(datapoint string) (iface, address, param string) {
	p := strings.Split(datapoint, "/")
	if len(p) != 3 {
		panic("fakesys: not a datapoint: " + datapoint)
	}
	return p[0], p[1], p[2]
}

func (s *Server) set(datapoint string, value any, confirmed bool) {
	iface, address, param := split(datapoint)
	if s.state[datapoint] == nil {
		s.keys = append(s.keys, datapoint)
	}
	source := "event"
	if !confirmed {
		source = "restored"
	}
	s.state[datapoint] = map[string]any{"interface": iface, "address": address, "datapoint": param, "value": value,
		"ts": s.clock.Now().UTC().Format(time.RFC3339Nano), "confirmed": confirmed, "source": source}
}

// Hide gives a datapoint a value that only its interface process knows (getParamset answers
// it): a datapoint the state store does not keep.
func (s *Server) Hide(datapoint string, value any) {
	iface, address, param := split(datapoint)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hidden[iface+"/"+address] == nil {
		s.hidden[iface+"/"+address] = map[string]any{}
	}
	s.hidden[iface+"/"+address][param] = value
}

// Report lets a device report a value: the store has it, and the stream carries the event.
func (s *Server) Report(datapoint string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.report(datapoint, value)
}

func (s *Server) report(datapoint string, value any) {
	iface, address, param := split(datapoint)
	s.set(datapoint, value, true)
	s.push("event", map[string]any{"interface": iface, "address": address, "key": param, "value": value, "ts": s.clock.Now().UTC().Format(time.RFC3339Nano)})
}

// Push sends a message on the event stream. The lock is held by the caller or not needed: the
// stream's position is kept so the state store can answer it.
func (s *Server) push(event string, data any) {
	s.eventID = s.Lite.Push(event, data)
}

// Push sends any message on the event stream.
func (s *Server) Push(event string, data any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.push(event, data)
}

// Resync has the stream tell its readers that it lost its place.
func (s *Server) Resync(reason string) { s.Lite.Resync(reason) }

// Reboot is a restart of the system: every stream ends, the next one has another boot id.
func (s *Server) Reboot(bootID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Lite.Reboot(bootID)
	s.eventID = bootID + "-0"
}

// Sweep sends a state message of the stream: the store read a value itself, nothing happened.
func (s *Server) Sweep(datapoint string, value any) {
	iface, address, param := split(datapoint)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.set(datapoint, value, true)
	s.push("state", map[string]any{"interface": iface, "address": address, "datapoint": param, "value": value,
		"ts": s.clock.Now().UTC().Format(time.RFC3339Nano), "confirmed": true, "source": "sweep"})
}

// Stop ends an interface process: it is not running, calls to it fail, the stream says so.
func (s *Server) Stop(iface string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped[iface] = true
	s.push("interface", map[string]any{"interface": iface, "state": "down"})
}

// Start lets an interface process run again; the stream says it is up.
func (s *Server) Start(iface string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.stopped, iface)
	s.push("interface", map[string]any{"interface": iface, "state": "up"})
}

// Halt ends an interface process without a word on the stream (StartQuiet lets it run again).
func (s *Server) Halt(iface string) {
	s.mu.Lock()
	s.stopped[iface] = true
	s.mu.Unlock()
}

// StartQuiet lets an interface process run again without a word on the stream.
func (s *Server) StartQuiet(iface string) {
	s.mu.Lock()
	delete(s.stopped, iface)
	s.mu.Unlock()
}

// Blind makes the descriptions of an interface unreadable (true) or readable again, while its
// process runs: the system's cache is not filled yet.
func (s *Server) Blind(iface string, blind bool) {
	s.mu.Lock()
	s.blind[iface] = blind
	s.mu.Unlock()
}

// Announce sends a newDevices message for an interface.
func (s *Server) Announce(iface string) {
	s.Push("newDevices", map[string]any{"interface": iface, "addresses": []string{}})
}

// Break makes every route but the stream answer 500 (true) or work again (false): the system
// is there and does not answer.
func (s *Server) Break(broken bool) {
	s.mu.Lock()
	s.broken = broken
	s.mu.Unlock()
}

// SetDutyCycle sets the duty cycle the interface's radio module reports (percent).
func (s *Server) SetDutyCycle(iface string, percent float64) {
	s.mu.Lock()
	s.duty[iface] = &percent
	s.mu.Unlock()
}

// Fail has f asked for every write before a device sees it: a text refuses the write with
// that fault (the radio module's duty cycle is used up, the device does not answer), "" lets
// it through. nil ends it.
func (s *Server) Fail(f func(Write) string) {
	s.mu.Lock()
	s.fail = f
	s.mu.Unlock()
}

// Writes answers every write so far, refused ones included.
func (s *Server) Writes() []Write {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Write(nil), s.writes...)
}

// Usage answers what reportValueUsage set, by "Interface/ADDRESS:CH/PARAM".
func (s *Server) Usage() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]int{}
	for k, v := range s.usage {
		out[k] = v
	}
	return out
}

// Unreached makes reportValueUsage answer false for a device ("Interface/ADDRESS") until it is
// reached again.
func (s *Server) Unreached(device string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unreached == nil {
		s.unreached = map[string]bool{}
	}
	s.unreached[device] = on
}

// Doing answers what an output ("Interface/ADDRESS:CH") does at the fake's time.
func (s *Server) Doing(ch string) Doing {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.channels[ch]
	if c == nil {
		return Doing{}
	}
	return c.doing
}

// Unlimited lists the outputs that were ever switched on without a time limit.
func (s *Server) Unlimited() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.ever...)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Handler answers the fake system's routes, for a server on an address of its own (the page's
// development and its tests run the daemon against cmd/fakesystem).
func (s *Server) Handler() http.Handler { return s.handler() }

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", s.Lite.Config.Handler)
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s.mu.Lock()
			broken := s.broken
			s.mu.Unlock()
			if broken {
				http.Error(w, `{"error":"internal"}`, http.StatusInternalServerError)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /api/rpc/v1/interfaces", guard(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		var out []map[string]any
		for _, i := range s.ifaces {
			out = append(out, map[string]any{"name": i, "protocol": "xmlrpc", "url_path": "/api/rpc/v1/xmlrpc/" + i, "running": !s.stopped[i]})
		}
		writeJSON(w, out)
	}))
	mux.HandleFunc("GET /api/rpc/v1/state", guard(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		in := func(list, v string) bool {
			if list == "" {
				return true
			}
			for _, x := range strings.Split(list, ",") {
				if x == v || strings.HasPrefix(v, x+":") {
					return true
				}
			}
			return false
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		entries := []map[string]any{}
		for _, dp := range s.keys {
			e := s.state[dp]
			if e == nil || !in(q.Get("interface"), e["interface"].(string)) || !in(q.Get("address"), e["address"].(string)) || !in(q.Get("key"), e["datapoint"].(string)) {
				continue
			}
			entries = append(entries, e)
		}
		writeJSON(w, map[string]any{"entries": entries, "total": len(entries), "unconfirmed": 0, "event_id": s.eventID, "sweeps": map[string]any{}})
	}))
	mux.HandleFunc("POST /api/rpc/v1/paramsets/{interface}", guard(func(w http.ResponseWriter, r *http.Request) {
		iface := r.PathValue("interface")
		var body struct {
			Addresses []string `json:"addresses"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.stopped[iface] || s.blind[iface] {
			http.Error(w, `{"error":"down"}`, http.StatusServiceUnavailable)
			return
		}
		keys, sets, errs := map[string]string{}, map[string]json.RawMessage{}, map[string]string{}
		for _, a := range body.Addresses {
			c := s.channels[iface+"/"+a]
			if c == nil {
				errs[a] = "unknown"
				continue
			}
			keys[a] = c.key
			sets[c.key] = s.raw[c.key]
		}
		writeJSON(w, map[string]any{"keys": keys, "paramsets": sets, "errors": errs})
	}))
	mux.HandleFunc("POST /api/rpc/v1/json/{interface}", guard(func(w http.ResponseWriter, r *http.Request) {
		iface := r.PathValue("interface")
		var req struct {
			Method string `json:"method"`
			Params []any  `json:"params"`
			ID     any    `json:"id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "not a call", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.stopped[iface] {
			http.Error(w, `{"error":"down"}`, http.StatusServiceUnavailable)
			return
		}
		result, fault := s.call(iface, req.Method, req.Params)
		out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if fault != "" {
			out["error"] = map[string]any{"code": -1, "message": fault}
		} else {
			out["result"] = result
		}
		writeJSON(w, out)
	}))
	return mux
}

// call answers one call to an interface process. The lock is held.
func (s *Server) call(iface, method string, params []any) (any, string) {
	switch method {
	case "listDevices":
		// the devices and their channels, as an interface process lists them
		out := []map[string]any{}
		seen := map[string]bool{}
		for _, id := range s.order {
			c := s.channels[id]
			if c.iface != iface {
				continue
			}
			parts := strings.Split(c.key, "/")
			device, _, _ := strings.Cut(c.address, ":")
			if !seen[device] {
				seen[device] = true
				out = append(out, map[string]any{"ADDRESS": device, "TYPE": parts[1], "PARENT": "", "FIRMWARE": parts[2]})
			}
			chType, _, _ := strings.Cut(parts[4], "#")
			out = append(out, map[string]any{"ADDRESS": c.address, "TYPE": chType, "PARENT": device, "PARENT_TYPE": parts[1]})
		}
		return out, ""
	case "listBidcosInterfaces":
		d := s.duty[iface]
		if d == nil {
			return nil, "listBidcosInterfaces: unknown method name"
		}
		return []map[string]any{{"ADDRESS": "FAKE0000001", "CONNECTED": true, "DEFAULT": true, "DUTY_CYCLE": *d}}, ""
	case "getParamset":
		if len(params) != 2 || params[1] != "VALUES" {
			return nil, "Failure"
		}
		address, _ := params[0].(string)
		if s.channels[iface+"/"+address] == nil {
			return nil, "Unknown instance"
		}
		out := map[string]any{}
		for dp, e := range s.state {
			if strings.HasPrefix(dp, iface+"/"+address+"/") {
				out[e["datapoint"].(string)] = e["value"]
			}
		}
		for k, v := range s.hidden[iface+"/"+address] {
			out[k] = v
		}
		return out, ""
	case "putParamset":
		if len(params) != 3 || params[1] != "VALUES" {
			return nil, "Failure"
		}
		address, _ := params[0].(string)
		values, _ := params[2].(map[string]any)
		return nil, s.put(iface, address, values)
	case "reportValueUsage":
		// (as hmipserver: the count of a datapoint is set, whoever sends it)
		address, _ := params[0].(string)
		param, _ := params[1].(string)
		n, _, ok := number(params[2])
		if len(params) != 3 || s.channels[iface+"/"+address] == nil || !ok {
			return nil, "Invalid device"
		}
		if s.unreached[iface+"/"+strings.SplitN(address, ":", 2)[0]] {
			return false, ""
		}
		if s.usage == nil {
			s.usage = map[string]int{}
		}
		key := iface + "/" + address + "/" + param
		if n == 0 {
			delete(s.usage, key)
		} else {
			s.usage[key] = int(n)
		}
		return true, ""
	}
	return nil, method + ": unknown method name"
}
