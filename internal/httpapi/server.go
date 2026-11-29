// Package httpapi is the addon's own HTTP server: the page's files and its JSON API under one
// base path (/addons/alarm/), which the system's web server proxies to the loopback port. Every
// request carries the system's session, confirmed through the kit; what a session may do
// follows its level: reading shows the dashboard, operating arms and disarms, administering
// changes the areas. Writes carry the kit's CSRF header. The API is the page's own, not a
// contract for other software.
package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/docs"
	"github.com/openccu-lite/lite-addon-alarm/internal/device"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// Devices is the device layer as the save of an area uses it.
type Devices interface {
	// Check holds an area's file to the devices; err says the system could not be asked.
	Check(ctx context.Context, a *model.Area) ([]device.Problem, error)
	// SetAreas tells the layer the areas' files, before the engine gets them.
	SetAreas(areas []*model.Area)
}

// Describer answers the descriptions of channels (the device layer's catalogue).
type Describer interface {
	Describe(ctx context.Context, channels []string) (found map[string]device.Channel, unknown map[string]bool, err error)
}

// Files keeps the areas' files.
type Files interface {
	SaveArea(a *model.Area) (path string, changed bool, err error)
	DeleteArea(key string) (path string, err error)
}

// Lister is the slice of the system's client the device picker and the names use.
type Lister interface {
	Interfaces(ctx context.Context) ([]litesource.Interface, error)
	Devices(ctx context.Context, iface string) ([]litesource.DeviceDescription, error)
	Names(ctx context.Context) (*litesource.Names, error)
}

// BadFile is a file of the tree that is no area.
type BadFile struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Options configure the server.
type Options struct {
	// BasePath is where the page is served, /addons/alarm (no trailing slash).
	BasePath string
	// WWW is the directory with the built page.
	WWW string
	// Wrap is the session check; nil: none (development only - every request administers).
	Wrap    func(http.Handler) http.Handler
	Version string
	Started time.Time
	// Engine runs the areas; Areas are their files as the engine was started with them.
	Engine *engine.Engine
	Areas  []*model.Area
	// Bad are the files that were not taken at the start.
	Bad []BadFile
	// Devices, Catalog and Files are what a save goes through; Commit records a changed file
	// in the history (nil: no history).
	Devices Devices
	Catalog Describer
	Files   Files
	Commit  func(paths []string, author, message string)
	// Lister answers the system's devices and names (nil: none).
	Lister Lister
	// Now is the time (time.Now when nil).
	Now func() time.Time
	// HookPath is where the webhook sensors are called: "<HookPath><token>", outside BasePath
	// and outside the session check - a camera cannot log in, the token is its credential.
	// Empty: no webhooks are taken.
	HookPath string
	// Log takes what the service's log should say (nil: nothing).
	Log func(format string, args ...any)
	// Notify says whether the addon that sends messages (lite-addon-notify) is installed on
	// this system (nil: it is not); the page then says how the areas' datapoints become
	// messages there.
	Notify func() bool
}

// Routes lists every "METHOD /path" the API serves.
var Routes []string

// The rights of a session on the page.
const (
	RightsRead    = "read"
	RightsOperate = "operate"
	RightsAdmin   = "admin"
)

type server struct {
	o   Options
	hub *hub

	// cfg guards the areas' files: one save at a time
	cfg   sync.Mutex
	mu    sync.Mutex
	areas map[string]*model.Area

	names   nameCache
	logs    logCache
	hooks   hookLimit
	hookLog hookLog
}

// hub counts what happened: a page that has seen a number waits for the next.
type hub struct {
	mu  sync.Mutex
	rev int64
	ch  chan struct{}
}

func (h *hub) bump() {
	h.mu.Lock()
	h.rev++
	close(h.ch)
	h.ch = make(chan struct{})
	h.mu.Unlock()
}

func (h *hub) now() (int64, <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rev, h.ch
}

// wait answers the number once it is not seen any more, at the latest after d.
func (h *hub) wait(ctx context.Context, seen int64, d time.Duration) int64 {
	rev, ch := h.now()
	if rev != seen || d <= 0 {
		return rev
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ch:
	case <-t.C:
	case <-ctx.Done():
	}
	rev, _ = h.now()
	return rev
}

// MaxWait bounds how long a request for the overview waits for something to happen.
const MaxWait = 25 * time.Second

func (s *server) handle(mux *http.ServeMux, need, pattern string, h http.HandlerFunc) {
	Routes = append(Routes, pattern)
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !admits(need, rightsOf(r)) {
			addonkit.WriteError(w, http.StatusForbidden, "forbidden", "the level of this session does not allow it")
			return
		}
		h(w, r)
	})
}

// New builds the handler.
func New(o Options) http.Handler {
	h, _ := build(o)
	return h
}

