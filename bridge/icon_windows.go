//go:build windows

package main

import _ "embed"

//go:embed assets/icon.ico
var trayIcon []byte // the Windows notification area wants an .ico
