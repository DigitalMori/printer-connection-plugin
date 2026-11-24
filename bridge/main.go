// ZenShop print bridge: forwards ZPL/BPL-Z jobs from the backoffice to label printers on the LAN
// (raw TCP) or attached over USB (raw job through the OS print queue).
//
// It runs in the background with an icon in the status bar (menu bar on macOS, notification area
// on Windows), starts at login, and serves its local API on a loopback address only. Its settings
// open in a native window ("-settings", a separate process: the window and the status bar icon each
// need the main thread's event loop).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const maxLogBytes = 1 << 20

func main() {
	defaultPath := ""
	if dir, err := os.UserConfigDir(); err == nil {
		defaultPath = filepath.Join(dir, "zenshop-printbridge", "config.json")
	}
	cfgPath := flag.String("config", defaultPath, "configuration file (created on first run)")
	headless := flag.Bool("headless", false, "run without the status bar icon (servers, terminals)")
	settings := flag.Bool("settings", false, "open the settings window of the running bridge")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if *cfgPath == "" {
		log.Fatal("no configuration path: pass -config")
	}
	setupLog(filepath.Dir(*cfgPath))

	_, statErr := os.Stat(*cfgPath)
	firstRun := errors.Is(statErr, os.ErrNotExist)

	existingToken := readToken(*cfgPath)
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("config %s: %v", *cfgPath, err)
	}

	if *settings {
		if !alreadyRunning(cfg.Listen, existingToken) {
			log.Fatalf("bridge non raggiungibile o non verificabile su %s", cfg.Listen)
		}
		showSettings(*cfgPath, panelURL(cfg.Listen, existingToken))
		return
	}
	// One bridge per user: a second launch (e.g. from the Start menu) only opens the settings.
	if alreadyRunning(cfg.Listen, existingToken) {
		log.Printf("bridge already running on %s: opening its settings", cfg.Listen)
		showSettings(*cfgPath, panelURL(cfg.Listen, existingToken))
		return
	}
	token, err := newToken()
	if err != nil {
		log.Fatalf("token: %v", err)
	}
	srv, err := newHTTPServer(*cfgPath, token)
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		log.Fatalf("listen %s: %v", srv.Addr, err)
	}
	if err := writeToken(*cfgPath, token); err != nil {
		_ = ln.Close()
		log.Fatalf("write token: %v", err)
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	log.Printf("ZenShop print bridge %s on http://%s/ (config: %s)", version, srv.Addr, *cfgPath)

	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		removeToken(*cfgPath)
		log.Print("bridge stopped")
	}

	if *headless {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		shutdown()
		return
	}

	auto := newAutostart()
	launcher := newSettingsLauncher(*cfgPath)
	if firstRun {
		// Installed to run in the background: start at login unless the user turns it off from the icon.
		if err := auto.SetEnabled(true); err != nil {
			log.Printf("autostart: %v", err)
		}
		// Open settings on first run so the user can add printers and authorize the backoffice right away.
		launcher.Open()
	}
	runTray(trayOptions{Listen: srv.Addr, Autostart: auto, OpenSettings: launcher.Open}, shutdown)
}

func panelURL(addr, token string) string {
	return "http://" + addr + "/#token=" + token
}

// alreadyRunning reports whether this user's bridge instance is already answering on addr
// by verifying the authenticated /api/health endpoint with the stored token.
func alreadyRunning(addr, token string) bool {
	if token == "" {
		return false
	}
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/health", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Print-Bridge", "1")
	req.Header.Set("X-Print-Bridge-Token", token)
	client := &http.Client{
		Timeout: 1 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var body struct {
		OK bool `json:"ok"`
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body) == nil && body.OK
}

// rotatingLog caps printbridge.log at maxBytes both at startup and during runtime.
type rotatingLog struct {
	mu       sync.Mutex
	f        *os.File
	size     int64
	maxBytes int64
}

func (l *rotatingLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size+int64(len(p)) > l.maxBytes {
		if err := l.f.Truncate(0); err == nil {
			_, _ = l.f.Seek(0, io.SeekStart)
			l.size = 0
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

// setupLog writes the log to <config dir>/printbridge.log (there is no console when started from the
// icon or at login), truncating it whenever it would grow past maxLogBytes.
func setupLog(dir string) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	path := filepath.Join(dir, "printbridge.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	var size int64
	if fi, err := f.Stat(); err == nil {
		size = fi.Size()
	}
	// File first: in a GUI process stderr may be invalid, and MultiWriter stops at the first error.
	log.SetOutput(io.MultiWriter(&rotatingLog{f: f, size: size, maxBytes: maxLogBytes}, os.Stderr))
}