func build(o Options) (http.Handler, *server) {
	o.BasePath = strings.TrimRight(o.BasePath, "/")
	if o.Now == nil {
		o.Now = time.Now
	}
	s := &server{o: o, hub: &hub{ch: make(chan struct{})}, areas: map[string]*model.Area{}}
	for _, a := range o.Areas {
		s.areas[a.Key] = a.Clone()
	}
	Routes = nil
	api := http.NewServeMux()
	s.handle(api, RightsRead, "GET /api/v1/health", s.health)
	if o.Engine != nil {
		o.Engine.Subscribe(func(string) { s.hub.bump() })
		s.handle(api, RightsRead, "GET /api/v1/overview", s.overview)
		s.handle(api, RightsRead, "GET /api/v1/log", s.log)
		s.handle(api, RightsOperate, "POST /api/v1/areas/{key}/arm", s.arm)
		s.handle(api, RightsOperate, "POST /api/v1/areas/{key}/disarm", s.command(func(key string, src engine.Source) error { return o.Engine.Disarm(key, src) }))
		s.handle(api, RightsOperate, "POST /api/v1/areas/{key}/silence", s.command(func(key string, src engine.Source) error { return o.Engine.Silence(key, src) }))
		s.handle(api, RightsOperate, "POST /api/v1/areas/{key}/acknowledge", s.command(func(key string, src engine.Source) error { return o.Engine.Acknowledge(key, src) }))
		s.handle(api, RightsAdmin, "POST /api/v1/areas/{key}/test", s.test)
		s.handle(api, RightsAdmin, "POST /api/v1/areas", s.createArea)
		s.handle(api, RightsAdmin, "PUT /api/v1/areas/{key}", s.updateArea)
		s.handle(api, RightsAdmin, "DELETE /api/v1/areas/{key}", s.deleteArea)
		s.handle(api, RightsAdmin, "GET /api/v1/devices", s.devices)
	}
	api.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		addonkit.WriteError(w, http.StatusNotFound, "not-found", r.URL.Path)
	})

	page := http.NewServeMux()
	page.Handle("/api/", addonkit.CSRF(api))
	page.HandleFunc("GET /docs/{lang}/{$}", s.guide)
	page.HandleFunc("GET /docs/screenshots/{lang}/{name}", s.picture)
	page.Handle("/", addonkit.AppFiles(o.WWW))

	var h http.Handler = http.StripPrefix(o.BasePath, page)
	if o.Wrap != nil {
		h = o.Wrap(h)
	}
	root := http.NewServeMux()
	root.Handle(o.BasePath+"/", guard(h))
	if o.HookPath != "" && o.Engine != nil {
		root.Handle(o.HookPath+"{token}", guard(http.HandlerFunc(s.hook)))
	}
	return root, s
}

// guard refuses a path that is not clean (a dot segment), before anything looks at it.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := r.URL.Path; path.Clean(p) != strings.TrimSuffix(p, "/") && path.Clean(p) != p {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// rightsOf answers what the request's session may do. A request without a session came through
// a server that checks none (development); a level the kit does not know reads only.
func rightsOf(r *http.Request) string {
	s := addonkit.FromRequest(r)
	if s == nil {
		return RightsAdmin
	}
	switch s.Level {
	case addonkit.LevelAdmin:
		return RightsAdmin
	case addonkit.LevelUser:
		return RightsOperate
	case addonkit.LevelGuest, addonkit.LevelUnknown:
	}
	return RightsRead
}

func admits(need, have string) bool {
	rank := map[string]int{RightsRead: 1, RightsOperate: 2, RightsAdmin: 3}
	return rank[have] >= rank[need]
}

// userOf names who a request comes from, for the log and the history.
func userOf(r *http.Request) string {
	if s := addonkit.FromRequest(r); s != nil {
		if s.User != "" {
			return s.User
		}
		if s.Token != "" {
			return s.Token
		}
	}
	return "page"
}

func sourceOf(r *http.Request) engine.Source {
	return engine.Source{Kind: engine.SourceUser, Name: userOf(r)}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// refusal is an answer that says no, with more than a code and a text.
func refusal(w http.ResponseWriter, status int, code, msg string, more map[string]any) {
	out := map[string]any{"error": code, "message": msg}
	for k, v := range more {
		out[k] = v
	}
	writeJSON(w, status, out)
}

// MaxBody bounds a request's body: an area's file is at most model.MaxFile.
const MaxBody = 1 << 20

func readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	if err == nil && len(data) > 0 {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "the request's body is not what this route takes: "+err.Error())
		return false
	}
	return true
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.o.Version, "started": s.o.Started.UTC().Format(time.RFC3339)})
}

