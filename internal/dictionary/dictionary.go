// Package dictionary is the general lookup behind 查词: a word the shelf
// does not hold is still a word a reader may point at, so the lookup window
// asks a dictionary on the web rather than stopping at the app's own
// vocabulary.
//
// The look is split in two: Quick answers with the word and its Chinese
// meaning from the fast suggestion endpoint, and Details fills in the
// phonetics, senses and examples. The window can show the first answer while
// the second is still on its way, which is what makes a lookup feel instant.
//
// Nothing here is stored: the answer is fetched for the query in front of
// the reader and dropped when the window closes. That keeps the app and its
// memory as small as the shelf alone.
package dictionary

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// Definition is one English sense of a looked-up word.
type Definition struct {
	POS  string
	Text string
}

// Example is one bilingual sentence the word appears in.
type Example struct {
	EN string
	ZH string
}

// Result is what a lookup found, in the order the window shows it.
type Result struct {
	// Query is what the reader typed.
	Query string
	// Word is the English headword the answer is about, which differs from
	// Query when the query was Chinese.
	Word string
	// Phonetic is the pronunciation, when the dictionary gives one.
	Phonetic string
	// ZH is the Chinese meaning: the entry's own senses for an English
	// query, or the reader's own query for a Chinese one.
	ZH string
	// ChineseQuery reports that the reader searched from Chinese.
	ChineseQuery bool
	// Sentence reports that the query was more than one word: a collocation
	// like "look forward to", or a whole line. The window labels the answer
	// accordingly and skips the word-level parts, which mean nothing here.
	Sentence bool
	// Tags are the exams the word is listed for, such as 高中 or CET6.
	Tags []string
	// Definitions are the English senses, which arrive with Details.
	Definitions []Definition
	// Examples are bilingual sentences, the part that makes a meaning land.
	Examples []Example
}

// client is one shared HTTP client: a lookup is a small request, and a new
// connection per word would be slower than the request itself.
var client = &http.Client{Timeout: 10 * time.Second}

// Quick answers with the headword and its Chinese meaning, before the fuller
// entry is fetched. A Chinese query comes back with the English words that
// carry it, so the window can open on the first of them at once.
//
// More than one word is answered the same way, and deliberately so: the
// suggestion endpoint knows collocations ("look forward to") and famous lines
// as entries of their own. A line it does not know is translated instead, so
// anything a reader can paste into the field gets a meaning rather than an
// error.
func Quick(ctx context.Context, query string) (Result, error) {
	q := strings.TrimSpace(query)
	res := Result{Query: q}
	if q == "" {
		return res, fmt.Errorf("没有可查的词")
	}
	if hasHan(q) {
		sug, err := suggest(ctx, q)
		if err != nil {
			return res, err
		}
		res.ChineseQuery = true
		res.ZH = q
		res.Word = firstEnglish(sug.Explain)
		if res.Word == "" {
			return res, fmt.Errorf("没有找到「%s」", q)
		}
		return res, nil
	}
	res.Sentence = len(strings.Fields(q)) > 1
	sug, err := suggest(ctx, q)
	if err == nil {
		res.Word = strings.TrimSpace(sug.Entry)
		if res.Word == "" {
			res.Word = q
		}
		res.ZH = clean(sug.Explain)
		return res, nil
	}
	if res.Sentence {
		if zh, terr := translateText(ctx, q); terr == nil {
			res.Word = q
			res.ZH = zh
			return res, nil
		}
	}
	// The entry may still know a word the suggestion endpoint does not, so
	// the second half of the lookup gets its chance rather than the window
	// giving up on the first request.
	res.Word = q
	return res, nil
}

// Details fills in a Quick answer with phonetics, exam tags, English senses
// and bilingual examples.
func Details(ctx context.Context, word string) (Result, error) {
	entry, err := fetch(ctx, word)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Query:       word,
		Word:        entry.Word,
		Phonetic:    entry.Phonetic,
		ZH:          entry.ZH,
		Tags:        entry.Tags,
		Definitions: entry.Definitions,
		Examples:    entry.Examples,
	}, nil
}

// suggestion is one line from the fast suggest endpoint.
type suggestion struct {
	Entry   string
	Explain string
}

