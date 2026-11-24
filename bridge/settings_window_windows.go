//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// settingsWindow shows the panel in a Win32 window with WebView2 (the Edge engine, part of Windows 10/11).
func settingsWindow(url string) error {
	dataPath := ""
	if dir, err := os.UserConfigDir(); err == nil {
		dataPath = filepath.Join(dir, "zenshop-printbridge", "webview2")
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  dataPath,
		WindowOptions: webview2.WindowOptions{
			Title: settingsTitle, Width: settingsWidth, Height: settingsHeight, Center: true,
		},
	})
	if w == nil {
		return errors.New("WebView2 not available (install the Microsoft Edge WebView2 Runtime)")
	}
	defer w.Destroy()
	setWindowIcon(uintptr(w.Window()))
	w.Navigate(url)
	w.Run()
	return nil
}

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procCreateIconFromResEx = user32.NewProc("CreateIconFromResourceEx")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procSendMessage         = user32.NewProc("SendMessageW")
)

const (
	wmSetIcon   = 0x0080
	iconSmall   = 0
	iconBig     = 1
	smCxIcon    = 11
	smCxSmIcon  = 49
	iconVersion = 0x00030000
)

// setWindowIcon gives the window (title bar, taskbar, Alt+Tab) the bridge icon from the embedded .ico.
func setWindowIcon(hwnd uintptr) {
	for _, kind := range []struct{ which, metric uintptr }{{iconBig, smCxIcon}, {iconSmall, smCxSmIcon}} {
		size, _, _ := procGetSystemMetrics.Call(kind.metric)
		image := icoImage(trayIcon, int(size))
		if len(image) == 0 {
			continue
		}
		icon, _, _ := procCreateIconFromResEx.Call(uintptr(unsafe.Pointer(&image[0])), uintptr(len(image)),
			1, iconVersion, size, size, 0)
		if icon != 0 {
			procSendMessage.Call(hwnd, wmSetIcon, kind.which, icon)
		}
	}
}

// icoImage returns the image of an .ico file whose size is the smallest one >= want (else the largest).
func icoImage(ico []byte, want int) []byte {
	if len(ico) < 6 {
		return nil
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	var best []byte
	bestSize := 0
	for i := 0; i < count; i++ {
		entry := 6 + 16*i
		if entry+16 > len(ico) {
			break
		}
		size := int(ico[entry])
		if size == 0 {
			size = 256
		}
		length := int(binary.LittleEndian.Uint32(ico[entry+8:]))
		offset := int(binary.LittleEndian.Uint32(ico[entry+12:]))
		if offset < 0 || length <= 0 || offset+length > len(ico) {
			continue
		}
		better := best == nil ||
			(size >= want && (bestSize < want || size < bestSize)) ||
			(size < want && bestSize < want && size > bestSize)
		if better {
			best, bestSize = ico[offset:offset+length], size
		}
	}
	return best
}
