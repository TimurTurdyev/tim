//go:build mcp

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include <stdlib.h>

static WKWebView *webIn(NSView *v) {
	if ([v isKindOfClass:[WKWebView class]]) return (WKWebView *)v;
	for (NSView *s in v.subviews) { WKWebView *w = webIn(s); if (w) return w; }
	return nil;
}
static void shot(void *win, const char *path, int dark) {
	NSString *to = [NSString stringWithUTF8String:path];
	NSWindow *w = (__bridge NSWindow *)win;
	dispatch_async(dispatch_get_main_queue(), ^{
		w.appearance = [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 300 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
			[webIn(w.contentView) takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *img, NSError *err) {
				if (!img) { NSLog(@"снимок: %@", err); return; }
				NSBitmapImageRep *r = [NSBitmapImageRep imageRepWithData:img.TIFFRepresentation];
				[[r representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:to atomically:YES];
			}];
		});
	});
}
*/
import "C"

import (
	"strings"
	"unsafe"
)

func init() {
	extra = func(a *desk, what, arg string) {
		win := a.win
		if strings.HasPrefix(what, "menu-") {
			win = a.menu
		}
		p := C.CString(arg)
		defer C.free(unsafe.Pointer(p))
		dark := C.int(1)
		if strings.HasSuffix(what, "-light") {
			dark = 0
		}
		C.shot(win.NativeWindow(), p, dark)
	}
}
