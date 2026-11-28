package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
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

	// the daemon starts, keeps the area's state, records the file in the history, and stops
	stop := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() { done <- run([]string{"-conf-dir", conf}, stop) }()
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
	if err := run([]string{"-conf-dir", conf}, make(chan os.Signal, 1)); err == nil {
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
