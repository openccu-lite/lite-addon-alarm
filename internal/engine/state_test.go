package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func fullState() *State {
	return &State{
		Mode: ModeEntryDelay, Level: model.LevelFull, Deadline: t0.Add(30 * time.Second), EntrySensor: "A/b:1/C",
		Bypassed: []string{"A/b:2/C"}, Waiting: []string{"A/b:3/C", "A/b:4/C"}, Tripped: []string{"A/b:1/C", "A/b|tamper"},
		Sounded: map[model.AlarmKind]int{model.AlarmHazard: 1, model.AlarmIntrusion: 3},
		Episode: &Episode{Kinds: []EpisodeKind{{Kind: model.AlarmHazard}, {Kind: model.AlarmPanic, Silent: true}}, Sounding: true, Lit: true,
			SoundUntil: t0.Add(3 * time.Minute), LightUntil: t0.Add(time.Hour)},
		Memory: &Memory{First: Activation{Kind: model.AlarmHazard, Sensor: "Rauchmelder", Datapoint: "A/b:5/C", At: t0},
			More: []Activation{{Kind: model.AlarmPanic, Sensor: "panic (user:admin)", At: t0, Silent: true}}, Dropped: 2},
		Seq: 42,
	}
}

func TestStateRoundTrip(t *testing.T) {
	for _, s := range []*State{{}, fullState(), {Mode: ModeArmed, Level: model.LevelPerimeter}, {Mode: ModeExitDelay, Level: model.LevelFull, Deadline: t0}} {
		data := EncodeState(s)
		got, err := DecodeState(data)
		if err != nil {
			t.Fatalf("%s: %v", data, err)
		}
		if again := EncodeState(got); !bytes.Equal(data, again) {
			t.Fatalf("the round trip differs:\n%s\n%s", data, again)
		}
		if !ValidState(data) {
			t.Fatal("a state file is not one")
		}
		// a clone is its own
		c := s.clone()
		if !bytes.Equal(EncodeState(&c), data) {
			t.Fatal("the clone differs")
		}
	}
	c := fullState()
	d := c.clone()
	d.Bypassed[0], d.Waiting[0], d.Tripped[0] = "x", "x", "x"
	d.Sounded[model.AlarmHazard] = 9
	d.Episode.Kinds[0].Silent = true
	d.Memory.More[0].Sensor = "x"
	if !bytes.Equal(EncodeState(c), EncodeState(fullState())) {
		t.Fatal("the clone shares with the state")
	}
	if !strings.HasPrefix(string(EncodeState(&State{})), "alarm-state 1 sha256:") {
		t.Fatal("the header")
	}
}

// file makes a state file of a JSON body, with the right checksum.
func file(body string) []byte {
	sum := sha256.Sum256([]byte(body))
	return []byte(stateMagic + hex.EncodeToString(sum[:]) + "\n" + body + "\n")
}

