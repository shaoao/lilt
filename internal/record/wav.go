// Package record captures microphone audio as a 16 kHz, 16-bit, mono WAV
// file for the reading page's pronunciation check. It exists so the reading
// page can use the same speech-checking service the site offers in a
// browser: the browser records with WebAudio and sends 16 kHz WAV chunks,
// and this package gives the app the same source.
//
// The audio goes to a temporary file that the caller removes when the check
// finishes, so a recording never adds to the learner's saved data. The WAV
// helpers in wav.go are pure Go and shared by every platform.
package record

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
)

const (
	// SampleRate is the rate the speech recogniser expects.
	SampleRate = 16000
	// Channels is mono.
	Channels = 1
	// Bits is 16-bit signed little-endian PCM.
	Bits = 16
	// BytesPerFrame is one sample in mono 16-bit.
	BytesPerFrame = Channels * Bits / 8
)

// WAVHeader returns the 44-byte RIFF/WAVE header for mono 16-bit PCM at
// SampleRate with dataLen bytes of audio.
func WAVHeader(dataLen int) []byte {
	if dataLen < 0 {
		dataLen = 0
	}
	h := make([]byte, 44)
	copy(h[0:4], "RIFF")
	binary.LittleEndian.PutUint32(h[4:8], uint32(36+dataLen))
	copy(h[8:12], "WAVE")
	copy(h[12:16], "fmt ")
	binary.LittleEndian.PutUint32(h[16:20], 16)
	binary.LittleEndian.PutUint16(h[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(h[22:24], Channels)
	binary.LittleEndian.PutUint32(h[24:28], SampleRate)
	binary.LittleEndian.PutUint32(h[28:32], SampleRate*Channels*Bits/8)
	binary.LittleEndian.PutUint16(h[32:34], Channels*Bits/8)
	binary.LittleEndian.PutUint16(h[34:36], Bits)
	copy(h[36:40], "data")
	binary.LittleEndian.PutUint32(h[40:44], uint32(dataLen))
	return h
}

// WrapPCM puts a WAV header in front of raw mono 16-bit PCM bytes. An odd
// trailing byte is dropped so the data length is always whole samples.
func WrapPCM(pcm []byte) []byte {
	if len(pcm)%2 != 0 {
		pcm = pcm[:len(pcm)-1]
	}
	out := make([]byte, 44+len(pcm))
	copy(out, WAVHeader(len(pcm)))
	copy(out[44:], pcm)
	return out
}

// DurationOfBytes is how many seconds a count of mono 16-bit PCM bytes is.
func DurationOfBytes(n int64) float64 {
	if n <= 0 {
		return 0
	}
	return float64(n) / (SampleRate * BytesPerFrame)
}

// BytesForSeconds is how many PCM bytes a duration spans.
func BytesForSeconds(sec float64) int64 {
	if sec <= 0 {
		return 0
	}
	return int64(math.Round(sec * SampleRate * BytesPerFrame))
}

// waveData locates the PCM data chunk in a WAV file. The size field is not
// trusted: a file still being recorded has it at zero until the recorder
// finalises the header, while the audio bytes already follow it.
func waveData(f *os.File, size int64) (dataOff int64, dataLen int64, ok bool) {
	if size < 12 {
		return 0, 0, false
	}
	head := make([]byte, 12)
	if _, err := f.ReadAt(head, 0); err != nil {
		return 0, 0, false
	}
	if string(head[0:4]) != "RIFF" || string(head[8:12]) != "WAVE" {
		return 0, 0, false
	}
	pos := int64(12)
	for pos+8 <= size {
		var ch [8]byte
		if _, err := f.ReadAt(ch[:], pos); err != nil {
			return 0, 0, false
		}
		id := string(ch[0:4])
		sz := int64(binary.LittleEndian.Uint32(ch[4:8]))
		body := pos + 8
		if id == "data" {
			end := size - body
			if end < 0 {
				end = 0
			}
			// Prefer the declared size when it is sane and the file is
			// finalised; otherwise take everything after the chunk header.
			if sz > 0 && body+sz <= size {
				end = sz
			}
			return body, end - end%BytesPerFrame, true
		}
		pos = body + sz + int64(sz&1)
	}
	return 0, 0, false
}

// WaveInfo reports the PCM data offset and available data bytes of a WAV
// file that may still be growing.
func WaveInfo(path string) (offset, length int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	off, n, ok := waveData(f, st.Size())
	if !ok {
		return 0, 0, errors.New("录音文件还没有写好")
	}
	return off, n, nil
}

// WAVDuration is the length in seconds of the audio already written to path.
func WAVDuration(path string) (float64, error) {
	_, n, err := WaveInfo(path)
	if err != nil {
		return 0, err
	}
	return DurationOfBytes(n), nil
}

// ExtractWAV reads a time range out of a recorded WAV file and returns a
// small self-contained WAV for playing it back. The range is clamped to the
// audio present and aligned down to whole samples.
func ExtractWAV(path string, startSec, endSec float64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	dataOff, dataLen, ok := waveData(f, st.Size())
	if !ok || dataLen <= 0 {
		return nil, errors.New("录音文件还没有写好")
	}
	if startSec < 0 {
		startSec = 0
	}
	if endSec <= startSec {
		return nil, errors.New("没有可播放的录音片段")
	}
	a := BytesForSeconds(startSec)
	b := BytesForSeconds(endSec)
	if a < 0 {
		a = 0
	}
	if b > dataLen {
		b = dataLen
	}
	a -= a % BytesPerFrame
	b -= b % BytesPerFrame
	if b <= a {
		return nil, errors.New("没有可播放的录音片段")
	}
	pcm := make([]byte, b-a)
	if _, err := f.ReadAt(pcm, dataOff+a); err != nil && err != io.EOF {
		return nil, err
	}
	return WrapPCM(pcm), nil
}

// ReadPCMRange reads a byte range of the recording's PCM data. It is used
// for uploading one take or the whole recording without copying audio that
// is not being sent.
func ReadPCMRange(path string, startByte, endByte int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	dataOff, dataLen, ok := waveData(f, st.Size())
	if !ok {
		return nil, errors.New("录音文件还没有写好")
	}
	if startByte < 0 {
		startByte = 0
	}
	if endByte > dataLen {
		endByte = dataLen
	}
	startByte -= startByte % BytesPerFrame
	endByte -= endByte % BytesPerFrame
	if endByte <= startByte {
		return nil, errors.New("没有录音内容")
	}
	out := make([]byte, endByte-startByte)
	if _, err := f.ReadAt(out, dataOff+startByte); err != nil && err != io.EOF {
		return nil, err
	}
	return out, nil
}

// ReadAllWAV reads the recording's PCM and returns a WAV ready to upload,
// up to maxSec if positive. The audio is read once into memory just for the
// request; the long-lived copy stays on disk.
func ReadAllWAV(path string, maxSec float64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	dataOff, dataLen, ok := waveData(f, st.Size())
	if !ok || dataLen <= 0 {
		return nil, errors.New("录音文件还没有写好")
	}
	if maxSec > 0 {
		if lim := BytesForSeconds(maxSec); lim < dataLen {
			dataLen = lim - lim%BytesPerFrame
		}
	}
	pcm := make([]byte, dataLen)
	if _, err := f.ReadAt(pcm, dataOff); err != nil && err != io.EOF {
		return nil, err
	}
	return WrapPCM(pcm), nil
}

// BoostWAV raises the level of a mono 16-bit WAV for playback. A close
// microphone take is often quiet; this normalises it toward targetRMS,
// bounded by maxGain and by a safe peak, and fades the first and last few
// milliseconds so the slice does not click.
func BoostWAV(wav []byte, targetRMS, maxGain float32) []byte {
	if len(wav) < 44 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return wav
	}
	off, n := -1, 0
	pos := 12
	for pos+8 <= len(wav) {
		id := string(wav[pos : pos+4])
		sz := int(binary.LittleEndian.Uint32(wav[pos+4 : pos+8]))
		body := pos + 8
		if id == "data" {
			off = body
			n = len(wav) - body
			if sz > 0 && body+sz <= len(wav) {
				n = sz
			}
			break
		}
		pos = body + sz + sz&1
	}
	if off < 0 || n < 2 {
		return wav
	}
	n -= n % 2
	samples := n / 2
	if samples <= 0 {
		return wav
	}
	var sum float64
	peak := 0.0
	for i := 0; i < samples; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(wav[off+2*i:])))
		sum += v * v
		if a := math.Abs(v); a > peak {
			peak = a
		}
	}
	if peak <= 0 {
		return wav
	}
	rms := math.Sqrt(sum / float64(samples))
	gain := float64(1)
	if rms > 0 {
		gain = float64(targetRMS) * 32768 / rms
	}
	if lim := 0.97 * 32768 / peak; gain > lim {
		gain = lim
	}
	if mg := float64(maxGain); gain > mg {
		gain = mg
	}
	if gain < 1.05 {
		return wav
	}
	out := make([]byte, len(wav))
	copy(out, wav)
	fade := int(float64(SampleRate) * 0.004)
	if fade > samples/2 {
		fade = samples / 2
	}
	for i := 0; i < samples; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(wav[off+2*i:]))) * gain
		if i < fade {
			v *= float64(i) / float64(fade)
		}
		if r := samples - 1 - i; r < fade {
			v *= float64(r) / float64(fade)
		}
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		binary.LittleEndian.PutUint16(out[off+2*i:], uint16(int16(v)))
	}
	return out
}