// picture serves a picture of the guide.
func (s *server) picture(w http.ResponseWriter, r *http.Request) {
	b, err := docs.Picture(r.PathValue("lang"), r.PathValue("name"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=86400")
	_, _ = w.Write(b)
}

// guide serves the user guide of a language as a page; the page's ?-icons link its sections.
func (s *server) guide(w http.ResponseWriter, r *http.Request) {
	page, err := docs.HTML(r.PathValue("lang"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(page)
}

// config answers the areas' files, in the order of their keys' areas in the engine.
func (s *server) config(key string) *model.Area {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.areas[key]
}

// Overview is everything the page shows: one answer, asked again when something happened.
type Overview struct {
	// Rev counts what happened; the page asks with it and waits for the next.
	Rev int64 `json:"rev"`
	// Now is the daemon's time: the countdowns run against it, not against the browser's.
	Now     time.Time `json:"now"`
	Version string    `json:"version"`
	// Rights says what this session may do: read, operate or admin.
	Rights   string `json:"rights"`
	User     string `json:"user"`
	MaxAreas int    `json:"max_areas"`
	// HookPath is the path of the webhook sensors on this system; a sensor's token follows it.
	HookPath string `json:"hook_path"`
	// Notify: the addon that sends messages is installed.
	Notify   bool       `json:"notify"`
	Areas    []AreaView `json:"areas"`
	BadFiles []BadFile  `json:"bad_files"`
	// Log holds the newest entries of all areas, the newest first.
	Log []LogEntry `json:"log"`
}

// OverviewLog is how many log entries the overview carries.
const OverviewLog = 12

func (s *server) overview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rev, _ := s.hub.now()
	if seen, err := strconv.ParseInt(q.Get("rev"), 10, 64); err == nil && q.Get("rev") != "" {
		wait, _ := strconv.ParseFloat(q.Get("wait"), 64)
		d := time.Duration(wait * float64(time.Second))
		if d > MaxWait {
			d = MaxWait
		}
		rev = s.hub.wait(r.Context(), seen, d)
	}
	out := Overview{Rev: rev, Now: s.o.Now().UTC(), Version: s.o.Version, Rights: rightsOf(r), User: userOf(r),
		MaxAreas: model.MaxAreas, HookPath: s.o.HookPath, Areas: []AreaView{}, BadFiles: append([]BadFile{}, s.o.Bad...)}
	if s.o.Notify != nil {
		out.Notify = s.o.Notify()
	}
	names := s.names.get(r.Context(), s.o.Lister, s.o.Now())
	for _, v := range s.o.Engine.Views() {
		if cfg := s.config(v.Key); cfg != nil {
			out.Areas = append(out.Areas, areaView(v, cfg, names, out.Rights == RightsAdmin))
		}
	}
	out.Log = s.logs.newest(rev, func() []LogEntry { return s.entries("", OverviewLog) })
	writeJSON(w, http.StatusOK, out)
}

// entries answers the newest entries of one area's log, or of all, the newest first.
func (s *server) entries(area string, limit int) []LogEntry {
	out := []LogEntry{}
	for _, v := range s.o.Engine.Views() {
		if area != "" && v.Key != area {
			continue
		}
		list, err := s.o.Engine.Log(v.Key, limit)
		if err != nil {
			continue
		}
		for _, e := range list {
			out = append(out, LogEntry{Area: v.Key, AreaName: v.Name, Entry: e})
		}
	}
	newestFirst(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// logCache keeps the overview's log entries for the number they were read at: every page that
// asks after the same event gets them without the files being read again.
type logCache struct {
	mu   sync.Mutex
	rev  int64
	have bool
	list []LogEntry
}

func (c *logCache) newest(rev int64, read func() []LogEntry) []LogEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.have || c.rev != rev {
		c.list, c.rev, c.have = read(), rev, true
	}
	return c.list
}

// MaxLog is how many entries of the log one answer carries at most.
const MaxLog = 4000

func (s *server) log(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := MaxLog
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n < MaxLog {
		limit = n
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": s.entries(q.Get("area"), limit)})
}

// nameCache keeps the system's names for a minute: the overview is asked often, the names
// change rarely, and a system that does not answer is not asked on every request.
type nameCache struct {
	mu    sync.Mutex
	names *litesource.Names
	read  time.Time
	asked bool
}

// NamesAge is how long the system's names are kept.
const NamesAge = time.Minute

func (c *nameCache) get(ctx context.Context, l Lister, now time.Time) func(channel string) string {
	if l == nil {
		return func(string) string { return "" }
	}
	c.mu.Lock()
	if !c.asked || now.Sub(c.read) >= NamesAge || now.Before(c.read) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		names, err := l.Names(ctx)
		cancel()
		c.asked, c.read = true, now
		if err == nil {
			c.names = names
		}
	}
	names := c.names
	c.mu.Unlock()
	return func(channel string) string {
		iface, address, _ := strings.Cut(channel, "/")
		if n := names.Name(iface, address); n != "" {
			return n
		}
		return names.Name(iface, model.DeviceOf(address))
	}
}
