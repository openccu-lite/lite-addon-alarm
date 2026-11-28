package store

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain lets the test binary be the writer of the kill test: started with ALARM_KILL_DIR it
// saves state after state there and says each one once its save returned.
func TestMain(m *testing.M) {
	if dir := os.Getenv("ALARM_KILL_DIR"); dir != "" {
		s := StateFile{Path: filepath.Join(dir, "haus.state")}
		r := &Ring{Path: filepath.Join(dir, "haus.log"), Max: 50}
		start, _ := strconv.Atoi(os.Getenv("ALARM_KILL_FROM"))
		for i := start; ; i++ {
			if err := r.Append([][]byte{[]byte(fmt.Sprintf(`{"n":%d}`, i))}); err != nil {
				fmt.Println("error", err)
				os.Exit(3)
			}
			if err := s.Save(stateBytes(i)); err != nil {
				fmt.Println("error", err)
				os.Exit(3)
			}
			fmt.Println(i)
		}
	}
	os.Exit(m.Run())
}

// A process that saves states as fast as it can is killed with SIGKILL, again and again, at
// moments of the scheduler's choosing: what loads afterwards is a whole state, never older
// than the last one whose save returned, the log reads, and nothing but the two generations,
// the log and at most one temporary file is in the directory.
func TestKillNine(t *testing.T) {
	if testing.Short() {
		t.Skip("kills processes")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s := StateFile{Path: filepath.Join(dir, "haus.state")}
	from, rounds := 1, 40
	for round := 0; round < rounds; round++ {
		cmd := exec.Command(exe)
		cmd.Env = append(os.Environ(), "ALARM_KILL_DIR="+dir, "ALARM_KILL_FROM="+strconv.Itoa(from))
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		acked := make(chan int, 1024)
		go func() {
			sc := bufio.NewScanner(out)
			for sc.Scan() {
				if n, err := strconv.Atoi(sc.Text()); err == nil {
					acked <- n
				} else {
					acked <- -1
				}
			}
			close(acked)
		}()
		// let it get going, then kill it somewhere in its work
		last, seen := 0, 0
		deadline := time.After(time.Duration(2+round%7) * 3 * time.Millisecond)
	running:
		for {
			select {
			case n, ok := <-acked:
				if !ok {
					break running
				}
				if n < 0 {
					t.Fatal("the writer reported an error")
				}
				last, seen = n, seen+1
			case <-deadline:
				if seen > 0 {
					break running
				}
				deadline = time.After(time.Millisecond)
			}
		}
		if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
		for n := range acked {
			if n > last {
				last = n
			}
		}
		_ = cmd.Wait()

		data, gen, damaged := s.Load(validState)
		if data == nil || damaged {
			t.Fatalf("round %d: after the kill no whole state loads (generation %d, damaged %v)", round, gen, damaged)
		}
		var n int
		fmt.Sscanf(string(data), "state %d", &n)
		if n < last || n > last+1 {
			t.Fatalf("round %d: state %d loads, the last save that returned was %d", round, n, last)
		}
		r := &Ring{Path: filepath.Join(dir, "haus.log"), Max: 50}
		lines, err := r.Load()
		if err != nil || len(lines) == 0 {
			t.Fatalf("round %d: the log: %d lines, %v", round, len(lines), err)
		}
		// at most the last line is torn
		for i, l := range lines[:len(lines)-1] {
			if !strings.HasPrefix(string(l), `{"n":`) || !strings.HasSuffix(string(l), "}") {
				t.Fatalf("round %d: line %d of the log is torn: %q", round, i, l)
			}
		}
		stale, err := RemoveStale(dir)
		if err != nil || len(stale) > 1 {
			t.Fatalf("round %d: stale files %v, %v", round, stale, err)
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			switch e.Name() {
			case "haus.state", "haus.state.1", "haus.log":
			default:
				t.Fatalf("round %d: %s is in the directory", round, e.Name())
			}
		}
		from = n + 1
	}
	if from < rounds {
		t.Fatalf("only %d states in %d rounds", from, rounds)
	}
}
