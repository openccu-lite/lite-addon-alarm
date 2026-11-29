// fakesystem serves the fake openccu-lite the page's development and its Playwright tests run
// the daemon against (scripts/dev-serve.sh): internal/fakesys with a house full of devices, and
// routes under /dev/ that let a test be the house - a door opens, a battery runs low, an
// interface process stops - and read what the outputs were sent.
package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"sync"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/fakesys"
)

// device is one device of the house: its type (fakesys.Types), its address and name, the
// names of its channels and the values its datapoints have at the start.
type device struct {
	typ, address, name string
	channels           map[string]string
	values             map[string]any
}

// quiet is what a device's maintenance channel reports when nothing is wrong.
func quiet(more map[string]any) map[string]any {
	out := map[string]any{"0/UNREACH": false, "0/LOW_BAT": false}
	for k, v := range more {
		out[k] = v
	}
	return out
}

var house = []device{
	{"HMIP-SWDO", "000A0000000001", "Haustür", map[string]string{"1": "Haustür"}, quiet(map[string]any{"1/STATE": 0, "0/SABOTAGE": false})},
	{"HMIP-SWDO", "000A0000000002", "Fenster Küche", map[string]string{"1": "Fenster Küche"}, quiet(map[string]any{"1/STATE": 0, "0/SABOTAGE": false})},
	{"HmIP-SMI", "000A0000000003", "Bewegung Flur", map[string]string{"1": "Bewegung Flur"}, quiet(map[string]any{"1/MOTION": false, "0/SABOTAGE": false})},
	{"HmIP-SRH", "000A0000000004", "Fenstergriff Bad", map[string]string{"1": "Fenstergriff Bad"}, quiet(map[string]any{"1/STATE": 0})},
	{"HmIP-SWSD", "000A0000000005", "Rauchmelder Flur", map[string]string{"1": "Rauchmelder Flur"}, quiet(map[string]any{"1/SMOKE_DETECTOR_ALARM_STATUS": 0})},
	{"HmIP-KRCA", "000A0000000006", "Schlüsselbund", map[string]string{"1": "Schlüsselbund Taste 1"}, quiet(nil)},
	{"HMIP-SWDO", "000A0000000007", "Terrassentür", map[string]string{"1": "Terrassentür"}, quiet(map[string]any{"1/STATE": 0, "0/SABOTAGE": false})},
	{"HMIP-SWDO", "000A0000000008", "Garagentor", map[string]string{"1": "Garagentor"}, quiet(map[string]any{"1/STATE": 0, "0/SABOTAGE": false})},
	{"HmIP-SWD", "000A0000000009", "Wassermelder Keller", map[string]string{"1": "Wassermelder Keller"}, quiet(map[string]any{"1/WATERLEVEL_DETECTED": false, "1/MOISTURE_DETECTED": false})},
	{"HM-Sec-SC", "OEQ0000010", "Kellerfenster", map[string]string{"1": "Kellerfenster"}, map[string]any{"1/STATE": false, "0/UNREACH": false, "0/LOWBAT": false}},
	{"HmIP-ASIR", "000B0000000001", "Sirene Flur", map[string]string{"3": "Sirene Flur"}, quiet(map[string]any{"0/SABOTAGE": false})},
	{"HMIP-PSM", "000B0000000002", "Steckdose Flurlicht", map[string]string{"3": "Flurlicht"}, map[string]any{"0/UNREACH": false}},
	{"HmIP-BDT", "000B0000000003", "Dimmer Wohnzimmer", map[string]string{"4": "Deckenlicht Wohnzimmer"}, map[string]any{"0/UNREACH": false}},
	{"HmIP-ASIR", "000B0000000004", "Sirene Garage", map[string]string{"3": "Sirene Garage"}, quiet(map[string]any{"0/SABOTAGE": false})},
	{"HMW-LC-Sw2-DR", "PEQ0000001", "Schaltaktor Keller", map[string]string{"3": "Kellerlicht"}, nil},
	// outdoors: a motion detector in the garden (an outdoor sensor of the pre-alarm); an MP3 player
	{"HmIP-SMI", "000A0000000013", "Bewegung Garten", map[string]string{"1": "Bewegung Garten"}, quiet(map[string]any{"1/MOTION": false, "0/SABOTAGE": false})},
	{"HmIP-MP3P", "000B0000000005", "MP3-Player Flur", map[string]string{"2": "Ansage Flur"}, quiet(nil)},
	// the control devices: a remote with a key for each action, a keypad, a classic wall button
	{"HmIP-KRCA", "000A0000000010", "Fernbedienung", map[string]string{"1": "Fernbedienung Vollschutz", "2": "Fernbedienung Hüllschutz", "3": "Fernbedienung Unscharf", "4": "Fernbedienung Licht"}, quiet(nil)},
	{"HmIP-WKP", "000A0000000011", "Keypad Haustür", nil, quiet(map[string]any{"0/SABOTAGE": false})},
	{"HM-PB-2-WM55-2", "OEQ0000012", "Wandtaster Garage", map[string]string{"1": "Wandtaster Garage oben", "2": "Wandtaster Garage unten"}, map[string]any{"0/UNREACH": false, "0/LOWBAT": false}},
}

