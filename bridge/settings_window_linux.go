//go:build linux

package main

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <stdlib.h>
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>

// A GTK window holding a WebKitGTK view on url; returns when the window is closed (1: no display).
static int zs_settings_window(const char *app_id, const char *title, const char *url, int width, int height,
                              const void *icon, gsize icon_len) {
	g_set_prgname(app_id); // Wayland app id / X11 WM_CLASS: matches the .desktop file, so the shell shows our icon
	if (!gtk_init_check(NULL, NULL)) return 1;

	GtkWidget *win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
	gtk_window_set_title(GTK_WINDOW(win), title);
	gtk_window_set_default_size(GTK_WINDOW(win), width, height);
	gtk_window_set_position(GTK_WINDOW(win), GTK_WIN_POS_CENTER);

	GdkPixbufLoader *loader = gdk_pixbuf_loader_new();
	if (gdk_pixbuf_loader_write(loader, icon, icon_len, NULL) && gdk_pixbuf_loader_close(loader, NULL)) {
		GdkPixbuf *pixbuf = gdk_pixbuf_loader_get_pixbuf(loader);
		if (pixbuf) gtk_window_set_icon(GTK_WINDOW(win), pixbuf);
	} else {
		gdk_pixbuf_loader_close(loader, NULL);
	}
	g_object_unref(loader);

	GtkWidget *view = webkit_web_view_new();
	gtk_container_add(GTK_CONTAINER(win), view);
	g_signal_connect(win, "destroy", G_CALLBACK(gtk_main_quit), NULL);
	webkit_web_view_load_uri(WEBKIT_WEB_VIEW(view), url);
	gtk_widget_show_all(win);
	gtk_main();
	return 0;
}
*/
import "C"

import (
	_ "embed"
	"errors"
	"os"
	"unsafe"
)

//go:embed assets/icon.png
var appIconPNG []byte // window icon (title bar, task switcher)

// settingsWindow shows the panel in a GTK window with WebKitGTK (API 4.1).
func settingsWindow(url string) error {
	appID := "zenshop-printbridge"
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		appID = id // the Flatpak exports its .desktop file under the app id
	}
	cAppID, cTitle, cURL := C.CString(appID), C.CString(settingsTitle), C.CString(url)
	defer C.free(unsafe.Pointer(cAppID))
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cURL))
	icon := C.CBytes(appIconPNG)
	defer C.free(icon)
	if C.zs_settings_window(cAppID, cTitle, cURL, settingsWidth, settingsHeight, icon, C.gsize(len(appIconPNG))) != 0 {
		return errors.New("no display available")
	}
	return nil
}
