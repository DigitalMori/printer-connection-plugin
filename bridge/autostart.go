package main

import (
	"os"
	"path/filepath"
)

// Autostart starts the bridge when the user logs in. Each OS has its own mechanism:
// the Run registry key on Windows, a LaunchAgent on macOS, an XDG autostart entry on Linux.
type Autostart interface {
	Enabled() bool
	SetEnabled(on bool) error
}

const autostartName = "ZenShopPrintBridge"

// executablePath is the bridge's own binary, symlinks resolved, as started at login.
func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}
