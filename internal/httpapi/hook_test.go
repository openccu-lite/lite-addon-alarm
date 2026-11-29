package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// lines collects what the server says in the service's log.
type lines struct {
	mu   sync.Mutex
	said []string
}

func (l *lines) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.said = append(l.said, fmt.Sprintf(format, args...))
}

func (l *lines) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.said
	l.said = nil
	return out
}

// call is a camera's call of a webhook: from the remote address, with the header lighttpd
// would add (none for "").
func (r *rig) call(method, token, remote, forwarded string) *httptest.ResponseRecorder {
	r.t.Helper()
	req := httptest.NewRequest(method, "/hooks/alarm/"+token, strings.NewReader(`{"type":"person"}`))
	req.RemoteAddr = remote
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	return rec
}

func hookRig(t *testing.T, allow ...string) (*rig, *lines) {
	t.Helper()
	a := harness.House()
	a.Sensor(harness.Camera).Allow = allow
	l := &lines{}
	r := newRig(t, func(o *Options) { o.HookPath = "/hooks/alarm/"; o.Log = l.logf }, a)
	return r, l
}

// lastCall is when the engine last took a call of the camera.
func (r *rig) lastCall() time.Time {
	for _, s := range r.w.View(haus).Sensors {
		if s.Datapoint == harness.Camera {
			return s.LastActive
		}
	}
	r.t.Fatal("no camera")
	return time.Time{}
}

func TestHook(t *testing.T) {
	r, l := hookRig(t)
	// a call of the right token reaches the engine, whatever method and body a camera sends
	for _, m := range []string{"GET", "POST", "PUT"} {
		r.w.Advance(2 * time.Second)
		if rec := r.call(m, harness.CameraToken, "127.0.0.1:4711", "192.0.2.7"); rec.Code != 200 {
			t.Fatalf("%s: %d %s", m, rec.Code, rec.Body)
		}
		if !r.lastCall().Equal(r.w.Clock.Now()) {
			t.Fatalf("%s: the engine did not take the call", m)
		}
	}
	if got := l.take(); len(got) != 1 || !strings.Contains(got[0], "Kamera Einfahrt") || !strings.Contains(got[0], "called from 192.0.2.7") {
		t.Fatalf("log: %q", got)
	}
	// other methods are refused
	rec := r.call("DELETE", harness.CameraToken, "127.0.0.1:4711", "")
	if rec.Code != 405 || rec.Header().Get("Allow") != "GET, POST, PUT" {
		t.Fatalf("DELETE: %d %q", rec.Code, rec.Header().Get("Allow"))
	}
	// a token that is none, or a part of one, is not found; and the log says it once a minute
	for _, tok := range []string{"x", harness.CameraToken[:40], harness.CameraToken + "x", strings.ToUpper(harness.CameraToken)} {
		if rec := r.call("GET", tok, "127.0.0.1:4711", "192.0.2.9"); rec.Code != 404 {
			t.Fatalf("%q: %d", tok, rec.Code)
		}
	}
	if got := l.take(); len(got) != 1 || !strings.Contains(got[0], "a token that is none, from 192.0.2.9") {
		t.Fatalf("log: %q", got)
	}
	r.w.Advance(time.Minute)
	r.call("GET", "x", "127.0.0.1:4711", "192.0.2.9")
	if got := l.take(); len(got) != 1 || !strings.Contains(got[0], "(and 3 more times since the last line)") {
		t.Fatalf("log: %q", got)
	}
	// a path that is not clean is not taken (the router sends it to its clean form, which is no webhook)
	if rec := r.call("GET", "../"+harness.CameraToken, "127.0.0.1:4711", ""); rec.Code == 200 {
		t.Fatalf("dot segment: %d", rec.Code)
	}
}

func TestHookRateLimit(t *testing.T) {
	r, _ := hookRig(t)
	r.w.Advance(time.Second)
	first := r.w.Clock.Now()
	r.call("GET", harness.CameraToken, "127.0.0.1:1", "")
	r.w.Advance(500 * time.Millisecond)
	// a camera that calls again at once is answered, and not passed on before a second is over
	if rec := r.call("GET", harness.CameraToken, "127.0.0.1:1", ""); rec.Code != 200 || !r.lastCall().Equal(first) {
		t.Fatalf("passed on within the second: %d %v", rec.Code, r.lastCall())
	}
	r.w.Advance(500 * time.Millisecond)
	r.call("GET", harness.CameraToken, "127.0.0.1:1", "")
	if !r.lastCall().Equal(r.w.Clock.Now()) {
		t.Fatal("not passed on after a second")
	}
	// a clock set back does not hold the camera off
	l := &hookLimit{}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	if !l.pass("a", now) || l.pass("a", now) || !l.pass("a", now.Add(-time.Hour)) || !l.pass("b", now) {
		t.Fatal("hookLimit")
	}
}

