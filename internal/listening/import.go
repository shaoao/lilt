package listening

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lilt/internal/speecher"
)

// Imported is one article the learner brought into 听力: a title, the body
// they pasted, the sentences it was cut into, and the Chinese line for each
// sentence once it has been translated. It is kept beside the downloaded
// lessons so it opens without the network next time.
type Imported struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Sentences []string  `json:"sentences"`
	Chinese   []string  `json:"chinese,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

var importMu sync.Mutex

func importsPath() string {
	dir := CacheDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "导入文章", "articles.json")
}

// Imports returns the learner's imported articles, newest first. A missing
// file simply means none have been added yet.
func Imports() []Imported {
	importMu.Lock()
	defer importMu.Unlock()
	return loadImports()
}

func loadImports() []Imported {
	path := importsPath()
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	var out []Imported
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	for i := range out {
		if len(out[i].Sentences) == 0 && strings.TrimSpace(out[i].Body) != "" {
			out[i].Sentences = speecher.SplitSentences(out[i].Body)
		}
	}
	return out
}

func saveImports(list []Imported) error {
	path := importsPath()
	if path == "" {
		return errors.New("没有听力缓存目录")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(list)
	if err != nil {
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
	now := time.Now()
	sum := sha1.Sum([]byte(now.Format(time.RFC3339Nano) + "\x00" + body))
	it := Imported{
		ID:        hex.EncodeToString(sum[:8]),
		Title:     title,
		Body:      body,
		Sentences: sentences,
		Chinese:   make([]string, len(sentences)),
		CreatedAt: now,
	}
	importMu.Lock()
	defer importMu.Unlock()
	list := loadImports()
	list = append([]Imported{it}, list...)
	if err := saveImports(list); err != nil {
		return Imported{}, err
	}
	return it, nil
}

// SaveImportTranslations stores the Chinese lines for an imported article.
func SaveImportTranslations(id string, zh []string) (Imported, error) {
	importMu.Lock()
	defer importMu.Unlock()
	list := loadImports()
	for i := range list {
		if list[i].ID != id {
			continue
		}
		list[i].Chinese = zh
		if err := saveImports(list); err != nil {
			return Imported{}, err
		}
		return list[i], nil
	}
	return Imported{}, errors.New("没有这篇文章")
}

// DeleteImport removes one imported article from the list.
func DeleteImport(id string) error {
	importMu.Lock()
	defer importMu.Unlock()
	list := loadImports()
	out := list[:0]
	found := false
	for _, it := range list {
		if it.ID == id {
			found = true
			continue
		}
		out = append(out, it)
	}
	if !found {
		return nil
	}
	return saveImports(out)
}
