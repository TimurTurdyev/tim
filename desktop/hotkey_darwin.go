package main

/*
#cgo LDFLAGS: -framework Carbon
#include <Carbon/Carbon.h>

// systemKey: сочетание занято самой macOS в настройках клавиатуры.
static int systemKey(int code, int mods) {
	CFArrayRef all = NULL;
	if (CopySymbolicHotKeys(&all) != noErr || !all) return 0;
	int found = 0;
	for (CFIndex i = 0; i < CFArrayGetCount(all) && !found; i++) {
		CFDictionaryRef d = CFArrayGetValueAtIndex(all, i);
		CFNumberRef c = CFDictionaryGetValue(d, kHISymbolicHotKeyCode), m = CFDictionaryGetValue(d, kHISymbolicHotKeyModifiers);
		CFBooleanRef on = CFDictionaryGetValue(d, kHISymbolicHotKeyEnabled);
		int code1 = -1, mods1 = -1;
		if (!c || !m || !on || !CFBooleanGetValue(on)) continue;
		CFNumberGetValue(c, kCFNumberIntType, &code1);
		CFNumberGetValue(m, kCFNumberIntType, &mods1);
		found = code1 == code && mods1 == mods;
	}
	CFRelease(all);
	return found;
}
static int claimKey(int code, int mods, EventHotKeyRef *ref) {
	EventHotKeyID id = {'timq', 1};
	return RegisterEventHotKey(code, mods, id, GetApplicationEventTarget(), kEventHotKeyExclusive, ref);
}
*/
import "C"

import (
	"errors"
	"fmt"
)

const (
	quickMods = C.controlKey | C.optionKey
	keyExists = -9878
)

// Коды клавиш по месту на клавиатуре: раскладка на них не влияет.
var keyCodes = map[string]int{"I": 34, "J": 38, "K": 40, "B": 11, "Y": 16}

// keyBusy: занято ли сочетание. Клавиша берется на миг и сразу отпускается, нажатия при этом не читаются.
// Обычное, не исключительное назначение в другой программе macOS не показывает.
func keyBusy(letter string) error {
	code, ok := keyCodes[letter]
	if !ok {
		return errors.New("такого сочетания в списке нет")
	}
	if C.systemKey(C.int(code), quickMods) != 0 {
		return errors.New("это сочетание занято macOS: настройки клавиатуры, сочетания клавиш")
	}
	free, err := claim(code, quickMods)
	if err != nil {
		return err
	}
	return free()
}

func claim(code, mods int) (func() error, error) {
	var ref C.EventHotKeyRef
	switch s := C.claimKey(C.int(code), C.int(mods), &ref); s {
	case 0:
	case keyExists:
		return nil, errors.New("это сочетание уже заняла другая программа")
	default:
		return nil, fmt.Errorf("macOS не дала проверить сочетание (%d)", int(s))
	}
	return func() error {
		if s := C.UnregisterEventHotKey(ref); s != 0 {
			return fmt.Errorf("сочетание не освободилось (%d)", int(s))
		}
		return nil
	}, nil
}
