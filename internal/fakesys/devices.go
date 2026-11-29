package fakesys

import (
	"fmt"
	"math"
	"time"
)

// number reads a value of a call: a number, or a number marked as a double.
func number(v any) (n float64, isDouble, ok bool) {
	switch x := v.(type) {
	case float64:
		return x, false, true
	case map[string]any:
		if d, is := x["double"].(float64); is && len(x) == 1 {
			return d, true, true
		}
	}
	return 0, false, false
}

// put is a putParamset on VALUES arriving at a device. It answers the fault, "" when the device
// took the write. The lock is held.
//
// The devices are strict where the real ones are, and stricter where the alarm system must
// never be sloppy: a value of the wrong type is refused (an interface process refuses an
// integer for a FLOAT), and so is a datapoint the channel does not have or cannot set.
func (s *Server) put(iface, address string, raw map[string]any) string {
	w := Write{At: s.clock.Now(), Interface: iface, Address: address, Values: map[string]any{}, Doubles: map[string]bool{}}
	c := s.channels[iface+"/"+address]
	fault := ""
	if c == nil {
		fault = "Unknown instance"
	}
	for id, v := range raw {
		if n, isDouble, ok := number(v); ok {
			w.Values[id], w.Doubles[id] = n, isDouble
		} else {
			w.Values[id] = v
		}
		if c == nil || fault != "" {
			continue
		}
		d, has := c.desc[id]
		n, isDouble, isNum := number(v)
		_, isBool := v.(bool)
		switch {
		case !has || d.Operations&2 == 0:
			fault = "Unknown Parameter value for value key: " + id
		case d.Type == "FLOAT" && !isDouble:
			fault = "Invalid value type for FLOAT: " + id
		case d.Type == "INTEGER" && (!isNum || isDouble || n != math.Trunc(n)):
			fault = "Invalid value type for INTEGER: " + id
		case d.Type == "ENUM" && (!isNum || isDouble || n != math.Trunc(n) || n < 0 || int(n) >= len(d.ValueList)):
			fault = "Invalid value for ENUM: " + id
		case (d.Type == "BOOL" || d.Type == "ACTION") && !isBool:
			fault = "Invalid value type for BOOL: " + id
		}
	}
	if fault == "" && s.fail != nil {
		fault = s.fail(w)
	}
	if fault == "" {
		fault = s.behave(c, w)
	}
	w.Fault = fault
	s.writes = append(s.writes, w)
	return fault
}

// behave lets the device do what the write says.
func (s *Server) behave(c *channel, w Write) string {
	_, siren := c.desc["ACOUSTIC_ALARM_SELECTION"]
	_, player := c.desc["SOUNDFILE"]
	_, state := w.Values["STATE"]
	_, level := w.Values["LEVEL"]
	switch {
	case siren:
		return s.siren(c, w)
	case player:
		return s.player(c, w)
	case state || level:
		return s.switched(c, w)
	}
	return ""
}

// siren is the HmIP-ASIR: tone, light pattern and duration arrive together; it sounds and
// shows for the duration and then stops by itself; "disable" for both stops it at once. What
// it reports depends on its firmware: ACOUSTIC_ALARM_ACTIVE and OPTICAL_ALARM_ACTIVE, or STATE.
// A duration of 0 is refused here: what a real siren does with it is not documented, and the
// alarm system must never find out.
func (s *Server) siren(c *channel, w Write) string {
	a, aok := w.Values["ACOUSTIC_ALARM_SELECTION"].(float64)
	o, ook := w.Values["OPTICAL_ALARM_SELECTION"].(float64)
	unit, uok := w.Values["DURATION_UNIT"].(float64)
	n, nok := w.Values["DURATION_VALUE"].(float64)
	if !aok || !ook || !uok || !nok {
		return "the siren takes its four values together"
	}
	if n < 1 {
		s.ever = append(s.ever, c.iface+"/"+c.address)
		return "a duration of 0"
	}
	d := Doing{}
	if a != 0 {
		d.Acoustic = c.desc["ACOUSTIC_ALARM_SELECTION"].ValueList[int(a)]
	}
	if o != 0 {
		d.Optical = c.desc["OPTICAL_ALARM_SELECTION"].ValueList[int(o)]
	}
	per := map[string]time.Duration{"S": time.Second, "M": time.Minute, "H": time.Hour}[c.desc["DURATION_UNIT"].ValueList[int(unit)]]
	s.become(c, d, time.Duration(n)*per)
	return ""
}

