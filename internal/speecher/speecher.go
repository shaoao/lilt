package speecher

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// speecher talks to speecher.org, the public library the listening and
// reading pages draw from. Every answer is cached under the app's own
// listening folder, so an article or a recording fetched once opens without
// the network afterwards.
//
// The site is a plain PHP application: pages carry their catalogues as
// `window.LN_LESSONS = [...]`, lessons answer as JSON from `action=lesson`,
// and recordings, speech and translations each have a small `action=` URL.

const (
	baseURL   = "https://speecher.org/index.php"
	siteURL   = "https://speecher.org"
	userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Lilt/1.0"
)

var client = &http.Client{
	Timeout: 90 * time.Second,
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 25 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          8,
		ForceAttemptHTTP2:     true,
	},
}

var (
	dirMu    sync.RWMutex
	cacheDir string
)

// SetCacheDir names the folder the fetched pages, recordings and speech are
// kept in. It is set once at start beside the learner's other data.
func SetCacheDir(dir string) {
	dirMu.Lock()
	cacheDir = dir
	dirMu.Unlock()
	catMu.Lock()
	listCat = nil
	readCat = nil
	catMu.Unlock()
}

// CacheDir is the folder this package writes to.
func CacheDir() string {
	dirMu.RLock()
	defer dirMu.RUnlock()
	return cacheDir
}

func subPath(parts ...string) string {
	dir := CacheDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(append([]string{dir, "speecher"}, parts...)...)
}

// ListeningLesson is one entry on the listening shelf, as the page embeds
// it in `window.LN_LESSONS`.
type ListeningLesson struct {
	Slug      string  `json:"slug"`
	Level     string  `json:"level"`
	Title     string  `json:"title"`
	Questions int     `json:"q"`
	Secs      float64 `json:"secs"`
}

// ReadingLesson is one entry on the reading shelf, from `window.RD_LESSONS`.
type ReadingLesson struct {
	Slug      string `json:"slug"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Words     int    `json:"words"`
	Questions int    `json:"q"`
	Excerpt   string `json:"excerpt"`
}

// Question is one comprehension question with its choices and the index of
// the right one.
type Question struct {
	Prompt  string   `json:"prompt"`
	Choices []string `json:"choices"`
	Correct int      `json:"correct"`
}

// Lesson is a lesson's body and questions. The listening and reading
// libraries share the same `action=lesson` response.
type Lesson struct {
	Slug      string     `json:"slug"`
	Level     string     `json:"level"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	WordCount int        `json:"word_count"`
	Questions []Question `json:"questions"`
}

// ReadingCatalog is the reading library's catalogue with the clip lengths
// the page embeds, which say how many recordings make up one article.
type ReadingCatalog struct {
	Lessons    []ReadingLesson                 `json:"lessons"`
	Audio      map[string][]float64            `json:"audio"`
	AudioExtra map[string]map[string][]float64 `json:"audio_extra"`
	Accents    map[string]string               `json:"accents"`
}

// Segments reports how many audio clips make up an article in one accent.
// The single-clip recordings are the common case; a few dialogues arrive
// as several clips that play one after another.
func (c *ReadingCatalog) Segments(slug, accent string) int {
	if c != nil && accent != "" && accent != "gb" {
		if extra, ok := c.AudioExtra[accent]; ok {
			if segs, ok := extra[slug]; ok && len(segs) > 0 {
				return len(segs)
			}
		}
	}
	if c != nil {
		if segs, ok := c.Audio[slug]; ok && len(segs) > 0 {
			return len(segs)
		}
	}
	return 1
}

var (
	catMu     sync.Mutex
	listCat   []ListeningLesson
	readCat   *ReadingCatalog
	lessonMu  sync.Mutex
	lessonMap = map[string]Lesson{}
)

