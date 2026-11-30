// Package rpciface is the interface process "Alarm": the alarm system's areas as devices of an
// XML-RPC interface of the kind rfd and hmipserver are, on a loopback port. The system lists it
// in InterfacesList.xml and lite-rpc offers it like the radios' interfaces, so other software -
// programs, Node-RED, an MQTT bridge, Home Assistant - reads, follows and switches an area with
// the API it already uses; there is no addon-specific one.
//
// One device per area: area-<key> of type ALARM-AREA (the key never changes; a rename changes
// the name), with the channel :0 every Homematic device has and its datapoints on :1. STATE says
// what Home Assistant's alarm panel says, one to one.
//
// A write is a command of a lite-rpc client (engine.SourceRPC): the machine decides what that
// source may do - arm always; disarm, silence and acknowledge where the area's switch allows it;
// never arm over sensors that are not in order - and a refusal is a fault that says why.
//
// The server (the XML-RPC codec, the subscribers and their callbacks, the names in the system's
// metadata) is lite-addon-logic's internal/rpciface at its commit d249722, with the alarm's
// devices in place of Logic's.
package rpciface

import (
	"sort"
	"strconv"
	"strings"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Interface is the name the manifest declares; Port its loopback port.
const (
	Interface = "Alarm"
	Port      = 31320
)

// The device's type, its value channel's type and the address prefix.
const (
	TypeArea    = "ALARM-AREA"
	ChannelArea = "ALARM_AREA"
	prefixArea  = "area-"
)

// Firmware is the device's FIRMWARE: the version of its shape. A client that keeps descriptions
// by type and firmware asks again when it changes - raise it with every change to Params.
const Firmware = "1.2"

// The datapoints.
const (
	ParamState       = "STATE"
	ParamArm         = "ARM"
	ParamArmLevel    = "ARM_LEVEL"
	ParamAlarm       = "ALARM"
	ParamAlarmKind   = "ALARM_KIND"
	ParamAlarmSensor = "ALARM_SENSOR"
	ParamReady       = "READY"
	ParamOpenSensors = "OPEN_SENSORS"
	ParamDelay       = "DELAY"
	ParamPrealarm    = "PREALARM"
	ParamSilence     = "SILENCE"
	ParamAcknowledge = "ACKNOWLEDGE"
	ParamPanic       = "PANIC"
)

// States are STATE's entries: the engine's statuses in their order, which are Home Assistant's
// disarmed, arming, armed_home, armed_away, pending and triggered.
var States = []string{"DISARMED", "ARMING", "ARMED_PERIMETER", "ARMED_FULL", "ENTRY_DELAY", "TRIGGERED"}

// ArmTargets are ARM's entries.
var ArmTargets = []string{"DISARMED", "PERIMETER", "FULL"}

// ArmLevels are ARM_LEVEL's entries: no level, perimeter, full protection - the same numbers as
// ARM's, so a client can write back what it read.
var ArmLevels = []string{"NONE", "PERIMETER", "FULL"}

// AlarmKinds are ALARM_KIND's entries.
var AlarmKinds = []string{"NONE", "INTRUSION", "TAMPER", "PANIC", "HAZARD"}

const flagVisible = 1

// Operations of a datapoint.
const (
	opRead  = 1
	opWrite = 2
	opEvent = 4
)

// param is one datapoint's description.
type param struct {
	name  string
	typ   string // BOOL, INTEGER, ENUM, STRING, ACTION
	ops   int
	min   any
	max   any
	def   any
	unit  string
	list  []string
	order int
}

func (p param) description() map[string]any {
	d := map[string]any{"ID": p.name, "TYPE": p.typ, "OPERATIONS": p.ops, "FLAGS": 1, "TAB_ORDER": p.order,
		"MIN": p.min, "MAX": p.max, "DEFAULT": p.def, "UNIT": p.unit}
	if p.list != nil {
		d["VALUE_LIST"] = p.list
	}
	return d
}

// MaxDelay bounds DELAY: the longest delay an area can have, in seconds.
const MaxDelay = 300

// Params are the datapoints of an area's value channel, the same for every area.
func Params() []param {
	enum := func(name string, ops int, list []string) param {
		return param{name: name, typ: "ENUM", ops: ops, min: 0, max: len(list) - 1, def: 0, list: list}
	}
	flag := func(name string) param {
		return param{name: name, typ: "BOOL", ops: opRead | opEvent, min: false, max: true, def: false}
	}
	action := func(name string) param {
		return param{name: name, typ: "ACTION", ops: opWrite, min: false, max: true, def: false}
	}
	ps := []param{
		enum(ParamState, opRead|opEvent, States),
		enum(ParamArm, opWrite, ArmTargets),
		enum(ParamArmLevel, opRead|opEvent, ArmLevels),
		flag(ParamAlarm),
		enum(ParamAlarmKind, opRead|opEvent, AlarmKinds),
		{name: ParamAlarmSensor, typ: "STRING", ops: opRead | opEvent, min: "", max: "", def: ""},
		flag(ParamReady),
		{name: ParamOpenSensors, typ: "INTEGER", ops: opRead | opEvent, min: 0, max: 1000, def: 0},
		{name: ParamDelay, typ: "INTEGER", ops: opRead | opEvent, min: 0, max: MaxDelay, def: 0, unit: "s"},
		flag(ParamPrealarm),
		action(ParamSilence),
		action(ParamAcknowledge),
		action(ParamPanic),
	}
	for i := range ps {
		ps[i].order = i
	}
	return ps
}

// ParamNames lists the datapoints, for the documents' check.
func ParamNames() []string {
	var out []string
	for _, p := range Params() {
		out = append(out, p.name)
	}
	return out
}

// Area is an area as the interface shows it: what the engine says of it now.
type Area struct {
	Key  string
	Name string
	View engine.View
}

// alarmKindIndex is ALARM_KIND's entry for an alarm's kind.
func alarmKindIndex(k model.AlarmKind) int {
	for i, name := range AlarmKinds {
		if strings.EqualFold(name, string(k)) {
			return i
		}
	}
	return 0
}

// values are the readable datapoints of the area as it is now.
//
// READY and OPEN_SENSORS are about full protection: everything that is watched then. DELAY is
// the whole length of the exit or entry delay that is running, 0 when none is - an event at its
// start and one at its end, none in between. PREALARM is true while a pre-alarm's outputs are on.
// ARM_LEVEL is the level being armed during the exit delay and the armed level after it (through
// an entry delay and an alarm too), 0 while disarmed: STATE's ARMING does not say which level.
func (a Area) values() map[string]any {
	v := a.View
	out := map[string]any{
		ParamState:       int(v.Status),
		ParamArmLevel:    armLevelIndex(v),
		ParamAlarm:       v.Alarm != nil,
		ParamAlarmKind:   0,
		ParamAlarmSensor: "",
		ParamReady:       len(v.Blockers[model.LevelFull]) == 0,
		ParamOpenSensors: len(v.Blockers[model.LevelFull]),
		ParamDelay:       0,
		ParamPrealarm:    v.Prealarm != nil && v.Prealarm.Running,
	}
	if v.Alarm != nil {
		out[ParamAlarmKind] = alarmKindIndex(v.Alarm.First.Kind)
		out[ParamAlarmSensor] = v.Alarm.First.Sensor
	}
	if v.Status == engine.StatusArming || v.Status == engine.StatusEntryDelay {
		out[ParamDelay] = int(v.Delay.Seconds())
	}
	return out
}

// armLevelIndex is ARM_LEVEL's entry for the area as it is now.
func armLevelIndex(v engine.View) int {
	if v.Mode == engine.ModeDisarmed {
		return 0
	}
	for i, l := range model.Levels {
		if v.Level == l {
			return i + 1
		}
	}
	return 0
}

// armTarget reads what was written to ARM: an entry's index or its name. "" is DISARMED.
func armTarget(x any) (model.Level, bool) {
	index := -1
	switch t := x.(type) {
	case int:
		index = t
	case float64:
		if t == float64(int(t)) {
			index = int(t)
		}
	case string:
		for i, name := range ArmTargets {
			if strings.EqualFold(strings.TrimSpace(t), name) {
				index = i
			}
		}
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			index = n
		}
	}
	switch index {
	case 0:
		return "", true
	case 1:
		return model.LevelPerimeter, true
	case 2:
		return model.LevelFull, true
	}
	return "", false
}

