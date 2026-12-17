package speecher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// speecher talks to speecher.org, the public library the listening and
// reading pages draw from. Online content is read through the network and
// kept only in memory for a short while: nothing from the site is written
// into the learner's folders, so the disk does not grow as pages are
// browsed. The only persistent listening audio is the one an imported
// article synthesises, which lives in the learner's own listening folder.
//
// The site is a plain PHP application: pages carry their catalogues as
// `window.LN_LESSONS = [...]`, lessons answer as JSON from `action=lesson`,
// and recordings, speech and translations each have a small `action=` URL.

const (
	baseURL   = "https://speecher.org/index.php"
	siteURL   = "https://speecher.org"
	userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Lilt/1.0"
	// siteReferer goes with every request: Cloudflare in front of the site
	// challenges traffic that arrives without one, while an in-site
	// referer is treated as ordinary browsing.
	siteReferer = siteURL + "/zh/"

	catalogTTL   = 30 * time.Minute
	lessonTTL    = 15 * time.Minute
	dataTTL      = 6 * time.Minute
	ttsTTL       = 15 * time.Minute
	translateTTL = 30 * time.Minute
	dataLimit    = 12 << 20
	lessonLimit  = 32
	transLimit   = 800
)

var client = &http.Client{
	Timeout: 90 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		// Keep the redirect to the human check page rather than following
		// it, so content loaders can tell it apart from a real page.
		if isCheckLoc(req.URL.String()) {
			return http.ErrUseLastResponse
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	},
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

// SetCacheDir names the folder the app keeps its listening data in. Online
// content is no longer cached on disk, so the folder's old speecher cache is
// swept away here and only the in-memory copies remain.
func SetCacheDir(dir string) {
	dirMu.Lock()
	cacheDir = dir
	dirMu.Unlock()
	resetMemory()
	resetSession()
	if dir != "" {
		_ = os.RemoveAll(filepath.Join(dir, "speecher"))
	}
}

// CacheDir is the folder this package's host keeps its listening data in.
func CacheDir() string {
	dirMu.RLock()
	defer dirMu.RUnlock()
	return cacheDir
}

// resetMemory drops every short-lived copy, so a test or a new data folder
// starts from a clean page.
func resetMemory() {
	catMu.Lock()
	listCat, listCatAt = nil, time.Time{}
	readCat, readCatAt = nil, time.Time{}
	catMu.Unlock()
	lessonMu.Lock()
	lessonMap = map[string]lessonEntry{}
	lessonMu.Unlock()
	transMu.Lock()
	transCache = map[string]transEntry{}
	transMu.Unlock()
	dataMu.Lock()
	dataCache = map[string]dataEntry{}
	dataBytes = 0
	dataMu.Unlock()
}

// ListeningLesson is one entry on the listening shelf, as the page embeds
// it in `window.LN_LESSONS`.
type ListeningLesson struct {
	Slug      string  `json:"slug"`
	Level     string  `json:"level"`
	Title     string  `json:"title"`
	Questions int     `json:"q"`
	Secs      float64 `json:"secs"`
	// Topic is the site's subject tag for this recording, read from the
	// page's own card list rather than from the JSON catalogue.
	Topic string `json:"-"`
}

// ReadingLesson is one entry on the reading shelf, from `window.RD_LESSONS`.
type ReadingLesson struct {
	Slug      string `json:"slug"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Words     int    `json:"words"`
	Questions int    `json:"q"`
	Excerpt   string `json:"excerpt"`
	// Topic is the site's subject tag for this article.
	Topic string `json:"-"`
}

// cardTopicRE reads the topic tag off each article card on the site's
// catalogue pages: every card carries its slug and its subject together.
var cardTopicRE = regexp.MustCompile(`data-slug="([^"]+)"\s+data-topic="([^"]+)"`)

// pageTopics collects the slug → topic map from a catalogue page.
func pageTopics(page string) map[string]string {
	ms := cardTopicRE.FindAllStringSubmatch(page, -1)
	if len(ms) == 0 {
		return nil
	}
	out := make(map[string]string, len(ms))
	for _, m := range ms {
		out[m[1]] = m[2]
	}
	return out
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
	catMu      sync.Mutex
	listCat    []ListeningLesson
	listCatAt  time.Time
	readCat    *ReadingCatalog
	readCatAt  time.Time
	lessonMu   sync.Mutex
	lessonMap  = map[string]lessonEntry{}
	transMu    sync.Mutex
	transCache = map[string]transEntry{}
	dataMu     sync.Mutex
	dataCache  = map[string]dataEntry{}
	dataBytes  int64
)

type lessonEntry struct {
	l  Lesson
	at time.Time
}

type transEntry struct {
	zh string
	at time.Time
}

type dataEntry struct {
	data []byte
	at   time.Time
	last time.Time
}

// ListeningCatalog returns the listening library's catalogue, kept in
// memory for a few minutes so flipping pages does not refetch it.
func ListeningCatalog(ctx context.Context) ([]ListeningLesson, error) {
	catMu.Lock()
	if listCat != nil && time.Since(listCatAt) < catalogTTL {
		out := listCat
		catMu.Unlock()
		return out, nil
	}
	catMu.Unlock()

	body, err := fetchBytes(ctx, siteURL+"/zh/english/listening", nil)
	if err != nil {
		// A refresh that fails keeps the last good catalogue on screen
		// rather than emptying the shelf the learner is browsing.
		catMu.Lock()
		if listCat != nil {
			out := listCat
			catMu.Unlock()
			return out, nil
		}
		catMu.Unlock()
		return nil, err
	}
	page := string(body)
	raw, ok := grabJSON(page, "LN_LESSONS")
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
	topics := pageTopics(page)
	for i := range out {
		out[i].Topic = topics[out[i].Slug]
	}
	catMu.Lock()
	listCat, listCatAt = out, time.Now()
	catMu.Unlock()
	return out, nil
}

// ReadingLibrary returns the reading library's catalogue together with the
// clip counts. The page embeds 880 entries, but 180 of them are course
// lessons without a comprehension question; the site itself shows the 700
// articles that have questions, and so does Lilt.
func ReadingLibrary(ctx context.Context) (*ReadingCatalog, error) {
	catMu.Lock()
	if readCat != nil && time.Since(readCatAt) < catalogTTL {
		out := readCat
		catMu.Unlock()
		return out, nil
	}
	catMu.Unlock()

	body, err := fetchBytes(ctx, siteURL+"/zh/english/reading", nil)
	if err != nil {
		catMu.Lock()
		if readCat != nil {
			out := readCat
			catMu.Unlock()
			return out, nil
		}
		catMu.Unlock()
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
	topics := pageTopics(page)
	kept := make([]ReadingLesson, 0, len(lessons))
	for _, l := range lessons {
		if l.Questions <= 0 || strings.TrimSpace(l.Slug) == "" {
			continue
		}
		l.Topic = topics[l.Slug]
		kept = append(kept, l)
	}
	if len(kept) == 0 {
		return nil, errors.New("阅读目录是空的")
	}
	out := &ReadingCatalog{Lessons: kept}
	if raw, ok := grabJSON(page, "RD_AUDIO"); ok {
		_ = json.Unmarshal([]byte(raw), &out.Audio)
	}
	if raw, ok := grabJSON(page, "RD_AUDIO_EXTRA"); ok {
		_ = json.Unmarshal([]byte(raw), &out.AudioExtra)
	}
	if raw, ok := grabJSON(page, "RD_ACCENTS"); ok {
		_ = json.Unmarshal([]byte(raw), &out.Accents)
	}
	catMu.Lock()
	readCat, readCatAt = out, time.Now()
	catMu.Unlock()
	return out, nil
}

// FetchLesson fetches one lesson's body and questions, remembered in
// memory by slug for a few minutes. Nothing is written to disk.
func FetchLesson(ctx context.Context, slug string) (Lesson, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return Lesson{}, errors.New("没有文章")
	}
	lessonMu.Lock()
	if e, ok := lessonMap[slug]; ok && time.Since(e.at) < lessonTTL {
		lessonMu.Unlock()
		return e.l, nil
	}
	lessonMu.Unlock()

	u := baseURL + "?action=lesson&slug=" + url.QueryEscape(slug) + "&lang=en"
	body, err := fetchBytes(ctx, u, nil)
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
	storeLesson(slug, l)
	return l, nil
}

func storeLesson(slug string, l Lesson) {
	lessonMu.Lock()
	defer lessonMu.Unlock()
	if len(lessonMap) >= lessonLimit {
		var oldestKey string
		var oldest time.Time
		for k, e := range lessonMap {
			if oldestKey == "" || e.at.Before(oldest) {
				oldestKey, oldest = k, e.at
			}
		}
		delete(lessonMap, oldestKey)
	}
	lessonMap[slug] = lessonEntry{l: l, at: time.Now()}
}

// ListeningAudioData fetches one listening lesson's recording into memory.
// A short in-memory cache keeps switching accents fast without keeping a
// copy on disk.
func ListeningAudioData(ctx context.Context, slug, accent string, on func(done, total int64)) ([]byte, error) {
	accent = normAccent(accent)
	key := "listen\x00" + slug + "\x00" + accent
	if data, ok := cachedData(key, dataTTL); ok {
		if on != nil {
			on(int64(len(data)), int64(len(data)))
		}
		return data, nil
	}
	u := baseURL + "?action=lesson_audio&lang=en&slug=" + url.QueryEscape(slug) +
		"&kind=passage&i=0&j=0&accent=" + accent
	data, err := fetchBytes(ctx, u, on)
	if err != nil {
		return nil, err
	}
	cacheData(key, data)
	return data, nil
}

// ReadingAudioData fetches a reading article's recording into memory. Most
// articles are one clip; a dialogue may arrive as several, which are joined
// into one mp3 so the player sees one continuous recording.
func ReadingAudioData(ctx context.Context, slug, accent string, on func(done, total int64)) ([]byte, error) {
	accent = normAccent(accent)
	key := "read\x00" + slug + "\x00" + accent
	if data, ok := cachedData(key, dataTTL); ok {
		if on != nil {
			on(int64(len(data)), int64(len(data)))
		}
		return data, nil
	}
	segs := 1
	if cat, err := ReadingLibrary(ctx); err == nil && cat != nil {
		segs = cat.Segments(slug, accent)
	}
	if segs <= 0 {
		segs = 1
	}
	var out bytes.Buffer
	var got int64
	for i := 0; i < segs; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		u := baseURL + "?action=reading_audio&slug=" + url.QueryEscape(slug) +
			"&lang=en&i=" + itoa(i) + "&accent=" + accent
		seg, err := fetchBytes(ctx, u, func(done, total int64) {
			if on != nil {
				on(got+done, 0)
			}
		})
		if err != nil {
			if i > 0 {
				break
			}
			return nil, err
		}
		if len(seg) == 0 {
			if i > 0 {
				break
			}
			return nil, errors.New("阅读音频是空的")
		}
		seg = trimID3(seg)
		out.Write(seg)
		got += int64(len(seg))
		if on != nil {
			on(got, 0)
		}
	}
	if out.Len() == 0 {
		return nil, errors.New("阅读音频是空的")
	}
	data := out.Bytes()
	cacheData(key, data)
	return data, nil
}

// TTSAudioData turns text into speech with speecher's own TTS endpoint.
// The mp3 bytes are kept in memory for a while by text and voice, so
// repeating a sentence or reopening a line is instant; nothing is saved to
// the app's cache folder.
func TTSAudioData(ctx context.Context, text, voice string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("没有要朗读的文字")
	}
	voice = normVoice(voice)
	key := "tts\x00" + voice + "\x00" + text
	if data, ok := cachedData(key, ttsTTL); ok {
		return data, nil
	}
	u := baseURL + "?action=tts&text=" + url.QueryEscape(text) + "&tl=" + url.QueryEscape(voice)
	data, err := fetchBytes(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	cacheData(key, data)
	return data, nil
}

// WriteJoinedMP3 appends several mp3 byte clips into one file, dropping
// ID3 tags so the result decodes as a single recording. It is how an
// imported article's sentence speech becomes one saved audio file.
func WriteJoinedMP3(dst string, parts [][]byte) error {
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
		b := trimID3(p)
		if _, err := f.Write(b); err != nil {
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
// The answer is remembered in memory for a while, because subtitles ask
// for the same line every time a lesson opens.
func Translate(ctx context.Context, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	transMu.Lock()
	if e, ok := transCache[text]; ok && time.Since(e.at) < translateTTL {
		zh := e.zh
		transMu.Unlock()
		return zh, nil
	}
	transMu.Unlock()

	u := baseURL + "?action=translate&sl=en&tl=zh&q=" + url.QueryEscape(text)
	body, err := fetchBytes(ctx, u, nil)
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
	transMu.Lock()
	if len(transCache) >= transLimit {
		var oldestKey string
		var oldest time.Time
		for k, e := range transCache {
			if oldestKey == "" || e.at.Before(oldest) {
				oldestKey, oldest = k, e.at
			}
		}
		delete(transCache, oldestKey)
	}
	transCache[text] = transEntry{zh: out.Translation, at: time.Now()}
	transMu.Unlock()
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

func cachedData(key string, ttl time.Duration) ([]byte, bool) {
	dataMu.Lock()
	defer dataMu.Unlock()
	e, ok := dataCache[key]
	if !ok {
		return nil, false
	}
	if time.Since(e.at) >= ttl {
		delete(dataCache, key)
		dataBytes -= int64(len(e.data))
		return nil, false
	}
	e.last = time.Now()
	dataCache[key] = e
	return e.data, true
}

func cacheData(key string, data []byte) {
	if len(data) == 0 || len(data) > dataLimit {
		return
	}
	dataMu.Lock()
	defer dataMu.Unlock()
	if old, ok := dataCache[key]; ok {
		dataBytes -= int64(len(old.data))
	}
	dataCache[key] = dataEntry{data: data, at: time.Now(), last: time.Now()}
	dataBytes += int64(len(data))
	for dataBytes > dataLimit && len(dataCache) > 1 {
		var oldestKey string
		var oldest time.Time
		for k, e := range dataCache {
			if k == key {
				continue
			}
			if oldestKey == "" || e.last.Before(oldest) {
				oldestKey, oldest = k, e.last
			}
		}
		if oldestKey == "" {
			break
		}
		dataBytes -= int64(len(dataCache[oldestKey].data))
		delete(dataCache, oldestKey)
	}
}

// applyHeaders puts the headers speecher.org expects on one request: the
// app's stable user agent (the human-check cookie is tied to it), a referer
// from the site itself, and the saved check cookie when there is one.
func applyHeaders(req *http.Request, referer string) {
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Encoding", "identity")
	if referer == "" {
		referer = siteReferer
	}
	req.Header.Set("Referer", referer)
	if c := sessionCookie(); c != "" {
		req.Header.Set("Cookie", c)
	}
}

func fetchBytes(ctx context.Context, rawurl string, on func(done, total int64)) ([]byte, error) {
	return fetchBytesReferer(ctx, rawurl, siteReferer, on)
}

func fetchBytesReferer(ctx context.Context, rawurl, referer string, on func(done, total int64)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, err
	}
	applyHeaders(req, referer)
	resp, err := client.Do(req)
	if err != nil && ctx.Err() == nil {
		// A dropped connection on a phone network is common; one quiet
		// retry recovers a page without making the learner try again.
		select {
		case <-ctx.Done():
		case <-time.After(250 * time.Millisecond):
			req2, rerr := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
			if rerr == nil {
				applyHeaders(req2, referer)
				resp, err = client.Do(req2)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if loc := resp.Header.Get("Location"); isCheckLoc(loc) {
			return nil, &HumanCheckError{URL: resolveSiteURL(rawurl, loc)}
		}
	}
	if resp.StatusCode == http.StatusForbidden {
		return nil, errors.New("speecher.org 拒绝了这次访问，稍后再试一次")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("speecher 返回 %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if on != nil {
		on(0, total)
	}
	var out bytes.Buffer
	if total > 0 && total < 64<<20 {
		out.Grow(int(total))
	}
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
			if on != nil {
				on(int64(out.Len()), total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, rerr
		}
	}
	if out.Len() == 0 {
		return nil, errors.New("speecher 返回了空内容")
	}
	// A check page is only an obstacle when it came in answer to an ordinary
	// page; fetched on purpose, it is the page the caller wants.
	if !isCheckLoc(rawurl) && isCheckPage(out.Bytes()) {
		return nil, &HumanCheckError{URL: checkURLFromBody(out.Bytes())}
	}
	return out.Bytes(), nil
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
