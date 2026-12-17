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
