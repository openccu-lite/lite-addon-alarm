package httpapi

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-alarm/internal/device"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
	"github.com/openccu-lite/lite-addon-alarm/internal/rpciface"
)

// The picker: the system's devices with the channels that can be a sensor, an output or a
// control device, what each could be, and the names the system has for them.

// ProposalJSON is a sensor a channel can be.
type ProposalJSON struct {
	Datapoint string   `json:"datapoint"`
	Kind      string   `json:"kind"`
	Levels    []string `json:"levels"`
	Active    []any    `json:"active"`
}

// OutputChoice is what a channel can be as an output.
type OutputChoice struct {
	// Types are the output types the channel can be; none: it cannot be switched on for a
	// time, which Reason says.
	Types  []string `json:"types"`
	Reason string   `json:"reason,omitempty"`
	// Tones and Lights are a siren's lists (the entries of its two selections).
	Tones  []string `json:"tones,omitempty"`
	Lights []string `json:"lights,omitempty"`
	// Level says the channel is a dimmer.
	Level bool `json:"level,omitempty"`
	// Sounds is how many entries a player's list of sound files has.
	Sounds int `json:"sounds,omitempty"`
}

// ControlChoice is a control device a channel can be: the datapoint that reports the press,
// and for a keypad's code its number and what the press does (lock arms, unlock disarms).
type ControlChoice struct {
	Datapoint string `json:"datapoint"`
	Action    string `json:"action,omitempty"`
	Code      int    `json:"code,omitempty"`
}

// ChannelJSON is one channel of a device.
type ChannelJSON struct {
	// Address is the channel's, "ADDRESS:CH".
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
	// Type is the channel's type (SHUTTER_CONTACT, ALARM_SWITCH_VIRTUAL_RECEIVER …).
	Type    string         `json:"type"`
	Rooms   []string       `json:"rooms,omitempty"`
	Sensors []ProposalJSON `json:"sensors,omitempty"`
	Output  *OutputChoice  `json:"output,omitempty"`
	// Controls are the control devices the channel can be: a key, a keypad's code.
	Controls []ControlChoice `json:"controls,omitempty"`
}

// DeviceJSON is one device with the channels that can be a sensor, an output or a control
// device.
type DeviceJSON struct {
	Interface string        `json:"interface"`
	Address   string        `json:"address"`
	Name      string        `json:"name,omitempty"`
	Type      string        `json:"type"`
	Channels  []ChannelJSON `json:"channels"`
}

// ReasonNoOnTime says a channel can be switched but takes no on-time with it.
const ReasonNoOnTime = "no-on-time"

// isKey says a channel reports key presses: a remote's key or the system's own virtual key. Such
// a channel may carry a LEVEL of its own (the virtual keys' do) and is still nothing to switch on.
func isKey(ch device.Channel) bool {
	for _, id := range []string{"PRESS_SHORT", "PRESS_LONG"} {
		if p, ok := ch[id]; ok && p.Type == "ACTION" {
			return true
		}
	}
	return false
}

func outputChoice(ch device.Channel) *OutputChoice {
	if isKey(ch) {
		return nil
	}
	switch device.ShapeOf(ch) {
	case device.ShapeSiren:
		return &OutputChoice{Types: []string{string(model.OutputSiren)}, Tones: ch[device.ParamAcoustic].Values, Lights: ch[device.ParamOptical].Values}
	case device.ShapeState, device.ShapeLevel:
		c := &OutputChoice{Types: []string{}, Level: device.ShapeOf(ch) == device.ShapeLevel}
		if device.Timed(ch) {
			c.Types = []string{string(model.OutputLight), string(model.OutputSwitch)}
		} else {
			c.Reason = ReasonNoOnTime
		}
		return c
	case device.ShapePlayer:
		return &OutputChoice{Types: []string{string(model.OutputPlayer)}, Sounds: len(ch[device.ParamSoundfile].Values)}
	case device.ShapeNone:
	}
	return nil
}

func channelIndex(address string) int {
	_, ch, _ := strings.Cut(address, ":")
	n, _ := strconv.Atoi(ch)
	return n
}

