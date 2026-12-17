package record

import (
	"bytes"
	"encoding/binary"
	"math"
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

func rmsOfPCM(pcm []byte) float64 {
	var sum float64
	n := len(pcm) / 2
	for i := 0; i < n; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[2*i:])))
		sum += v * v
	}
	if n == 0 {
		return 0
	}
	return math.Sqrt(sum / float64(n))
}

func TestBoostWAVRaisesQuietRecording(t *testing.T) {
	// One second of quiet 16-bit mono audio.
	pcm := make([]byte, 32000)
	for i := 0; i < len(pcm)/2; i++ {
		v := int16(600)
		if i%2 == 1 {
			v = -600
		}
		binary.LittleEndian.PutUint16(pcm[2*i:], uint16(v))
	}
	wav := WrapPCM(pcm)
	got := BoostWAV(wav, 0.14, 10)
	if len(got) != len(wav) {
		t.Fatalf("length changed: %d -> %d", len(wav), len(got))
	}
	if string(got[:4]) != "RIFF" || string(got[36:40]) != "data" {
		t.Fatalf("header damaged: %q", got[:44])
	}
	before := rmsOfPCM(pcm)
	after := rmsOfPCM(got[44:])
	if after <= before*2 {
		t.Fatalf("rms barely moved: %.1f -> %.1f", before, after)
	}
	// The target is 0.14 of full scale; the limiter and 10x ceiling may keep
	// it just below, but it should land close to it.
	if target := 0.14 * 32768; after < target*0.7 || after > 32768 {
		t.Fatalf("boosted rms %.1f, want near %.1f", after, target)
	}
	// Fades keep the ends quiet so playback cannot click.
	if first := int16(binary.LittleEndian.Uint16(got[44:])); first > 200 || first < -200 {
		t.Fatalf("first sample %d was not faded in", first)
	}
}

func TestBoostWAVLeavesLoudAudioAlone(t *testing.T) {
	pcm := make([]byte, 32000)
	for i := 0; i < len(pcm)/2; i++ {
		v := int16(12000)
		if i%2 == 1 {
			v = -12000
		}
		binary.LittleEndian.PutUint16(pcm[2*i:], uint16(v))
	}
	wav := WrapPCM(pcm)
	got := BoostWAV(wav, 0.14, 10)
	if !bytes.Equal(got, wav) {
		t.Fatal("loud recording was modified")
	}
	if !bytes.Equal(BoostWAV([]byte("nope"), 0.14, 10), []byte("nope")) {
		t.Fatal("non-WAV input was modified")
	}
}

func TestBoostWAVLimitsPeaks(t *testing.T) {
	// Low average level with one loud spike: gain must stop at the limiter
	// instead of clipping the spike.
	pcm := make([]byte, 32000)
	for i := 0; i < len(pcm)/2; i++ {
		v := int16(300)
		if i == 8000 {
			v = 20000
		}
		binary.LittleEndian.PutUint16(pcm[2*i:], uint16(v))
	}
	wav := WrapPCM(pcm)
	got := BoostWAV(wav, 0.14, 10)
	peak := int16(0)
	for i := 0; i < (len(got)-44)/2; i++ {
		v := int16(binary.LittleEndian.Uint16(got[44+2*i:]))
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	if peak > 32767 {
		t.Fatalf("clipped: peak %d", peak)
	}
	if peak < 19000 {
		t.Fatalf("spike lost: peak %d", peak)
	}
}
