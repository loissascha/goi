//go:build !android && !sdl3

package webview

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// GTK3 and WebKitGTK 4.1. Resolve the dependency tree through one local
// handle. GTK4 has neither GdkOffscreenWindow nor writable GdkEvents.
var gtk struct {
	initCheck                                               func(uintptr, uintptr) int32
	iterate                                                 func(uintptr, int32) int32
	wakeup, destroy, show, unref, flush                     func(uintptr)
	connect                                                 func(uintptr, string, uintptr, uintptr, uintptr, uint32) uintptr
	ref, window, surface, settings, seat, pointer, keyboard func(uintptr) uintptr
	offscreen, context, display                             func() uintptr
	sandbox, acceleration                                   func(uintptr, int32)
	view                                                    func(uintptr) uintptr
	add, unmap                                              func(uintptr, uintptr)
	size                                                    func(uintptr, int32, int32)
	zoom                                                    func(uintptr, float64)
	mapImage                                                func(uintptr, uintptr) uintptr
	width, height, stride, format                           func(uintptr) int32
	data                                                    func(uintptr) *byte
	url, title                                              func(uintptr) string
	loading, canBack, canForward                            func(uintptr) int32
	back, forward, reload, stop                             func(uintptr)
	load                                                    func(uintptr, string)
	html                                                    func(uintptr, string, uintptr)
	eval                                                    func(uintptr, string, int, uintptr, uintptr, uintptr, uintptr, uintptr)
	evalWorld                                               func(uintptr, string, int, string, uintptr, uintptr, uintptr, uintptr)
	finish                                                  func(uintptr, uintptr, uintptr) uintptr
	isString                                                func(uintptr) int32
	toString                                                func(uintptr) *byte
	free                                                    func(*byte)
	insert                                                  func(uintptr, string, string)
	edit                                                    func(uintptr, string)
	eventNew                                                func(int32) unsafe.Pointer
	eventFree                                               func(unsafe.Pointer)
	device                                                  func(unsafe.Pointer, uintptr)
	event, focus                                            func(uintptr, unsafe.Pointer) int32
	keyval                                                  func(uint32) uint32
	keymap                                                  func(uintptr) uintptr
	entries                                                 func(uintptr, uint32, **keymapKey, *int32) int32
	networkError                                            func() uint32
}

func loadGTK() error {
	lib, err := purego.Dlopen("libwebkit2gtk-4.1.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return fmt.Errorf("webview: install WebKitGTK 4.1: %w", err)
	}
	for name, fn := range map[string]any{
		"webkit_network_error_quark": &gtk.networkError,
		"gdk_keymap_get_for_display": &gtk.keymap, "gdk_keymap_get_entries_for_keyval": &gtk.entries,
		"gtk_init_check": &gtk.initCheck, "g_main_context_iteration": &gtk.iterate, "g_main_context_wakeup": &gtk.wakeup,
		"g_signal_connect_data": &gtk.connect, "g_object_ref": &gtk.ref, "g_object_unref": &gtk.unref,
		"gtk_offscreen_window_new": &gtk.offscreen, "gtk_offscreen_window_get_surface": &gtk.surface,
		"gtk_container_add": &gtk.add, "gtk_widget_show_all": &gtk.show, "gtk_widget_destroy": &gtk.destroy,
		"gtk_widget_set_size_request": &gtk.size, "gtk_widget_get_window": &gtk.window,
		"cairo_surface_map_to_image": &gtk.mapImage, "cairo_surface_unmap_image": &gtk.unmap,
		"cairo_surface_flush": &gtk.flush, "cairo_image_surface_get_width": &gtk.width,
		"cairo_image_surface_get_height": &gtk.height, "cairo_image_surface_get_stride": &gtk.stride,
		"cairo_image_surface_get_format": &gtk.format, "cairo_image_surface_get_data": &gtk.data,
		"webkit_web_context_new_ephemeral": &gtk.context, "webkit_web_context_set_sandbox_enabled": &gtk.sandbox,
		"webkit_web_view_new_with_context": &gtk.view, "webkit_web_view_get_settings": &gtk.settings,
		"webkit_settings_set_hardware_acceleration_policy": &gtk.acceleration, "webkit_web_view_set_zoom_level": &gtk.zoom,
		"webkit_web_view_get_uri": &gtk.url, "webkit_web_view_get_title": &gtk.title, "webkit_web_view_is_loading": &gtk.loading,
		"webkit_web_view_can_go_back": &gtk.canBack, "webkit_web_view_can_go_forward": &gtk.canForward,
		"webkit_web_view_go_back": &gtk.back, "webkit_web_view_go_forward": &gtk.forward,
		"webkit_web_view_reload": &gtk.reload, "webkit_web_view_stop_loading": &gtk.stop,
		"webkit_web_view_load_uri": &gtk.load, "webkit_web_view_load_html": &gtk.html,
		"webkit_web_view_evaluate_javascript":        &gtk.eval,
		"webkit_web_view_evaluate_javascript_finish": &gtk.finish, "jsc_value_is_string": &gtk.isString,
		"jsc_value_to_string": &gtk.toString, "g_free": &gtk.free,
		"webkit_web_view_execute_editing_command_with_argument": &gtk.insert,
		"webkit_web_view_execute_editing_command":               &gtk.edit,
		"gdk_display_get_default":                               &gtk.display, "gdk_display_get_default_seat": &gtk.seat,
		"gdk_seat_get_pointer": &gtk.pointer, "gdk_seat_get_keyboard": &gtk.keyboard,
		"gdk_event_new": &gtk.eventNew, "gdk_event_free": &gtk.eventFree, "gdk_event_set_device": &gtk.device,
		"gtk_widget_event": &gtk.event, "gtk_widget_send_focus_change": &gtk.focus, "gdk_unicode_to_keyval": &gtk.keyval,
	} {
		addr, e := purego.Dlsym(lib, name)
		if e != nil {
			return fmt.Errorf("webview: WebKitGTK 4.1 (%s): %w", name, e)
		}
		purego.RegisterFunc(fn, addr)
		if name == "webkit_web_view_evaluate_javascript" {
			purego.RegisterFunc(&gtk.evalWorld, addr)
		}
	}
	if gtk.initCheck(0, 0) == 0 {
		return errors.New("webview: GTK could not open display")
	}
	return nil
}

// One process-wide GTK thread. Block in GLib between events, including
// while idle. Never iterate the context on a Goi render thread.
var jobs = make(chan func(), 64)

func post(f func()) {
	jobs <- f
	gtk.wakeup(0)
}

var startGTK = sync.OnceValue(func() error {
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		err := loadGTK()
		ready <- err
		if err != nil {
			return
		}
		connectSignals()
		for {
			select {
			case f := <-jobs:
				f()
				gtk.iterate(0, 0)
			default:
				gtk.iterate(0, 1)
			}
		}
	}()
	return <-ready
})
