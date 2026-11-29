package httpapi

import (
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The webhook sensors: an address a camera calls when it sees somebody - "<HookPath><token>".
// It is outside the page's path and its session check, because a camera cannot log in: the
// token in the address is the credential, and all it buys is "motion now" at one outdoor
// sensor - a pre-alarm while the area is armed at full protection, nothing while it is not.
// Whatever the request carries besides is not read: any method a camera can send, any body.
// A sensor can name the addresses it may be called from; a call from another is refused. What
// happens here is said in the service's log, each thing at most once a minute.

// HookMethods are the methods a webhook is taken with.
var HookMethods = map[string]bool{http.MethodGet: true, http.MethodPost: true, http.MethodPut: true}

// MaxHookBody is how much of a call's body is read (and thrown away) before the answer.
const MaxHookBody = 64 << 10

// HookInterval is the shortest time between two calls of one sensor that are passed on: a
// camera that calls ten times a second is one that sees somebody.
const HookInterval = time.Second

// hookLimit remembers when each webhook sensor was last passed on.
type hookLimit struct {
	mu   sync.Mutex
	last map[string]time.Time
}

// pass says whether a call of the sensor is passed on now.
func (l *hookLimit) pass(datapoint string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if at, seen := l.last[datapoint]; seen && now.Sub(at) < HookInterval && !now.Before(at) {
		return false
	}
	if l.last == nil {
		l.last = map[string]time.Time{}
	}
	l.last[datapoint] = now
	return true
}

// HookLogEvery is how often the same thing about a webhook is said in the service's log: once,
// and then how often it happened meanwhile.
const HookLogEvery = time.Minute

// hookLog says what happens at the webhooks without filling the log: the same line at most
// once in HookLogEvery, with the count of what was left out.
type hookLog struct {
	mu   sync.Mutex
	said map[string]time.Time
	more map[string]int
}

func (l *hookLog) note(logf func(string, ...any), now time.Time, key, format string, args ...any) {
	if logf == nil {
		return
	}
	l.mu.Lock()
	if at, seen := l.said[key]; seen && now.Sub(at) < HookLogEvery && !now.Before(at) {
		l.more[key]++
		l.mu.Unlock()
		return
	}
	if l.said == nil {
		l.said, l.more = map[string]time.Time{}, map[string]int{}
	}
	// (what is remembered is bounded: an address that tries tokens makes a line per address)
	if len(l.said) > 256 {
		l.said, l.more = map[string]time.Time{}, map[string]int{}
	}
	more := l.more[key]
	l.said[key], l.more[key] = now, 0
	l.mu.Unlock()
	if more > 0 {
		format += fmt.Sprintf(" (and %d more times since the last line)", more)
	}
	logf(format, args...)
}

// hookSensors answers the webhook sensors a token belongs to - one datapoint, in every area
// that has it -, none for a token that is none. Every token is compared, each in a time that
// does not tell how much of it was right.
func (s *server) hookSensors(token string) []model.Sensor {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found []model.Sensor
	for _, a := range s.areas {
		for i := range a.Sensors {
			if sn := &a.Sensors[i]; sn.IsWebhook() && subtle.ConstantTimeCompare([]byte(sn.Token), []byte(token)) == 1 {
				found = append(found, *sn)
			}
		}
	}
	return found
}

// callerOf answers the address a call comes from. The daemon listens on the loopback; a call
// from outside reaches it through the system's web server, which says in X-Forwarded-For whom
// it serves - the last address there is the one it added itself, whatever the caller wrote in
// front of it. The header counts only when the connection comes from the loopback.
func callerOf(r *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}, false
	}
	remote, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	remote = remote.Unmap()
	if !remote.IsLoopback() {
		return remote, true
	}
	forwarded := r.Header.Values("X-Forwarded-For")
	if len(forwarded) == 0 {
		// a process on the system itself
		return remote, true
	}
	list := strings.Split(strings.Join(forwarded, ","), ",")
	a, err := netip.ParseAddr(strings.TrimSpace(list[len(list)-1]))
	if err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}

func (s *server) hook(w http.ResponseWriter, r *http.Request) {
	if !HookMethods[r.Method] {
		w.Header().Set("Allow", "GET, POST, PUT")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method"})
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, MaxHookBody))
	now := s.o.Now()
	caller, known := callerOf(r)
	from := "an address that cannot be read"
	if known {
		from = caller.String()
	}
	sensors := s.hookSensors(r.PathValue("token"))
	if len(sensors) == 0 {
		// (no word to the caller about why: a token that is none, one that was one, a sensor that is gone)
		s.hookLog.note(s.o.Log, now, "unknown "+from, "webhook: a call with a token that is none, from %s", from)
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not-found"})
		return
	}
	datapoint, label := sensors[0].Datapoint.String(), sensors[0].Label()
	for i := range sensors {
		// a sensor with a list of addresses is called from one of them, or not at all
		if len(sensors[i].Allow) > 0 && (!known || !sensors[i].Allows(caller)) {
			s.hookLog.note(s.o.Log, now, "refused "+datapoint+" "+from, "webhook %s (%s): refused, %s is not among the addresses it may be called from", label, datapoint, from)
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
			return
		}
	}
	s.hookLog.note(s.o.Log, now, "called "+datapoint, "webhook %s (%s): called from %s", label, datapoint, from)
	if s.hooks.pass(datapoint, now) {
		s.o.Engine.Hook(datapoint)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
