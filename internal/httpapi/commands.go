package httpapi

import (
	"errors"
	"net/http"
	"sort"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// refuse answers an engine's refusal in the page's terms.
func refuse(w http.ResponseWriter, err error) {
	var notReady *engine.NotReadyError
	switch {
	case errors.As(err, &notReady):
		refusal(w, http.StatusConflict, "not-ready", err.Error(), map[string]any{"blockers": blockersJSON(notReady.Blockers), "bypass_refused": notReady.BypassRefused})
	case errors.Is(err, engine.ErrUnknownArea), errors.Is(err, engine.ErrUnknownOutput):
		addonkit.WriteError(w, http.StatusNotFound, "not-found", err.Error())
	case errors.Is(err, engine.ErrAlreadyArmed):
		addonkit.WriteError(w, http.StatusConflict, "already-armed", err.Error())
	case errors.Is(err, engine.ErrNotDisarmed):
		addonkit.WriteError(w, http.StatusConflict, "not-disarmed", err.Error())
	case errors.Is(err, engine.ErrLevel):
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", err.Error())
	case errors.Is(err, engine.ErrNotAllowed):
		addonkit.WriteError(w, http.StatusForbidden, "forbidden", err.Error())
	default:
		addonkit.WriteError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}

func ok(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]any{"ok": true}) }

// command is a command without more to say: disarm, silence, acknowledge.
func (s *server) command(do func(key string, src engine.Source) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := do(r.PathValue("key"), sourceOf(r)); err != nil {
			refuse(w, err)
			return
		}
		ok(w)
	}
}

func datapoints(list []engine.Blocker) []string {
	out := []string{}
	for _, b := range list {
		out = append(out, b.Datapoint)
	}
	sort.Strings(out)
	return out
}

func sameStrings(a, b []string) bool {
	a, b = append([]string{}, a...), append([]string{}, b...)
	sort.Strings(a)
	sort.Strings(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// arm arms an area. Sensors that block it refuse the arming and are named. With "anyway" the
// page says which sensors its dialog listed (expect): when other sensors block by now, the
// arming is refused again with the new list - nobody arms over a sensor the dialog did not show.
func (s *server) arm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Level  string   `json:"level"`
		Anyway bool     `json:"anyway"`
		Expect []string `json:"expect"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	key, level := r.PathValue("key"), model.Level(body.Level)
	if body.Anyway {
		if v, found := s.o.Engine.View(key); found {
			if now := v.Blockers[level]; !sameStrings(datapoints(now), body.Expect) {
				refuse(w, &engine.NotReadyError{Blockers: now})
				return
			}
		}
	}
	if err := s.o.Engine.Arm(key, level, body.Anyway, sourceOf(r)); err != nil {
		refuse(w, err)
		return
	}
	ok(w)
}

// test switches one output on for a few seconds (engine.TestTime); the engine refuses it unless
// the area is disarmed and no alarm is running, and writes it into the log.
func (s *server) test(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Channel string `json:"channel"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.o.Engine.Test(r.PathValue("key"), body.Channel, sourceOf(r)); err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "seconds": engine.TestTime.Seconds()})
}
