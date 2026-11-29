package device

import (
	"fmt"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Guard is the one way a write leaves the package, and the alarm system's first promise held a
// second time, apart from the code that builds writes: whatever switches something on carries
// a time limit of at least a second and at most what the model allows, and a write names
// nothing but the datapoints an output is driven with. It looks at the values as they go out
// - not at what the command meant - so a mistake in the planning cannot pass it.
//
//   - A siren's write has all four of its datapoints: both selections, the unit - seconds - and
//     a duration of 1 to 3600; with a tone other than "no acoustic signal" at most 600.
//   - A switch's or light's write that says on (STATE true, LEVEL above 0) has ON_TIME, more
//     than 0 and at most 3600; one that says off has nothing else.
//   - An MP3 player's write has its volume (LEVEL), the unit - seconds - and a duration of 1
//     to 600; one that plays (a volume above 0) has a sound file and a number of repetitions
//     that is not "endless"; nothing else.
func Guard(w Write, ch Channel) error {
	has := func(id string) bool { _, ok := w.Values[id]; return ok }
	player := has(ParamSoundfile) || has(ParamRepetitions) || (has(ParamLevel) && (has(ParamDurationUnit) || has(ParamDurationValue)))
	siren := !player && (has(ParamAcoustic) || has(ParamOptical) || has(ParamDurationUnit) || has(ParamDurationValue))
	sw := !player && (has(ParamState) || has(ParamLevel) || has(ParamOnTime))
	if len(w.Values) == 0 || (!player && siren == sw) {
		return fmt.Errorf("guard: not a write for an output: %v", w.Keys())
	}
	if player {
		return guardPlayer(w, ch)
	}
	longest := int(model.MaxLightDuration.Std().Seconds())
	if siren {
		if len(w.Values) != 4 {
			return fmt.Errorf("guard: a siren's write needs its tone, its light, the unit and the duration together: %v", w.Keys())
		}
		a, aok := w.Values[ParamAcoustic].(int)
		_, ook := w.Values[ParamOptical].(int)
		unit, uok := w.Values[ParamDurationUnit].(int)
		n, nok := w.Values[ParamDurationValue].(int)
		seconds, sok := ch[ParamDurationUnit].Index(UnitSeconds)
		off, offok := ch[ParamAcoustic].Index(AcousticOff)
		switch {
		case !aok || !ook || !uok || !nok || !sok || !offok:
			return fmt.Errorf("guard: a siren's write with a value that is no entry or no number")
		case unit != seconds:
			return fmt.Errorf("guard: a siren's duration in another unit than seconds")
		case n < 1:
			return fmt.Errorf("guard: a siren's write without a duration")
		case n > longest || (a != off && n > int(model.MaxAlarmDuration.Std().Seconds())):
			return fmt.Errorf("guard: a siren's duration of %d s is longer than an alarm may sound or show", n)
		}
		return nil
	}
	if has(ParamState) && has(ParamLevel) {
		return fmt.Errorf("guard: a write with both %s and %s", ParamState, ParamLevel)
	}
	on := false
	if v, ok := w.Values[ParamState]; ok {
		b, isBool := v.(bool)
		if !isBool {
			return fmt.Errorf("guard: %s is neither true nor false", ParamState)
		}
		on = b
	}
	if v, ok := w.Values[ParamLevel]; ok {
		l, isDouble := v.(litesource.Double)
		if !isDouble || l < 0 || l > 1 {
			return fmt.Errorf("guard: %s is no level from 0 to 1", ParamLevel)
		}
		on = l > 0
	}
	t, timed := w.Values[ParamOnTime].(litesource.Double)
	switch {
	case !has(ParamState) && !has(ParamLevel):
		return fmt.Errorf("guard: an on-time without a state")
	case on && (!timed || !(t > 0)):
		return fmt.Errorf("guard: switching on without an on-time")
	case on && float64(t) > float64(longest):
		return fmt.Errorf("guard: an on-time of %s s is longer than an alarm may show", short(float64(t)))
	case !on && has(ParamOnTime):
		return fmt.Errorf("guard: an on-time with a write that switches off")
	}
	return nil
}

// guardPlayer holds an MP3 player's write to its rules.
func guardPlayer(w Write, ch Channel) error {
	for id := range w.Values {
		switch id {
		case ParamSoundfile, ParamLevel, ParamRepetitions, ParamDurationUnit, ParamDurationValue:
		default:
			return fmt.Errorf("guard: a player's write with %s", id)
		}
	}
	l, lok := w.Values[ParamLevel].(litesource.Double)
	unit, uok := w.Values[ParamDurationUnit].(int)
	n, nok := w.Values[ParamDurationValue].(int)
	seconds, sok := ch[ParamDurationUnit].Index(UnitSeconds)
	switch {
	case !lok || l < 0 || l > 1:
		return fmt.Errorf("guard: a player's write without a volume from 0 to 1")
	case !uok || !nok || !sok:
		return fmt.Errorf("guard: a player's write without its unit and duration")
	case unit != seconds:
		return fmt.Errorf("guard: a player's duration in another unit than seconds")
	case n < 1:
		return fmt.Errorf("guard: a player's write without a duration")
	case n > int(model.MaxAlarmDuration.Std().Seconds()):
		return fmt.Errorf("guard: a player's duration of %d s is longer than an alarm may sound", n)
	}
	if !(l > 0) {
		if len(w.Values) != 3 {
			return fmt.Errorf("guard: a player's stop with more than its volume and duration: %v", w.Keys())
		}
		return nil
	}
	sound, sfok := w.Values[ParamSoundfile].(int)
	rep, rok := w.Values[ParamRepetitions].(int)
	endless, eok := ch[ParamRepetitions].Index(RepetitionsEndless)
	switch {
	case !sfok || !rok:
		return fmt.Errorf("guard: a player that plays without its sound file and repetitions")
	case (eok && rep == endless) || rep < 0 || rep >= len(ch[ParamRepetitions].Values):
		return fmt.Errorf("guard: a player's sound played without end")
	case sound < 0 || sound >= len(ch[ParamSoundfile].Values):
		return fmt.Errorf("guard: a player's sound file that is none")
	}
	return nil
}
