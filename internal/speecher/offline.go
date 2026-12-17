package speecher

import (
	"context"
	"crypto/sha1"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"lilt/internal/cache"
)

// The two library shelves are small pieces of metadata: 300 listening
// lessons and 700 reading articles, each with its topic and clip counts. A
// snapshot of both travels inside the program (snapshot.json, embedded
// below), so a shelf paints the moment it is opened — no matter how slow or
// blocked the network is, and without ever sending the learner through the
// site's picture check just to see the list.
//
// The site's own pages are still read, quietly, in the background: a
// successful refresh replaces the snapshot copy in memory and on disk, and
// a challenged or failed refresh leaves the shelf already held untouched.

//go:embed snapshot.json
var snapshotFS embed.FS

type snapListening struct {
	Slug      string  `json:"slug"`
	Level     string  `json:"level"`
	Title     string  `json:"title"`
	Questions int     `json:"q"`
	Secs      float64 `json:"secs,omitempty"`
	Topic     string  `json:"topic,omitempty"`
}

type snapReadingLesson struct {
	Slug      string `json:"slug"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Words     int    `json:"words,omitempty"`
	Questions int    `json:"q"`
	Excerpt   string `json:"excerpt,omitempty"`
}

type snapReading struct {
	Lessons    []snapReadingLesson             `json:"lessons"`
	Audio      map[string][]float64            `json:"audio"`
	AudioExtra map[string]map[string][]float64 `json:"audio_extra"`
	Accents    map[string]string               `json:"accents"`
}

type snapshotFile struct {
	Version   int               `json:"version"`
	Updated   string            `json:"updated"`
	Listening []snapListening   `json:"listening"`
	Reading   snapReading       `json:"reading"`
	ReadTopic map[string]string `json:"read_topic,omitempty"`
}

type listeningCache struct {
	Saved   time.Time       `json:"saved"`
	Lessons []snapListening `json:"lessons"`
}

type readingCache struct {
	Saved     time.Time         `json:"saved"`
	Reading   snapReading       `json:"reading"`
	ReadTopic map[string]string `json:"read_topic,omitempty"`
}

var (
	snapOnce sync.Once
	snapList []ListeningLesson
	snapRead *ReadingCatalog
)

func loadSnapshot() {
	snapOnce.Do(func() {
		data, err := snapshotFS.ReadFile("snapshot.json")
		if err != nil {
			return
		}
		var f snapshotFile
		if json.Unmarshal(data, &f) != nil {
			return
		}
		snapList = listenFromSnap(f.Listening)
		snapRead = readFromSnap(f.Reading, f.ReadTopic)
	})
}

func snapshotListening() []ListeningLesson {
	loadSnapshot()
	return snapList
}

func snapshotReading() *ReadingCatalog {
	loadSnapshot()
	return snapRead
}

func listenFromSnap(in []snapListening) []ListeningLesson {
	out := make([]ListeningLesson, len(in))
	for i, l := range in {
		out[i] = ListeningLesson{
			Slug: l.Slug, Level: l.Level, Title: l.Title,
			Questions: l.Questions, Secs: l.Secs, Topic: l.Topic,
		}
	}
	return out
}

func listenToSnap(in []ListeningLesson) []snapListening {
	out := make([]snapListening, len(in))
	for i, l := range in {
		out[i] = snapListening{
			Slug: l.Slug, Level: l.Level, Title: l.Title,
			Questions: l.Questions, Secs: l.Secs, Topic: l.Topic,
		}
	}
	return out
}

func readFromSnap(r snapReading, topics map[string]string) *ReadingCatalog {
	out := &ReadingCatalog{
		Lessons:    make([]ReadingLesson, len(r.Lessons)),
		Audio:      r.Audio,
		AudioExtra: r.AudioExtra,
		Accents:    r.Accents,
	}
	for i, l := range r.Lessons {
		out.Lessons[i] = ReadingLesson{
			Slug: l.Slug, Level: l.Level, Title: l.Title,
			Words: l.Words, Questions: l.Questions, Excerpt: l.Excerpt,
			Topic: topics[l.Slug],
		}
	}
	return out
}

func readToSnap(cat *ReadingCatalog) (snapReading, map[string]string) {
	if cat == nil {
		return snapReading{}, nil
	}
	r := snapReading{
		Lessons:    make([]snapReadingLesson, len(cat.Lessons)),
		Audio:      cat.Audio,
		AudioExtra: cat.AudioExtra,
		Accents:    cat.Accents,
	}
	topics := make(map[string]string)
	for i, l := range cat.Lessons {
		r.Lessons[i] = snapReadingLesson{
			Slug: l.Slug, Level: l.Level, Title: l.Title,
			Words: l.Words, Questions: l.Questions, Excerpt: l.Excerpt,
		}
		if l.Topic != "" {
			topics[l.Slug] = l.Topic
		}
	}
	return r, topics
}

// ---- on-disk cache ------------------------------------------------------

const (
	// Lesson bodies are tiny (a couple of kilobytes), so a few hundred of
	// them cost almost nothing and make reopening an article instant.
	lessonCacheMax = 500
	// Recordings are bigger; the folder is held to a fixed budget and the
	// oldest files give way first.
	audioCacheBudget = 72 << 20
)

func isFreshName(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return s != ""
}

func onlineDir(parts ...string) string {
	dir := CacheDir()
	if dir == "" {
		return ""
	}
	all := append([]string{dir, "speecher_online"}, parts...)
	return filepath.Join(all...)
}

func listenCachePath() string {
	return onlineDir("listening.json")
}

func readCachePath() string {
	return onlineDir("reading.json")
}

func lessonCachePath(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" || !isFreshName(slug) {
		slug = fmt.Sprintf("h-%x", sha1.Sum([]byte(slug)))
	}
	return onlineDir("lessons", slug+".json")
}

func audioCachePath(key string) string {
	if key == "" {
		return ""
	}
	sum := sha1.Sum([]byte(key))
	return onlineDir("audio", hex.EncodeToString(sum[:])+".mp3")
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	if path == "" {
		return errors.New("没有可写的路径")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadListeningDisk() ([]ListeningLesson, bool) {
	path := listenCachePath()
	if path == "" {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var c listeningCache
	if json.Unmarshal(data, &c) != nil || len(c.Lessons) == 0 {
		return nil, false
	}
	return listenFromSnap(c.Lessons), true
}

func saveListeningDisk(list []ListeningLesson) {
	path := listenCachePath()
	if path == "" || len(list) == 0 {
		return
	}
	data, err := json.Marshal(listeningCache{Saved: time.Now(), Lessons: listenToSnap(list)})
	if err != nil {
		return
	}
	_ = writeFileAtomic(path, data, 0o644)
}

func loadReadingDisk() (*ReadingCatalog, bool) {
	path := readCachePath()
	if path == "" {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var c readingCache
	if json.Unmarshal(data, &c) != nil || len(c.Reading.Lessons) == 0 {
		return nil, false
	}
	return readFromSnap(c.Reading, c.ReadTopic), true
}

func saveReadingDisk(cat *ReadingCatalog) {
	path := readCachePath()
	if path == "" || cat == nil || len(cat.Lessons) == 0 {
		return
	}
	r, topics := readToSnap(cat)
	data, err := json.Marshal(readingCache{Saved: time.Now(), Reading: r, ReadTopic: topics})
	if err != nil {
		return
	}
	_ = writeFileAtomic(path, data, 0o644)
}

func loadLessonDisk(slug string) (Lesson, bool) {
	path := lessonCachePath(slug)
	if path == "" {
		return Lesson{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Lesson{}, false
	}
	var l Lesson
	if json.Unmarshal(data, &l) != nil || strings.TrimSpace(l.Body) == "" {
		return Lesson{}, false
	}
	cache.Touch(path)
	return l, true
}

func saveLessonDisk(slug string, l Lesson) {
	path := lessonCachePath(slug)
	if path == "" || strings.TrimSpace(l.Body) == "" {
		return
	}
	data, err := json.Marshal(l)
	if err != nil {
		return
	}
	if writeFileAtomic(path, data, 0o644) == nil {
		pruneFiles(filepath.Dir(path), lessonCacheMax, 0)
		cache.EnforceSoon()
	}
}

func loadAudioDisk(key string) ([]byte, bool) {
	path := audioCachePath(key)
	if path == "" {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	cache.Touch(path)
	return data, true
}

func saveAudioDisk(key string, data []byte) {
	if len(data) == 0 || len(data) > dataLimit {
		return
	}
	path := audioCachePath(key)
	if path == "" {
		return
	}
	if writeFileAtomic(path, data, 0o644) == nil {
		pruneFiles(filepath.Dir(path), 0, audioCacheBudget)
		cache.EnforceSoon()
	}
}

// pruneFiles keeps a cache folder bounded: when it holds more than maxCount
// files or more than maxBytes bytes, the oldest files are removed first.
// Zero means "no limit on this axis".
func pruneFiles(dir string, maxCount int, maxBytes int64) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return
	}
	if maxCount <= 0 && maxBytes <= 0 {
		return
	}
	type fInfo struct {
		name string
		size int64
		mod  time.Time
	}
	files := make([]fInfo, 0, len(entries))
	var total int64
	for _, e := range entries {
		if e.IsDir() || strings.HasSuffix(e.Name(), ".tmp") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fInfo{e.Name(), info.Size(), info.ModTime()})
		total += info.Size()
	}
	if (maxCount <= 0 || len(files) <= maxCount) && (maxBytes <= 0 || total <= maxBytes) {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	for len(files) > 0 {
		overCount := maxCount > 0 && len(files) > maxCount
		overBytes := maxBytes > 0 && total > maxBytes
		if !overCount && !overBytes {
			break
		}
		f := files[0]
		files = files[1:]
		if err := os.Remove(filepath.Join(dir, f.name)); err == nil {
			total -= f.size
		}
	}
}

// ---- live refresh -------------------------------------------------------

// RefreshListeningCatalog reads the live listening shelf from speecher.org
// and replaces the memory and disk copies when the page is usable. A
// challenged, truncated or failed response leaves the shelf already held
// untouched, and never asks the learner to solve anything: the snapshot
// already on screen is good enough to browse.
func RefreshListeningCatalog(ctx context.Context) ([]ListeningLesson, error) {
	body, err := fetchBytes(ctx, siteURL+"/zh/english/listening", nil)
	if err != nil {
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
	if base := len(snapshotListening()); base >= 100 && len(out) < base/2 {
		return nil, errors.New("听力目录不完整")
	}
	topics := pageTopics(page)
	for i := range out {
		out[i].Topic = topics[out[i].Slug]
	}
	catMu.Lock()
	listCat, listCatAt = out, time.Now()
	catMu.Unlock()
	saveListeningDisk(out)
	return out, nil
}

// RefreshReadingLibrary reads the live reading shelf, keeping only the
// articles that carry a comprehension question, exactly as the site does.
// Like the listening refresh it is silent about a challenge or a failure.
func RefreshReadingLibrary(ctx context.Context) (*ReadingCatalog, error) {
	body, err := fetchBytes(ctx, siteURL+"/zh/english/reading", nil)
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
	if base := snapshotReading(); base != nil && len(base.Lessons) >= 100 && len(kept) < len(base.Lessons)/2 {
		return nil, errors.New("阅读目录不完整")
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
	saveReadingDisk(out)
	return out, nil
}
