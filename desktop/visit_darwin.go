package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
void visit(const char *address, double limit);
*/
import "C"

import (
	"runtime"
	"unsafe"
)

const canVisit = true

// openAsVisitor открывает страницу движком Safari и пишет ход в вывод. Из функции не выходит: процесс кончается сам.
func openAsVisitor(address string) {
	runtime.LockOSThread()
	to := C.CString(address)
	defer C.free(unsafe.Pointer(to))
	C.visit(to, C.double(visitLimit.Seconds()))
}