// Refusal is a write the alarm system refused: the fault's code and what it says.
type Refusal struct {
	Code int
	Msg  string
}

func (r *Refusal) Error() string { return r.Msg }

// Backend is what the interface serves: the areas, and the commands of a lite-rpc client.
type Backend interface {
	Areas() []Area
	Arm(key string, level model.Level) error
	Disarm(key string) error
	Silence(key string) error
	Acknowledge(key string) error
	Panic(key string) error
}

// device is one area as a device.
type device struct {
	address  string
	typ      string
	key      string
	name     string
	params   []param
	firmware string
	// values are the readable datapoints when the device was built.
	values map[string]any
}

func (d *device) param(name string) *param {
	for i := range d.params {
		if d.params[i].name == name {
			return &d.params[i]
		}
	}
	return nil
}

func (d *device) channels() []string { return []string{d.address + ":0", d.address + ":1"} }

// descriptions are the device's and its two channels', as listDevices gives them.
func (d *device) descriptions() []any {
	dev := map[string]any{"ADDRESS": d.address, "TYPE": d.typ, "PARENT": "", "CHILDREN": d.channels(), "PARAMSETS": []string{"MASTER"},
		"FIRMWARE": d.firmware, "VERSION": 1, "FLAGS": 1, "INTERFACE": Interface, "RF_ADDRESS": 0, "ROAMING": 0, "RX_MODE": 0}
	channel := func(index int, typ string) map[string]any {
		return map[string]any{"ADDRESS": d.address + ":" + strconv.Itoa(index), "TYPE": typ, "PARENT": d.address, "PARENT_TYPE": d.typ, "INDEX": index,
			"PARAMSETS": []string{"MASTER", "VALUES"}, "VERSION": 1, "FLAGS": flagVisible, "DIRECTION": 0, "AES_ACTIVE": 0,
			"LINK_SOURCE_ROLES": "", "LINK_TARGET_ROLES": ""}
	}
	return []any{dev, channel(0, "MAINTENANCE"), channel(1, ChannelArea)}
}

// Address is an area's device address.
func Address(key string) string { return prefixArea + key }

// build makes the devices of the areas the backend has, by address.
func build(b Backend) map[string]*device {
	out := map[string]*device{}
	for _, a := range b.Areas() {
		if model.ValidKey(a.Key) {
			name := a.Name
			if name == "" {
				name = a.Key
			}
			out[Address(a.Key)] = &device{address: Address(a.Key), typ: TypeArea, key: a.Key, name: name, params: Params(), firmware: Firmware, values: a.values()}
		}
	}
	return out
}

func sorted(m map[string]*device) []*device {
	out := make([]*device, 0, len(m))
	for _, d := range m {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].address < out[j].address })
	return out
}
