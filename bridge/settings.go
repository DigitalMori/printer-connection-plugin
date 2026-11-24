package main

import (
	"html"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
)

// The settings window: the bridge panel (served by the bridge itself) in a native window with the
// system web engine (settings_window_*.go). It runs in its own process, started with -settings:
// the window and the status bar icon each need the main thread's event loop.

const (
	settingsTitle  = "Bridge stampanti ZenShop"
	settingsWidth  = 540
	settingsHeight = 820
)

func init() {
	// GUI toolkits (Cocoa, GTK, Win32) must be driven from the main thread: keep main() on it.
	runtime.LockOSThread()
}

// settingsLauncher starts the settings window process, one at a time.
type settingsLauncher struct {
	cfgPath string
	mu      sync.Mutex
	running bool
}

func newSettingsLauncher(cfgPath string) *settingsLauncher {
	return &settingsLauncher{cfgPath: cfgPath}
}

// Open starts the settings window, unless it is already open.
func (l *settingsLauncher) Open() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		log.Printf("settings window: %v", err)
		return
	}
	cmd := exec.Command(exe, "-settings", "-config", l.cfgPath)
	if err := cmd.Start(); err != nil {
		log.Printf("settings window: %v", err)
		return
	}
	l.running = true
	go func() {
		_ = cmd.Wait()
		l.mu.Lock()
		l.running = false
		l.mu.Unlock()
	}()
}

// showSettings opens the settings window in this process and blocks until it is closed. Without a
// usable web engine (e.g. no display) it falls back to the default browser via a 0600 local redirect
// file so the session token never appears in CLI arguments (ps / /proc/<pid>/cmdline).
func showSettings(cfgPath, panel string) {
	if err := settingsWindow(panel); err != nil {
		log.Printf("settings window: %v; opening the browser instead", err)
		target, err := writePanelRedirect(cfgPath, panel)
		if err != nil {
			log.Printf("open browser redirect: %v", err)
			return
		}
		if err := openURL(target); err != nil {
			log.Printf("open browser: %v", err)
		}
	}
}

func panelRedirectPath(cfgPath string) string {
	return filepath.Join(filepath.Dir(cfgPath), "open-panel.html")
}

func writePanelRedirect(cfgPath, panel string) (string, error) {
	path := panelRedirectPath(cfgPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	doc := "<!doctype html><meta charset=\"utf-8\"><meta http-equiv=\"refresh\" content=\"0;url=" +
		html.EscapeString(panel) + "\"><title>Bridge stampanti ZenShop</title>\n"
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