// suggest is the quick half of a lookup: one small request that answers with
// the headword and a Chinese meaning, in either direction.
func suggest(ctx context.Context, query string) (suggestion, error) {
	u := "https://dict.youdao.com/suggest?num=3&doctype=json&q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return suggestion{}, err
	}
	req.Header.Set("User-Agent", "Lilt/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return suggestion{}, fmt.Errorf("网络不可用，先查词库里有的词")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return suggestion{}, fmt.Errorf("查词服务暂时不可用")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return suggestion{}, fmt.Errorf("查词服务暂时不可用")
	}
	var page struct {
		Data struct {
			Entries []struct {
				Entry   string `json:"entry"`
				Explain string `json:"explain"`
			} `json:"entries"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &page); err != nil || len(page.Data.Entries) == 0 {
		return suggestion{}, fmt.Errorf("没有找到「%s」", query)
	}
	return suggestion{
		Entry:   page.Data.Entries[0].Entry,
		Explain: page.Data.Entries[0].Explain,
	}, nil
}

// translateText asks for the meaning of a whole line. It is the last resort
// for a sentence the dictionary keeps no entry for: a reader who has pasted a
// line wants the line's meaning, not four unknown words. The answer arrives
// as rows of [translation, detected language], one row per sentence.
func translateText(ctx context.Context, text string) (string, error) {
	u := "https://clients5.google.com/translate_a/t?client=dict-chrome-ex&sl=auto&tl=zh-CN&q=" +
		url.QueryEscape(text)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Lilt/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("网络不可用，先查词库里有的词")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("翻译服务暂时不可用")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("翻译服务暂时不可用")
	}
	var rows [][]string
	if err := json.Unmarshal(body, &rows); err != nil {
		return "", fmt.Errorf("没有找到这句话的翻译")
	}
	var parts []string
	for _, row := range rows {
		if len(row) > 0 && strings.TrimSpace(row[0]) != "" {
			parts = append(parts, strings.TrimSpace(row[0]))
		}
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("没有找到这句话的翻译")
	}
	return strings.Join(parts, ""), nil
}

// entry is the part of a dictionary answer the window needs.
type entry struct {
	Word        string
	Phonetic    string
	ZH          string
	Tags        []string
	Definitions []Definition
	Examples    []Example
}

// fetch asks Youdao's public dictionary page for one word. It answers with
// both sides at once — Chinese senses, English senses, phonetics and
// bilingual examples — so the second half of a lookup is one request.
func fetch(ctx context.Context, word string) (entry, error) {
	u := "https://dict.youdao.com/jsonapi?q=" + url.QueryEscape(word)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return entry{}, err
	}
	req.Header.Set("User-Agent", "Lilt/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return entry{}, fmt.Errorf("网络不可用")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return entry{}, fmt.Errorf("查词服务暂时不可用")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return entry{}, fmt.Errorf("查词服务暂时不可用")
	}
	var page youdao
	if err := json.Unmarshal(body, &page); err != nil {
		return entry{}, fmt.Errorf("查词服务暂时不可用")
	}

	out := entry{Word: word}
	if page.Simple != nil && page.Simple.Query != "" {
		out.Word = page.Simple.Query
	}
	if page.EC != nil && len(page.EC.Word) > 0 {
		w := page.EC.Word[0]
		if w.USPhone != "" {
			out.Phonetic = w.USPhone
		} else if w.UKPhone != "" {
			out.Phonetic = w.UKPhone
		}
		var senses []string
		for _, trs := range w.Trs {
			for _, tr := range trs.Tr {
				for _, line := range lines(tr.L.I) {
					if line = clean(line); line != "" {
						senses = appendUnique(senses, line)
					}
				}
			}
		}
		out.ZH = strings.Join(senses, "；")
		out.Tags = trimTags(page.EC.ExamType, 4)
	}
	if page.EE != nil {
		if out.Phonetic == "" {
			out.Phonetic = page.EE.Word.Phone
		}
		for _, trs := range page.EE.Word.Trs {
			for _, tr := range trs.Tr {
				text := clean(tr.L.I)
				if text == "" {
					continue
				}
				out.Definitions = append(out.Definitions, Definition{
					POS: trs.Pos, Text: text,
				})
				if len(out.Definitions) >= 6 {
					break
				}
			}
			if len(out.Definitions) >= 6 {
				break
			}
		}
	}
	if out.ZH == "" && page.WebTrans != nil {
		for _, w := range page.WebTrans.Translation {
			if !strings.EqualFold(w.Key, word) {
				continue
			}
			for _, t := range w.Trans {
				if v := clean(t.Value); v != "" {
					out.ZH = v
					break
				}
			}
			if out.ZH != "" {
				break
			}
		}
	}
	if page.Blng != nil && !isLine(word) {
		// Examples belong to a word or a collocation. For a whole line they
		// would only be other lines that happen to contain it, which is not
		// what was asked.
		for _, pair := range page.Blng.Pairs {
			en := clean(pair.Sentence)
			if en == "" {
				continue
			}
			out.Examples = append(out.Examples, Example{
				EN: en, ZH: clean(pair.Translation),
			})
			if len(out.Examples) >= 3 {
				break
			}
		}
	}
	if out.Word == "" {
		out.Word = word
	}
	if out.ZH == "" && len(out.Definitions) == 0 && len(out.Examples) == 0 {
		return entry{}, fmt.Errorf("没有找到「%s」", word)
	}
	return out, nil
}

// youdao is the part of the dictionary page the window reads.
type youdao struct {
	EC *struct {
		ExamType []string `json:"exam_type"`
		Word     []struct {
			USPhone string `json:"usphone"`
			UKPhone string `json:"ukphone"`
			Trs     []struct {
				Tr []struct {
					L struct {
						I json.RawMessage `json:"i"`
					} `json:"l"`
				} `json:"tr"`
			} `json:"trs"`
		} `json:"word"`
	} `json:"ec"`
	EE *struct {
		Word struct {
			Phone string `json:"phone"`
			Trs   []struct {
				Pos string `json:"pos"`
				Tr  []struct {
					L struct {
						I string `json:"i"`
					} `json:"l"`
				} `json:"tr"`
			} `json:"trs"`
		} `json:"word"`
	} `json:"ee"`
	Simple *struct {
		Query string `json:"query"`
	} `json:"simple"`
	Blng *struct {
		Pairs []struct {
			Sentence    string `json:"sentence"`
			Translation string `json:"sentence-translation"`
		} `json:"sentence-pair"`
	} `json:"blng_sents_part"`
	WebTrans *struct {
		Translation []struct {
			Key   string `json:"key"`
			Trans []struct {
				Value string `json:"value"`
			} `json:"trans"`
		} `json:"web-translation"`
	} `json:"web_trans"`
}

// lines reads a sense that may be written as one string or as a list.
func lines(raw json.RawMessage) []string {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		return many
	}
	return nil
}

// clean strips the markup the dictionary puts around a headword and folds
// whitespace, so a sense can be shown as a sentence.
func clean(s string) string {
	s = html.UnescapeString(s)
	s = strings.NewReplacer("<b>", "", "</b>", "", "<em>", "", "</em>", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// appendUnique adds a line that is not already there.
func appendUnique(list []string, s string) []string {
	for _, have := range list {
		if have == s {
			return list
		}
	}
	return append(list, s)
}

// trimTags keeps the exam labels that fit in a small row.
func trimTags(tags []string, limit int) []string {
	out := make([]string, 0, min(len(tags), limit))
	for _, tag := range tags {
		if tag = strings.TrimSpace(tag); tag != "" {
			out = append(out, tag)
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

// firstEnglish picks the first English word out of a Chinese query's
// suggestion, which lists its equivalents separated by semicolons.
func firstEnglish(s string) string {
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ';' || r == '；' || r == ',' || r == '，' || r == '/' || r == '、'
	}) {
		part = strings.TrimSpace(part)
		if part == "" || hasHan(part) {
			continue
		}
		if i := strings.IndexAny(part, " \t"); i > 0 {
			part = part[:i]
		}
		return strings.Trim(part, " \t.,!?;:\"'")
	}
	return ""
}

// isLine reports whether a query reads as a whole line rather than as a word
// or a collocation: four words is already a sentence ("I am very happy").
func isLine(q string) bool {
	return len(strings.Fields(q)) >= 4
}

// hasHan reports whether a query is Chinese.
func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
