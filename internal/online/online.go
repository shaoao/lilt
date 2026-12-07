// Package online is the shelf that is not in the binary.
//
// The app carries a handful of books; TypeWords publishes a few hundred more.
// They live in the project's GitHub repository under books/online and are
// served through a CDN, so a learner can browse the whole shelf without any
// of it taking room in the download until a book is opened.
package online

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Base is where the shelf lives. It is the jsDelivr mirror of the project's
// repository: a directory tree on GitHub, addressed like a folder, cached at
// the edge.
const Base = "https://cdn.jsdmirror.com/gh/shaoao/lilt@main/books/online"

// mirrors are the same shelf served by the other jsDelivr edges. One edge
// sometimes answers 403 for a file it has not cached, while another has it;
// a request tries them in turn before it gives up, so a book that is on
// GitHub is a book that opens.
var mirrors = []string{
	Base,
	"https://fastly.jsdelivr.net/gh/shaoao/lilt@main/books/online",
	"https://gcore.jsdelivr.net/gh/shaoao/lilt@main/books/online",
	"https://testingcf.jsdelivr.net/gh/shaoao/lilt@main/books/online",
}

// Book is one entry of index.json: everything a learner wants to know before
// opening a book, without downloading any of its words.
type Book struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Desc       string   `json:"desc"`
	Category   string   `json:"category"`
	Tags       []string `json:"tags"`
	Difficulty string   `json:"difficulty"`
	Level      int      `json:"level"`
	Words      int      `json:"words"`
	Bytes      int      `json:"bytes"`
	Path       string   `json:"path"`
	Updated    string   `json:"updated"`
}

// Index is the whole shelf as one file.
type Index struct {
	Version int    `json:"version"`
	Updated string `json:"updated"`
	Total   int    `json:"total"`
	Words   int    `json:"words"`
	Bytes   int    `json:"bytes"`
	Books   []Book `json:"books"`
}

// client speaks to the CDN without the environment's proxy. A machine whose
// local proxy is not running would otherwise make every request fail before
// it left the app, and the CDN is reachable without one.
var client = &http.Client{
	Timeout: 40 * time.Second,
	Transport: &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     true,
	},
}

// FetchIndex reads the shelf list. A successful read is kept at cache so the
// shelf still opens when the network does not: the cache is the last shelf
// the learner saw, not an empty page. The URL carries the second, which costs
// one query and makes a book added to the folder visible on the next open
// rather than whenever an edge decides to expire.
func FetchIndex(cache string) (Index, error) {
	var idx Index
	body, err := fetchShelf("/index.json?t="+strconv.FormatInt(time.Now().Unix(), 10), nil)
	if err == nil {
		if json.Unmarshal(body, &idx) == nil && len(idx.Books) > 0 {
			if cache != "" {
				_ = os.MkdirAll(filepath.Dir(cache), 0o755)
				_ = writeFile(cache, body)
			}
			return idx, nil
		}
		err = errors.New("词库索引读不出来")
	}
	if cache != "" {
		if b, readErr := os.ReadFile(cache); readErr == nil {
			if json.Unmarshal(b, &idx) == nil && len(idx.Books) > 0 {
				return idx, nil
			}
		}
	}
	return Index{}, err
}

// Word is one entry of a book, read for the preview. It is only what the
// screen shows; a book opened for study goes through the app's own loader.
type Word struct {
	W    string `json:"w"`
	IPA  string `json:"ipa"`
	Pos  string `json:"pos"`
	ZH   string `json:"zh"`
	Ex   string `json:"ex"`
	ExZH string `json:"exzh"`
}

