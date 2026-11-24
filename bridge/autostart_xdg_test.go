//go:build !windows && !darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestXDGAutostartTogglesTheDesktopEntry(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("FLATPAK_ID", "")
	t.Setenv("APPIMAGE", "")
	a := newAutostart()
	if a.Enabled() {
		t.Fatal("enabled before being turned on")
	}
	if err := a.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart", "zenshop-printbridge.desktop")
	data, err := os.ReadFile(path)
	if err != nil || !a.Enabled() {
		t.Fatalf("entry not written: %v", err)
	}
	exe, _ := executablePath()
	if !strings.Contains(string(data), "Exec=\""+exe+"\"\n") {
		t.Fatalf("Exec line does not start this binary:\n%s", data)
	}
	if err := a.SetEnabled(false); err != nil || a.Enabled() {
		t.Fatalf("entry not removed: %v", err)
	}
	if err := a.SetEnabled(false); err != nil {
		t.Fatalf("turning off twice must not fail: %v", err)
	}
}

func TestLaunchCommandForAppImageAndFlatpak(t *testing.T) {
	t.Setenv("FLATPAK_ID", "")
	t.Setenv("APPIMAGE", "/home/u/Apps/ZenShop Print Bridge.AppImage")
	if got, _ := launchCommand(); got != `"/home/u/Apps/ZenShop Print Bridge.AppImage"` {
		t.Fatalf("AppImage: %s", got)
	}
	t.Setenv("FLATPAK_ID", "com.zenshop.PrintBridge")
	if got, _ := launchCommand(); got != `flatpak run "com.zenshop.PrintBridge"` {
		t.Fatalf("Flatpak: %s", got)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".var", "app", "com.zenshop.PrintBridge", "config"))
	a := newAutostart()
	pa, ok := a.(portalAutostart)
	if !ok {
		t.Fatalf("Flatpak must use portalAutostart, got %T", a)
	}
	if pa.Enabled() {
		t.Fatal("portalAutostart should start disabled")
	}
	if err := pa.setState(true); err != nil || !pa.Enabled() {
		t.Fatalf("portalAutostart state enable failed: %v", err)
	}
	// Verify no host ~/.config/autostart file was created.
	if _, err := os.Stat(filepath.Join(home, ".config", "autostart", "zenshop-printbridge.desktop")); !os.IsNotExist(err) {
		t.Fatal("Flatpak autostart must not write to host ~/.config/autostart")
	}
	if err := pa.setState(false); err != nil || pa.Enabled() {
		t.Fatalf("portalAutostart state disable failed: %v", err)
	}
}

func TestDesktopQuoteAndFlatpakIDValidation(t *testing.T) {
	q, err := desktopQuote(`/opt/100% "bridge"/app`)
	if err != nil || q != `"/opt/100%% \"bridge\"/app"` {
		t.Fatalf("desktopQuote = (%q, %v)", q, err)
	}
	if _, err := desktopQuote("/opt/app\nExec=evil"); err == nil {
		t.Fatal("newline in Exec argument must be rejected")
	}
	t.Setenv("FLATPAK_ID", "com.evil\nExec=sh")
	if _, err := launchCommand(); err == nil {
		t.Fatal("malicious FLATPAK_ID must be rejected")
	}
}
