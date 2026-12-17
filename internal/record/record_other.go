//go:build !darwin

package record

import "errors"

// Session is one microphone recording. Only macOS has a recorder today;
// elsewhere the reading page explains that recording is unavailable.
type Session struct {
	path string
}

// Authorize reports whether microphone recording can start on this device.
func Authorize() error {
	return errors.New("当前设备不支持录音")
}

// Begin starts a recording. On this platform it always fails cleanly.
func Begin() (*Session, error) {
	return nil, errors.New("当前设备不支持录音")
}

// Path is the temporary WAV file being written.
func (s *Session) Path() string { return s.path }

// Stop ends the recording and finalises the file.
func (s *Session) Stop() {}

// Remove stops and deletes the temporary recording.
func (s *Session) Remove() {}
