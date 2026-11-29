package rpciface

import (
	"errors"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Engine is what the backend needs of the engine.
type Engine interface {
	Views() []engine.View
	Arm(key string, level model.Level, anyway bool, src engine.Source) error
	Disarm(key string, src engine.Source) error
	Silence(key string, src engine.Source) error
	Acknowledge(key string, src engine.Source) error
	Panic(key string, src engine.Source) error
}

// Client is the name the alarm log gives a command of the interface. The system's lite-rpc hands
// calls on without saying which of its clients made them, so every one of them is "lite-rpc".
const Client = "lite-rpc"

// EngineBackend serves the engine's areas. Every command is one of a lite-rpc client: what it
// may do is the machine's to decide, never this package's.
type EngineBackend struct {
	Engine Engine
}

var source = engine.Source{Kind: engine.SourceRPC, Name: Client}

// Areas lists the areas as they are now.
func (b EngineBackend) Areas() []Area {
	views := b.Engine.Views()
	out := make([]Area, 0, len(views))
	for _, v := range views {
		out = append(out, Area{Key: v.Key, Name: v.Name, View: v})
	}
	return out
}

// refusal turns the engine's refusals into the interface's faults: an area that is gone is an
// unknown device, what the source may not do or the area's state does not allow is "not
// supported" - with the engine's words, which for an arming name the sensors in the way.
func refusal(err error) error {
	if err == nil {
		return nil
	}
	var notReady *engine.NotReadyError
	switch {
	case errors.Is(err, engine.ErrUnknownArea):
		return &Refusal{Code: FaultUnknownDevice, Msg: err.Error()}
	case errors.As(err, &notReady), errors.Is(err, engine.ErrNotAllowed), errors.Is(err, engine.ErrAlreadyArmed):
		return &Refusal{Code: FaultNotSupported, Msg: err.Error()}
	}
	return err
}

// Arm arms the area, where its switch lets lite-rpc clients; never over sensors that are not in
// order.
func (b EngineBackend) Arm(key string, level model.Level) error {
	return refusal(b.Engine.Arm(key, level, false, source))
}

// Disarm, like Arm, Silence and Acknowledge, follows the area's switch for lite-rpc clients.
func (b EngineBackend) Disarm(key string) error { return refusal(b.Engine.Disarm(key, source)) }

// Silence stops the sound and the light of the running alarm.
func (b EngineBackend) Silence(key string) error { return refusal(b.Engine.Silence(key, source)) }

// Acknowledge clears the alarm memory.
func (b EngineBackend) Acknowledge(key string) error {
	return refusal(b.Engine.Acknowledge(key, source))
}

// Panic raises a panic alarm: the one command a client may always give.
func (b EngineBackend) Panic(key string) error { return refusal(b.Engine.Panic(key, source)) }
