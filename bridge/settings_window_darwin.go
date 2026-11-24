//go:build darwin

package main

import (
	"errors"

	webview "github.com/webview/webview_go"
)

// settingsWindow shows the panel in a Cocoa window with WKWebView (the app icon comes from the bundle).
func settingsWindow(url string) error {
	w := webview.New(false)
	if w == nil {
		return errors.New("WKWebView not available")
	}
	defer w.Destroy()
	w.SetTitle(settingsTitle)
	w.SetSize(settingsWidth, settingsHeight, webview.HintNone)
	w.Navigate(url)
	w.Run()
	return nil
}