func TestStateRefusals(t *testing.T) {
	good := EncodeState(fullState())
	flipped := append([]byte(nil), good...)
	flipped[len(flipped)-5] ^= 1
	for want, data := range map[string][]byte{
		"not a state file":                  []byte("hello"),
		"not a state file ":                 []byte("alarm-state 2 sha256:00\n{}\n"),
		"not a state file  ":                []byte("alarm-state 1 sha256:00"),
		"checksum does not hold":            flipped,
		"checksum does not hold ":           good[:len(good)-10],
		"too large":                         make([]byte, maxStateFile+1),
		"unknown field":                     file(`{"mode":"disarmed","seq":0,"colour":1}`),
		"unknown mode":                      file(`{"mode":"asleep","seq":0}`),
		"unexpected EOF":                    file(`{"mode":`),
		"a disarmed area with a level":      file(`{"mode":"disarmed","level":"full","seq":0}`),
		"a delay without its deadline":      file(`{"mode":"exit_delay","level":"full","seq":0}`),
		`an armed area with the level ""`:   file(`{"mode":"armed","seq":0}`),
		"an armed area with a deadline":     file(`{"mode":"armed","level":"full","deadline":"2026-11-28T12:00:00Z","seq":0}`),
		"an entry sensor without":           file(`{"mode":"armed","level":"full","entry_sensor":"A/b:1/C","seq":0}`),
		"too long or not sorted":            file(`{"mode":"armed","level":"full","bypassed":["A/b:2/C","A/b:1/C"],"seq":0}`),
		"is not a datapoint":                file(`{"mode":"armed","level":"full","waiting":["x"],"seq":0}`),
		"a sensor is listed twice":          file(`{"mode":"armed","level":"full","waiting":["A/b:1/C","A/b:1/C"],"seq":0}`),
		"counted activations is too long":   file(`{"mode":"disarmed","tripped":["b","a"],"seq":0}`),
		"counted activations holds":         file(`{"mode":"disarmed","tripped":["a","a"],"seq":0}`),
		"counted activations holds ":        file(`{"mode":"disarmed","tripped":[""],"seq":0}`),
		"a count of alarms":                 file(`{"mode":"disarmed","sounded":{"fire":1},"seq":0}`),
		"a count of alarms ":                file(`{"mode":"disarmed","sounded":{"hazard":11},"seq":0}`),
		"an alarm without a kind":           file(`{"mode":"disarmed","episode":{"kinds":[],"sound_until":"2026-11-28T12:00:00Z","light_until":"2026-11-28T12:00:00Z","sounding":true},"seq":0}`),
		`an alarm with the kind "fire"`:     file(`{"mode":"disarmed","episode":{"kinds":[{"kind":"fire"}],"sound_until":"2026-11-28T12:00:00Z","light_until":"2026-11-28T12:00:00Z","sounding":true},"seq":0}`),
		`an alarm with the kind "hazard"`:   file(`{"mode":"disarmed","episode":{"kinds":[{"kind":"hazard"},{"kind":"hazard"}],"sound_until":"2026-11-28T12:00:00Z","light_until":"2026-11-28T12:00:00Z","sounding":true},"seq":0}`),
		"an alarm without its deadlines":    file(`{"mode":"disarmed","episode":{"kinds":[{"kind":"hazard"}],"sound_until":"0001-01-01T00:00:00Z","light_until":"2026-11-28T12:00:00Z","sounding":true},"seq":0}`),
		"neither on nor silenced, or both":  file(`{"mode":"disarmed","episode":{"kinds":[{"kind":"hazard"}],"sound_until":"2026-11-28T12:00:00Z","light_until":"2026-11-28T12:00:00Z"},"seq":0}`),
		"neither on nor silenced, or both ": file(`{"mode":"disarmed","episode":{"kinds":[{"kind":"hazard"}],"sound_until":"2026-11-28T12:00:00Z","light_until":"2026-11-28T12:00:00Z","lit":true,"silenced":true},"seq":0}`),
		"an alarm without its memory":       file(`{"mode":"disarmed","episode":{"kinds":[{"kind":"hazard"}],"sound_until":"2026-11-28T12:00:00Z","light_until":"2026-11-28T12:00:00Z","sounding":true},"seq":0}`),
		`unknown alarm kind "fire"`:         file(`{"mode":"disarmed","memory":{"first":{"kind":"fire","sensor":"x","at":"2026-11-28T12:00:00Z"}},"seq":0}`),
		"a text is not one":                 file(`{"mode":"disarmed","memory":{"first":{"kind":"hazard","sensor":"` + strings.Repeat("x", 600) + `","at":"2026-11-28T12:00:00Z"}},"seq":0}`),
		"a text is not one ":                file(`{"mode":"disarmed","memory":{"first":{"kind":"hazard","sensor":"x","datapoint":"` + strings.Repeat("x", 600) + `","at":"2026-11-28T12:00:00Z"}},"seq":0}`),
		"a text is not one  ":               file(`{"mode":"entry_delay","level":"full","deadline":"2026-11-28T12:00:00Z","entry_sensor":"` + strings.Repeat("x", 600) + `","seq":0}`),
		"the alarm memory is too long":      file(`{"mode":"disarmed","memory":{"first":{"kind":"hazard","sensor":"x","at":"2026-11-28T12:00:00Z"},"dropped":-1},"seq":0}`),
		`unknown alarm kind ""`:             file(`{"mode":"disarmed","memory":{"first":{"kind":"hazard","sensor":"x","at":"2026-11-28T12:00:00Z"},"more":[{}]},"seq":0}`),
		"not armed at full protection":      file(`{"mode":"armed","level":"perimeter","pre":{"from":"2026-11-28T12:00:00Z"},"seq":0}`),
		"not armed at full protection ":     file(`{"mode":"exit_delay","level":"full","deadline":"2026-11-28T12:00:00Z","pre":{"from":"2026-11-28T12:00:00Z"},"seq":0}`),
		"not armed at full protection  ":    file(`{"mode":"disarmed","pre":{"from":"2026-11-28T12:00:00Z"},"seq":0}`),
		"a pre-alarm without its times":     file(`{"mode":"armed","level":"full","pre":{},"seq":0}`),
		"a pre-alarm without its times ":    file(`{"mode":"armed","level":"full","pre":{"from":"2026-11-28T12:00:00Z","running":true},"seq":0}`),
		"a pre-alarm's state holds":         file(`{"mode":"armed","level":"full","pre":{"from":"2026-11-28T12:00:00Z","sensor":"` + strings.Repeat("x", 600) + `"},"seq":0}`),
		"a pre-alarm's state holds ":        file(`{"mode":"armed","level":"full","pre":{"from":"2026-11-28T12:00:00Z","datapoint":"` + strings.Repeat("x", 600) + `"},"seq":0}`),
		"is not a datapoint ":               file(`{"mode":"entry_delay","level":"full","deadline":"2026-11-28T12:00:00Z","pre":{"from":"2026-11-28T12:00:00Z","seen":{"x":{}}},"seq":0}`),
	} {
		_, err := DecodeState(data)
		if err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("want %q, got %v", want, err)
		}
		if ValidState(data) {
			t.Errorf("%q: valid", want)
		}
	}
}

