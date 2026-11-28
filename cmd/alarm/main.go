// alarm is the daemon of lite-addon-alarm: an alarm system for openccu-lite.
//
// This is the first phase: the model, the file format and the state machine. The daemon reads
// the areas' files, resumes each area's state and keeps it, and writes what the outputs would
// be told to its log; the device layer (sensor values in, output commands out through
// lite-rpc), the page and the lite-rpc interface come in the next phases.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/repo"
	"github.com/openccu-lite/lite-addon-alarm/internal/store"
)

// version is set by the build (-ldflags "-X main.version=…").
var version = "dev"

// logged is the outputs while there is no device layer: every command goes to the log.
type logged struct{ logf func(string, ...any) }

func (l logged) Send(c engine.Command) { l.logf("output (no device layer yet): %s: %s", c.Area, c) }

func main() {
	if err := run(os.Args[1:], make(chan os.Signal, 1)); err != nil {
		fmt.Fprintln(os.Stderr, "alarm:", err)
		os.Exit(1)
	}
}

func run(args []string, stop chan os.Signal) error {
	fs := flag.NewFlagSet("alarm", flag.ContinueOnError)
	confDir := fs.String("conf-dir", "/usr/local/etc/config/addons/alarm", "the data directory (tree/: the areas as files, with their history; state/: each area's state and log; mode 0700)")
	fs.String("addon-dir", "/usr/local/addons/alarm", "the addon's directory")
	check := fs.Bool("check", false, "read the areas' files, say what is wrong with them, and exit")
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		fmt.Println(version)
		return nil
	}
	logf := log.New(os.Stderr, "", 0).Printf

	treeDir := filepath.Join(*confDir, "tree")
	tree, err := store.Open(treeDir)
	if err != nil {
		return err
	}
	if stale, err := store.RemoveStale(treeDir); err != nil {
		return err
	} else if len(stale) > 0 {
		logf("removed what a write that was cut off left: %v", stale)
	}
	areas, bad, err := tree.Load()
	if err != nil {
		return err
	}
	for _, f := range bad {
		logf("not taken: %v", f.Err)
	}
	if *check {
		if len(bad) > 0 {
			return fmt.Errorf("%d of %d files are not taken", len(bad), len(bad)+len(areas))
		}
		logf("%d areas", len(areas))
		return nil
	}

	// the history of the areas' files: a commit of whatever changed while the daemon was down
	// (a file edited by hand), in the background - nothing waits for it
	history, err := repo.Open(treeDir)
	if err != nil {
		return err
	}
	queue := repo.NewQueue(history)
	queue.OnError = func(err error) { logf("history: %v", err) }
	queue.Enqueue(nil, repo.Author{Name: "lite-addon-alarm", Email: "alarm@localhost"}, "Changed while the service was not running")
	defer queue.Close()

	states, err := store.OpenStates(filepath.Join(*confDir, "state"))
	if err != nil {
		return err
	}
	eng, err := engine.New(clock.System{}, states, logged{logf}, areas)
	if err != nil {
		return err
	}
	defer eng.Close()
	for _, v := range eng.Views() {
		logf("%s: area %q is %s", version, v.Key, v.Status)
	}
	eng.Subscribe(func(key string) {
		if v, ok := eng.View(key); ok {
			logf("area %q is %s", key, v.Status)
		}
	})
	logf("%s: %d areas; no device layer yet (phase 1: model and state machine)", version, len(areas))

	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	<-stop
	logf("stopping")
	return nil
}
