package device

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
)

// The usage of key datapoints: an HmIP key - of a remote control, a wall button, a keypad -
// reports its presses to the system only while somebody has said that the datapoint is used.
// On a CCU the logic layer says it for every key a program uses (reportValueUsage); openccu-lite
// has none, so the alarm system says it itself, for the keys of its control devices and its
// key sensors (panic keys).
//
// reportValueUsage(address, datapoint, count) is per datapoint of a channel; the interface
// process keeps one count per datapoint, whoever sent it - it is set, not added to. So the count
// sent is the number of uses in the areas' files (a key that arms two areas: 2), and 0 when the
// last use went away. BidCos-RF keys report their presses without it and are not told.
//
// What the process took is remembered; what it did not take ("false": the device must be
// reached first) or a call that failed is tried again every UsageRetry, and whenever the files
// change. After a start the uses of the files are said once more; a use that went away while the
// daemon did not run is not taken back.

// UsageInterface is the interface whose keys are told that they are used.
const UsageInterface = "HmIP-RF"

// UsageRetry is how often what the interface process did not take is said again.
const UsageRetry = 10 * time.Minute

// UsageTimeout bounds one call.
const UsageTimeout = 20 * time.Second

// IsKeyParam says whether a datapoint is a key's press: PRESS_SHORT, PRESS_LONG, and a
// keypad's PRESS_LOCK and PRESS_UNLOCK.
func IsKeyParam(param string) bool { return strings.HasPrefix(param, "PRESS_") }

// Usages answers the key datapoints of the interface UsageInterface that the areas use - a
// control device's, a key sensor's - with how often each is used.
func Usages(areas []*model.Area) map[model.Ref]int {
	out := map[model.Ref]int{}
	add := func(r model.Ref) {
		if r.Interface == UsageInterface && IsKeyParam(r.Param) {
			out[r]++
		}
	}
	for _, a := range areas {
		for i := range a.Sensors {
			add(a.Sensors[i].Datapoint)
		}
		for i := range a.Controls {
			add(a.Controls[i].Datapoint)
		}
	}
	return out
}

// Usage tells the interface process which key datapoints are used.
type Usage struct {
	Lite  Caller
	Clock clock.Clock
	Log   func(format string, args ...any)

	mu   sync.Mutex
	want map[model.Ref]int
	told map[model.Ref]int
	// said is what the log last said about a datapoint, so a refusal is said once
	said  map[model.Ref]string
	kick  chan struct{}
	retry clock.Timer
}

func (u *Usage) init() {
	if u.kick == nil {
		u.kick = make(chan struct{}, 1)
		u.told, u.said = map[model.Ref]int{}, map[model.Ref]string{}
	}
}

// SetAreas tells the usage the areas' files; what changed is said at once (by Run).
func (u *Usage) SetAreas(areas []*model.Area) {
	u.mu.Lock()
	u.init()
	u.want = Usages(areas)
	u.mu.Unlock()
	u.poke()
}

func (u *Usage) poke() {
	u.mu.Lock()
	u.init()
	k := u.kick
	u.mu.Unlock()
	select {
	case k <- struct{}{}:
	default:
	}
}

// Run says what is used until ctx ends.
func (u *Usage) Run(ctx context.Context) {
	u.mu.Lock()
	u.init()
	k := u.kick
	u.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			u.mu.Lock()
			if u.retry != nil {
				u.retry.Stop()
			}
			u.mu.Unlock()
			return
		case <-k:
			if !u.Sync(ctx) {
				u.mu.Lock()
				if u.retry != nil {
					u.retry.Stop()
				}
				u.retry = u.Clock.AfterFunc(UsageRetry, u.poke)
				u.mu.Unlock()
			}
		}
	}
}

// Sync says every count that differs from what the process took; it answers whether all were
// taken.
func (u *Usage) Sync(ctx context.Context) bool {
	u.mu.Lock()
	u.init()
	var todo []model.Ref
	for r, n := range u.want {
		if u.told[r] != n {
			todo = append(todo, r)
		}
	}
	for r := range u.told {
		if _, used := u.want[r]; !used {
			todo = append(todo, r)
		}
	}
	want := map[model.Ref]int{}
	for _, r := range todo {
		want[r] = u.want[r]
	}
	u.mu.Unlock()
	sort.Slice(todo, func(i, j int) bool { return todo[i].String() < todo[j].String() })
	all := true
	for _, r := range todo {
		n := want[r]
		cctx, cancel := context.WithTimeout(ctx, UsageTimeout)
		raw, err := u.Lite.Call(cctx, r.Interface, "reportValueUsage", r.Address, r.Param, n)
		cancel()
		var took bool
		what := ""
		switch {
		case err != nil:
			what = "failed: " + err.Error()
		case json.Unmarshal(raw, &took) != nil || !took:
			what = "not taken yet (the device must be reached first)"
		}
		u.mu.Lock()
		if what == "" {
			if n == 0 {
				delete(u.told, r)
			} else {
				u.told[r] = n
			}
			what = "taken"
		} else {
			all = false
		}
		if u.said[r] != what && u.Log != nil {
			u.Log("key usage %s = %d: %s", r, n, what)
		}
		u.said[r] = what
		u.mu.Unlock()
	}
	return all
}