// ListeningLessons returns the listening library's catalogue. It reads the
// cached copy first and only fetches the page when there is none.
func ListeningCatalog(ctx context.Context) ([]ListeningLesson, error) {
	catMu.Lock()
	if listCat != nil {
		out := listCat
		catMu.Unlock()
		return out, nil
	}
	catMu.Unlock()

	path := subPath("listening.json")
	if out := readListeningCache(path); out != nil {
		catMu.Lock()
		listCat = out
		catMu.Unlock()
		return out, nil
	}
	body, err := getBytes(ctx, siteURL+"/zh/english/listening", nil)
	if err != nil {
		return nil, err
	}
	raw, ok := grabJSON(string(body), "LN_LESSONS")
	if !ok {
		return nil, errors.New("听力目录格式不对")
	}
	var out []ListeningLesson
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, fmt.Errorf("听力目录解析失败: %w", err)
	}
	if len(out) == 0 {
		return nil, errors.New("听力目录是空的")
	}
	writeJSON(path, out)
	catMu.Lock()
	listCat = out
	catMu.Unlock()
	return out, nil
}

func readListeningCache(path string) []ListeningLesson {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	var out []ListeningLesson
	if json.Unmarshal(b, &out) != nil || len(out) == 0 {
		return nil
	}
	return out
}

// ReadingCatalog returns the reading library's catalogue together with the
// clip counts. Like the listening catalogue it is cached to disk.
func ReadingLibrary(ctx context.Context) (*ReadingCatalog, error) {
	catMu.Lock()
	if readCat != nil {
		out := readCat
		catMu.Unlock()
		return out, nil
	}
	catMu.Unlock()

	path := subPath("reading.json")
	if out := readReadingCache(path); out != nil {
		catMu.Lock()
		readCat = out
		catMu.Unlock()
		return out, nil
	}
	body, err := getBytes(ctx, siteURL+"/zh/english/reading", nil)
	if err != nil {
		return nil, err
	}
	page := string(body)
	raw, ok := grabJSON(page, "RD_LESSONS")
	if !ok {
		return nil, errors.New("阅读目录格式不对")
	}
	var lessons []ReadingLesson
	if err := json.Unmarshal([]byte(raw), &lessons); err != nil {
		return nil, fmt.Errorf("阅读目录解析失败: %w", err)
	}
	if len(lessons) == 0 {
		return nil, errors.New("阅读目录是空的")
	}
	out := &ReadingCatalog{Lessons: lessons}
	if raw, ok := grabJSON(page, "RD_AUDIO"); ok {
		_ = json.Unmarshal([]byte(raw), &out.Audio)
	}
	if raw, ok := grabJSON(page, "RD_AUDIO_EXTRA"); ok {
		_ = json.Unmarshal([]byte(raw), &out.AudioExtra)
	}
	if raw, ok := grabJSON(page, "RD_ACCENTS"); ok {
		_ = json.Unmarshal([]byte(raw), &out.Accents)
	}
	writeJSON(path, out)
	catMu.Lock()
	readCat = out
	catMu.Unlock()
	return out, nil
}

func readReadingCache(path string) *ReadingCatalog {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	var out ReadingCatalog
	if json.Unmarshal(b, &out) != nil || len(out.Lessons) == 0 {
		return nil
	}
	return &out
}

// Lesson fetches one lesson's body and questions, cached by slug. The
// listening and reading pages share this endpoint.
func FetchLesson(ctx context.Context, slug string) (Lesson, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return Lesson{}, errors.New("没有文章")
	}
	lessonMu.Lock()
	if l, ok := lessonMap[slug]; ok {
		lessonMu.Unlock()
		return l, nil
	}
	lessonMu.Unlock()

	path := subPath("lessons", slug+".json")
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		var l Lesson
		if json.Unmarshal(b, &l) == nil && l.Slug != "" {
			lessonMu.Lock()
			lessonMap[slug] = l
			lessonMu.Unlock()
			return l, nil
		}
	}
	u := baseURL + "?action=lesson&slug=" + url.QueryEscape(slug) + "&lang=en"
	body, err := getBytes(ctx, u, nil)
	if err != nil {
		return Lesson{}, err
	}
	var l Lesson
	if err := json.Unmarshal(body, &l); err != nil {
		return Lesson{}, fmt.Errorf("文章内容解析失败: %w", err)
	}
	if l.Slug == "" {
		l.Slug = slug
	}
	if strings.TrimSpace(l.Body) == "" {
		return Lesson{}, errors.New("这篇文章还没有正文")
	}
	writeJSON(path, l)
	lessonMu.Lock()
	lessonMap[slug] = l
	lessonMu.Unlock()
	return l, nil
}