// DevicesTimeout bounds the questions one listing asks the system.
const DevicesTimeout = 30 * time.Second

func (s *server) devices(w http.ResponseWriter, r *http.Request) {
	if s.o.Lister == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "system-unreachable", "no system")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), DevicesTimeout)
	defer cancel()
	lang := "de"
	if r.URL.Query().Get("lang") == "en" {
		lang = "en"
	}
	ifs, err := s.o.Lister.Interfaces(ctx)
	if err != nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "system-unreachable", err.Error())
		return
	}
	// without the metadata the devices are listed by their addresses
	names, _ := s.o.Lister.Names(ctx)
	types := map[string]bool{}
	for _, t := range device.SensorChannelTypes() {
		types[t] = true
	}
	controlTypes := map[string]bool{}
	for _, t := range device.ControlChannelTypes() {
		controlTypes[t] = true
	}
	out := []DeviceJSON{}
	down := []string{}
	for _, i := range ifs {
		// (the addon's own interface: its areas are no sensors and no outputs of an area)
		if i.Name == rpciface.Interface {
			continue
		}
		descs, err := s.o.Lister.Devices(ctx, i.Name)
		if err != nil {
			down = append(down, i.Name)
			continue
		}
		var channels []string
		for _, d := range descs {
			if strings.Contains(d.Address, ":") {
				channels = append(channels, i.Name+"/"+d.Address)
			}
		}
		found, _, err := s.o.Catalog.Describe(ctx, channels)
		if err != nil {
			down = append(down, i.Name)
			continue
		}
		byAddr := map[string]*DeviceJSON{}
		var order []string
		for _, d := range descs {
			if !strings.Contains(d.Address, ":") {
				byAddr[d.Address] = &DeviceJSON{Interface: i.Name, Address: d.Address, Name: names.Name(i.Name, d.Address), Type: d.Type, Channels: []ChannelJSON{}}
				order = append(order, d.Address)
			}
		}
		for _, d := range descs {
			parent, _, isChannel := strings.Cut(d.Address, ":")
			dev := byAddr[parent]
			ch, described := found[i.Name+"/"+d.Address]
			if !isChannel || dev == nil || !described {
				continue
			}
			c := ChannelJSON{Address: d.Address, Name: names.Name(i.Name, d.Address), Type: d.Type, Rooms: names.RoomNames(i.Name, d.Address, lang)}
			if types[d.Type] {
				for _, p := range device.Propose(d.Type, ch) {
					j := ProposalJSON{Datapoint: p.Datapoint, Kind: string(p.Kind), Levels: []string{}, Active: append([]any{}, p.Active...)}
					for _, l := range p.Levels {
						j.Levels = append(j.Levels, string(l))
					}
					c.Sensors = append(c.Sensors, j)
				}
			}
			if controlTypes[d.Type] {
				for _, p := range device.ProposeControl(d.Type, ch, channelIndex(d.Address)) {
					c.Controls = append(c.Controls, ControlChoice{Datapoint: p.Datapoint, Action: string(p.Action), Code: p.Code})
				}
			}
			c.Output = outputChoice(ch)
			if len(c.Sensors) > 0 || c.Output != nil || len(c.Controls) > 0 {
				dev.Channels = append(dev.Channels, c)
			}
		}
		for _, a := range order {
			dev := byAddr[a]
			if len(dev.Channels) == 0 {
				continue
			}
			sort.SliceStable(dev.Channels, func(x, y int) bool {
				return channelIndex(dev.Channels[x].Address) < channelIndex(dev.Channels[y].Address)
			})
			out = append(out, *dev)
		}
	}
	sort.SliceStable(out, func(x, y int) bool {
		a, b := strings.ToLower(out[x].Name), strings.ToLower(out[y].Name)
		if (a == "") != (b == "") {
			return a != "" // the named ones first
		}
		if a != b {
			return a < b
		}
		return out[x].Address < out[y].Address
	})
	writeJSON(w, http.StatusOK, map[string]any{"devices": out, "interfaces_down": down})
}
