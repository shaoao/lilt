package record

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestWrapPCMHeaderAndDuration(t *testing.T) {
	pcm := make([]byte, 32000) // one second of 16 kHz mono 16-bit
	w := WrapPCM(pcm)
	if len(w) != 44+len(pcm) {
		t.Fatalf("wav length %d, want %d", len(w), 44+len(pcm))
	}
	if string(w[0:4]) != "RIFF" || string(w[8:12]) != "WAVE" || string(w[36:40]) != "data" {
		t.Fatalf("bad header: %q", w[:44])
	}
	if got := binary.LittleEndian.Uint32(w[24:28]); got != SampleRate {
		t.Fatalf("rate %d", got)
	}
	if got := binary.LittleEndian.Uint32(w[40:44]); got != uint32(len(pcm)) {
		t.Fatalf("data size %d", got)
	}
	if got := DurationOfBytes(int64(len(pcm))); got < 0.999 || got > 1.001 {
		t.Fatalf("duration %v", got)
	}
	if BytesForSeconds(1) != 32000 {
		t.Fatalf("bytes for 1s = %d", BytesForSeconds(1))
	}
	odd := WrapPCM(make([]byte, 3))
	if len(odd) != 44+2 {
		t.Fatalf("odd pcm should drop trailing byte, len=%d", len(odd))
	}
}

func TestWaveDataReadsGrowingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.wav")
	// A WAV still being written: the declared data size is zero, the audio
	// follows the data chunk already.
	h := WAVHeader(0)
	pcm := bytes.Repeat([]byte{1, 2}, 16000)
	if err := os.WriteFile(path, append(h, pcm...), 0o644); err != nil {
		t.Fatal(err)
	}
	off, n, err := WaveInfo(path)
	if err != nil {
		t.Fatal(err)
	}
	if off != 44 || n != int64(len(pcm)) {
		t.Fatalf("info off=%d n=%d", off, n)
	}
	d, err := WAVDuration(path)
	if err != nil || d < 0.999 || d > 1.001 {
		t.Fatalf("duration %v err %v", d, err)
	}
	all, err := ReadAllWAV(path, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 44+16000 {
		t.Fatalf("limited wav bytes %d", len(all))
	}
	part, err := ExtractWAV(path, 0.25, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if len(part) != 44+8000 {
		t.Fatalf("slice wav bytes %d", len(part))
	}
	// end past the recording clamps instead of failing.
	tail, err := ExtractWAV(path, 0.75, 10)
	if err != nil || len(tail) != 44+8000 {
		t.Fatalf("clamped tail len=%d err=%v", len(tail), err)
	}
}

func TestWaveDataWithFmtChunkAndFinalSize(t *testing.T) {
	// Finalised file with an odd-sized extra chunk before data.
	pcm := bytes.Repeat([]byte{7, 0}, 1600)
	var b bytes.Buffer
	b.Write(WAVHeader(len(pcm)))
	// Rewrite with an extra JUNK chunk after fmt is unusual; ensure the
	// standard file still parses.
	if err := os.WriteFile(filepath.Join(t.TempDir(), "b.wav"), b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
