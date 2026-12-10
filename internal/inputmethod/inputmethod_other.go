//go:build !darwin

// Package inputmethod switches the system's keyboard input source for the
// seconds a text field is focused. Only macOS needs the switch; elsewhere
// the two calls are no-ops.
package inputmethod

// English is a no-op outside macOS.
func English() {}

// Restore is a no-op outside macOS.
func Restore() {}