func main() {
	addr := flag.String("addr", "127.0.0.1:18091", "the address to listen on")
	flag.Parse()
	s := fakesys.New(clock.System{})
	defer s.Close()
	for _, d := range house {
		ref := s.Add(d.typ, d.address)
		s.Name(ref, d.name)
		for ch, name := range d.channels {
			s.Name(ref+":"+ch, name)
		}
		for dp, v := range d.values {
			s.Set(ref+":"+dp, v)
		}
	}
	s.SetDutyCycle("HmIP-RF", 4)
	s.SetDutyCycle("BidCos-RF", 1)

	var mu sync.Mutex
	faults := map[string]string{}
	s.Fail(func(w fakesys.Write) string {
		mu.Lock()
		defer mu.Unlock()
		return faults[w.Channel()]
	})
	body := func(w http.ResponseWriter, r *http.Request, into any) bool {
		data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err == nil {
			err = json.Unmarshal(data, into)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return err == nil
	}
	answer := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.Handle("/", s.Handler())
	// a device reports a value: the store has it and the stream carries the event
	mux.HandleFunc("POST /dev/report", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Datapoint string `json:"datapoint"`
			Value     any    `json:"value"`
		}
		if body(w, r, &b) {
			s.Report(b.Datapoint, b.Value)
			answer(w, map[string]any{"ok": true})
		}
	})
	// an interface process stops or runs again
	mux.HandleFunc("POST /dev/interface", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name    string `json:"name"`
			Running bool   `json:"running"`
		}
		if body(w, r, &b) {
			if b.Running {
				s.Start(b.Name)
			} else {
				s.Stop(b.Name)
			}
			answer(w, map[string]any{"ok": true})
		}
	})
	// an output refuses every write with a fault ("" lets them through again)
	mux.HandleFunc("POST /dev/fail", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Channel string `json:"channel"`
			Fault   string `json:"fault"`
		}
		if body(w, r, &b) {
			mu.Lock()
			faults[b.Channel] = b.Fault
			mu.Unlock()
			answer(w, map[string]any{"ok": true})
		}
	})
	// every write the outputs were sent, and what an output does now
	mux.HandleFunc("GET /dev/writes", func(w http.ResponseWriter, r *http.Request) { answer(w, s.Writes()) })
	mux.HandleFunc("GET /dev/doing", func(w http.ResponseWriter, r *http.Request) {
		answer(w, map[string]any{"doing": s.Doing(r.URL.Query().Get("channel")), "unlimited": s.Unlimited()})
	})
	log.Printf("fakesystem: on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
