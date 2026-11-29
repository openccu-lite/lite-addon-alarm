package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/fakesys"
	"github.com/openccu-lite/lite-addon-alarm/internal/harness"
	"github.com/openccu-lite/lite-addon-alarm/internal/model"
	"github.com/openccu-lite/lite-addon-alarm/internal/store"
)

func TestRun(t *testing.T) {
	conf := t.TempDir()
	if err := run([]string{"-version"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-nonsense"}, nil); err == nil {
		t.Fatal("a flag that is none")
	}
	// an empty system checks out; a broken file does not
	if err := run([]string{"-conf-dir", conf, "-check"}, nil); err != nil {
		t.Fatal(err)
	}
	tree, _ := store.Open(filepath.Join(conf, "tree"))
	if _, _, err := tree.SaveArea(harness.House()); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(conf, "tree", "areas", "broken.yaml")
	os.WriteFile(broken, []byte("name: ["), 0o644)
	os.WriteFile(filepath.Join(conf, "tree", "areas", ".tmp-1"), []byte("x"), 0o644)
	if err := run([]string{"-conf-dir", conf, "-check"}, nil); err == nil || !strings.Contains(err.Error(), "1 of 2 files") {
		t.Fatalf("a broken file: %v", err)
	}
	os.Remove(broken)

	// the daemon starts, keeps the area's state, records the file in the history, reads the
	// sensors from the system, stops every output, and stops
	sys := fakesys.New(clock.System{})
	defer sys.Close()
	for typ, address := range map[string]string{"HmIP-ASIR": "000B0000000001", "HmIP-BDT": "000B0000000002", "HM-LC-Sw1-Pl": "OEQ0000003", "HmIP-ASIR/1": "000B0000000004", "HMIP-SWDO": "000A0000000001"} {
		sys.Add(typ, address)
	}
	sys.Set(harness.Door, 1)
	token := filepath.Join(t.TempDir(), "token")
	os.WriteFile(token, []byte("olt_test\n"), 0o600)
	stop := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() {
		done <- run([]string{"-conf-dir", conf, "-system", sys.URL, "-token-file", token, "-port", "0", "-no-session-check"}, stop)
	}()
	for deadline := time.Now().Add(10 * time.Second); len(sys.Writes()) < 4; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the outputs were not stopped at the start: %+v", sys.Writes())
		}
	}
	state := filepath.Join(conf, "state", "haus.state")
	deadline := time.Now().Add(10 * time.Second)
	for {
		if b, err := os.ReadFile(state); err == nil && engine.ValidState(b) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no state was kept")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop <- syscall.SIGUSR1
	stop <- syscall.SIGTERM
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(conf, "tree", ".git", "HEAD")); err != nil {
		t.Fatalf("no history: %v", err)
	}
	b, _ := os.ReadFile(state)
	if st, err := engine.DecodeState(b); err != nil || st.Mode != engine.ModeDisarmed {
		t.Fatalf("the state: %+v %v", st, err)
	}

	// what cannot be: a data directory that is a file, areas that do not go together
	file := filepath.Join(t.TempDir(), "f")
	os.WriteFile(file, nil, 0o644)
	if err := run([]string{"-conf-dir", file}, nil); err == nil {
		t.Fatal("a data directory that is a file")
	}
	os.RemoveAll(filepath.Join(conf, "state"))
	os.WriteFile(filepath.Join(conf, "state"), nil, 0o644)
	if err := run([]string{"-conf-dir", conf, "-system", sys.URL, "-port", "0"}, make(chan os.Signal, 1)); err == nil {
		t.Fatal("a state directory that is a file")
	}
	// areas that do not go together are told at the start
	os.Remove(filepath.Join(conf, "state"))
	twin := model.NewArea("zwei", "Zwei")
	os.WriteFile(filepath.Join(conf, "tree", "areas", "zwei.yaml"), model.EncodeArea(twin), 0o644)
	if err := run([]string{"-conf-dir", conf, "-check"}, nil); err != nil {
		t.Fatalf("two areas: %v", err)
	}
}

// A stop does not wait for the pages: a request that waits for something to happen (the long
// poll of an open dashboard) is answered when the daemon stops, not when its wait is over.
func TestStopDoesNotWaitForAnOpenPage(t *testing.T) {
	conf := t.TempDir()
	sys := fakesys.New(clock.System{})
	defer sys.Close()
	token := filepath.Join(t.TempDir(), "token")
	os.WriteFile(token, []byte("olt_test\n"), 0o600)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	stop := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() {
		done <- run([]string{"-conf-dir", conf, "-addon-dir", t.TempDir(), "-system", sys.URL, "-token-file", token, "-port", fmt.Sprint(port), "-no-session-check"}, stop)
	}()
	base := fmt.Sprintf("http://127.0.0.1:%d/addons/alarm/api/v1/overview", port)
	var res *http.Response
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if res, err = http.Get(base); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the daemon does not answer: %v", err)
		}
	}
	res.Body.Close()
	// the page's request: nothing happens, so it waits (20 s at most)
	polled := make(chan error, 1)
	go func() {
		res, err := http.Get(base + "?rev=0&wait=20")
		if err == nil {
			_, err = io.Copy(io.Discard, res.Body)
			res.Body.Close()
		}
		polled <- err
	}()
	select {
	case err := <-polled:
		t.Fatalf("the request did not wait: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	began := time.Now()
	stop <- syscall.SIGTERM
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the daemon waits for the open page")
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Fatalf("the stop took %v", took)
	}
	if err := <-polled; err != nil {
		t.Fatalf("the waiting request was cut off instead of answered: %v", err)
	}
}
