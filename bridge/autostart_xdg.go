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

// desktopQuote quotes an argument for a Desktop Entry Exec line (\ " ` $ escaped, % doubled),
// rejecting control characters that could inject extra lines/keys into the .desktop file.
func desktopQuote(arg string) (string, error) {
	if strings.ContainsAny(arg, "\r\n\x00") {
		return "", errors.New("percorso di avvio non valido (caratteri di controllo)")
	}
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`).Replace(arg)
	return `"` + escaped + `"`, nil
}

func isValidFlatpakID(id string) bool {
	if len(id) < 3 || len(id) > 255 || !strings.Contains(id, ".") ||
		strings.HasPrefix(id, ".") || strings.HasSuffix(id, ".") || strings.HasPrefix(id, "-") {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// launchCommand is the Exec line that starts this copy of the bridge at login.
func launchCommand() (string, error) {
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		if !isValidFlatpakID(id) {
			return "", errors.New("FLATPAK_ID non valido")
		}
		q, err := desktopQuote(id)
		if err != nil {
			return "", err
		}
		return "flatpak run " + q, nil
	}
	if appImage := os.Getenv("APPIMAGE"); appImage != "" {
		return desktopQuote(appImage)
	}
	exe, err := executablePath()
	if err != nil {
		return "", err
	}
	return desktopQuote(exe)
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
	if id := os.Getenv("FLATPAK_ID"); isValidFlatpakID(id) {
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
