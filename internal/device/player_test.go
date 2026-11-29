package device

import (
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The MP3 player (HmIP-MP3P): its sound file at its volume, again and again for the time that is
// left or its own shorter duration; never endless; its stop is the volume at 0 for a second.
func TestPlayer(t *testing.T) {
	mp3 := describe(t, "HmIP-MP3P/ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER")
	plain := &model.Output{Channel: "HmIP-RF/MP3:2", Type: model.OutputPlayer, On: []model.AlarmKind{model.AlarmIntrusion}}
	own := &model.Output{Channel: "HmIP-RF/MP3:2", Type: model.OutputPlayer, On: []model.AlarmKind{model.AlarmIntrusion},
		Values: map[string]any{ParamSoundfile: 7.0, ParamLevel: 0.8, ParamDurationValue: 20.0}}
	byName := &model.Output{Channel: "HmIP-RF/MP3:2", Type: model.OutputPlayer, Values: map[string]any{ParamSoundfile: "RANDOM_SOUNDFILE"}}
	for _, c := range []struct {
		name string
		out  *model.Output
		cmd  engine.Command
		left time.Duration
		want string
		on   bool
		secs int
	}{
		{"the defaults: the first file at half the volume, for the time that is left", plain, signal("", true, false, 0), 180 * time.Second,
			`{"DURATION_UNIT":0,"DURATION_VALUE":180,"LEVEL":{"double":0.5},"REPETITIONS":14,"SOUNDFILE":1}`, true, 180},
		{"its own file, volume and a shorter duration", own, signal("", true, false, 0), 180 * time.Second,
			`{"DURATION_UNIT":0,"DURATION_VALUE":20,"LEVEL":{"double":0.8},"REPETITIONS":14,"SOUNDFILE":7}`, true, 20},
		{"its own duration is no more than the time that is left", own, signal("", true, false, 0), 12500 * time.Millisecond,
			`{"DURATION_UNIT":0,"DURATION_VALUE":12,"LEVEL":{"double":0.8},"REPETITIONS":14,"SOUNDFILE":7}`, true, 12},
		{"a file by its entry", byName, signal("", true, true, 0), time.Minute,
			`{"DURATION_UNIT":0,"DURATION_VALUE":60,"LEVEL":{"double":0.5},"REPETITIONS":14,"SOUNDFILE":253}`, true, 60},
		{"nothing acoustic asked: the stop", own, signal("", false, true, 0), time.Minute,
			`{"DURATION_UNIT":0,"DURATION_VALUE":1,"LEVEL":{"double":0}}`, false, 0},
		{"the stop", own, stop(""), 0, `{"DURATION_UNIT":0,"DURATION_VALUE":1,"LEVEL":{"double":0}}`, false, 0},
		{"the stop needs no output", nil, stop(""), 0, `{"DURATION_UNIT":0,"DURATION_VALUE":1,"LEVEL":{"double":0}}`, false, 0},
	} {
		w, err := Plan(c.out, c.cmd, c.left, mp3)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := values(w); got != c.want || w.On != c.on || (w.On && w.Seconds != c.secs) {
			t.Errorf("%s:\n got  %s on=%v %ds\n want %s on=%v %ds", c.name, got, w.On, w.Seconds, c.want, c.on, c.secs)
		}
		if err := Guard(w, mp3); err != nil {
			t.Errorf("%s: the guard refuses it: %v", c.name, err)
		}
	}
	plug := describe(t, "HMIP-PSM/SWITCH_VIRTUAL_RECEIVER")
	with := func(v map[string]any) *model.Output {
		return &model.Output{Channel: "HmIP-RF/MP3:2", Type: model.OutputPlayer, On: []model.AlarmKind{model.AlarmIntrusion}, Values: v}
	}
	for _, c := range []struct {
		name string
		out  *model.Output
		ch   Channel
		cmd  engine.Command
		left time.Duration
		want string
	}{
		{"a player that is a plug", plain, plug, signal("", true, false, 0), time.Minute, "no MP3 player"},
		{"a player that is a siren", plain, describe(t, "HmIP-ASIR/2/ALARM_SWITCH_VIRTUAL_RECEIVER"), signal("", true, false, 0), time.Minute, "no MP3 player"},
		{"the light ring is no player", plain, describe(t, "HmIP-MP3P/DIMMER_VIRTUAL_RECEIVER"), signal("", true, false, 0), time.Minute, "no MP3 player"},
		{"longer than an alarm sounds", plain, mp3, signal("", true, false, 0), 601 * time.Second, "time limit"},
		{"the file before", with(map[string]any{ParamSoundfile: "OLD_VALUE"}), mp3, signal("", true, false, 0), time.Minute, "no sound to play"},
		{"do not care", with(map[string]any{ParamSoundfile: 255.0}), mp3, signal("", true, false, 0), time.Minute, "no sound to play"},
		{"a file the list has not", with(map[string]any{ParamSoundfile: 256.0}), mp3, signal("", true, false, 0), time.Minute, "no entry"},
		{"silent", with(map[string]any{ParamLevel: 0.0}), mp3, signal("", true, false, 0), time.Minute, "volume"},
		{"too loud", with(map[string]any{ParamLevel: 1.01}), mp3, signal("", true, false, 0), time.Minute, "volume"},
		{"its own duration of 0", with(map[string]any{ParamDurationValue: 0.0}), mp3, signal("", true, false, 0), time.Minute, "whole seconds"},
		{"its own duration beyond an alarm's", with(map[string]any{ParamDurationValue: 601.0}), mp3, signal("", true, false, 0), time.Minute, "whole seconds"},
		{"its own duration in parts of a second", with(map[string]any{ParamDurationValue: 1.5}), mp3, signal("", true, false, 0), time.Minute, "whole seconds"},
		{"a value a player does not have", with(map[string]any{ParamRepetitions: "INFINITE_REPETITIONS"}), mp3, signal("", true, false, 0), time.Minute, "not a setting"},
	} {
		_, err := Plan(c.out, c.cmd, c.left, c.ch)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want %q)", c.name, err, c.want)
		}
	}
	// the check of an area's file plans every command a player can get
	if err := CheckOutput(own, mp3); err != nil {
		t.Errorf("check: %v", err)
	}
	if err := CheckOutput(plain, plug); err == nil {
		t.Error("check: a plug as a player")
	}
}

