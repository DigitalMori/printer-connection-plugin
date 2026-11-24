//go:build darwin

package main

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// launchAgent writes ~/Library/LaunchAgents/com.zenshop.printbridge.plist, run by launchd at login.
type launchAgent struct{}

func newAutostart() Autostart { return launchAgent{} }

func launchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", "com.zenshop.printbridge.plist"), nil
}

func (launchAgent) Enabled() bool {
	path, err := launchAgentPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func (launchAgent) SetEnabled(on bool) error {
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := executablePath()
	if err != nil {
		return err
	}
	var b strings.Builder
	if err := xml.EscapeText(&b, []byte(exe)); err != nil {
		return err
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>com.zenshop.printbridge</string>
  <key>ProgramArguments</key><array><string>` + b.String() + `</string></array>
  <key>RunAtLoad</key><true/>
  <key>ProcessType</key><string>Interactive</string>
</dict>
</plist>
`
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(plist), 0o644)
}
