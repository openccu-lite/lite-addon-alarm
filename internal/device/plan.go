package device

import (
	"fmt"
	"sort"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The datapoints the outputs are driven with.
const (
	// a siren (HmIP-ASIR and its relatives): tone, light pattern and duration in one command
	ParamAcoustic      = "ACOUSTIC_ALARM_SELECTION"
	ParamOptical       = "OPTICAL_ALARM_SELECTION"
	ParamDurationUnit  = "DURATION_UNIT"
	ParamDurationValue = "DURATION_VALUE"
	// a switch or a light: the state or the level with its on-time
	ParamState  = "STATE"
	ParamLevel  = "LEVEL"
	ParamOnTime = "ON_TIME"
	// an MP3 player (HmIP-MP3P): a sound file at a volume (LEVEL) for a duration, played again
	// and again within it
	ParamSoundfile   = "SOUNDFILE"
	ParamRepetitions = "REPETITIONS"
)

// The entries of an MP3 player's lists this package uses by name, and its defaults.
const (
	// PlayerRepetitions is how often a sound is played again within its duration: the most
	// the list has short of "endless", so a sound ends by itself even on a device that does
	// not stop at the end of the duration.
	PlayerRepetitions = "REPETITIONS_014"
	// RepetitionsEndless is the entry that is never sent.
	RepetitionsEndless = "INFINITE_REPETITIONS"
	// DefaultSound and DefaultVolume are what a player plays when the area's file does not say:
	// its first sound file, at half the volume.
	DefaultSound  = 1.0
	DefaultVolume = 0.5
)

// SoundsNever are the entries of SOUNDFILE an output never plays: "the one before" and "do
// not care" are no sound one can choose.
var SoundsNever = []string{"OLD_VALUE", "DO_NOT_CARE"}

// The entries of a siren's lists this package uses by name.
const (
	AcousticOff = "DISABLE_ACOUSTIC_SIGNAL"
	OpticalOff  = "DISABLE_OPTICAL_SIGNAL"
	// DefaultTone and DefaultLight are what a siren sounds and shows at an alarm when the
	// area's file does not say.
	DefaultTone  = "FREQUENCY_RISING"
	DefaultLight = "BLINKING_ALTERNATELY_REPEATING"
	// UnitSeconds is the entry of DURATION_UNIT every duration is given in: the longest time an
	// output is on is an hour, and the value reaches 16343.
	UnitSeconds = "S"
)

// StopSeconds is the duration a siren's stop carries: both signals disabled for a second. A
// duration of 0 is never sent - what a siren does with it is not documented.
const StopSeconds = 1

// Shape is what a channel can be driven as, by its description.
type Shape int

// The shapes.
const (
	// ShapeNone: nothing this package can switch.
	ShapeNone Shape = iota
	// ShapeSiren: tone, light pattern and duration.
	ShapeSiren
	// ShapeState: on and off (STATE).
	ShapeState
	// ShapeLevel: a level from 0 to 1 (LEVEL).
	ShapeLevel
	// ShapePlayer: a sound file at a volume for a duration (an MP3 player).
	ShapePlayer
)

// ShapeOf reads a channel's shape from its description.
func ShapeOf(ch Channel) Shape {
	_, a := ch.writable(ParamAcoustic)
	_, o := ch.writable(ParamOptical)
	unit, u := ch.writable(ParamDurationUnit)
	_, v := ch.writable(ParamDurationValue)
	if _, seconds := unit.Index(UnitSeconds); a && o && u && v && seconds {
		return ShapeSiren
	}
	sound, sf := ch.writable(ParamSoundfile)
	rep, r := ch.writable(ParamRepetitions)
	level, l := ch.writable(ParamLevel)
	_, seconds := unit.Index(UnitSeconds)
	_, limited := rep.Index(PlayerRepetitions)
	if sf && sound.Type == "ENUM" && r && limited && l && level.Type == "FLOAT" && u && v && seconds {
		return ShapePlayer
	}
	if p, ok := ch.writable(ParamState); ok && p.Type == "BOOL" {
		return ShapeState
	}
	if p, ok := ch.writable(ParamLevel); ok && p.Type == "FLOAT" {
		return ShapeLevel
	}
	return ShapeNone
}

// Timed says whether a switch's or light's channel takes an on-time with its state.
func Timed(ch Channel) bool {
	p, ok := ch.writable(ParamOnTime)
	return ok && p.Type == "FLOAT"
}

// ToneEntries answers the entries of a siren's lists a confirmation tone is played with: the
// tone, and the light signal that goes with it ("" for none).
//
// The siren's list has a tone for "disarmed", for each armed level and for each level's exit
// delay. It has none for the entry delay; the tone of the exit delay at full protection is
// played then - the siren's sound for "a delay is running", whichever way one walks.
// The light signals are the siren's three confirmation signals (long long, long short, long
// short short) for disarmed, perimeter and full; a delay shows none.
func ToneEntries(t engine.Tone) (acoustic, optical string) {
	switch t {
	case engine.ToneNone:
		return "", ""
	case engine.ToneDisarmed:
		return "DISARMED", "CONFIRMATION_SIGNAL_0"
	case engine.ToneArmedPerimeter:
		return "INTERNALLY_ARMED", "CONFIRMATION_SIGNAL_1"
	case engine.ToneArmedFull:
		return "EXTERNALLY_ARMED", "CONFIRMATION_SIGNAL_2"
	case engine.ToneExitDelayPerimeter:
		return "DELAYED_INTERNALLY_ARMED", ""
	case engine.ToneExitDelayFull, engine.ToneEntryDelay:
		return "DELAYED_EXTERNALLY_ARMED", ""
	}
	return "", ""
}

// Tones lists the confirmation tones.
var Tones = []engine.Tone{engine.ToneDisarmed, engine.ToneArmedPerimeter, engine.ToneArmedFull,
	engine.ToneExitDelayPerimeter, engine.ToneExitDelayFull, engine.ToneEntryDelay}

// Write is one command for a channel: the values of one putParamset on VALUES, in the form the
// channel's description asks for.
type Write struct {
	Values map[string]any
	// On says the write switches something on - sound, light or a tone; Seconds is then its
	// time limit.
	On      bool
	Seconds int
}

// Keys lists the write's datapoints in order.
func (w Write) Keys() []string {
	keys := make([]string, 0, len(w.Values))
	for k := range w.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// whole is the whole seconds of a time that is left: never rounded up, so no output is on
// longer than the engine said.
func whole(left time.Duration) int { return int(left / time.Second) }

func fit(ch Channel, id string, value any, into map[string]any) error {
	p, ok := ch.writable(id)
	if !ok {
		return fmt.Errorf("the channel has no datapoint %s that can be set", id)
	}
	v, err := p.Fit(value)
	if err != nil {
		return err
	}
	into[id] = v
	return nil
}

// sirenWrite builds a siren's command from the entries by name.
func sirenWrite(ch Channel, acoustic, optical any, seconds int) (Write, error) {
	w := Write{Values: map[string]any{}, Seconds: seconds}
	for _, f := range []struct {
		id    string
		value any
	}{{ParamAcoustic, acoustic}, {ParamOptical, optical}, {ParamDurationUnit, UnitSeconds}, {ParamDurationValue, float64(seconds)}} {
		if err := fit(ch, f.id, f.value, w.Values); err != nil {
			return Write{}, err
		}
	}
	aOff, _ := ch[ParamAcoustic].Index(AcousticOff)
	oOff, _ := ch[ParamOptical].Index(OpticalOff)
	w.On = w.Values[ParamAcoustic] != aOff || w.Values[ParamOptical] != oOff
	return w, nil
}

// setting answers an output's own value for a datapoint, or the default.
func setting(o *model.Output, id string, def any) any {
	if v, ok := o.Values[id]; ok {
		return v
	}
	return def
}

// checkValues refuses values in an output's file that its type does not have.
func checkValues(o *model.Output, shape Shape) error {
	for id := range o.Values {
		ok := false
		switch o.Type {
		case model.OutputSiren:
			ok = id == ParamAcoustic || id == ParamOptical
		case model.OutputLight, model.OutputSwitch:
			ok = id == ParamLevel && shape == ShapeLevel
		case model.OutputPlayer:
			ok = id == ParamSoundfile || id == ParamLevel || id == ParamDurationValue
		}
		if !ok {
			return fmt.Errorf("values: %s is not a setting of this output (a siren has %s and %s, a light or switch with a level has %s, a player has %s, %s and %s)", id, ParamAcoustic, ParamOptical, ParamLevel, ParamSoundfile, ParamLevel, ParamDurationValue)
		}
	}
	return nil
}

// playerWrite builds an MP3 player's command: the output's sound file at its volume, played
// again and again for the time that is left - or for the output's own duration, when that is
// shorter.
func playerWrite(o *model.Output, ch Channel, seconds int) (Write, error) {
	if own, ok := o.Values[ParamDurationValue].(float64); ok {
		if own < 1 || own > model.MaxAlarmDuration.Std().Seconds() || own != float64(int(own)) {
			return Write{}, fmt.Errorf("values: %s must be whole seconds from 1 to %d", ParamDurationValue, int(model.MaxAlarmDuration.Std().Seconds()))
		}
		seconds = min(seconds, int(own))
	}
	volume, _ := setting(o, ParamLevel, DefaultVolume).(float64)
	if volume <= 0 || volume > 1 {
		return Write{}, fmt.Errorf("values: %s (the volume) must be more than 0 and at most 1", ParamLevel)
	}
	w := Write{Values: map[string]any{}, On: true, Seconds: seconds}
	for _, f := range []struct {
		id    string
		value any
	}{{ParamSoundfile, setting(o, ParamSoundfile, DefaultSound)}, {ParamLevel, volume}, {ParamRepetitions, PlayerRepetitions},
		{ParamDurationUnit, UnitSeconds}, {ParamDurationValue, float64(seconds)}} {
		if err := fit(ch, f.id, f.value, w.Values); err != nil {
			return Write{}, err
		}
	}
	for _, never := range SoundsNever {
		if i, has := ch[ParamSoundfile].Index(never); has && w.Values[ParamSoundfile] == i {
			return Write{}, fmt.Errorf("values: %s %s is no sound to play", ParamSoundfile, never)
		}
	}
	return w, nil
}

// stopWrite switches a channel off, by its description alone: a stop must not depend on what
// the area's file says the channel is.
func stopWrite(ch Channel) (Write, error) {
	switch ShapeOf(ch) {
	case ShapeSiren:
		return sirenWrite(ch, AcousticOff, OpticalOff, StopSeconds)
	case ShapeState:
		return Write{Values: map[string]any{ParamState: false}}, nil
	case ShapeLevel:
		w := Write{Values: map[string]any{}}
		return w, fit(ch, ParamLevel, 0.0, w.Values)
	case ShapePlayer:
		// the volume at 0 for a second: what plays is replaced by silence that ends by itself
		w := Write{Values: map[string]any{}}
		for _, f := range []struct {
			id    string
			value any
		}{{ParamLevel, 0.0}, {ParamDurationUnit, UnitSeconds}, {ParamDurationValue, float64(StopSeconds)}} {
			if err := fit(ch, f.id, f.value, w.Values); err != nil {
				return Write{}, err
			}
		}
		return w, nil
	case ShapeNone:
	}
	return Write{}, fmt.Errorf("the channel has nothing that can be switched off (no siren, no %s, no %s)", ParamState, ParamLevel)
}

// Plan turns a command of the engine into the write for the channel, whose description is ch.
// left is the time until the output must be off again by itself (the command's For, less the
// time the command waited); o is the output as the area's file has it, nil when no area has
// the channel any more - then only a stop can be planned.
//
// What it refuses: a signal or a tone with less than a second left or more than the longest
// time the model allows; a siren that is not a siren by its description; a light or switch
// whose channel has no on-time; a value the channel's lists do not have.
func Plan(o *model.Output, cmd engine.Command, left time.Duration, ch Channel) (Write, error) {
	if cmd.Op == engine.OpStop {
		return stopWrite(ch)
	}
	if o == nil {
		return Write{}, fmt.Errorf("no area has this output")
	}
	shape := ShapeOf(ch)
	if err := checkValues(o, shape); err != nil {
		return Write{}, err
	}
	seconds := whole(left)
	limit := model.MaxLightDuration
	switch {
	case cmd.Op == engine.OpConfirm:
		limit = model.MaxDelay
	case cmd.Acoustic:
		limit = model.MaxAlarmDuration
	}
	if seconds < 1 || left > limit.Std() {
		return Write{}, fmt.Errorf("a time limit of %s is not one an output is switched on with (1s to %s)", model.Duration(left), limit)
	}
	switch cmd.Op {
	case engine.OpConfirm:
		acoustic, optical := ToneEntries(cmd.Tone)
		if o.Type != model.OutputSiren || shape != ShapeSiren || acoustic == "" {
			return Write{}, fmt.Errorf("a confirmation tone is for a siren with its own tones")
		}
		if _, has := ch[ParamOptical].Index(optical); !has {
			optical = OpticalOff
		}
		return sirenWrite(ch, acoustic, optical, seconds)
	case engine.OpSignal:
		switch o.Type {
		case model.OutputSiren:
			if shape != ShapeSiren {
				return Write{}, fmt.Errorf("the channel is no siren: it lacks %s, %s, %s or %s", ParamAcoustic, ParamOptical, ParamDurationUnit, ParamDurationValue)
			}
			var acoustic, optical any = AcousticOff, OpticalOff
			if cmd.Acoustic {
				acoustic = setting(o, ParamAcoustic, DefaultTone)
			}
			if cmd.Optical {
				optical = setting(o, ParamOptical, DefaultLight)
			}
			w, err := sirenWrite(ch, acoustic, optical, seconds)
			if err == nil && !w.On {
				// the file disables what the command asked for: nothing to switch on is a stop
				return stopWrite(ch)
			}
			return w, err
		case model.OutputLight, model.OutputSwitch:
			on := cmd.Optical
			if o.Type == model.OutputSwitch {
				on = cmd.Acoustic
			}
			if shape != ShapeState && shape != ShapeLevel {
				return Write{}, fmt.Errorf("the channel can not be switched: it has neither %s nor %s", ParamState, ParamLevel)
			}
			if !Timed(ch) {
				return Write{}, fmt.Errorf("the channel has no %s: it cannot be switched on for a time, and nothing is switched on without one", ParamOnTime)
			}
			if !on {
				return stopWrite(ch)
			}
			w := Write{Values: map[string]any{}, On: true, Seconds: seconds}
			if err := fit(ch, ParamOnTime, float64(seconds), w.Values); err != nil {
				return Write{}, err
			}
			if shape == ShapeState {
				w.Values[ParamState] = true
				return w, nil
			}
			level, _ := setting(o, ParamLevel, 1.0).(float64)
			if level <= 0 || level > 1 {
				return Write{}, fmt.Errorf("values: %s must be more than 0 and at most 1", ParamLevel)
			}
			return w, fit(ch, ParamLevel, level, w.Values)
		case model.OutputPlayer:
			if shape != ShapePlayer {
				return Write{}, fmt.Errorf("the channel is no MP3 player: it lacks %s, %s, %s, %s or %s", ParamSoundfile, ParamLevel, ParamRepetitions, ParamDurationUnit, ParamDurationValue)
			}
			if !cmd.Acoustic {
				return stopWrite(ch)
			}
			return playerWrite(o, ch, seconds)
		}
	case engine.OpStop:
	}
	return Write{}, fmt.Errorf("an unknown command: %s", cmd)
}