// EnsureListeningAudio returns a listening lesson's recording on disk,
// fetching it for the chosen accent (gb or us) once.
func EnsureListeningAudio(ctx context.Context, slug, accent string, on func(done, total int64)) (string, error) {
	accent = normAccent(accent)
	path := subPath("audio", slug+"-"+accent+".mp3")
	if path == "" {
		return "", errors.New("没有听力缓存目录")
	}
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		return path, nil
	}
	u := baseURL + "?action=lesson_audio&lang=en&slug=" + url.QueryEscape(slug) +
		"&kind=passage&i=0&j=0&accent=" + accent
	if err := downloadTo(ctx, u, path, on); err != nil {
		return "", err
	}
	return path, nil
}

// EnsureReadingAudio returns a reading article's recording on disk. Most
// articles are one clip; a dialogue may arrive as several, which are
// joined into one mp3 so the player sees one recording.
func EnsureReadingAudio(ctx context.Context, slug, accent string, on func(done, total int64)) (string, error) {
	accent = normAccent(accent)
	path := subPath("reading", slug+"-"+accent+".mp3")
	if path == "" {
		return "", errors.New("没有阅读缓存目录")
	}
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		return path, nil
	}
	segs := 1
	if cat, err := ReadingLibrary(ctx); err == nil && cat != nil {
		segs = cat.Segments(slug, accent)
	}
	if segs <= 0 {
		segs = 1
	}
	tmp := path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	var done int64
	fail := func(e error) (string, error) {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", e
	}
	for i := 0; i < segs; i++ {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		u := baseURL + "?action=reading_audio&slug=" + url.QueryEscape(slug) +
			"&lang=en&i=" + itoa(i) + "&accent=" + accent
		seg, err := getBytes(ctx, u, func(n int64) {
			done += n
			if on != nil {
				on(done, 0)
			}
		})
		if err != nil {
			if i > 0 && len(seg) == 0 {
				break
			}
			return fail(err)
		}
		if len(seg) == 0 {
			if i > 0 {
				break
			}
			return fail(errors.New("阅读音频是空的"))
		}
		seg = trimID3(seg)
		if _, err := f.Write(seg); err != nil {
			return fail(err)
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return path, nil
}

// EnsureTTS turns text into speech with speecher's own TTS endpoint and
// returns the mp3 on disk. Each piece is cached by its text and voice, so
// replaying a sentence is instant and offline.
func EnsureTTS(ctx context.Context, text, voice string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("没有要朗读的文字")
	}
	voice = normVoice(voice)
	sum := sha1.Sum([]byte(voice + "\x00" + text))
	name := hex.EncodeToString(sum[:]) + ".mp3"
	path := subPath("tts", name)
	if path == "" {
		return "", errors.New("没有语音缓存目录")
	}
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		return path, nil
	}
	u := baseURL + "?action=tts&text=" + url.QueryEscape(text) + "&tl=" + url.QueryEscape(voice)
	if err := downloadTo(ctx, u, path, nil); err != nil {
		return "", err
	}
	return path, nil
}

