package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// Вид задается программе, а не окну: его берут все окна, их списки и системные вопросы.
static void paintApp(int theme) {
	void (^paint)(void) = ^{
		NSAppearanceName name = theme == 1 ? NSAppearanceNameAqua : NSAppearanceNameDarkAqua;
		NSApplication.sharedApplication.appearance = theme ? [NSAppearance appearanceNamed:name] : nil;
	};
	if (NSThread.isMainThread) paint(); else dispatch_async(dispatch_get_main_queue(), paint);
}
*/
import "C"

func paintApp(theme string) {
	C.paintApp(map[string]C.int{themeLight: 1, themeDark: 2}[theme])
}
