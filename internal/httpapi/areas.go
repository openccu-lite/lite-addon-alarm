package httpapi

import (
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// ProblemJSON is one thing about an area's file the devices do not bear out: at a sensor (its
// datapoint), at an output (its channel) or at a control device (its datapoint).
type ProblemJSON struct {
	Sensor  string `json:"sensor,omitempty"`
	Output  string `json:"output,omitempty"`
	Control string `json:"control,omitempty"`
	Error   string `json:"error"`
}

func (s *server) all(with *model.Area, without string) []*model.Area {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*model.Area
	for k, a := range s.areas {
		if k != without && (with == nil || k != with.Key) {
			out = append(out, a)
		}
	}
	if with != nil {
		out = append(out, with)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// changed answers what of an area's file the devices have not been asked about: the sensors,
// outputs and control devices that are new or differ from the file that is kept (a name alone is no difference).
// What stood in the file before was checked when it came in; a device that left the system
// since shows on the page as unknown or failed, and must not keep a delay from being changed.
func changed(old, a *model.Area) *model.Area {
	probe := a.Clone()
	probe.Sensors, probe.Outputs, probe.Controls = nil, nil, nil
	for i := range a.Controls {
		n := a.Controls[i]
		if old != nil && old.Control(n.Datapoint.String()) != nil {
			// (what a press does is not the devices' to say)
			continue
		}
		probe.Controls = append(probe.Controls, n)
	}
	for i := range a.Sensors {
		n := a.Sensors[i]
		if old != nil {
			if o := old.Sensor(n.Datapoint.String()); o != nil {
				x, y := *o, n
				x.Name, y.Name = "", ""
				if reflect.DeepEqual(x, y) {
					continue
				}
			}
		}
		probe.Sensors = append(probe.Sensors, n)
	}
	for i := range a.Outputs {
		n := a.Outputs[i]
		if old != nil {
			if o := old.Output(n.Channel); o != nil {
				x, y := *o, n
				x.Name, y.Name = "", ""
				if reflect.DeepEqual(x, y) {
					continue
				}
			}
		}
		probe.Outputs = append(probe.Outputs, n)
	}
	return probe
}

// save is the one way an area's file changes: the model's rules, the set of all areas, the
// devices (what is new in the file), the file, the device layer, the engine - in this order,
// so the outputs know an output's type before the engine commands it and nothing runs that is
// not kept.
func (s *server) save(w http.ResponseWriter, r *http.Request, key string, body *AreaJSON, create bool) {
	a, err := body.toArea(key)
	if err == nil {
		err = a.Check()
	}
	if err != nil {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	old := s.config(key)
	if (old != nil) == create {
		if create {
			addonkit.WriteError(w, http.StatusConflict, "conflict", "an area with this key exists")
		} else {
			addonkit.WriteError(w, http.StatusNotFound, "not-found", engine.ErrUnknownArea.Error())
		}
		return
	}
	set := s.all(a, "")
	for _, o := range set {
		if o.Key != a.Key && strings.EqualFold(o.Name, a.Name) {
			addonkit.WriteError(w, http.StatusConflict, "name-taken", fmt.Sprintf("an area named %q exists", o.Name))
			return
		}
	}
	if err := model.CheckSet(set); err != nil {
		addonkit.WriteError(w, http.StatusConflict, "conflict", err.Error())
		return
	}
	if probe := changed(old, a); len(probe.Sensors)+len(probe.Outputs)+len(probe.Controls) > 0 {
		problems, err := s.o.Devices.Check(r.Context(), probe)
		if err != nil {
			addonkit.WriteError(w, http.StatusServiceUnavailable, "system-unreachable", err.Error())
			return
		}
		if len(problems) > 0 {
			list := []ProblemJSON{}
			for _, p := range problems {
				list = append(list, ProblemJSON{Sensor: p.Sensor, Output: p.Output, Control: p.Control, Error: p.Err})
			}
			refusal(w, http.StatusUnprocessableEntity, "problems", problems[0].Error(), map[string]any{"problems": list})
			return
		}
	}
	path, fileChanged, err := s.o.Files.SaveArea(a)
	if err != nil {
		addonkit.WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	s.o.Devices.SetAreas(set)
	if err := s.o.Engine.Put(a, sourceOf(r)); err != nil {
		addonkit.WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	s.mu.Lock()
	s.areas[key] = a
	s.mu.Unlock()
	if fileChanged && s.o.Commit != nil {
		verb := "Changed"
		if create {
			verb = "Created"
		}
		s.o.Commit([]string{path}, userOf(r), fmt.Sprintf("%s the area %s", verb, a.Name))
	}
	s.hub.bump()
	writeJSON(w, http.StatusOK, map[string]any{"area": areaJSON(a)})
}

// freeKey makes a key of a name that no area has yet.
func (s *server) freeKey(name string) string {
	base := model.Slug(name)
	key := base
	for n := 2; s.config(key) != nil; n++ {
		suffix := fmt.Sprintf("-%d", n)
		key = strings.TrimRight(base[:min(len(base), 48-len(suffix))], "-") + suffix
	}
	return key
}

type areaBody struct {
	Area AreaJSON `json:"area"`
}

func (s *server) createArea(w http.ResponseWriter, r *http.Request) {
	var body areaBody
	if !readJSON(w, r, &body) {
		return
	}
	s.cfg.Lock()
	defer s.cfg.Unlock()
	s.save(w, r, s.freeKey(body.Area.Name), &body.Area, true)
}

func (s *server) updateArea(w http.ResponseWriter, r *http.Request) {
	var body areaBody
	if !readJSON(w, r, &body) {
		return
	}
	s.cfg.Lock()
	defer s.cfg.Unlock()
	s.save(w, r, r.PathValue("key"), &body.Area, false)
}

// deleteArea takes an area away: only while it is disarmed and no alarm sounds. Its outputs get
// the stop, its state goes, its log stays on the system.
func (s *server) deleteArea(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	s.cfg.Lock()
	defer s.cfg.Unlock()
	old := s.config(key)
	v, found := s.o.Engine.View(key)
	if old == nil || !found {
		addonkit.WriteError(w, http.StatusNotFound, "not-found", engine.ErrUnknownArea.Error())
		return
	}
	if v.Status != engine.StatusDisarmed {
		addonkit.WriteError(w, http.StatusConflict, "not-disarmed", "an area is removed only while it is disarmed")
		return
	}
	s.o.Devices.SetAreas(s.all(nil, key))
	if err := s.o.Engine.Remove(key); err != nil {
		addonkit.WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	s.mu.Lock()
	delete(s.areas, key)
	s.mu.Unlock()
	path, err := s.o.Files.DeleteArea(key)
	if err != nil {
		addonkit.WriteError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if s.o.Commit != nil {
		s.o.Commit([]string{path}, userOf(r), fmt.Sprintf("Removed the area %s", old.Name))
	}
	s.hub.bump()
	ok(w)
}