// JoinMP3 appends several mp3 files into one, dropping any ID3 tags so the
// result decodes as a single continuous recording. It returns the path of
// the joined file, which is written atomically.
func JoinMP3(dst string, parts []string) error {
	if len(parts) == 0 {
		return errors.New("没有要合并的音频")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	for _, p := range parts {
		b, err := os.ReadFile(p)
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
		if _, err := f.Write(trimID3(b)); err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// trimID3 removes a leading ID3v2 tag and a trailing ID3v1 tag, which would
// sit in the middle of a joined file and confuse the decoder.
func trimID3(b []byte) []byte {
	if len(b) > 10 && string(b[:3]) == "ID3" {
		size := int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f)
		if end := 10 + size; end <= len(b) {
			b = b[end:]
		}
	}
	if len(b) > 128 && string(b[len(b)-128:len(b)-125]) == "TAG" {
		b = b[:len(b)-128]
	}
	return b
}

// Translate asks speecher for a Chinese rendering of one English sentence.
// The answer is cached by text, because subtitles ask for the same line
// every time a lesson opens.
func Translate(ctx context.Context, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	sum := sha1.Sum([]byte("zh\x00" + text))
	path := subPath("translate", hex.EncodeToString(sum[:])+".json")
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		var out struct {
			Translation string `json:"translation"`
		}
		if json.Unmarshal(b, &out) == nil && out.Translation != "" {
			return out.Translation, nil
		}
	}
	u := baseURL + "?action=translate&sl=en&tl=zh&q=" + url.QueryEscape(text)
	body, err := getBytes(ctx, u, nil)
	if err != nil {
		return "", err
	}
	var out struct {
		Translation string `json:"translation"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.Translation == "" {
		return "", errors.New("没有译文")
	}
	writeJSON(path, out)
	return out.Translation, nil
}

// TranslateLines translates a lesson's sentences with a few requests in
// flight at once and keeps their order. A sentence that fails is left
// empty rather than holding up the rest.
func TranslateLines(ctx context.Context, lines []string) []string {
	out := make([]string, len(lines))
	type job struct{ i int }
	ch := make(chan job)
	var wg sync.WaitGroup
	workers := 4
	if len(lines) < workers {
		workers = len(lines)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				if ctx.Err() != nil {
					continue
				}
				zh, err := Translate(ctx, lines[j.i])
				if err == nil {
					out[j.i] = zh
				}
			}
		}()
	}
	for i := range lines {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		ch <- job{i: i}
	}
	close(ch)
	wg.Wait()
	return out
}

func normAccent(a string) string {
	if a == "us" {
		return "us"
	}
	return "gb"
}

func normVoice(v string) string {
	switch v {
	case "en-gb", "gb":
		return "en-gb"
	}
	return "en-us"
}

func getBytes(ctx context.Context, rawurl string, onChunk func(int64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("speecher 返回 %d", resp.StatusCode)
	}
	if onChunk == nil {
		return io.ReadAll(resp.Body)
	}
	var out []byte
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			out = append(out, buf[:n]...)
			onChunk(int64(n))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, rerr
		}
	}
	return out, nil
}

func downloadTo(ctx context.Context, rawurl, path string, on func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("speecher 返回 %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	var done int64
	buf := make([]byte, 64*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				_ = os.Remove(tmp)
				return werr
			}
			done += int64(n)
			if on != nil {
				on(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if done == 0 {
		_ = os.Remove(tmp)
		return errors.New("音频是空的")
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func writeJSON(path string, v any) {
	if path == "" {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// grabJSON pulls a JavaScript assignment of an array, object, string or
// number out of an HTML page. It scans balanced brackets and quotes rather
// than matching to the end of the line, because the page embeds one long
// line for the whole catalogue.
func grabJSON(page, name string) (string, bool) {
	needle := "window." + name
	i := strings.Index(page, needle)
	if i < 0 {
		return "", false
	}
	rest := page[i+len(needle):]
	eq := strings.IndexByte(rest, '=')
	if eq < 0 {
		return "", false
	}
	rest = strings.TrimSpace(rest[eq+1:])
	if rest == "" {
		return "", false
	}
	switch rest[0] {
	case '[', '{':
		depth := 0
		var quote byte
		esc := false
		for j := 0; j < len(rest); j++ {
			ch := rest[j]
			if quote != 0 {
				if esc {
					esc = false
				} else if ch == '\\' {
					esc = true
				} else if ch == quote {
					quote = 0
				}
				continue
			}
			switch ch {
			case '"', '\'':
				quote = ch
			case '[', '{':
				depth++
			case ']', '}':
				depth--
				if depth == 0 {
					return rest[:j+1], true
				}
			}
		}
	case '"', '\'':
		q := rest[0]
		for j := 1; j < len(rest); j++ {
			if rest[j] == '\\' {
				j++
				continue
			}
			if rest[j] == q {
				return rest[:j+1], true
			}
		}
	default:
		end := strings.IndexAny(rest, ";\n")
		if end < 0 {
			end = len(rest)
		}
		raw := strings.TrimSpace(rest[:end])
		if raw != "" {
			return raw, true
		}
	}
	return "", false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
