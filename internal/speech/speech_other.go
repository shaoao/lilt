//go:build !darwin

package speech

// speak is silent until Lilt gains a voice on this platform: Windows will
// speak through SAPI and Linux through speech-dispatcher, behind the same
// interface, without a change in the app around it.
func speak(text, voice string, rate int) func() { return func() {} }

// Voices lists no voices where the platform has none wired yet.
func Voices() []Voice { return nil }

// DefaultVoice is empty where there is no voice to choose.
func DefaultVoice() string { return "" }