// player is the HmIP-MP3P's sound channel: a sound file at a volume (LEVEL), played again as
// often as REPETITIONS says, for the duration; a volume of 0 is silence. Without a duration, or
// with endless repetitions, it would play on - noted as "ever on", the fault the alarm system
// must never make (what the real one does then is not documented).
func (s *Server) player(c *channel, w Write) string {
	l, lok := w.Values["LEVEL"].(float64)
	unit, uok := w.Values["DURATION_UNIT"].(float64)
	n, nok := w.Values["DURATION_VALUE"].(float64)
	if !lok || !uok || !nok {
		return "the player takes its volume and duration together"
	}
	if l <= 0 {
		s.become(c, Doing{}, 0)
		return ""
	}
	if n < 1 {
		s.ever = append(s.ever, c.iface+"/"+c.address)
		return "a duration of 0"
	}
	d := Doing{Acoustic: "SOUNDFILE"}
	if f, ok := w.Values["SOUNDFILE"].(float64); ok {
		d.Acoustic = c.desc["SOUNDFILE"].ValueList[int(f)]
	}
	if r, ok := w.Values["REPETITIONS"].(float64); ok && c.desc["REPETITIONS"].ValueList[int(r)] == "INFINITE_REPETITIONS" {
		s.ever = append(s.ever, c.iface+"/"+c.address)
		s.become(c, d, 0)
		return ""
	}
	per := map[string]time.Duration{"S": time.Second, "M": time.Minute, "H": time.Hour, "10MS": 10 * time.Millisecond}[c.desc["DURATION_UNIT"].ValueList[int(unit)]]
	s.become(c, d, time.Duration(n)*per)
	return ""
}

// switched is a switch or a dimmer: on for its on-time, or - without one - until it is
// switched off.
func (s *Server) switched(c *channel, w Write) string {
	on := false
	if v, ok := w.Values["STATE"].(bool); ok {
		on = v
	}
	if v, ok := w.Values["LEVEL"].(float64); ok {
		on = v > 0
	}
	t, timed := w.Values["ON_TIME"].(float64)
	if on && (!timed || t <= 0) {
		s.ever = append(s.ever, c.iface+"/"+c.address)
		s.become(c, Doing{On: true}, 0)
		return ""
	}
	s.become(c, Doing{On: on}, time.Duration(t*float64(time.Second)))
	return ""
}

// become sets what an output does, reports it, and arms its own time limit (none for 0).
func (s *Server) become(c *channel, d Doing, limit time.Duration) {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if d.active() {
		if limit > 0 {
			d.Until = s.clock.Now().Add(limit)
			c.timer = s.clock.AfterFunc(limit, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				c.timer = nil
				c.doing = Doing{}
				s.tell(c)
			})
		} else {
			d.Forever = true
		}
	}
	c.doing = d
	s.tell(c)
}

// tell reports what an output does, with the datapoints its description has.
func (s *Server) tell(c *channel) {
	dp := func(param string) string { return fmt.Sprintf("%s/%s/%s", c.iface, c.address, param) }
	d := c.doing
	if _, ok := c.desc["ACOUSTIC_ALARM_ACTIVE"]; ok {
		s.report(dp("ACOUSTIC_ALARM_ACTIVE"), d.Acoustic != "")
		s.report(dp("OPTICAL_ALARM_ACTIVE"), d.Optical != "")
		return
	}
	if _, ok := c.desc["STATE"]; ok {
		s.report(dp("STATE"), d.active())
		return
	}
	if _, ok := c.desc["LEVEL"]; ok {
		s.report(dp("LEVEL"), map[bool]float64{true: 1, false: 0}[d.active()])
	}
}
