package device

import (
	"context"
	"fmt"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Problem is one thing about an area's file that the devices do not bear out.
type Problem struct {
	// Sensor, Output or Control names what it is about: a sensor's datapoint, an output's
	// channel or a control device's datapoint.
	Sensor  string
	Output  string
	Control string
	Err     string
}

func (p Problem) Error() string {
	if p.Output != "" {
		return "output " + p.Output + ": " + p.Err
	}
	if p.Control != "" {
		return "control device " + p.Control + ": " + p.Err
	}
	return "sensor " + p.Sensor + ": " + p.Err
}

// CheckOutput holds an output of an area's file to its channel's description, by planning
// every command the engine can give it: what is refused here would be refused when the alarm
// sounds. So a channel that cannot be switched on for a time is not taken as an output.
func CheckOutput(o *model.Output, ch Channel) error {
	probes := []engine.Command{{Op: engine.OpStop}}
	switch o.Type {
	case model.OutputSiren:
		probes = append(probes,
			engine.Command{Op: engine.OpSignal, Acoustic: true, Optical: true, For: model.MinAlarmDuration.Std()},
			engine.Command{Op: engine.OpSignal, Acoustic: true, For: model.MaxAlarmDuration.Std()},
			engine.Command{Op: engine.OpSignal, Optical: true, For: model.MaxLightDuration.Std()})
		if o.Confirm {
			for _, t := range Tones {
				probes = append(probes, engine.Command{Op: engine.OpConfirm, Tone: t, For: engine.ConfirmTime})
			}
		}
	case model.OutputLight:
		probes = append(probes, engine.Command{Op: engine.OpSignal, Optical: true, For: model.MaxLightDuration.Std()})
	case model.OutputSwitch, model.OutputPlayer:
		probes = append(probes, engine.Command{Op: engine.OpSignal, Acoustic: true, For: model.MaxAlarmDuration.Std()},
			engine.Command{Op: engine.OpSignal, Acoustic: true, For: time.Second})
	}
	for _, c := range probes {
		c.Channel = o.Channel
		w, err := Plan(o, c, c.For, ch)
		if err == nil && c.Op != engine.OpStop {
			err = Guard(w, ch)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// CheckTimeout bounds the questions one check asks the system.
const CheckTimeout = 20 * time.Second

// CheckArea holds an area's file to the devices the system has, before it is saved: every
// sensor's datapoint and values (CheckSensor), every output's channel (CheckOutput), every
// control device's datapoint (CheckControl), and that the system has the channels at all. The problems come in the file's order. err says the
// system could not be asked - then nothing is known, and the caller decides whether to save
// unchecked; what the file gets wrong is refused again when it matters: a sensor without a
// description stays unknown, and a write without a time limit never leaves (Guard).
func CheckArea(ctx context.Context, cat *Catalog, a *model.Area) ([]Problem, error) {
	var channels []string
	for i := range a.Sensors {
		if !a.Sensors[i].IsWebhook() {
			channels = append(channels, a.Sensors[i].Datapoint.Channel())
		}
	}
	for i := range a.Outputs {
		channels = append(channels, a.Outputs[i].Channel)
	}
	for i := range a.Controls {
		channels = append(channels, a.Controls[i].Datapoint.Channel())
	}
	ctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	found, _, err := cat.Describe(ctx, channels)
	if err != nil {
		return nil, err
	}
	var out []Problem
	const gone = "the system has no such channel"
	for i := range a.Sensors {
		s := &a.Sensors[i]
		// (a webhook is no channel of the system; the model holds it to its form)
		if s.IsWebhook() {
			continue
		}
		ch, ok := found[s.Datapoint.Channel()]
		if !ok {
			out = append(out, Problem{Sensor: s.Datapoint.String(), Err: gone})
		} else if err := CheckSensor(s, ch); err != nil {
			out = append(out, Problem{Sensor: s.Datapoint.String(), Err: err.Error()})
		}
	}
	for i := range a.Outputs {
		o := &a.Outputs[i]
		ch, ok := found[o.Channel]
		if !ok {
			out = append(out, Problem{Output: o.Channel, Err: gone})
		} else if err := CheckOutput(o, ch); err != nil {
			out = append(out, Problem{Output: o.Channel, Err: err.Error()})
		}
	}
	for i := range a.Controls {
		c := &a.Controls[i]
		ch, ok := found[c.Datapoint.Channel()]
		if !ok {
			out = append(out, Problem{Control: c.Datapoint.String(), Err: gone})
		} else if err := CheckControl(c, ch); err != nil {
			out = append(out, Problem{Control: c.Datapoint.String(), Err: err.Error()})
		}
	}
	return out, nil
}

// Problems joins problems into one error, nil for none.
func Problems(list []Problem) error {
	if len(list) == 0 {
		return nil
	}
	msg := list[0].Error()
	if len(list) > 1 {
		msg += fmt.Sprintf(" (and %d more)", len(list)-1)
	}
	return fmt.Errorf("%s", msg)
}
