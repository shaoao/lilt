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
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"lilt/internal/speecher"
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
	// Translation is the translated line or passage, in the direction the
	// query asked for: Chinese for English text, English for Chinese text.
	// It is set for whole lines and paragraphs in either language, and for
	// a Chinese phrase whose English reading was found.
	Translation string
	// TranslatedTo names the language Translation is in: "zh" or "en".
	TranslatedTo string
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

// The translation endpoints are variables so a test can point them at a
// local server. Youdao answers fastest on an ordinary domestic connection
// and is tried first; Speecher and Google stay as fallbacks for the rare
// request Youdao cannot answer.
var (
	youdaoTranslateBase  = "https://dict.youdao.com/w/eng/"
	speecherTranslateURL = "https://speecher.org/index.php?action=translate"
	googleTranslateURL   = "https://clients5.google.com/translate_a/t"
)

// transCache keeps a small, bounded set of finished translations for the
// sitting: the same line is often looked up twice while reading, and a cache
// hit answers in a frame instead of another round trip. A mutex keeps the
// concurrent lookups of one passage from racing over the map.
const transCacheLimit = 256

var (
	transMu    sync.Mutex
	transCache = map[string]string{}
)

func cachedTranslation(key string) (string, bool) {
	transMu.Lock()
	v, ok := transCache[key]
	transMu.Unlock()
	return v, ok
}

func rememberTranslation(key, value string) {
	transMu.Lock()
	if _, exists := transCache[key]; !exists && len(transCache) >= transCacheLimit {
		// The map has no order; dropping one arbitrary entry keeps memory
		// flat without paying for a list on every hit.
		for k := range transCache {
			delete(transCache, k)
			break
		}
	}
	transCache[key] = value
	transMu.Unlock()
}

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
		res.ChineseQuery = true
		res.ZH = q
		res.Sentence = isLine(q)
		// The suggestion endpoint gives the English headword and the
		// translation endpoint gives the whole meaning; they are two small
		// requests, so they run together and whichever answers is used.
		type sugOut struct {
			s   suggestion
			err error
		}
		type trOut struct {
			text string
			err  error
		}
		sugCh := make(chan sugOut, 1)
		trCh := make(chan trOut, 1)
		go func() { s, err := suggest(ctx, q); sugCh <- sugOut{s, err} }()
		go func() { t, err := translate(ctx, q); trCh <- trOut{t, err} }()
		so, to := <-sugCh, <-trCh
		if to.err == nil && to.text != "" {
			res.Translation = to.text
			res.TranslatedTo = "en"
		}
		if so.err == nil {
			res.Word = firstEnglish(so.s.Explain)
		}
		if res.Word == "" {
			if res.Translation == "" {
				if so.err != nil {
					return res, so.err
				}
				return res, fmt.Errorf("没有找到「%s」", q)
			}
			// A sentence or a phrase with no single-word equivalent: the
			// translated line itself is the answer.
			res.Word = strings.TrimSpace(res.Translation)
			res.Sentence = true
		}
		return res, nil
	}
	res.Sentence = isLine(q)
	if res.Sentence {
		if zh, err := translate(ctx, q); err == nil && zh != "" {
			res.Word = q
			res.ZH = zh
			res.Translation = zh
			res.TranslatedTo = "zh"
			return res, nil
		}
		// Translation may be out of reach; the dictionary still gets its
		// chance below.
		res.Sentence = false
	}
	sug, err := suggest(ctx, q)
	if err == nil {
		res.Word = strings.TrimSpace(sug.Entry)
		if res.Word == "" {
			res.Word = q
		}
		res.ZH = clean(sug.Explain)
		return res, nil
	}
	if len(strings.Fields(q)) > 1 {
		if zh, terr := translate(ctx, q); terr == nil && zh != "" {
			res.Word = q
			res.ZH = zh
			res.Translation = zh
			res.TranslatedTo = "zh"
			res.Sentence = true
			return res, nil
		}
	}
	// The entry may still know a word the suggestion endpoint does not, so
	// the second half of the lookup gets its chance rather than the window
	// giving up on the first request.
	res.Word = q
	return res, nil
}

// VoiceURL is the address of a spoken clip of a word or line. Youdao's
// dictvoice endpoint reads the text aloud in a natural recorded voice:
// type 2 is American and type 1 is British.
func VoiceURL(text string, us bool) string {
	t := "1"
	if us {
		t = "2"
	}
	return "https://dict.youdao.com/dictvoice?audio=" + url.QueryEscape(strings.TrimSpace(text)) + "&type=" + t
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

// translate translates a word, a line or a whole passage in either
// direction: Chinese becomes English, anything else becomes Chinese. A
// paragraph is split into its sentences before it is sent, because a long
// request to the translation service comes back shortened; the translated
// sentences are then joined back into the one paragraph the reader started
// with, so nothing is added to the page's shape.
func translate(ctx context.Context, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("没有可翻译的内容")
	}
	target := "zh-CN"
	if hasHan(text) {
		target = "en"
	}
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			out = append(out, "")
			continue
		}
		sentences := speecher.SplitSentences(line)
		if len(sentences) == 0 {
			sentences = []string{line}
		}
		parts := make([]string, 0, len(sentences))
		for _, sentence := range sentences {
			for _, chunk := range chunkText(sentence, 450) {
				tr, err := translateChunk(ctx, chunk, target)
				if err != nil {
					return "", err
				}
				parts = append(parts, tr)
			}
		}
		if target == "zh-CN" {
			out = append(out, strings.Join(parts, ""))
		} else {
			out = append(out, strings.Join(parts, " "))
		}
	}
	res := strings.TrimSpace(strings.Join(out, "\n"))
	if res == "" {
		return "", fmt.Errorf("没有找到这段内容的翻译")
	}
	return res, nil
}

