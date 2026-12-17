package speecher

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestLiveReadFullWithSynthVoice(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if os.Getenv("LILT_LIVE") != "1" {
		t.Skip("set LILT_LIVE=1 to call speecher.org")
	}
	wavPath := t.TempDir() + "/speech.wav"
	cmd := exec.Command("/usr/bin/say", "-o", wavPath,
		"--data-format=LEI16@16000", "--file-format=WAVE",
		"I live in a block of flats in Swansea. Behind the block there is a yard.")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("say unavailable: %v %s", err, out)
	}
	audio, err := os.ReadFile(wavPath)
	if err != nil {
		t.Fatal(err)
	}
	text := "I live in a block of flats in Swansea. Behind the block there is a yard."
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := ReadFull(ctx, audio, "en", text, "https://speecher.org/zh/english/reading/a-bench-in-the-yard")
	if err != nil {
		t.Fatalf("ReadFull: %v", err)
	}
	if res.Total == 0 || len(res.Ops) == 0 {
		t.Fatalf("empty result: %+v", res)
	}
	if len(ParseTimes(res.Times)) == 0 {
		t.Fatalf("no word times: %+v", res.Times)
	}
	free, err := ReadFullFree(ctx, "https://speecher.org/zh/english/reading/a-bench-in-the-yard")
	if err != nil {
		t.Fatalf("ReadFullFree: %v", err)
	}
	_ = free
}
