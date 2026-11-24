package main

import (
	_ "embed"
	"log"

	"fyne.io/systray"
)

//go:embed assets/tray-template.png
var trayTemplatePNG []byte // macOS menu bar: black on transparent, tinted by the system

type trayOptions struct {
	Panel     string // URL of the bridge panel
	Listen    string // address the bridge listens on
	Autostart Autostart
}

// runTray shows the status bar icon and blocks until "Quit" (it must run on the main goroutine).
func runTray(o trayOptions, onExit func()) {
	systray.Run(func() { trayReady(o) }, onExit)
}

func trayReady(o trayOptions) {
	systray.SetTemplateIcon(trayTemplatePNG, trayIcon)
	systray.SetTooltip("Bridge stampanti ZenShop · " + o.Listen)

	title := systray.AddMenuItem("Bridge stampanti ZenShop "+version, "")
	title.Disable()
	listening := systray.AddMenuItem("In ascolto su "+o.Listen, "")
	listening.Disable()
	systray.AddSeparator()
	open := systray.AddMenuItem("Apri pannello", "Configura le stampanti del bridge")
	auto := systray.AddMenuItemCheckbox("Avvia all'accesso", "Avvia il bridge quando accedi al computer", o.Autostart.Enabled())
	systray.AddSeparator()
	quit := systray.AddMenuItem("Esci", "Chiudi il bridge: il backoffice non potrà più stampare")

	go func() {
		for {
			select {
			case <-open.ClickedCh:
				if err := openURL(o.Panel); err != nil {
					log.Printf("open panel: %v", err)
				}
			case <-auto.ClickedCh:
				want := !auto.Checked()
				if err := o.Autostart.SetEnabled(want); err != nil {
					log.Printf("autostart: %v", err)
					continue
				}
				if want {
					auto.Check()
				} else {
					auto.Uncheck()
				}
			case <-quit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}