// TranslateLines translates a list of lines in a few requests at once
// and keeps their order. It is the shared path for reading paragraphs and
// listening subtitles, so both use the same domestic-first endpoint and the
// same quiet Google fallback as a word lookup.
func TranslateLines(ctx context.Context, lines []string) []string {
	out := make([]string, len(lines))
	type job struct{ i int }
	ch := make(chan job)
	workers := 6
	if len(lines) < workers {
		workers = len(lines)
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				if ctx.Err() != nil {
					continue
				}
				zh, err := translate(ctx, lines[j.i])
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

// translateChunk asks for one short piece of text. Youdao is the default:
// its dictionary page answers in a couple of hundred milliseconds on an
// ordinary domestic connection, with no key. Speecher and Google are only
// tried when Youdao cannot answer, each with a short deadline of its own, so
// a stalling fallback never decides whether a reader sees a translation.
func translateChunk(ctx context.Context, text, target string) (string, error) {
	key := target + "\x00" + text
	if v, ok := cachedTranslation(key); ok {
		return v, nil
	}
	yctx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	out, yerr := translateYoudao(yctx, text, target)
	cancel()
	if yerr == nil {
		out = strings.TrimSpace(out)
		if out != "" {
			rememberTranslation(key, out)
			return out, nil
		}
	}
	sctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	out, serr := translateSpeecher(sctx, text, target)
	cancel()
	if serr == nil {
		out = strings.TrimSpace(out)
		if out != "" {
			rememberTranslation(key, out)
			return out, nil
		}
	}
	out, gerr := translateGoogle(ctx, text, target)
	if gerr == nil {
		out = strings.TrimSpace(out)
		if out != "" {
			rememberTranslation(key, out)
			return out, nil
		}
	}
	if yerr != nil {
		return "", yerr
	}
	if serr != nil {
		return "", serr
	}
	if gerr != nil {
		return "", gerr
	}
	return "", fmt.Errorf("没有找到这段内容的翻译")
}

// Youdao's dictionary page answers a whole line with its own machine
// translation: English pages carry it in #ydTrans, Chinese pages list the
// English equivalents in the first sense list. Parsing the page is one
// small request, and cheaper than the old web endpoint that now redirects
// away.
var (
	youdaoParaRE   = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	youdaoTitleRE  = regexp.MustCompile(`(?s)<span class="contentTitle">(.*?)</span>`)
	youdaoAnchorRE = regexp.MustCompile(`(?s)>([^<]+)</a>`)
	youdaoTagRE    = regexp.MustCompile(`<[^>]+>`)
)

func translateYoudao(ctx context.Context, text, target string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("没有可翻译的内容")
	}
	u := youdaoTranslateBase + url.PathEscape(text) + "/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Lilt/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("网络不可用，先查词库里有的词")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("翻译服务暂时不可用")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", fmt.Errorf("翻译服务暂时不可用")
	}
	page := string(body)
	var out string
	if target == "en" {
		out = youdaoEnglishFrom(page)
		// A whole Chinese sentence has no dictionary senses, only the
		// machine translation block under #ydTrans; read it the same way
		// as an English line.
		if out == "" {
			out = youdaoChineseFrom(page)
		}
	} else {
		out = youdaoChineseFrom(page)
	}
	if out == "" {
		return "", fmt.Errorf("没有找到这段内容的翻译")
	}
	return out, nil
}

// youdaoChineseFrom reads the machine translation block of an English
// entry. The first paragraph repeats the source and the last is the
// translator's plea, so the answer is the paragraph in between.
func youdaoChineseFrom(page string) string {
	i := strings.Index(page, `id="ydTrans"`)
	if i < 0 {
		return ""
	}
	j := strings.Index(page[i:], `class="trans-container"`)
	if j < 0 {
		return ""
	}
	j += i
	k := strings.Index(page[j:], "</div>")
	if k < 0 {
		return ""
	}
	block := page[j : j+k]
	for n, m := range youdaoParaRE.FindAllStringSubmatch(block, -1) {
		t := cleanHTML(m[1])
		if t == "" || strings.Contains(t, "以上为机器翻译结果") {
			continue
		}
		if n == 0 {
			continue
		}
		return t
	}
	return ""
}

