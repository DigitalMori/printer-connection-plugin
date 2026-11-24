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

	srv, err := newHTTPServer(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	panel := "http://" + srv.Addr + "/"

	if *settings {
		showSettings(panel)
		return
	}
	// One bridge per user: a second launch (e.g. from the Start menu) only opens the settings.
	if alreadyRunning(srv.Addr) {
		log.Printf("bridge already running on %s: opening its settings", srv.Addr)
		showSettings(panel)
		return
	}
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		log.Fatalf("listen %s: %v", srv.Addr, err)
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	log.Printf("ZenShop print bridge %s on %s (config: %s)", version, panel, *cfgPath)

	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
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
	if firstRun {
		// Installed to run in the background: start at login unless the user turns it off from the icon.
		if err := auto.SetEnabled(true); err != nil {
			log.Printf("autostart: %v", err)
		}
	}
	runTray(trayOptions{Listen: srv.Addr, Autostart: auto, OpenSettings: newSettingsLauncher(*cfgPath).Open}, shutdown)
}

// alreadyRunning reports whether something already answers on addr (another bridge instance).
func alreadyRunning(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// setupLog writes the log to <config dir>/printbridge.log (there is no console when started from the
// icon or at login), restarting it when it grows past 1 MB.
func setupLog(dir string) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	path := filepath.Join(dir, "printbridge.log")
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxLogBytes {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return
	}
	// File first: in a GUI process stderr may be invalid, and MultiWriter stops at the first error.
	log.SetOutput(io.MultiWriter(f, os.Stderr))
}
