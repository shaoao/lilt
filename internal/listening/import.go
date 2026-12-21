package listening

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"lilt/internal/speecher"
)

// Imported is one article the learner brought into 听力: a title, the body
// they pasted, the sentences it was cut into, and the Chinese line for each
// sentence once it has been translated.
//
// Each article is kept as its own folder under 导入文章, with its text, its
// translation file and its synthesised audio side by side, so the learner
// can see and manage the files in 离线内容 and the folder stays readable.
type Imported struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Sentences []string `json:"sentences"`
	Chinese   []string `json:"chinese,omitempty"`
	// Source remembers the file an article came from, so the list can show
	// where it was imported from; pasted articles leave it empty.
	Source    string    `json:"source,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

var importMu sync.Mutex

func importsRoot() string {
	dir := CacheDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "导入文章")
}

func validImportID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	return !strings.ContainsAny(id, `/\`)
}

// Imports returns the learner's imported articles, newest first. A missing
// folder simply means none have been added yet.
func Imports() []Imported {
	importMu.Lock()
	defer importMu.Unlock()
	migrateLegacyLocked()
	return loadAllLocked()
}

func migrateLegacyLocked() {
	root := importsRoot()
	if root == "" {
		return
	}
	legacy := filepath.Join(root, "articles.json")
	b, err := os.ReadFile(legacy)
	if err != nil || len(b) == 0 {
		return
	}
	var list []Imported
	if json.Unmarshal(b, &list) != nil {
		return
	}
	for _, it := range list {
		if !validImportID(it.ID) {
			continue
		}
		dir := filepath.Join(root, it.ID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			continue
		}
		meta := it
		meta.Chinese = nil
		metaPath := filepath.Join(dir, "article.json")
		if _, err := os.Stat(metaPath); os.IsNotExist(err) {
			writeJSONFile(metaPath, meta)
		}
		if len(it.Chinese) > 0 {
			zhPath := filepath.Join(dir, "zh.json")
			if _, err := os.Stat(zhPath); os.IsNotExist(err) {
				writeJSONFile(zhPath, it.Chinese)
			}
		}
		oldAudio := filepath.Join(root, it.ID+".mp3")
		if _, err := os.Stat(oldAudio); err == nil {
			newAudio := filepath.Join(dir, "audio.mp3")
			if _, err := os.Stat(newAudio); os.IsNotExist(err) {
				_ = os.Rename(oldAudio, newAudio)
			}
		}
	}
	_ = os.Remove(legacy)
}

func loadAllLocked() []Imported {
	root := importsRoot()
	if root == "" {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := make([]Imported, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || !validImportID(e.Name()) {
			continue
		}
		it, ok := loadOneLocked(e.Name())
		if ok {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func loadOneLocked(id string) (Imported, bool) {
	dir := filepath.Join(importsRoot(), id)
	b, err := os.ReadFile(filepath.Join(dir, "article.json"))
	if err != nil || len(b) == 0 {
		return Imported{}, false
	}
	var it Imported
	if json.Unmarshal(b, &it) != nil {
		return Imported{}, false
	}
	if it.ID == "" {
		it.ID = id
	}
	it.Chinese = nil
	if b, err := os.ReadFile(filepath.Join(dir, "zh.json")); err == nil && len(b) > 0 {
		var zh []string
		if json.Unmarshal(b, &zh) == nil {
			it.Chinese = zh
		}
	}
	if len(it.Sentences) == 0 && strings.TrimSpace(it.Body) != "" {
		it.Sentences = speecher.SplitSentences(it.Body)
	}
	return it, true
}

func writeJSONFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ImportedByID looks one imported article up.
func ImportedByID(id string) (Imported, bool) {
	for _, it := range Imports() {
		if it.ID == id {
			return it, true
		}
	}
	return Imported{}, false
}

// AddImport cuts the pasted body into sentences and keeps the article.
// The title falls back to the first sentence when the learner leaves it
// blank.
func AddImport(title, body string) (Imported, error) {
	return AddImportSource(title, body, "")
}

// AddImportSource is AddImport for an article read from a file: source is
// the file's name, kept with the article for display.
func AddImportSource(title, body, source string) (Imported, error) {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if body == "" {
		return Imported{}, errors.New("文章内容是空的")
	}
	sentences := speecher.SplitSentences(body)
	if len(sentences) == 0 {
		return Imported{}, errors.New("没有读到英文句子")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = sentences[0]
	}
	if r := []rune(title); len(r) > 56 {
		title = string(r[:56]) + "…"
	}
	root := importsRoot()
	if root == "" {
		return Imported{}, errors.New("没有听力数据目录")
	}
	now := time.Now()
	sum := sha1.Sum([]byte(now.Format(time.RFC3339Nano) + "\x00" + body))
	id := hex.EncodeToString(sum[:8])
	it := Imported{
		ID:        id,
		Title:     title,
		Body:      body,
		Sentences: sentences,
		Chinese:   make([]string, len(sentences)),
		Source:    strings.TrimSpace(source),
		CreatedAt: now,
	}
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Imported{}, err
	}
	meta := it
	meta.Chinese = nil
	if err := writeJSONFile(filepath.Join(dir, "article.json"), meta); err != nil {
		return Imported{}, err
	}
	return it, nil
}

// SaveImportTranslations stores the Chinese lines for an imported article
// in its own zh.json file beside the article.
func SaveImportTranslations(id string, zh []string) (Imported, error) {
	importMu.Lock()
	defer importMu.Unlock()
	if !validImportID(id) {
		return Imported{}, errors.New("没有这篇文章")
	}
	dir := filepath.Join(importsRoot(), id)
	if _, err := os.Stat(filepath.Join(dir, "article.json")); err != nil {
		return Imported{}, errors.New("没有这篇文章")
	}
	if err := writeJSONFile(filepath.Join(dir, "zh.json"), zh); err != nil {
		return Imported{}, err
	}
	it, ok := loadOneLocked(id)
	if !ok {
		return Imported{}, errors.New("没有这篇文章")
	}
	return it, nil
}

// DeleteImport removes one imported article and every file it owns.
func DeleteImport(id string) error {
	importMu.Lock()
	defer importMu.Unlock()
	if !validImportID(id) {
		return nil
	}
	root := importsRoot()
	if root == "" {
		return nil
	}
	if err := os.RemoveAll(filepath.Join(root, id)); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(root, id+".mp3"))
	return nil
}

// ImportDir is the folder that holds one imported article's files.
func ImportDir(id string) string {
	root := importsRoot()
	if root == "" || !validImportID(id) {
		return ""
	}
	return filepath.Join(root, id)
}

// ImportAudioPath is where an imported article's joined speech lives.
func ImportAudioPath(id string) string {
	dir := ImportDir(id)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "audio.mp3")
}

// ImportSize reports how many bytes one imported article takes on disk:
// its text, translation file and synthesised audio.
func ImportSize(id string) int64 {
	dir := ImportDir(id)
	if dir == "" {
		return 0
	}
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// ImportStats reports how many imported articles are kept and how much
// room all of them take, for 离线内容's summary.
func ImportStats() (count int, bytes int64) {
	importMu.Lock()
	defer importMu.Unlock()
	migrateLegacyLocked()
	list := loadAllLocked()
	for _, it := range list {
		count++
		bytes += ImportSize(it.ID)
	}
	return count, bytes
}