// youdaoEnglishFrom reads the English equivalents of a Chinese phrase, the
// content titles above the example link.
func youdaoEnglishFrom(page string) string {
	i := strings.Index(page, `id="phrsListTab"`)
	if i < 0 {
		return ""
	}
	j := strings.Index(page[i:], `class="trans-container"`)
	if j < 0 {
		return ""
	}
	j += i
	k := strings.Index(page[j:], "</div>")
	if k < 0 {
		return ""
	}
	block := page[j : j+k]
	for _, m := range youdaoTitleRE.FindAllStringSubmatch(block, -1) {
		if a := youdaoAnchorRE.FindStringSubmatch(m[1]); a != nil {
			if t := cleanHTML(a[1]); t != "" {
				return t
			}
		}
		if t := cleanHTML(m[1]); t != "" {
			return t
		}
	}
	return ""
}

func cleanHTML(s string) string {
	s = html.UnescapeString(s)
	s = youdaoTagRE.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

// translateGoogle is the browser translation endpoint lookup has always
// used: a JSON array of rows, one per sentence.
func translateGoogle(ctx context.Context, text, target string) (string, error) {
	u := googleTranslateURL + "?client=dict-chrome-ex&sl=auto&tl=" +
		url.QueryEscape(target) + "&q=" + url.QueryEscape(text)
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
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", fmt.Errorf("没有找到这段内容的翻译")
	}
	var parts []string
	collectTranslations(raw, &parts)
	if len(parts) == 0 {
		return "", fmt.Errorf("没有找到这段内容的翻译")
	}
	sep := " "
	if target != "en" {
		sep = ""
	}
	return strings.TrimSpace(strings.Join(parts, sep)), nil
}

// translateSpeecher translates one chunk with speecher.org's own translate
// action. It is a small JSON endpoint that has stayed reachable where the
// browser translate endpoint redirects to a consent page, so lookup of a
// whole line works again.
func translateSpeecher(ctx context.Context, text, target string) (string, error) {
	sl, tl := "en", "zh"
	if target == "en" {
		sl, tl = "zh", "en"
	}
	u := speecherTranslateURL + "&sl=" + sl + "&tl=" + tl +
		"&q=" + url.QueryEscape(text)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Lilt/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("翻译服务暂时不可用")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var out struct {
		Translation string `json:"translation"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	out.Translation = strings.TrimSpace(out.Translation)
	if out.Translation == "" {
		return "", fmt.Errorf("没有找到这段内容的翻译")
	}
	return out.Translation, nil
}

// collectTranslations walks the translation response for rows shaped
// [translation, source language] and appends each translation.
func collectTranslations(v any, out *[]string) {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return
	}
	if len(list) >= 2 {
		if s, ok := list[0].(string); ok {
			if _, ok := list[1].(string); ok {
				if t := strings.TrimSpace(s); t != "" {
					*out = append(*out, t)
				}
				return
			}
		}
	}
	for _, item := range list {
		switch x := item.(type) {
		case string:
			if t := strings.TrimSpace(x); t != "" && len(list) == 1 {
				*out = append(*out, t)
			}
		default:
			collectTranslations(item, out)
		}
	}
}

// chunkText cuts a line into pieces of at most limit runes, preferring a
// sentence mark, then a comma, then a space, and only cutting mid-word when
// there is no other way. Chinese has no spaces, so it breaks at punctuation
// or at the limit.
func chunkText(line string, limit int) []string {
	r := []rune(line)
	if len(r) <= limit {
		return []string{line}
	}
	var out []string
	for len(r) > limit {
		cut := -1
		// Look back from the limit for the best break.
		for i := limit; i > limit/2; i-- {
			switch r[i-1] {
			case '。', '！', '？', '；', '，', '.', '!', '?', ';', ',':
				cut = i
			}
			if cut > 0 {
				break
			}
		}
		if cut < 0 {
			for i := limit; i > limit/2; i-- {
				if r[i-1] == ' ' || r[i-1] == '\t' {
					cut = i
					break
				}
			}
		}
		if cut < 0 {
			cut = limit
		}
		if piece := strings.TrimSpace(string(r[:cut])); piece != "" {
			out = append(out, piece)
		}
		r = []rune(strings.TrimLeft(string(r[cut:]), " \t"))
	}
	if piece := strings.TrimSpace(string(r)); piece != "" {
		out = append(out, piece)
	}
	return out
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
// or a collocation: four English words is already a sentence ("I am very
// happy"), punctuation marks a sentence in either language, and Chinese has
// no spaces, so length and punctuation stand in for word count.
func isLine(q string) bool {
	q = strings.TrimSpace(q)
	if q == "" {
		return false
	}
	if hasHan(q) {
		n := 0
		for _, r := range q {
			if unicode.Is(unicode.Han, r) {
				n++
			}
			if strings.ContainsRune("。！？；，、.!?;,", r) {
				return true
			}
		}
		return n > 8
	}
	if strings.ContainsAny(q, ".!?;,") {
		return true
	}
	return len(strings.Fields(q)) >= 4 || len([]rune(q)) > 48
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