// ParseWords reads a book file into the words a preview shows.
func ParseWords(body []byte) ([]Word, error) {
	var doc struct {
		Words []Word `json:"words"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	if len(doc.Words) == 0 {
		return nil, errors.New("这本书是空的")
	}
	return doc.Words, nil
}

// FetchBook reads one book's words.
func FetchBook(rel string) ([]byte, error) {
	return FetchBookProgress(rel, nil)
}

// FetchBookProgress reads one book's words and reports how much has arrived,
// so a download can show its own progress instead of a spinner. The callback
// is called from the fetching goroutine.
func FetchBookProgress(rel string, on func(done, total int64)) ([]byte, error) {
	if rel == "" {
		return nil, errors.New("这本书没有文件")
	}
	body, err := fetchShelf(escapePath(rel), on)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Words []json.RawMessage `json:"words"`
	}
	if json.Unmarshal(body, &doc) != nil || len(doc.Words) == 0 {
		return nil, errors.New("这本书的文件是空的")
	}
	return body, nil
}

// escapePath quotes each segment of a book's path, because a few of the
// site's file names carry a space.
func escapePath(p string) string {
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// Filename is the name a book is kept under in a folder.
func Filename(id string) string {
	if id == "" {
		return "book.json"
	}
	// The id comes from a file anyone can publish, so it is a name only once
	// it has been proven to be one: a book called "../progress" would
	// otherwise be written over the learner's record.
	clean := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '-' || r == '_' || r == '.':
			return r
		}
		return '-'
	}, id)
	clean = strings.Trim(clean, ".")
	for strings.Contains(clean, "..") {
		clean = strings.ReplaceAll(clean, "..", ".")
	}
	clean = strings.Trim(clean, ".")
	if clean == "" || clean == "." {
		clean = "book"
	}
	if clean != id {
		// Two ids that clean to the same name would share one file, so a
		// name that had to be changed carries its own tag: the same id
		// always lands in the same place, and different ids never collide.
		h := fnv.New32a()
		h.Write([]byte(id))
		clean += "-" + fmt.Sprintf("%08x", h.Sum32())
	}
	return clean + ".json"
}

// Store writes a book file into dir, all at once: a reader in another
// goroutine, or a reload, must see the whole file or none of it.
func Store(dir, id string, body []byte) error {
	if dir == "" {
		return errors.New("没有词库目录")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, Filename(id))
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Has reports whether a book is already kept in dir.
func Has(dir, id string) bool {
	if dir == "" {
		return false
	}
	st, err := os.Stat(filepath.Join(dir, Filename(id)))
	return err == nil && st.Size() > 0
}

// Remove deletes a book's local copy. A missing file is not an error: the
// action is "make sure it is not here".
func Remove(dir, id string) error {
	if dir == "" {
		return nil
	}
	err := os.Remove(filepath.Join(dir, Filename(id)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// fetchShelf asks every edge at once for one file and takes the first that
// answers. The edges share one repository, so racing them turns a slow edge
// into no more than a slow edge: the fastest one wins and the rest are
// dropped. The search is still bounded, so a network that is simply down
// fails in the time a person would give a page.
func fetchShelf(path string, on func(done, total int64)) ([]byte, error) {
	deadline := time.Now().Add(25 * time.Second)
	resp, cancel, err := openShelf(path, deadline)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return readBody(resp, on)
}

// openShelf starts one request per edge and returns the first 200. The
// response keeps its body unread, so the caller streams it and reports real
// progress; the losing requests are cancelled the moment a winner exists.
func openShelf(path string, deadline time.Time) (*http.Response, func(), error) {
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	type result struct {
		resp   *http.Response
		cancel context.CancelFunc
		err    error
	}
	done := make(chan result, len(mirrors))
	for _, base := range mirrors {
		base := base
		go func() {
			rctx, rcancel := context.WithCancel(ctx)
			resp, err := request(rctx, base+"/"+path)
			if err != nil {
				rcancel()
				done <- result{err: err}
				return
			}
			done <- result{resp: resp, cancel: rcancel}
		}()
	}
	var last error
	for range mirrors {
		r := <-done
		if r.err == nil {
			// The winner keeps its request alive; every other request is
			// already closed or cancelled when its result came back, and
			// this cancel covers the ones still in flight.
			winner := r.resp
			// The losers have already been asked to give up, but requests
			// that were on the wire still report back. Take their results
			// and hang up on them, so no socket is left holding a body
			// nobody will read.
			go func() {
				for i := 0; i < len(mirrors)-1; i++ {
					loser := <-done
					if loser.err == nil {
						loser.resp.Body.Close()
					}
					if loser.cancel != nil {
						loser.cancel()
					}
				}
			}()
			return winner, func() {
				r.cancel()
				cancel()
			}, nil
		}
		last = r.err
	}
	cancel()
	if last == nil {
		last = errors.New("连接不上词库")
	}
	return nil, func() {}, last
}

// request makes one GET and hands back a 200 response with its body open.
func request(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "lilt-online-shelf/1.0")
	// Ask for the bytes as they are. Go's transport otherwise negotiates
	// gzip and hides the length, and a download without a length cannot say
	// how far along it is.
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s：%s", url, resp.Status)
	}
	return resp, nil
}

// readBody reads a response in chunks, reporting the count after each one.
func readBody(resp *http.Response, on func(done, total int64)) ([]byte, error) {
	const limit = 32 << 20
	total := resp.ContentLength
	if total < 0 || total > limit {
		total = 0
	}
	var buf bytes.Buffer
	if total > 0 {
		buf.Grow(int(total))
	}
	chunk := make([]byte, 128<<10)
	var done int64
	for {
		n, err := resp.Body.Read(chunk)
		if n > 0 {
			done += int64(n)
			if done > limit {
				return nil, errors.New("文件太大了")
			}
			buf.Write(chunk[:n])
			if on != nil {
				on(done, total)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// writeFile writes a file through a temporary name, so a half-written cache
// cannot be read back as a shelf.
func writeFile(path string, body []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
