//go:build !windows && !darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// xdgAutostart writes ~/.config/autostart/zenshop-printbridge.desktop (freedesktop autostart, honoured
// by GNOME, KDE, XFCE, Cinnamon, ...) for native binaries, .deb/.rpm and AppImages ($APPIMAGE).
// Inside a Flatpak sandbox, portalAutostart uses org.freedesktop.portal.Background instead so the
// Flatpak needs no filesystem access to the host's ~/.config/autostart directory.
type xdgAutostart struct{}

func newAutostart() Autostart {
	if os.Getenv("FLATPAK_ID") != "" {
		return portalAutostart{}
	}
	return xdgAutostart{}
}

func xdgAutostartPath() (string, error) {
	dir, err := os.UserConfigDir() // $XDG_CONFIG_HOME or ~/.config
	if err != nil {
		return "", err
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

// portalAutostart manages login autostart inside a Flatpak sandbox via the XDG Background Portal
// (org.freedesktop.portal.Background), avoiding direct write access to the host's autostart dir.
type portalAutostart struct{}

func portalAutostartStatePath() (string, error) {
	dir, err := os.UserConfigDir() // private sandbox $XDG_CONFIG_HOME
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "zenshop-printbridge", "autostart.enabled"), nil
}

func (portalAutostart) Enabled() bool {
	path, err := portalAutostartStatePath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func (portalAutostart) setState(on bool) error {
	path, err := portalAutostartStatePath()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte("1\n"), 0o600)
}

func (p portalAutostart) SetEnabled(on bool) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("session bus: %w", err)
	}
	tok := "pb_" + newID()
	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	expectedPath := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + tok)

	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath(expectedPath),
		dbus.WithMatchInterface("org.freedesktop.portal.Request"),
		dbus.WithMatchMember("Response"),
	); err != nil {
		return err
	}
	defer func() {
		_ = conn.RemoveMatchSignal(
			dbus.WithMatchObjectPath(expectedPath),
			dbus.WithMatchInterface("org.freedesktop.portal.Request"),
			dbus.WithMatchMember("Response"),
		)
	}()

	ch := make(chan *dbus.Signal, 1)
	conn.Signal(ch)
	defer conn.RemoveSignal(ch)

	opts := map[string]dbus.Variant{
		"handle_token":     dbus.MakeVariant(tok),
		"reason":           dbus.MakeVariant("Avvia il bridge stampanti ZenShop in background all'accesso"),
		"autostart":        dbus.MakeVariant(on),
		"background":       dbus.MakeVariant(on),
		"dbus-activatable": dbus.MakeVariant(false),
	}
	if on {
		opts["commandline"] = dbus.MakeVariant([]string{"zenshop-printbridge"})
	}

	obj := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	var handle dbus.ObjectPath
	if err := obj.Call("org.freedesktop.portal.Background.RequestBackground", 0, "", opts).Store(&handle); err != nil {
		return fmt.Errorf("portale Background non disponibile: %w", err)
	}

	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	for {
		select {
		case sig := <-ch:
			if sig == nil || sig.Path != handle || len(sig.Body) < 2 {
				continue
			}
			code, ok := sig.Body[0].(uint32)
			if !ok {
				return errors.New("risposta non valida dal portale Background")
			}
			if code != 0 {
				return fmt.Errorf("richiesta autostart rifiutata dal portale (codice %d)", code)
			}
			granted := on
			if results, ok := sig.Body[1].(map[string]dbus.Variant); ok {
				if v, exists := results["autostart"]; exists {
					if b, ok := v.Value().(bool); ok {
						granted = b
					}
				}
			}
			return p.setState(granted)
		case <-timer.C:
			return errors.New("timeout in attesa della risposta del portale Background")
		}
	}
}
