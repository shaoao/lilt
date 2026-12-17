//go:build darwin

package record

import (
	"os"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

// TestLiveRecord records a real second of microphone audio. It is opt-in
// because it asks the system for microphone access.
func TestLiveRecord(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1 to record from the microphone")
	}
	if err := Authorize(); err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	s, err := Begin()
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	time.Sleep(1200 * time.Millisecond)
	s.Stop()
	path := s.Path()
	defer s.Remove()
	dur, err := WAVDuration(path)
	if err != nil {
		t.Fatalf("WAVDuration: %v", err)
	}
	if dur < 0.8 || dur > 3 {
		t.Fatalf("recorded duration = %.2fs, want about 1.2s", dur)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() > 256<<10 {
		t.Fatalf("recording is %d bytes for %.1fs; want small files", st.Size(), dur)
	}
	t.Logf("recorded %.2fs in %d bytes at %s", dur, st.Size(), path)
}

func TestLiveRequestMicAccess(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1 to ask the system for microphone access")
	}
	if err := Authorize(); err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	media := nsString("soun")
	ok, answered := requestMicAccess(objc.ID(objc.GetClass("AVCaptureDevice")), media)
	if !answered || !ok {
		t.Fatalf("requestMicAccess = granted %v, answered %v", ok, answered)
	}
}
