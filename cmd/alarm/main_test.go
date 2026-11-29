package main

import (
	"context"
	"encoding/json"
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
	"github.com/openccu-lite/lite-addon-alarm/internal/rpciface"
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
	// the system's service manager listens: the daemon says it is ready, alive, and stopping
	notify := filepath.Join(t.TempDir(), "notify")
	manager, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: notify, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	told := make(chan string, 256)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := manager.Read(buf)
			if err != nil {
				close(told)
				return
			}
			select {
			case told <- string(buf[:n]):
			default:
			}
		}
	}()
	t.Setenv("NOTIFY_SOCKET", notify)
	t.Setenv("WATCHDOG_USEC", "40000")
	stop := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() {
		done <- run([]string{"-conf-dir", conf, "-addon-dir", t.TempDir(), "-system", sys.URL, "-token-file", token, "-port", "0", "-rpc-port", "0", "-no-session-check"}, stop)
	}()
	for i, want := range []string{"READY=1", "WATCHDOG=1", "WATCHDOG=1", "WATCHDOG=1"} {
		select {
		case got := <-told:
			if got != want {
				t.Fatalf("the service manager was told %q as number %d, want %q", got, i+1, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the service manager was not told %s", want)
		}
	}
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
	stopping := false
	for deadline := time.After(10 * time.Second); !stopping; {
		select {
		case got := <-told:
			stopping = got == "STOPPING=1"
		case <-deadline:
			t.Fatal("the service manager was not told that the daemon stops")
		}
	}
	// a socket that cannot be: said, and the daemon runs all the same (-check ends before it)
	t.Setenv("NOTIFY_SOCKET", "")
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
	if err := run([]string{"-conf-dir", conf, "-system", sys.URL, "-port", "0", "-rpc-port", "0"}, make(chan os.Signal, 1)); err == nil {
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
		done <- run([]string{"-conf-dir", conf, "-addon-dir", t.TempDir(), "-system", sys.URL, "-token-file", token, "-port", fmt.Sprint(port), "-rpc-port", "-1", "-no-session-check"}, stop)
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

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// The daemon is an interface process: its areas answer as devices on the interface's port, a
// write there is a command of the engine, and a port that is taken is said at the start.
func TestTheInterfaceAnswers(t *testing.T) {
	conf, addon := t.TempDir(), t.TempDir()
	tree, _ := store.Open(filepath.Join(conf, "tree"))
	if _, _, err := tree.SaveArea(model.NewArea("flur", "Flur")); err != nil {
		t.Fatal(err)
	}
	sys := fakesys.New(clock.System{})
	defer sys.Close()
	token := filepath.Join(t.TempDir(), "token")
	os.WriteFile(token, []byte("olt_test\n"), 0o600)
	port := freePort(t)
	page := freePort(t)
	marker := filepath.Join(t.TempDir(), "notify")
	args := []string{"-conf-dir", conf, "-addon-dir", addon, "-system", sys.URL, "-token-file", token, "-port", fmt.Sprint(page), "-rpc-port", fmt.Sprint(port), "-notify-rc", marker, "-no-session-check"}
	stop := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() { done <- run(args, stop) }()
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	ctx := context.Background()
	var list any
	var err error
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if list, err = rpciface.Call(ctx, http.DefaultClient, url, "listDevices"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the interface does not answer: %v", err)
		}
	}
	// the page is told whether the addon that sends messages is installed: its service script is there
	notify := func() bool {
		var res *http.Response
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			// (the page's port opens after the interface's)
			if res, err = http.Get(fmt.Sprintf("http://127.0.0.1:%d/addons/alarm/api/v1/overview", page)); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal(err)
			}
		}
		defer res.Body.Close()
		var o struct {
			Notify bool `json:"notify"`
		}
		if err := json.NewDecoder(res.Body).Decode(&o); err != nil {
			t.Fatal(err)
		}
		return o.Notify
	}
	if notify() {
		t.Fatal("notify without its script")
	}
	os.WriteFile(marker, nil, 0o755)
	if !notify() {
		t.Fatal("notify's script is there and the page is not told")
	}
	if l := list.([]any); len(l) != 3 || l[0].(map[string]any)["ADDRESS"] != "area-flur" {
		t.Fatalf("the devices: %v", list)
	}
	// the port is taken: a second daemon says so and does not start
	if err := run([]string{"-conf-dir", t.TempDir(), "-addon-dir", t.TempDir(), "-system", sys.URL, "-token-file", token, "-port", "0", "-rpc-port", fmt.Sprint(port)}, make(chan os.Signal, 1)); err == nil {
		t.Fatal("two daemons on one interface port")
	}
	if _, err := rpciface.Call(ctx, http.DefaultClient, url, "setValue", "area-flur:1", "PANIC", true); err != nil {
		t.Fatal(err)
	}
	if v, err := rpciface.Call(ctx, http.DefaultClient, url, "getValue", "area-flur:1", "ALARM_KIND"); err != nil || v != 3 {
		t.Fatalf("the panic alarm through the interface: %v %v", v, err)
	}
	// a subscriber is kept in the addon's own directory
	if _, err := rpciface.Call(ctx, http.DefaultClient, url, "init", "http://127.0.0.1:9/", "test"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(addon, "var", "subscribers.json")); err != nil || !strings.Contains(string(b), `"id":"test"`) {
		t.Fatalf("the subscribers' file: %s %v", b, err)
	}
	stop <- syscall.SIGTERM
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(conf, "state", "flur.state"))
	if st, err := engine.DecodeState(b); err != nil || st.Memory == nil {
		t.Fatalf("the state after the panic: %+v %v", st, err)
	}
}
