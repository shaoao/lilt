package speech

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Online voices: a recorded clip of one word or line, fetched once and kept
// in the user's cache folder so the second listen is instant and offline.
// The recorded dictionary voice is a different thing from the system's
// synthesizer — one is how the word really sounds, the other is a reader —
// so both live behind the same Speaker and either one stops the other.

var clipClient = &http.Client{Timeout: 10 * time.Second}

// PlayURL fetches a clip from the web and plays it, replacing whatever was
// being said. It returns at once: the download and the player run on their
// own goroutine, so tapping 美 or 英 never stalls a frame.
func (s *Speaker) PlayURL(rawURL string) {
	if rawURL == "" {
		return
	}
	s.mu.Lock()
	muted := s.muted
	s.mu.Unlock()
	if muted {
		return
	}
	// Silence the current utterance at once: the new clip may take a beat
	// to arrive, and overlapping voices are worse than a small pause.
	s.Stop()
	s.mu.Lock()
	s.gen++
	gen := s.gen
	s.mu.Unlock()
	go s.playURL(rawURL, gen)
}

func (s *Speaker) playURL(rawURL string, gen uint64) {
	path, err := fetchClip(rawURL)
	if err != nil {
		return
	}
	s.mu.Lock()
	if s.muted || s.gen != gen {
		s.mu.Unlock()
		return
	}
	if stop := s.stop; stop != nil {
		stop()
	}
	s.stop = playFile(path)
	s.mu.Unlock()
}

// clipPath is where the clip for a URL is cached: a short hash under the
// system's temporary folder, so clips live with other throwaway data and
// the app's record folder stays the learner's own.
func clipPath(rawURL string) string {
	sum := sha1.Sum([]byte(rawURL))
	return filepath.Join(os.TempDir(), "lilt-voice", hex.EncodeToString(sum[:10])+".mp3")
}

// fetchClip returns the cached file for a URL, downloading it if it is not
// there yet. A file that is smaller than a few hundred bytes is a truncated
// earlier attempt or an error page, not audio, and is fetched again.
func fetchClip(rawURL string) (string, error) {
	path := clipPath(rawURL)
	if st, err := os.Stat(path); err == nil && st.Size() > 512 {
		return path, nil
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Lilt/1.0")
	resp, err := clipClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("voice: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if len(body) <= 512 {
		return "", fmt.Errorf("voice: empty clip")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, "clip-*.mp3")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		os.Remove(name)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		// Another goroutine may have written the same clip first; the
		// file is there, which is all this function promises.
		if st, serr := os.Stat(path); serr == nil && st.Size() > 512 {
			return path, nil
		}
		return "", err
	}
	return path, nil
}