func TestGuardPlayer(t *testing.T) {
	mp3 := describe(t, "HmIP-MP3P/ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER")
	d := func(f float64) litesource.Double { return litesource.Double(f) }
	play := func(change func(v map[string]any)) map[string]any {
		v := map[string]any{ParamSoundfile: 3, ParamLevel: d(0.5), ParamRepetitions: 14, ParamDurationUnit: 0, ParamDurationValue: 60}
		change(v)
		return v
	}
	for _, c := range []struct {
		name string
		v    map[string]any
		want string
	}{
		{"endless", play(func(v map[string]any) { v[ParamRepetitions] = 15 }), "without end"},
		{"repetitions the list has not", play(func(v map[string]any) { v[ParamRepetitions] = 16 }), "without end"},
		{"no repetitions", play(func(v map[string]any) { delete(v, ParamRepetitions) }), "repetitions"},
		{"no sound file", play(func(v map[string]any) { delete(v, ParamSoundfile) }), "sound file"},
		{"a sound file the list has not", play(func(v map[string]any) { v[ParamSoundfile] = 256 }), "sound file that is none"},
		{"no duration", play(func(v map[string]any) { delete(v, ParamDurationValue) }), "unit and duration"},
		{"a duration of 0", play(func(v map[string]any) { v[ParamDurationValue] = 0 }), "without a duration"},
		{"601 seconds", play(func(v map[string]any) { v[ParamDurationValue] = 601 }), "longer"},
		{"in minutes", play(func(v map[string]any) { v[ParamDurationUnit] = 1 }), "another unit"},
		{"a volume that is no double", play(func(v map[string]any) { v[ParamLevel] = 1 }), "volume"},
		{"too loud", play(func(v map[string]any) { v[ParamLevel] = d(1.01) }), "volume"},
		{"no volume", play(func(v map[string]any) { delete(v, ParamLevel) }), "volume"},
		{"one more", play(func(v map[string]any) { v[ParamOnTime] = d(5) }), "a player's write with ON_TIME"},
		{"a stop with a sound file", play(func(v map[string]any) { v[ParamLevel] = d(0) }), "stop with more"},
		{"repetitions alone", map[string]any{ParamRepetitions: 3}, "volume"},
	} {
		err := Guard(Write{Values: c.v}, mp3)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want %q)", c.name, err, c.want)
		}
	}
	for _, v := range []map[string]any{
		play(func(map[string]any) {}),
		play(func(v map[string]any) { v[ParamDurationValue] = 600 }),
		{ParamLevel: d(0), ParamDurationUnit: 0, ParamDurationValue: 1},
	} {
		if err := Guard(Write{Values: v}, mp3); err != nil {
			t.Errorf("%v: %v", v, err)
		}
	}
	// a channel whose list has no "endless" lets every entry of it pass
	short := Channel{}
	for k, p := range mp3 {
		short[k] = p
	}
	r := short[ParamRepetitions]
	r.Values = r.Values[:15]
	short[ParamRepetitions] = r
	if err := Guard(Write{Values: play(func(map[string]any) {})}, short); err != nil {
		t.Errorf("without endless: %v", err)
	}
}
