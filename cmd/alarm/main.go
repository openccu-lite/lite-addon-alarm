// alarm is the daemon of lite-addon-alarm: an alarm system for openccu-lite.
//
// The daemon reads the areas' files, resumes each area's state and keeps it. Its device layer
// reads the sensors' values and the devices' conditions from the system (lite-rpc: the state
// store and the event stream) and sends the engine's commands to the outputs - sirens, lights,
// switches - with the addon's own token. The page and the lite-rpc interface come in the next
// phases.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/device"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/repo"
	"github.com/openccu-lite/lite-addon-alarm/internal/store"
)

// version is set by the build (-ldflags "-X main.version=…").
var version = "dev"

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
	id := fs.String("id", "alarm", "the addon id (its token file)")
	system := fs.String("system", "http://127.0.0.1", "openccu-lite's URL")
	tokenFile := fs.String("token-file", "", "a token file for the system's API (the addon's own token by default)")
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
	// the system: the sensors' values and the devices' conditions come in from its state store
	// and event stream, the commands for the outputs go out through lite-rpc
	var token addonkit.TokenSource = addonkit.AddonToken(*id)
	if *tokenFile != "" {
		token = &addonkit.FileToken{Path: *tokenFile}
	}
	lite := litesource.New(*system, token)
	lite.Log = logf
	devices := device.New(clock.System{}, lite, logf)
	devices.SetAreas(areas)
	eng, err := engine.New(clock.System{}, states, devices, areas)
	if err != nil {
		return err
	}
	defer eng.Close()
	ctx, cancel := context.WithCancel(context.Background())
	fed := make(chan struct{})
	go func() {
		devices.Run(ctx, eng)
		close(fed)
	}()
	defer func() {
		cancel()
		<-fed
	}()
	// the log says when an area's status changes, not every report of a sensor
	var mu sync.Mutex
	said := map[string]engine.Status{}
	for _, v := range eng.Views() {
		said[v.Key] = v.Status
		logf("%s: area %q is %s", version, v.Key, v.Status)
	}
	eng.Subscribe(func(key string) {
		v, ok := eng.View(key)
		mu.Lock()
		defer mu.Unlock()
		if old, known := said[key]; ok && (!known || old != v.Status) {
			said[key] = v.Status
			logf("area %q is %s", key, v.Status)
		}
	})
	logf("%s: %d areas; the system is %s", version, len(areas), lite.Base())

	// until there is a page: SIGUSR1 writes every area as it is now to the log, one line each
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT, syscall.SIGUSR1)
	for sig := range stop {
		if sig != syscall.SIGUSR1 {
			break
		}
		for _, v := range eng.Views() {
			b, _ := json.Marshal(v)
			logf("area %q: %s", v.Key, b)
		}
	}
	logf("stopping")
	return nil
}
