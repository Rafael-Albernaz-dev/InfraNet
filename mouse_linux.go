//go:build linux && gtk3 && cgo

package main

/*
#cgo pkg-config: webkit2gtk-4.1
#include <webkit2/webkit2.h>

// WebKitGTK maps both thumb buttons to DOM button 0. Consume the pair
// before WebKit synthesizes a primary click, only in the receiving view.
static gboolean navigationButton(GtkWidget *view, GdkEventButton *event, gpointer unused) {
	if (event->button != 8 && event->button != 9) return FALSE;
	if (event->type == GDK_BUTTON_PRESS) {
		const char *script = event->button == 8
			? "document.dispatchEvent(new CustomEvent('infranet-navigation',{detail:{direction:'back'}}))"
			: "document.dispatchEvent(new CustomEvent('infranet-navigation',{detail:{direction:'forward'}}))";
		webkit_web_view_evaluate_javascript(WEBKIT_WEB_VIEW(view), script, -1, NULL, NULL, NULL, NULL, NULL);
	}
	return TRUE;
}

static void wireButtons(GtkWidget *widget, gpointer unused) {
	if (WEBKIT_IS_WEB_VIEW(widget)) {
		g_signal_connect(widget, "button-press-event", G_CALLBACK(navigationButton), NULL);
		g_signal_connect(widget, "button-release-event", G_CALLBACK(navigationButton), NULL);
	} else if (GTK_IS_CONTAINER(widget)) {
		gtk_container_foreach(GTK_CONTAINER(widget), wireButtons, NULL);
	}
}
*/
import "C"
import "github.com/wailsapp/wails/v3/pkg/application"

func wireMouse(win *application.WebviewWindow) {
	application.InvokeSync(func() {
		if handle := win.NativeWindow(); handle != nil {
			C.wireButtons((*C.GtkWidget)(handle), nil)
		}
	})
}
