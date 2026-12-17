package listening

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lilt/internal/cache"
)

// client speaks to the CDN without the environment's proxy. A machine whose
// local proxy is not running would otherwise make every request fail before
// it left the app.
var client = &http.Client{
	Timeout: 180 * time.Second,
	Transport: &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 25 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          6,
		ForceAttemptHTTP2:     true,
	},
}

var (
	cacheMu  sync.RWMutex
	cacheDir string
)

// SetCacheDir is where fetched lessons are kept. It is set once at start,
// beside the learner's record and their word books.
func SetCacheDir(dir string) {
	cacheMu.Lock()
	cacheDir = dir
	cacheMu.Unlock()
}

// CacheDir is the folder lessons are kept in.
func CacheDir() string {
	cacheMu.RLock()
	defer cacheMu.RUnlock()
	return cacheDir
}

// Protect marks the folder as the learner's own work rather than scratch.
// The lessons already live under Application Support beside the record — not
// in ~/Library/Caches — so a tool that sweeps caches never sees them; the
// marker keeps Spotlight from indexing the audio, and the note says in plain
// words what the folder is for.
func Protect() {
	dir := CacheDir()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, ".metadata_never_index"), nil, 0o644)
	note := filepath.Join(dir, "请勿删除 · Lilt 离线课程.txt")
	if _, err := os.Stat(note); os.IsNotExist(err) {
		_ = os.WriteFile(note, []byte(
			"这里是 Lilt 保存的听力课程，删掉后需要重新下载才能离线收听。\n"+
				"如需清理，请打开 Lilt 的「离线内容」页删除。\n"), 0o644)
	}
}

// bookDir is the folder a file belongs to: one folder per volume, so the
// cache reads like the shelf rather than one flat heap of files. Both the
// audio tree (`NCE1-美音`) and the subtitle tree (`us/NCE1`) carry the volume
// in their path, and that one token is enough to file a file correctly.
func bookDir(rel string) string {
	for i := 0; i+4 <= len(rel); i++ {
		if rel[i] == 'N' && rel[i+1] == 'C' && rel[i+2] == 'E' &&
			rel[i+3] >= '1' && rel[i+3] <= '4' {
			return "NCE" + string(rel[i+3])
		}
	}
	return "其他"
}

// Local returns where a lesson's file would be kept. The volume folder is
// the file's own classification; the original name is kept as it is, because
// it is the name a learner sees in Finder and it already says the lesson.
func Local(rel string) string {
	dir := CacheDir()
	if dir == "" {
		return ""
	}
	name := filepath.Base(rel)
	name = strings.ReplaceAll(name, ":", "-")
	if name == "." || name == "/" || name == "" {
		return ""
	}
	return filepath.Join(dir, bookDir(rel), name)
}

// The files already on disk, so a page that marks downloaded rows does not
// stat every lesson on every frame. A miss is remembered too: a list of a
// hundred lessons that are not downloaded yet would otherwise stat every one
// of them sixty times a second. Every fetch marks its file in this map when
// it finishes, which is what turns a remembered miss into a hit.
var (
	haveMu sync.RWMutex
	have   = map[string]bool{}
)

// Has reports whether a lesson's file is already kept, whole.
func Has(rel string) bool {
	haveMu.RLock()
	ok, seen := have[rel]
	haveMu.RUnlock()
	if seen {
		return ok
	}
	path := Local(rel)
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	ok = err == nil && st.Size() > 0
	haveMu.Lock()
	have[rel] = ok
	haveMu.Unlock()
	return ok
}

func markHave(rel string) {
	haveMu.Lock()
	have[rel] = true
	haveMu.Unlock()
}

