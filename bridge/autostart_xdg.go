//go:build !windows && !darwin

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// xdgAutostart writes $XDG_CONFIG_HOME/autostart/zenshop-printbridge.desktop (freedesktop autostart,
// honoured by GNOME, KDE, XFCE, Cinnamon, ...).
type xdgAutostart struct{}

func newAutostart() Autostart { return xdgAutostart{} }

func xdgAutostartPath() (string, error) {
	dir, err := os.UserConfigDir() // $XDG_CONFIG_HOME or ~/.config
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", "zenshop-printbridge.desktop"), nil
}

func (xdgAutostart) Enabled() bool {
	path, err := xdgAutostartPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func (xdgAutostart) SetEnabled(on bool) error {
	path, err := xdgAutostartPath()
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
	// Desktop Entry quoting: the path in double quotes, with \ " ` $ escaped.
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(exe) + `"`
	entry := "[Desktop Entry]\nType=Application\nName=ZenShop Print Bridge\n" +
		"Comment=Bridge di stampa etichette per ZenShop\nExec=" + quoted + "\nIcon=zenshop-printbridge\n" +
		"Terminal=false\nX-GNOME-Autostart-enabled=true\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(entry), 0o644)
}
