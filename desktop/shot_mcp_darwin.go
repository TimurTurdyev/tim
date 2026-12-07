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

// Настоящее нажатие: событие проходит путь AppKit и WebKit, а не создается на странице.
static void press(void *win, int code, const char *chars, int cmd, int shift) {
	NSString *s = [NSString stringWithUTF8String:chars];
	NSWindow *w = (__bridge NSWindow *)win;
	dispatch_async(dispatch_get_main_queue(), ^{
		WKWebView *web = webIn(w.contentView);
		if (code < 0) { [web.undoManager undo]; return; }
		if (w.firstResponder != web) [w makeFirstResponder:web];
		NSEventModifierFlags f = (cmd ? NSEventModifierFlagCommand : 0) | (shift ? NSEventModifierFlagShift : 0);
		for (int up = 0; up < 2; up++) {
			NSEvent *e = [NSEvent keyEventWithType:up ? NSEventTypeKeyUp : NSEventTypeKeyDown location:NSZeroPoint modifierFlags:f timestamp:NSProcessInfo.processInfo.systemUptime
				windowNumber:w.windowNumber context:nil characters:s charactersIgnoringModifiers:s isARepeat:NO keyCode:code];
			if (up) [web keyUp:e]; else if (!cmd || ![web performKeyEquivalent:e]) [web keyDown:e];
		}
	});
}
*/
import "C"

import (
	"strconv"
	"strings"
	"unsafe"
)

func init() {
	extra = func(a *desk, what, arg string) {
		win := a.win
		if strings.HasPrefix(what, "menu-") {
			win = a.menu
		}
		if strings.HasPrefix(what, "quick-") {
			win, what = a.quick, strings.TrimPrefix(what, "quick-")
		}
		if what == "press" { // код клавиши, символ, cmd, shift
			part := strings.SplitN(arg, "|", 4)
			code, err := strconv.Atoi(part[0])
			if err != nil || len(part) != 4 {
				return
			}
			chars := C.CString(part[1])
			defer C.free(unsafe.Pointer(chars))
			C.press(win.NativeWindow(), C.int(code), chars, C.int(len(part[2])), C.int(len(part[3])))
			return
		}
		switch what {
		case "close", "system-close":
			win.Close()
			return
		case "drop": // точка окна и пути: дальше тот же путь, что у брошенных из Finder
			part := strings.Split(arg, "|")
			x, _ := strconv.Atoi(part[0])
			y, _ := strconv.Atoi(part[1])
			a.win.InitiateFrontendDropProcessing(part[2:], x, y)
			return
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
