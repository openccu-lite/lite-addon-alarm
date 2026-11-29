// alarm is the daemon of lite-addon-alarm: an alarm system for openccu-lite.
//
// The daemon reads the areas' files, resumes each area's state and keeps it. Its device layer
// reads the sensors' values and the devices' conditions from the system (lite-rpc: the state
// store and the event stream) and sends the engine's commands to the outputs - sirens, lights,
// switches - with the addon's own token. It serves the addon's page - the dashboard, the areas
// with their sensors and outputs, the alarm log - on a loopback port the system's web server
// proxies to, and is an interface process of its own, "Alarm": every area a device that
// lite-rpc offers like the radios' (internal/rpciface).
//
// Where the system's service manager listens (NOTIFY_SOCKET), the daemon tells it that it is
// ready, and - again and again, each time after its engine answered - that it is alive: with a
// watchdog time set for the service, a daemon that hangs is restarted, and the restart resumes
// every area's state.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-alarm/internal/clock"
	"github.com/openccu-lite/lite-addon-alarm/internal/device"
	"github.com/openccu-lite/lite-addon-alarm/internal/engine"
	"github.com/openccu-lite/lite-addon-alarm/internal/httpapi"
	"github.com/openccu-lite/lite-addon-alarm/internal/repo"
	"github.com/openccu-lite/lite-addon-alarm/internal/rpciface"
	"github.com/openccu-lite/lite-addon-alarm/internal/store"
	"github.com/openccu-lite/lite-addon-alarm/internal/watchdog"
)

// version is set by the build (-ldflags "-X main.version=…").
var version = "dev"

// overdue is how late a timer of the engine may be before the daemon stops telling the
// system's watchdog that it is alive.
const overdue = 30 * time.Second

func main() {
	if err := run(os.Args[1:], make(chan os.Signal, 1)); err != nil {
		fmt.Fprintln(os.Stderr, "alarm:", err)
		os.Exit(1)
	}
}

