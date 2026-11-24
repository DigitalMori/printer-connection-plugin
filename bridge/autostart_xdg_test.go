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
