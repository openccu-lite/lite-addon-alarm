package device

import (
	"context"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Client is the system's client as the device layer uses it: openccu-lite's lite-rpc - the
// calls to the interface processes, the paramset descriptions, the state store and the event
// stream - with the addon's own token (the scope rpc:operate).
type Client interface {
	Source
	Describer
}

// Engine is the engine's side of the device layer.
type Engine interface {
	Sink
	Results
}

// Layer is the device layer as the daemon uses it: the engine's outputs, and the reader that
// feeds the engine.
type Layer struct {
	Catalog *Catalog
	Outputs *Outputs
	Reader  *Reader
	// Usage tells the interface process which keys the areas use (reportValueUsage).
	Usage *Usage
}

// New makes a device layer on a client of the system. It does nothing until Run; commands the
// engine gives before that wait.
func New(clk clock.Clock, lite Client, logf func(format string, args ...any)) *Layer {
	cat := &Catalog{Lite: lite, Clock: clk}
	out := &Outputs{Clock: clk, Lite: lite, Catalog: cat, Log: logf}
	return &Layer{Catalog: cat, Outputs: out, Reader: &Reader{Lite: lite, Catalog: cat, Outputs: out, Log: logf},
		Usage: &Usage{Lite: lite, Clock: clk, Log: logf}}
}

// Send is the engine's Outputs.
func (l *Layer) Send(cmd engine.Command) { l.Outputs.Send(cmd) }

// SetAreas tells the layer the areas' files: which sensors and devices to read, and what each
// output is. Call it before the engine gets the same files - at the start, and before every
// change of a file.
func (l *Layer) SetAreas(areas []*model.Area) {
	l.Outputs.SetAreas(areas)
	l.Reader.SetAreas(areas)
	l.Usage.SetAreas(areas)
}

// Check holds an area's file to the devices before it is saved (CheckArea).
func (l *Layer) Check(ctx context.Context, a *model.Area) ([]Problem, error) {
	return CheckArea(ctx, l.Catalog, a)
}

// Run feeds the engine and reports the outputs' results to it until ctx ends.
func (l *Layer) Run(ctx context.Context, eng Engine) {
	l.Outputs.Attach(eng)
	l.Reader.Sink = eng
	used := make(chan struct{})
	go func() {
		l.Usage.Run(ctx)
		close(used)
	}()
	l.Reader.Run(ctx)
	l.Outputs.Close()
	<-used
}
