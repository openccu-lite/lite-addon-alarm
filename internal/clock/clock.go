// Package clock is the one way the alarm system reads the time and waits: the daemon gives the
// system's clock, the tests a fake one they move by hand.
package clock

import "time"

// Clock reads the time and arms timers.
type Clock interface {
	Now() time.Time
	// AfterFunc calls f once d has passed, on a goroutine of the clock's; Stop on the answer
	// keeps a call that has not started from happening.
	AfterFunc(d time.Duration, f func()) Timer
}

// Timer is a pending AfterFunc.
type Timer interface {
	Stop() bool
}

// System is the system's clock.
type System struct{}

// Now is time.Now.
func (System) Now() time.Time { return time.Now() }

// AfterFunc is time.AfterFunc: the wait is measured on the monotonic clock, so a correction of
// the wall clock neither shortens nor lengthens it.
func (System) AfterFunc(d time.Duration, f func()) Timer { return time.AfterFunc(d, f) }
