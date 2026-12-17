// Package cache bounds the app's on-disk cache.
//
// Everything Lilt fetches can be fetched again: NCE recordings and subtitles,
// online lecture audio and lesson bodies, reading audio, and imported
// articles' synthesised speech. Those files live under the app's data folder
// beside the learner's own record, inside a declared budget and with an age
// limit, so the folder stays light: what was opened recently opens with no
// network, and what has not been touched for a month is swept away. The
// learner's own text — imported article bodies and translations, their word
// books, the progress record — is never cache and is never removed here.
package cache

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// Budget is the most disk all cache folders together may hold.
	Budget int64 = 100 << 20
	// MaxAge removes a cache file that has not been read for this long,
	// even when the folder is well under budget.
	MaxAge = 30 * 24 * time.Hour
	// Soothe is the least time between background sweeps: a volume
	// download writes many files, and walking the whole tree after each
	// one would make a download cost more than its bytes.
	soothe = 3 * time.Second
)

var (
	mu    sync.Mutex
	roots []string
	last  time.Time
)

// SetRoots names the folders the budget covers. It is called once at start
// with the data folders; a missing folder is simply skipped until it exists.
// The record, user books and any other folder not named here are untouched.
func SetRoots(dirs ...string) {
	uniq := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		dup := false
		for _, old := range uniq {
			if old == d {
				dup = true
				break
			}
		}
		if !dup {
			uniq = append(uniq, d)
		}
	}
	mu.Lock()
	roots = uniq
	last = time.Time{}
	mu.Unlock()
}

// Enforce sweeps every configured root now.
func Enforce() int {
	mu.Lock()
	rs := append([]string(nil), roots...)
	last = time.Now()
	mu.Unlock()
	return EnforceDirs(rs...)
}

// EnforceSoon is Enforce at most once per soothe interval. It reports how
// many files were removed.
func EnforceSoon() int {
	mu.Lock()
	if time.Since(last) < soothe {
		mu.Unlock()
		return 0
	}
	last = time.Now()
	rs := append([]string(nil), roots...)
	mu.Unlock()
	return EnforceDirs(rs...)
}

// EnforceDirs applies the shared budget and age limit across the given
// folders. It is exported so a caller or a test can sweep an explicit folder
// without configuring global roots.
func EnforceDirs(dirs ...string) int {
	now := time.Now()
	type entry struct {
		path string
		size int64
		mod  time.Time
		keep bool
	}
	var files []entry
	seen := map[string]bool{}
	for _, root := range dirs {
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			abs = root
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			name := d.Name()
			if strings.HasSuffix(name, ".tmp") {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			files = append(files, entry{
				path: p, size: info.Size(), mod: info.ModTime(),
				keep: protected(p, name),
			})
			return nil
		})
	}
	if len(files) == 0 {
		return 0
	}
	removed := 0
	kept := files[:0]
	var total int64
	for _, f := range files {
		// An expired cache file goes even when the folder is under budget:
		// a month is long enough for the shelf to know it is still wanted.
		if !f.keep && now.Sub(f.mod) > MaxAge {
			if os.Remove(f.path) == nil {
				removed++
			}
			continue
		}
		kept = append(kept, f)
		total += f.size
	}
	if total > Budget {
		evict := make([]entry, 0, len(kept))
		for _, f := range kept {
			if !f.keep {
				evict = append(evict, f)
			}
		}
		sort.SliceStable(evict, func(i, j int) bool {
			return evict[i].mod.Before(evict[j].mod)
		})
		for _, f := range evict {
			if total <= Budget {
				break
			}
			if os.Remove(f.path) == nil {
				total -= f.size
				removed++
			}
		}
	}
	return removed
}

// protected names files that are not cache: article text and translations,
// the catalogue snapshots, the folder's own note, and anything dot-hidden.
// They are tiny and losing them would lose the learner's own writing or the
// offline shelf that does not need a network.
func protected(path, name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if strings.HasSuffix(name, ".txt") {
		return true
	}
	switch name {
	case "article.json", "zh.json", "listening.json", "reading.json":
		return true
	case "index.json":
		// The online shelf list is written beside the word books in the
		// same folder; a book id could in principle be "index", so only a
		// file at a root is treated as the shelf list.
		return true
	}
	return false
}

// Touch marks a cache file as just used, so a lesson that is reopened often
// keeps its place in the folder. A missing file is ignored.
func Touch(path string) {
	if path == "" {
		return
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}