// Remove deletes a kept file. The cached answer goes with it, so a page that
// marks downloaded rows sees the lesson gone on its next frame rather than
// after a restart.
func Remove(rel string) error {
	path := Local(rel)
	if path == "" {
		return nil
	}
	unlock := lockRel(rel)
	defer unlock()
	haveMu.Lock()
	delete(have, rel)
	haveMu.Unlock()
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// fileLocks serialises two fetches of the same file: playing a lesson while
// its volume is being downloaded must join the download, not race it.
var fileLocks sync.Map // rel -> *sync.Mutex

func lockRel(rel string) func() {
	v, _ := fileLocks.LoadOrStore(rel, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// legacyName is the flat, hashed name an earlier build used. The files are
// still valid; adopting them moves a learner's downloads into the new
// per-volume folders instead of fetching them a second time.
func legacyName(rel string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(rel))
	ext := ".bin"
	switch {
	case strings.HasSuffix(rel, ".mp3"):
		ext = ".mp3"
	case strings.HasSuffix(rel, ".lrc"):
		ext = ".lrc"
	}
	return fmt.Sprintf("%08x%s", h.Sum32(), ext)
}

// adoptLegacy moves an old flat cache file to its new place when the new
// place is still empty.
func adoptLegacy(rel, path string) bool {
	dir := CacheDir()
	if dir == "" {
		return false
	}
	old := filepath.Join(dir, legacyName(rel))
	st, err := os.Stat(old)
	if err != nil || st.Size() == 0 {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false
	}
	if err := os.Rename(old, path); err == nil {
		return true
	}
	// A rename across volumes fails; copying is the fallback, and the old
	// copy goes only once the new one is written.
	b, err := os.ReadFile(old)
	if err != nil {
		return false
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return false
	}
	_ = os.Remove(old)
	return true
}

// Ensure returns the local path of a lesson's file, fetching it once if it
// is not here yet. on, when not nil, is called from the fetching goroutine
// with how many bytes have arrived and the file's length.
func Ensure(rel string, on func(done, total int64)) (string, error) {
	return EnsureCtx(context.Background(), rel, on)
}

// EnsureCtx is Ensure with a context. Cancelling the context cancels the
// request in flight, which is what lets a whole-volume download stop now
// rather than after the lesson it happens to be on.
//
// The file is written as it arrives rather than buffered whole: a lesson is
// a megabyte or two, and holding twenty of them in memory while a volume
// downloads is the difference between a quiet app and a heavy one.
func EnsureCtx(ctx context.Context, rel string, on func(done, total int64)) (string, error) {
	path := Local(rel)
	if path == "" {
		return "", errors.New("没有听力缓存目录")
	}
	unlock := lockRel(rel)
	defer unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		cache.Touch(path)
		markHave(rel)
		return path, nil
	}
	if adoptLegacy(rel, path) {
		cache.Touch(path)
		markHave(rel)
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := downloadFile(ctx, escapePath(rel), tmp, on); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	markHave(rel)
	enforceCache()
	return path, nil
}

// EnsureText returns a lesson's subtitle file, fetching it if needed. The
// text is cached the same way as the audio, so a lesson heard once is
// readable offline the next time.
func EnsureText(rel string) ([]byte, error) {
	return EnsureTextCtx(context.Background(), rel)
}

// EnsureTextCtx is EnsureText with a context, so a cancelled volume download
// does not wait for a subtitle host either.
func EnsureTextCtx(ctx context.Context, rel string) ([]byte, error) {
	path := Local(rel)
	if path == "" {
		return nil, errors.New("没有听力缓存目录")
	}
	unlock := lockRel(rel)
	defer unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		cache.Touch(path)
		markHave(rel)
		return b, nil
	}
	if adoptLegacy(rel, path) {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			cache.Touch(path)
			markHave(rel)
			return b, nil
		}
	}
	body, err := fetchText(ctx, escapePath(rel))
	if err != nil {
		return nil, err
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path+".tmp", body, 0o644)
	_ = os.Rename(path+".tmp", path)
	markHave(rel)
	enforceCache()
	return body, nil
}

// enforceCache sweeps the shared cache budget and drops the remembered
// file states when something was evicted, so a download the sweep removed
// is not still marked as kept on the page.
func enforceCache() {
	if cache.EnforceSoon() > 0 {
		haveMu.Lock()
		have = map[string]bool{}
		haveMu.Unlock()
	}
}

