//go:build !windows && !darwin

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// xdgAutostart writes ~/.config/autostart/zenshop-printbridge.desktop (freedesktop autostart, honoured
// by GNOME, KDE, XFCE, Cinnamon, ...). It knows the two ways the bridge is shipped on Linux:
//   - AppImage: the binary runs from a mount point that changes at every start, so the entry starts
//     the .AppImage file itself ($APPIMAGE);
//   - Flatpak: the entry runs "flatpak run <app id>" and goes to the host's ~/.config/autostart (the
//     sandbox's $XDG_CONFIG_HOME is private; the manifest grants xdg-config/autostart).
type xdgAutostart struct{}

func newAutostart() Autostart { return xdgAutostart{} }

func xdgAutostartPath() (string, error) {
	var dir string
	if os.Getenv("FLATPAK_ID") != "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	} else {
		var err error
		if dir, err = os.UserConfigDir(); err != nil { // $XDG_CONFIG_HOME or ~/.config
			return "", err
		}
	}
	return filepath.Join(dir, "autostart", "zenshop-printbridge.desktop"), nil
}

// desktopQuote quotes an argument for a Desktop Entry Exec line (\ " ` $ escaped).
func desktopQuote(arg string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(arg) + `"`
}

// launchCommand is the Exec line that starts this copy of the bridge at login.
func launchCommand() (string, error) {
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		return "flatpak run " + desktopQuote(id), nil
	}
	if appImage := os.Getenv("APPIMAGE"); appImage != "" {
		return desktopQuote(appImage), nil
	}
	exe, err := executablePath()
	if err != nil {
		return "", err
	}
	return desktopQuote(exe), nil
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
	command, err := launchCommand()
	if err != nil {
		return err
	}
	icon := "zenshop-printbridge"
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		icon = id // the Flatpak exports its icon under the app id
	}
	entry := "[Desktop Entry]\nType=Application\nName=ZenShop Print Bridge\n" +
		"Comment=Bridge di stampa etichette per ZenShop\nExec=" + command + "\nIcon=" + icon + "\n" +
		"Terminal=false\nX-GNOME-Autostart-enabled=true\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(entry), 0o644)
}
