//go:build darwin

package record

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestFrameworksLoad(t *testing.T) {
	if err := loadFrameworks(); err != nil {
		t.Fatalf("AVFoundation/AVFAudio failed to load: %v", err)
	}
	if objc.GetClass("AVAudioRecorder") == 0 {
		t.Fatal("AVAudioRecorder missing after load")
	}
}

func TestAuthorizeNeedsBundle(t *testing.T) {
	// The test binary is not an .app; Authorize must answer with a clear
	// message instead of touching privacy-protected APIs.
	if err := Authorize(); err == nil {
		t.Fatal("Authorize in an unbundled binary should explain it needs Lilt.app")
	}
}
