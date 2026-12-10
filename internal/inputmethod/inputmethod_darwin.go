//go:build darwin

// Package inputmethod switches the system's keyboard input source for the
// seconds a text field is focused. Lilt asks for English spellings, so a
// learner should not have to remember to leave a Chinese input method before
// typing; the field does it, and the source that was in use comes back when
// the field is left.
//
// The calls go through purego rather than cgo, so the universal .app is built
// with CGO_ENABLED=0 like the rest of the app and still carries the feature.
package inputmethod

import (
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
)

const (
	kCFStringEncodingUTF8 = 0x08000100
	rtldLazy              = 1
)

var (
	once    sync.Once
	ready   bool
	mu      sync.Mutex
	saved   uintptr
	cfFree  func(cf uintptr)
	tisCur  func() uintptr
	tisLang func(lang uintptr) uintptr
	tisPick func(src uintptr) int32
	newStr  func(alloc uintptr, cstr *byte, encoding uint32) uintptr
)

func load() {
	defer func() {
		if !ready {
			// A missing framework must not take the app down; the fields
			// simply keep whatever source the learner already has.
			tisPick = nil
		}
	}()
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", rtldLazy)
	if err != nil {
		return
	}
	hit, err := purego.Dlopen("/System/Library/Frameworks/Carbon.framework/Frameworks/HIToolbox.framework/HIToolbox", rtldLazy)
	if err != nil {
		return
	}
	sym := func(h uintptr, name string) uintptr {
		p, err := purego.Dlsym(h, name)
		if err != nil {
			return 0
		}
		return p
	}
	rel := sym(cf, "CFRelease")
	cur := sym(hit, "TISCopyCurrentKeyboardInputSource")
	lang := sym(hit, "TISCopyInputSourceForLanguage")
	pick := sym(hit, "TISSelectInputSource")
	str := sym(cf, "CFStringCreateWithCString")
	if rel == 0 || cur == 0 || lang == 0 || pick == 0 || str == 0 {
		return
	}
	purego.RegisterFunc(&cfFree, rel)
	purego.RegisterFunc(&newStr, str)
	purego.RegisterFunc(&tisCur, cur)
	purego.RegisterFunc(&tisLang, lang)
	purego.RegisterFunc(&tisPick, pick)
	ready = true
}

// English switches to the English keyboard layout, remembering the source
// that was in use. Selecting English when it is already current is harmless;
// the saved source is put back by Restore either way.
func English() {
	once.Do(load)
	if !ready {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if saved != 0 {
		return
	}
	cur := tisCur()
	if cur == 0 {
		return
	}
	saved = cur
	lang, err := syscall.BytePtrFromString("en")
	if err != nil {
		return
	}
	// kCFAllocatorDefault is NULL; the string is released as soon as the
	// source that answers with it has been copied.
	name := newStr(0, lang, kCFStringEncodingUTF8)
	if name == 0 {
		return
	}
	src := tisLang(name)
	cfFree(name)
	if src == 0 {
		return
	}
	tisPick(src)
	cfFree(src)
}

// Restore puts back the source that was in use before English.
func Restore() {
	if !ready {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if saved == 0 {
		return
	}
	tisPick(saved)
	cfFree(saved)
	saved = 0
}