func run(args []string, stop chan os.Signal) error {
	fs := flag.NewFlagSet("alarm", flag.ContinueOnError)
	confDir := fs.String("conf-dir", "/usr/local/etc/config/addons/alarm", "the data directory (tree/: the areas as files, with their history; state/: each area's state and log; mode 0700)")
	addonDir := fs.String("addon-dir", "/usr/local/addons/alarm", "the addon's directory (app/: the page)")
	rpcPort := fs.Int("rpc-port", rpciface.Port, "the loopback port of the interface process \"Alarm\" (the manifest's runtime.rpc_interface; 0: a free one, -1: no interface)")
	port := fs.Int("port", 8302, "the loopback port the system's web server proxies to (0: a free one)")
	basePath := fs.String("base-path", "", "the path the page is served at (/addons/<id> by default)")
	www := fs.String("www", "", "the built page (<addon-dir>/app by default)")
	noSession := fs.Bool("no-session-check", false, "serve the page without the session check (development only)")
	id := fs.String("id", "alarm", "the addon id (its token file)")
	system := fs.String("system", "http://127.0.0.1", "openccu-lite's URL")
	tokenFile := fs.String("token-file", "", "a token file for the system's API (the addon's own token by default)")
	hookPath := fs.String("hook-path", "/hooks/alarm/", "the path the webhook sensors are called at, a sensor's token after it; outside the page's path and its session check (the system's web server proxies it; empty: no webhooks)")
	notifyRC := fs.String("notify-rc", "/usr/local/etc/config/rc.d/notify", "the service script of lite-addon-notify: while it is there the page says how the areas' datapoints become messages")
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

	// the interface process "Alarm": the areas as devices, on its own loopback port. Its
	// commands enter the engine as a lite-rpc client's; what the engine tells goes to its
	// subscribers as events.
	if *rpcPort >= 0 {
		varDir := filepath.Join(*addonDir, "var")
		_ = os.MkdirAll(varDir, 0o755)
		iface := rpciface.New(rpciface.Options{Backend: rpciface.EngineBackend{Engine: eng}, Version: version, Log: logf,
			SubscribersFile: filepath.Join(varDir, "subscribers.json"),
			Names:           rpciface.MetaNames{Client: &http.Client{Transport: &addonkit.AuthTransport{Source: token}, Timeout: 30 * time.Second}, Base: *system}})
		il, err := addonkit.Listen(*rpcPort, "")
		if err != nil {
			return err
		}
		eng.Subscribe(func(string) { iface.Changed() })
		isrv := &http.Server{Handler: iface.Handler(), ReadHeaderTimeout: 10 * time.Second}
		go iface.Run(ctx)
		go func() {
			if err := isrv.Serve(il); err != nil && err != http.ErrServerClosed {
				logf("the interface stopped: %v", err)
			}
		}()
		defer func() {
			sctx, done := context.WithTimeout(context.Background(), 2*time.Second)
			defer done()
			_ = isrv.Shutdown(sctx)
		}()
		logf("%s: the interface %s answers on %s", version, rpciface.Interface, il.Addr())
	}

	// the page: its files and its API on the loopback, behind the system's session
	if *basePath == "" {
		*basePath = "/addons/" + *id
	}
	if *www == "" {
		*www = filepath.Join(*addonDir, "app")
	}
	wrap := devSession
	if !*noSession {
		wrap = addonkit.NewChecker(addonkit.SessionOptions{Base: *system, Need: addonkit.LevelGuest, AddonID: *id, OnRefused: func(r *http.Request, reason string) {
			logf("refused %s %s: %s", r.Method, r.URL.Path, reason)
		}}).Handler
	}
	var badFiles []httpapi.BadFile
	for _, f := range bad {
		badFiles = append(badFiles, httpapi.BadFile{Path: f.Path, Error: f.Err.Error()})
	}
	l, err := addonkit.Listen(*port, "")
	if err != nil {
		return err
	}
	// the pages' requests that wait for something to happen (the long poll) end with the daemon:
	// their context is the server's, which the stop cancels before it waits for them
	serving, release := context.WithCancel(context.Background())
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, BaseContext: func(net.Listener) context.Context { return serving }, Handler: httpapi.New(httpapi.Options{
		BasePath: *basePath, WWW: *www, Wrap: wrap, Version: version, Started: time.Now(),
		Engine: eng, Areas: areas, Bad: badFiles, Devices: devices, Catalog: devices.Catalog, Files: tree, Lister: lite,
		HookPath: *hookPath, Log: logf,
		Notify: func() bool { _, err := os.Stat(*notifyRC); return err == nil },
		Commit: func(paths []string, author, message string) {
			queue.Enqueue(paths, repo.Author{Name: author, Email: "alarm@localhost"}, message)
		},
	})}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(l) }()
	defer func() {
		release()
		// the waiting requests are answered now; a second is plenty for them to go out. What is
		// left then is a connection a browser opened and never used - the server would wait
		// five seconds for it - and that is closed.
		sctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
		_ = srv.Close()
	}()
	logf("%s: serving %s on %s", version, *basePath, l.Addr())

	// the system's service manager, where it listens: ready now, and alive for as long as the
	// engine answers and none of its timers is overdue
	wd, every, err := watchdog.Open(os.Getenv)
	if err != nil {
		logf("watchdog: %v", err)
	}
	defer wd.Close()
	if wd != nil {
		logf("%s: telling the service manager every %s that the engine is alive", version, every)
		_ = wd.Send("READY=1")
		defer func() { _ = wd.Send("STOPPING=1") }()
	}
	go watchdog.Run(ctx, wd, every, func() error { return eng.Healthy(overdue) }, logf)

	// SIGUSR1 writes every area as it is now to the log, one line each
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT, syscall.SIGUSR1)
	for {
		select {
		case err := <-served:
			return err
		case sig := <-stop:
			if sig != syscall.SIGUSR1 {
				logf("stopping")
				return nil
			}
			for _, v := range eng.Views() {
				b, _ := json.Marshal(v)
				logf("area %q: %s", v.Key, b)
			}
		}
	}
}

// DevLevelCookie names the cookie that says, on a page served without the session check, which
// level the request has: read, operate or administer (the default). Development and the page's
// tests only.
const DevLevelCookie = "alarm-dev-level"

// devSession stands in for the session check (-no-session-check): every request is the user
// "dev", with the level its cookie names.
func devSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		level := "administer"
		if c, err := r.Cookie(DevLevelCookie); err == nil {
			level = c.Value
		}
		next.ServeHTTP(w, addonkit.WithSession(r, &addonkit.SessionInfo{ID: "dev", User: "dev", Level: addonkit.LevelOf(level, "")}))
	})
}