// The names the log, the interface and the documents use.
func TestNames(t *testing.T) {
	for got, want := range map[string]string{
		ModeDisarmed.String(): "disarmed", ModeExitDelay.String(): "exit_delay", ModeArmed.String(): "armed", ModeEntryDelay.String(): "entry_delay", Mode(9).String(): "mode(9)",
		StatusDisarmed.String(): "DISARMED", StatusArming.String(): "ARMING", StatusArmedPerimeter.String(): "ARMED_PERIMETER", StatusArmedFull.String(): "ARMED_FULL",
		StatusEntryDelay.String(): "ENTRY_DELAY", StatusTriggered.String(): "TRIGGERED", Status(9).String(): "status(9)",
		SourceNone.String(): "none", SourceUser.String(): "user", SourceDevice.String(): "device", SourceRPC.String(): "rpc", SourceKind(9).String(): "source(9)",
		Source{Kind: SourceUser}.String(): "user", Source{Kind: SourceRPC, Name: "ha"}.String(): "rpc:ha",
		CondTamper.String(): "tamper", CondUnreachable.String(): "unreachable", CondLowBattery.String(): "low_battery", Condition(9).String(): "condition(9)",
		OpSignal.String(): "signal", OpStop.String(): "stop", OpConfirm.String(): "confirm", Op(9).String(): "op(9)",
		ToneNone.String(): "none", ToneDisarmed.String(): "disarmed", ToneArmedPerimeter.String(): "armed_perimeter", ToneArmedFull.String(): "armed_full",
		ToneExitDelayPerimeter.String(): "exit_delay_perimeter", ToneExitDelayFull.String(): "exit_delay_full", ToneEntryDelay.String(): "entry_delay", Tone(9).String(): "tone(9)",
		EventKind(99).String():                         "event(99)",
		Command{Channel: "A/b:1", Op: Op(9)}.String():  "A/b:1 op(9)",
		Command{Channel: "A/b:1", Op: OpStop}.String(): "A/b:1 stop",
		ErrNotAllowed.Error():                          "not allowed for this source",
		(&NotReadyError{Blockers: []Blocker{{Label: "T", Reason: ReasonOpen}}, BypassRefused: true}).Error(): "not ready: T (open); this source may not arm anyway",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	names := map[string]bool{}
	for _, k := range EventKinds {
		if s := k.String(); strings.HasPrefix(s, "event(") || names[s] {
			t.Errorf("event kind %d: %s", k, s)
		} else {
			names[s] = true
		}
	}
	var m Mode
	if err := m.UnmarshalText([]byte("armed")); err != nil || m != ModeArmed {
		t.Fatal(err)
	}
	if _, err := Mode(9).MarshalText(); err == nil {
		t.Fatal("a mode that is none was written")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a state with a mode that is none was written")
		}
	}()
	EncodeState(&State{Mode: Mode(9)})
}

