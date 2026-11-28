package clock

import (
	"strings"
	"testing"
	"time"
)

var start = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func TestFakeClockRunsTimersInOrderAtTheirTime(t *testing.T) {
	c := NewFakeClock(start)
	var got []string
	note := func(name string) func() {
		return func() { got = append(got, name+"@"+c.Now().Sub(start).String()) }
	}
	c.AfterFunc(3*time.Second, note("c"))
	c.AfterFunc(time.Second, note("a"))
	c.AfterFunc(time.Second, note("b"))
	stopped := c.AfterFunc(2*time.Second, note("never"))
	// a timer armed by a timer runs in the same Advance when it is due in it
	c.AfterFunc(2*time.Second, func() { c.AfterFunc(500*time.Millisecond, note("chained")) })
	if c.Pending() != 5 {
		t.Fatalf("%d pending", c.Pending())
	}
	if !stopped.Stop() || stopped.Stop() {
		t.Fatal("stopping a timer: once true, then false")
	}
	c.Advance(999 * time.Millisecond)
	if len(got) != 0 {
		t.Fatalf("early: %v", got)
	}
	c.Advance(10 * time.Second)
	if s := strings.Join(got, " "); s != "a@1s b@1s chained@2.5s c@3s" {
		t.Fatalf("order: %s", s)
	}
	if c.Pending() != 0 || !c.Now().Equal(start.Add(10*time.Second+999*time.Millisecond)) {
		t.Fatalf("%d pending at %v", c.Pending(), c.Now())
	}
}

func TestFakeClockSetAndJump(t *testing.T) {
	c := NewFakeClock(start)
	ran := 0
	tm := c.AfterFunc(10*time.Second, func() { ran++ })
	// Set shows another time and runs nothing; the timer keeps the time it was armed for
	c.Set(start.Add(time.Hour))
	if ran != 0 {
		t.Fatal("Set ran a timer")
	}
	c.Advance(0)
	if ran != 1 || tm.Stop() {
		t.Fatalf("the timer that is due after a Set: ran %d", ran)
	}
	// Jump moves the wall clock under a waiting timer: it still waits its ten seconds
	c.AfterFunc(10*time.Second, func() { ran++ })
	c.Jump(-time.Hour)
	c.Advance(9 * time.Second)
	if ran != 1 {
		t.Fatal("a timer ran early after a jump back")
	}
	c.Advance(time.Second)
	if ran != 2 {
		t.Fatal("a timer did not run after a jump back")
	}
}

func TestSystemClock(t *testing.T) {
	var c Clock = System{}
	before := time.Now()
	if c.Now().Before(before) {
		t.Fatal("the system's clock runs backwards")
	}
	done := make(chan struct{})
	c.AfterFunc(time.Millisecond, func() { close(done) })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the timer did not run")
	}
	if tm := c.AfterFunc(time.Hour, func() {}); !tm.Stop() {
		t.Fatal("a timer that waits cannot be stopped")
	}
}