func TestHookAllowlist(t *testing.T) {
	r, l := hookRig(t, "192.0.2.0/24", "2001:db8::7")
	for _, c := range []struct {
		remote, forwarded string
		want              int
	}{
		{"127.0.0.1:1", "192.0.2.50", 200},
		{"127.0.0.1:1", "2001:db8::7", 200},
		{"127.0.0.1:1", "::ffff:192.0.2.51", 200},
		{"[::1]:1", "192.0.2.52", 200},
		// lighttpd adds the caller last: what the caller wrote in front of it does not count
		{"127.0.0.1:1", "192.0.2.53, 198.51.100.1", 403},
		{"127.0.0.1:1", "198.51.100.1, 192.0.2.53", 200},
		{"127.0.0.1:1", "198.51.100.1", 403},
		{"127.0.0.1:1", "2001:db8::8", 403},
		// the header counts only from the loopback: a caller on the network cannot write it
		{"198.51.100.1:1", "192.0.2.50", 403},
		{"192.0.2.60:1", "198.51.100.1", 200},
		// a process on the system itself is the loopback, which the list does not hold
		{"127.0.0.1:1", "", 403},
		// an address that cannot be read is no address on the list
		{"127.0.0.1:1", "somebody", 403},
		{"not an address", "", 403},
		{"localhost:1", "", 403},
	} {
		r.w.Advance(2 * time.Second)
		if rec := r.call("POST", harness.CameraToken, c.remote, c.forwarded); rec.Code != c.want {
			t.Errorf("%s %q: %d, want %d", c.remote, c.forwarded, rec.Code, c.want)
		}
	}
	said := strings.Join(l.take(), "\n")
	for _, want := range []string{"refused, 198.51.100.1 is not among", "refused, an address that cannot be read is not among", "refused, 2001:db8::8"} {
		if !strings.Contains(said, want) {
			t.Errorf("log lacks %q:\n%s", want, said)
		}
	}
}

// The webhook needs no session: it is outside the page's path and the gate's wrap. Without a
// HookPath, or without an engine, there is none.
func TestHookOutsideTheSession(t *testing.T) {
	r, _ := hookRig(t)
	wrapped := false
	r2 := newRig(t, func(o *Options) {
		o.HookPath = "/hooks/alarm/"
		inner := o.Wrap
		o.Wrap = func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { wrapped = true; inner(next).ServeHTTP(w, q) })
		}
	}, harness.House())
	if rec := r2.call("GET", harness.CameraToken, "127.0.0.1:1", ""); rec.Code != 200 || wrapped {
		t.Fatalf("%d, through the gate's wrap: %v", rec.Code, wrapped)
	}
	if o := r.overview(); o.HookPath != "/hooks/alarm/" {
		t.Fatalf("hook path %q", o.HookPath)
	}
	none := newRig(t, nil, harness.House())
	if rec := none.call("GET", harness.CameraToken, "127.0.0.1:1", ""); rec.Code != 404 {
		t.Fatalf("without a hook path: %d", rec.Code)
	}
	if o := none.overview(); o.HookPath != "" {
		t.Fatalf("hook path %q", o.HookPath)
	}
}

// Only a session that administers is told a webhook's token: whoever may only look or operate
// sees the area without it.
func TestHookTokenOnlyForAdministrators(t *testing.T) {
	r, _ := hookRig(t)
	for level, want := range map[string]string{"administer": harness.CameraToken, "operate": "", "read": ""} {
		r.level = level
		got := "?"
		for _, s := range r.area(haus).Config.Sensors {
			if s.Datapoint == harness.Camera {
				got = s.Token
			}
		}
		if got != want {
			t.Errorf("%s: token %q", level, got)
		}
	}
}

// A call while the area is armed at full protection is a pre-alarm; after the area's file
// changed its token, the old one is none.
func TestHookPrealarm(t *testing.T) {
	r, _ := hookRig(t)
	if err := r.w.Engine.Arm(haus, model.LevelFull, false, engine.Source{Kind: engine.SourceUser, Name: "anna"}); err != nil {
		t.Fatal(err)
	}
	r.w.Advance(time.Hour)
	if rec := r.call("GET", harness.CameraToken, "127.0.0.1:1", "192.0.2.7"); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if p := r.w.View(haus).Prealarm; p == nil || !p.Running || p.Sensor != "Kamera Einfahrt" {
		t.Fatalf("no pre-alarm: %+v", p)
	}
	a := harness.House()
	a.Sensor(harness.Camera).Token = strings.Repeat("n", 40)
	r.want(r.do("PUT", "/api/v1/areas/haus", body(a)), 200, "")
	if rec := r.call("GET", harness.CameraToken, "127.0.0.1:1", ""); rec.Code != 404 {
		t.Fatalf("the old token: %d", rec.Code)
	}
	r.w.Advance(2 * time.Second)
	if rec := r.call("GET", strings.Repeat("n", 40), "127.0.0.1:1", ""); rec.Code != 200 {
		t.Fatalf("the new token: %d", rec.Code)
	}
}

// What callerOf answers for any address and header: an address the server can name or none,
// never a panic; from the network, the connection's address whatever the header says.
func FuzzCallerOf(f *testing.F) {
	for _, c := range [][2]string{{"127.0.0.1:1", "192.0.2.1"}, {"[::1]:1", "a, b, 2001:db8::1"}, {"192.0.2.9:80", "10.0.0.1"}, {"x", ""}, {"127.0.0.1:1", ","}, {"[::ffff:127.0.0.1]:1", "::ffff:10.0.0.1"}} {
		f.Add(c[0], c[1])
	}
	f.Fuzz(func(t *testing.T, remote, forwarded string) {
		req := httptest.NewRequest("GET", "/hooks/alarm/x", nil)
		req.RemoteAddr = remote
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
		}
		a, ok := callerOf(req)
		if !ok {
			return
		}
		if !a.IsValid() || a.Is4In6() {
			t.Fatalf("%q %q: %v", remote, forwarded, a)
		}
		host, _, _ := strings.Cut(strings.TrimPrefix(remote, "["), "]")
		if r, err := netip.ParseAddrPort(remote); err == nil && !r.Addr().Unmap().IsLoopback() && a != r.Addr().Unmap() {
			t.Fatalf("from the network %q (%s), answered %v", remote, host, a)
		}
	})
}