// FuzzDecodeState gives the state file's reader anything: it must never panic, and whatever it
// takes is a state the machine can be in - it is written the same again, and a machine started
// with it resumes, keeps the output rules and ends everything by itself.
func FuzzDecodeState(f *testing.F) {
	f.Add(EncodeState(&State{}))
	f.Add(EncodeState(fullState()))
	f.Add([]byte("alarm-state 1 sha256:00\n{}\n"))
	f.Add(file(`{"mode":"entry_delay","level":"perimeter","deadline":"9999-12-31T23:59:59Z","seq":18446744073709551615}`))
	f.Add(file(`{"mode":"disarmed","episode":{"kinds":[{"kind":"hazard"}],"sound_until":"9999-01-01T00:00:00Z","light_until":"0002-01-01T00:00:00Z","sounding":true},"memory":{"first":{"kind":"hazard","sensor":"x","at":"2026-11-28T12:00:00Z"}},"seq":1}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := DecodeState(data)
		if err != nil {
			return
		}
		again, err := DecodeState(EncodeState(s))
		if err != nil {
			t.Fatalf("a state that was read is refused when written: %v", err)
		}
		if a, b := EncodeState(s), EncodeState(again); !bytes.Equal(a, b) {
			t.Fatalf("the writer is not stable:\n%s\n%s", a, b)
		}
		cfg := model.NewArea("k", "K")
		cfg.Sensors = []model.Sensor{{Datapoint: model.Ref{Interface: "A", Address: "b:1", Param: "C"}, Kind: model.KindDoor, Levels: []model.Level{model.LevelFull}, EntryDelay: true}}
		cfg.Outputs = []model.Output{{Channel: "A/c:1", Type: model.OutputSiren, On: []model.AlarmKind{model.AlarmIntrusion, model.AlarmHazard, model.AlarmPanic, model.AlarmTamper}, Confirm: true}}
		m := newMachine(cfg, *s)
		now := t0
		for i := 0; i < 8; i++ {
			ev := Event{Kind: EvTick}
			if i == 0 {
				ev.Kind = EvResume
			}
			res := m.apply(ev, now)
			for _, c := range res.cmds {
				if c.Op != OpStop && (c.For <= 0 || c.For > cfg.LightDuration.Std() || (c.Acoustic && c.For > cfg.AlarmDuration.Std())) {
					t.Fatalf("%s from a state that was read", c)
				}
			}
			if b, err := json.Marshal(&m.st); err != nil || m.st.check() != nil {
				t.Fatalf("the machine left the states it can be in: %s %v %v", b, err, m.st.check())
			}
			next := m.next()
			if next.IsZero() {
				break
			}
			if next.Sub(now) > cfg.LightDuration.Std() {
				t.Fatalf("a deadline %s away", next.Sub(now))
			}
			if next.After(now) {
				now = next
			}
		}
		if !m.next().IsZero() || m.st.Mode == ModeExitDelay || m.st.Mode == ModeEntryDelay || len(m.desired()) != 0 {
			t.Fatalf("it does not end by itself: %+v", m.st)
		}
	})
}