// escapePath quotes each segment of a repository path, because the folder
// and file names carry spaces, brackets and a plus sign.
func escapePath(p string) string {
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// fetchText fetches a subtitle file, which lives in its own collection. It
// is given a short deadline: a subtitle is a few kilobytes, and a host that
// cannot answer in a quarter of a minute must not keep the lesson from
// playing — the audio is already on its way, and a lesson with no lines is
// still a lesson.
func fetchText(ctx context.Context, path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	resp, err := openAny(ctx, lrcMirrors, path)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// downloadFile fetches one audio file and writes it to dst. The edges are
// asked at the same time and the first answer wins: asking them in turn meant
// waiting out a slow edge's timeout before a fast one was even tried, which
// is why a single megabyte could take a minute.
func downloadFile(ctx context.Context, path, dst string, on func(done, total int64)) error {
	var last error
	deadline := time.Now().Add(150 * time.Second)
	for attempt := 0; attempt < 2; attempt++ {
		if time.Now().After(deadline) {
			if last == nil {
				last = errors.New("连接超时")
			}
			return last
		}
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(350 * time.Millisecond):
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		resp, err := openAny(ctx, mirrors, path)
		if err == nil {
			err = writeBody(resp, dst, on)
			if err == nil {
				return nil
			}
		}
		last = err
	}
	if last == nil {
		last = errors.New("连接不上听力库")
	}
	return last
}

// writeBody streams one response into a file as the bytes arrive.
func writeBody(resp *http.Response, dst string, on func(done, total int64)) error {
	defer resp.Body.Close()
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	var done int64
	buf := make([]byte, 64*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				_ = f.Close()
				return err
			}
			done += int64(n)
			if on != nil {
				on(done, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = f.Close()
			return readErr
		}
	}
	return f.Close()
}

// openAny asks every edge for the same file at once and keeps the first
// usable answer. A host that is slow, or that answers 403 for a file it has
// not cached, no longer holds up the ones that are ready.
func openAny(ctx context.Context, bases []string, path string) (*http.Response, error) {
	type answer struct {
		i    int
		resp *http.Response
		err  error
	}
	ch := make(chan answer, len(bases))
	cancels := make([]context.CancelFunc, len(bases))
	for i, base := range bases {
		reqCtx, cancel := context.WithCancel(ctx)
		cancels[i] = cancel
		go func(i int, u string) {
			resp, err := open(reqCtx, u)
			ch <- answer{i: i, resp: resp, err: err}
		}(i, base+"/"+path)
	}
	var last error
	for range bases {
		a := <-ch
		if a.err != nil {
			if cancels[a.i] != nil {
				cancels[a.i]()
				cancels[a.i] = nil
			}
			last = a.err
			continue
		}
		// The winner's request stays alive; every other one is let go.
		for i, cancel := range cancels {
			if i != a.i && cancel != nil {
				cancel()
			}
		}
		cancels[a.i] = nil
		return a.resp, nil
	}
	if last == nil {
		last = errors.New("连接不上听力库")
	}
	return nil, last
}

// open sends one request and checks the answer.
func open(ctx context.Context, rawurl string) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, 170*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("User-Agent", "lilt-listening/1.0")
	// Ask for the bytes as they are. Go's transport otherwise negotiates
	// gzip and hides the length, and a download without a length cannot say
	// how far along it is.
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	// The response body owns the deadline cancel: it stops the timer when
	// the body is closed. Wrapping the body keeps that ownership.
	resp.Body = &bodyWithCancel{ReadCloser: resp.Body, cancel: cancel}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, fmt.Errorf("听力文件返回 %d", resp.StatusCode)
	}
	return resp, nil
}

// bodyWithCancel closes the request's context when the body is closed.
type bodyWithCancel struct {
	io.ReadCloser
	cancel func()
}

func (b *bodyWithCancel) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}
