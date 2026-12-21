package listening

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"lilt/internal/speecher"
)

// Importing an article should be as easy as dropping the file the learner
// already has: a text or Markdown note, a saved web page, a subtitle track,
// a word list from Excel or CSV, a Word document, an EPUB or a Lilt
// word-book. Each reader below only extracts the English reading text; the
// article itself is then cut into sentences and stored like a pasted one.

const (
	// ImportFileMaxBytes is the largest input file read in full. School
	// texts and subtitles sit well under it; a video or archive is refused
	// with a clear message rather than filling memory.
	ImportFileMaxBytes = 16 << 20
	// importReadMaxBytes caps an entry inflated from a zip container
	// (docx, xlsx, epub) so a small hostile archive cannot balloon.
	importReadMaxBytes = 12 << 20
	// importBodyMaxRunes keeps a whole imported book from becoming one
	// enormous speech job; the text is cut at a paragraph boundary.
	importBodyMaxRunes = 360000
)

// ImportFilters are the extensions the native open dialog offers.
func ImportFilters() []string {
	return []string{
		"txt", "text", "md", "markdown", "html", "htm", "xhtml",
		"srt", "vtt", "lrc", "ass", "ssa",
		"csv", "tsv", "json",
		"docx", "xlsx", "xlsm", "epub", "rtf",
	}
}

// ParseImportFile reads one file and returns a title and a cleaned body
// ready for AddImportSource.
func ParseImportFile(p string) (title, body string, err error) {
	info, err := os.Stat(p)
	if err != nil {
		return "", "", errors.New("读不到这个文件：" + filepath.Base(p))
	}
	if info.IsDir() {
		return "", "", errors.New("这是一个文件夹，请选择文章文件")
	}
	if info.Size() > ImportFileMaxBytes {
		return "", "", fmt.Errorf("文件太大（%s），请选择 16 MB 以内的文件", humanBytes(info.Size()))
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", "", errors.New("读不到这个文件：" + filepath.Base(p))
	}
	return ParseImportData(filepath.Base(p), data)
}

// ParseImportData reads a file's bytes given its name (used for the
// extension and the fallback title).
func ParseImportData(name string, data []byte) (title, body string, err error) {
	base := strings.TrimSpace(filepath.Base(name))
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(base), "."))
	stem := fileTitleStem(base)
	if len(data) == 0 {
		return "", "", errors.New("这个文件是空的")
	}
	switch ext {
	case "txt", "text", "log":
		body = cleanArticleText(decodeText(data))
	case "md", "markdown":
		body = cleanArticleText(stripMarkdown(decodeText(data)))
	case "html", "htm", "xhtml":
		raw := decodeText(data)
		title = htmlTitle(raw)
		body = cleanArticleText(stripHTML(raw))
	case "srt", "vtt":
		body = cleanArticleText(parseSubtitles(decodeText(data), ext == "vtt"))
	case "lrc":
		t, b := parseLRC(decodeText(data))
		title, body = t, cleanArticleText(b)
	case "ass", "ssa":
		body = cleanArticleText(parseASS(decodeText(data)))
	case "csv":
		body, err = parseDelimited(decodeText(data), ',')
		if err != nil {
			return "", "", err
		}
		body = cleanArticleText(body)
	case "tsv":
		body, err = parseDelimited(decodeText(data), '\t')
		if err != nil {
			return "", "", err
		}
		body = cleanArticleText(body)
	case "json":
		t, b, jerr := parseImportJSON(data)
		if jerr != nil {
			return "", "", jerr
		}
		title, body = t, cleanArticleText(b)
	case "docx":
		t, b, derr := readDOCX(data)
		if derr != nil {
			return "", "", derr
		}
		title, body = t, cleanArticleText(b)
	case "xlsx", "xlsm":
		b, xerr := readXLSX(data)
		if xerr != nil {
			return "", "", xerr
		}
		body = cleanArticleText(b)
	case "epub":
		t, b, eerr := readEPUB(data)
		if eerr != nil {
			return "", "", eerr
		}
		title, body = t, cleanArticleText(b)
	case "rtf":
		t, b := parseRTF(decodeText(data))
		title, body = t, cleanArticleText(b)
	case "doc":
		return "", "", errors.New("暂不支持旧版 .doc 文件，请另存为 .docx 或 .txt 后再导入")
	case "pdf":
		return "", "", errors.New("暂不支持 PDF 文件，请导出为 .txt、.md 或 .docx 后再导入")
	case "mp3", "m4a", "wav", "aac", "ogg", "flac", "mp4", "mov", "m4v":
		return "", "", errors.New("这是音视频文件，请选择文章、字幕或词表文件")
	default:
		// An unknown extension may still be a plain text note; only take it
		// when the bytes read as text, otherwise name the supported kinds.
		if utf8.Valid(data) && printableShare(data) > 0.9 {
			body = cleanArticleText(decodeText(data))
			break
		}
		return "", "", fmt.Errorf("不支持 .%s 文件，支持 txt、md、html、srt、vtt、lrc、csv、tsv、json、docx、xlsx、epub、rtf", ext)
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = stem
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return "", "", errors.New("文件里没有读到可用的英文内容")
	}
	if !hasAnyLatin(body) {
		return "", "", errors.New("文件里没有读到英文内容，请选择英文文章或词表")
	}
	if sentences := speecher.SplitSentences(body); len(sentences) == 0 {
		return "", "", errors.New("文件里没有读到可用的英文句子")
	}
	return title, body, nil
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func fileTitleStem(name string) string {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	stem = strings.NewReplacer("_", " ", "-", " ", "　", " ").Replace(stem)
	stem = strings.Join(strings.Fields(stem), " ")
	if stem == "" {
		stem = "导入文章"
	}
	if r := []rune(stem); len(r) > 56 {
		stem = string(r[:56]) + "…"
	}
	return stem
}

func hasAnyLatin(s string) bool {
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return true
		}
	}
	return false
}

func latinLetters(s string) int {
	n := 0
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			n++
		}
	}
	return n
}

func cjkRunes(s string) int {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			n++
		}
	}
	return n
}

func printableShare(b []byte) float64 {
	if len(b) == 0 {
		return 0
	}
	good := 0
	limit := min(len(b), 4096)
	for _, c := range b[:limit] {
		if c >= 0x20 || c == '\n' || c == '\r' || c == '\t' {
			good++
		}
	}
	return float64(good) / float64(limit)
}

// decodeText turns a text file's bytes into a string: BOM-marked UTF-16,
// UTF-8 (with or without BOM), and otherwise GB18030 (which covers GBK and
// GB2312 files saved by Windows editors).
func decodeText(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return decodeUTF16(data[2:], false)
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return decodeUTF16(data[2:], true)
	}
	if utf8.Valid(data) {
		return string(data)
	}
	if s, err := simplifiedchinese.GB18030.NewDecoder().String(string(data)); err == nil && s != "" {
		return s
	}
	return strings.ToValidUTF8(string(data), "")
}

func decodeUTF16(b []byte, big bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if big {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
		}
	}
	return string(utf16.Decode(u))
}

// cleanArticleText normalises line endings, strips invisible control
// characters and keeps paragraphs on single lines so SplitSentences sees
// one thought per line.
func cleanArticleText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\uFEFF' || r == '\u200B' || r == '\u200C' || r == '\u200D' || r == '\u2060':
			continue
		case r == '\u00A0' || r == '\u2007' || r == '\u202F':
			r = ' '
		case r == '\u2018' || r == '\u2019':
			r = '\''
		case r == '\u201C' || r == '\u201D':
			r = '"'
		case r == '\t':
			r = ' '
		case r == '\n':
		case r < 0x20 || r == 0x7F:
			continue
		}
		b.WriteRune(r)
	}
	lines := strings.Split(b.String(), "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, ln := range lines {
		ln = strings.Join(strings.Fields(strings.TrimSpace(ln)), " ")
		if ln == "" {
			blank++
			if blank > 1 {
				continue
			}
			out = append(out, "")
			continue
		}
		blank = 0
		out = append(out, ln)
	}
	for len(out) > 0 && out[0] == "" {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	res := strings.Join(out, "\n")
	if r := []rune(res); len(r) > importBodyMaxRunes {
		cut := string(r[:importBodyMaxRunes])
		if i := strings.LastIndex(cut, "\n"); i > 0 {
			cut = cut[:i]
		}
		res = cut
	}
	return strings.TrimSpace(res)
}

var (
	reScript  = regexp.MustCompile(`(?is)<(script|style|noscript|template)[^>]*>.*?</(script|style|noscript|template)\s*>`)
	reComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reTitle   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reHead    = regexp.MustCompile(`(?is)<head[^>]*>.*?</head\s*>`)
	reTag     = regexp.MustCompile(`(?s)<[^>]*>`)
	reBreak   = regexp.MustCompile(`(?i)</?(p|div|br|li|ul|ol|tr|table|h[1-6]|section|article|blockquote|pre|hr|header|footer|nav|aside|figure|figcaption|dd|dt|dl|main|title)\b[^>]*>`)
	reCell    = regexp.MustCompile(`(?i)</?(td|th)\b[^>]*>`)
)

func stripHTML(s string) string {
	s = reScript.ReplaceAllString(s, "\n")
	s = reComment.ReplaceAllString(s, " ")
	s = reHead.ReplaceAllString(s, "\n")
	s = reBreak.ReplaceAllString(s, "\n")
	s = reCell.ReplaceAllString(s, " — ")
	s = reTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return s
}

func htmlTitle(s string) string {
	m := reTitle.FindStringSubmatch(s)
	if len(m) != 2 {
		return ""
	}
	t := html.UnescapeString(reTag.ReplaceAllString(m[1], " "))
	t = strings.Join(strings.Fields(t), " ")
	if r := []rune(t); len(r) > 80 {
		t = string(r[:80])
	}
	return t
}

var (
	reMDCodeFence = regexp.MustCompile("(?m)^\\s*```.*$")
	reMDInline    = regexp.MustCompile("`([^`]*)`")
	reMDImage     = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	reMDLink      = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	reMDRefDef    = regexp.MustCompile(`(?m)^\s*\[[^\]]+\]:\s*\S+.*$`)
	reMDHeading   = regexp.MustCompile(`^#{1,6}\s*`)
	reMDQuote     = regexp.MustCompile(`^\s*>\s?`)
	reMDList      = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s+`)
	reMDEmphStar  = regexp.MustCompile(`(^|[^A-Za-z0-9])\*([^*\n]+)\*`)
	reMDEmphUnder = regexp.MustCompile(`(^|[^A-Za-z0-9])_([^_\n]+)_`)
	reMDHR        = regexp.MustCompile(`^([-*_=]\s*){3,}$`)
)

// stripMarkdown removes formatting marks while keeping the prose and the
// paragraph breaks a learner reads.
func stripMarkdown(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = reMDCodeFence.ReplaceAllString(s, "")
	s = reMDInline.ReplaceAllString(s, "$1")
	s = reMDImage.ReplaceAllString(s, "")
	s = reMDLink.ReplaceAllString(s, "$1")
	s = reMDRefDef.ReplaceAllString(s, "")
	s = stripHTML(s)
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			out = append(out, "")
			continue
		}
		t = reMDHeading.ReplaceAllString(t, "")
		t = reMDQuote.ReplaceAllString(t, "")
		t = reMDList.ReplaceAllString(t, "")
		t = strings.NewReplacer("**", "", "__", "", "~~", "", "==", "", "\\*", "*", "\\_", "_", "\\#", "#").Replace(t)
		t = reMDEmphStar.ReplaceAllString(t, "$1$2")
		t = reMDEmphUnder.ReplaceAllString(t, "$1$2")
		if reMDHR.MatchString(t) {
			continue
		}
		out = append(out, t)
	}
	return strings.Join(out, "\n")
}

var (
	reSubTag    = regexp.MustCompile(`(?s)<[^>]*>|\{[^}]*\}`)
	reLRCAll    = regexp.MustCompile(`\[(\d{1,3}):(\d{2})(?:[.:](\d{1,3}))?\]`)
	reLRCTag    = regexp.MustCompile(`^\[[a-zA-Z]+:.*\]$`)
	reLRCWord   = regexp.MustCompile(`^\[ti:(.*)\]$`)
	reCueTiming = regexp.MustCompile(`\d{1,2}:\d{2}`)
)

func ensureCueEnd(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ',' || r == ';' || r == ':' {
		return s + "."
	}
	return s
}

func parseSubtitles(s string, vtt bool) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var cues []string
	var cur []string
	flush := func() {
		if len(cur) == 0 {
			return
		}
		if line := ensureCueEnd(strings.Join(cur, " ")); line != "" {
			cues = append(cues, line)
		}
		cur = nil
	}
	inNote := false
	for _, raw := range strings.Split(s, "\n") {
		ln := strings.TrimSpace(raw)
		if ln == "" {
			inNote = false
			flush()
			continue
		}
		if vtt && strings.HasPrefix(strings.ToUpper(ln), "WEBVTT") {
			continue
		}
		if vtt && (strings.HasPrefix(ln, "NOTE") || strings.HasPrefix(ln, "STYLE") || strings.HasPrefix(ln, "REGION")) {
			inNote = true
			continue
		}
		if inNote {
			continue
		}
		if strings.Contains(ln, "-->") {
			flush()
			continue
		}
		if strings.HasPrefix(ln, "Dialogue:") {
			continue
		}
		if _, err := strconv.Atoi(ln); err == nil {
			continue
		}
		t := strings.TrimSpace(reSubTag.ReplaceAllString(ln, " "))
		t = strings.Join(strings.Fields(html.UnescapeString(t)), " ")
		if t != "" {
			cur = append(cur, t)
		}
	}
	flush()
	return strings.Join(cues, "\n")
}

func parseASS(s string) string {
	var out []string
	for _, raw := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		ln := strings.TrimSpace(raw)
		if !strings.HasPrefix(ln, "Dialogue:") {
			continue
		}
		parts := strings.SplitN(ln, ",", 10)
		if len(parts) < 10 {
			continue
		}
		t := reSubTag.ReplaceAllString(parts[9], " ")
		t = strings.NewReplacer(`\N`, " ", `\n`, " ", `\h`, " ").Replace(t)
		t = strings.Join(strings.Fields(t), " ")
		if t != "" {
			out = append(out, ensureCueEnd(t))
		}
	}
	return strings.Join(out, "\n")
}

func parseLRC(s string) (title, body string) {
	var lines []string
	for _, raw := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		ln := strings.TrimSpace(raw)
		if ln == "" {
			continue
		}
		if m := reLRCWord.FindStringSubmatch(ln); len(m) == 2 {
			title = strings.TrimSpace(m[1])
			continue
		}
		if reLRCTag.MatchString(ln) {
			continue // [ar:], [al:], [by:], [offset:]
		}
		ln = strings.TrimSpace(reLRCAll.ReplaceAllString(ln, ""))
		if ln == "" {
			continue
		}
		// "English | 中文" bilingual lyrics: keep the English side.
		if strings.Contains(ln, "|") {
			best, bestScore := "", -1
			for _, p := range strings.Split(ln, "|") {
				p = strings.TrimSpace(p)
				score := latinLetters(p) - 2*cjkRunes(p)
				if score > bestScore {
					best, bestScore = p, score
				}
			}
			ln = best
		}
		ln = strings.Join(strings.Fields(ln), " ")
		if ln == "" {
			continue
		}
		lines = append(lines, ensureCueEnd(ln))
	}
	return title, strings.Join(lines, "\n")
}

// parseDelimited reads a CSV / TSV word list, a vocabulary sheet or a
// column of example sentences.
func parseDelimited(s string, comma rune) (string, error) {
	if comma == ',' {
		// Semicolon-separated exports are common; choose by the first line.
		first := s
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			first = s[:i]
		}
		if strings.Count(first, ";") > strings.Count(first, ",") && strings.Count(first, ";") > 0 {
			comma = ';'
		}
	}
	r := csv.NewReader(strings.NewReader(s))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil && len(rows) == 0 {
		return "", errors.New("表格文件读不出来，请检查格式")
	}
	return rowsToEntries(rows), nil
}

func parseImportJSON(data []byte) (title, body string, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", "", errors.New("JSON 文件格式不对，读不出来")
	}
	switch x := v.(type) {
	case string:
		return "", x, nil
	case []any:
		return "", jsonValueToText(x), nil
	case map[string]any:
		title = firstStringField(x, "title", "name", "标题", "book", "bookName")
		if b := firstStringField(x, "body", "text", "content", "article", "passage", "正文"); strings.TrimSpace(b) != "" {
			return title, b, nil
		}
		for _, key := range []string{"sentences", "paragraphs", "lines", "articles", "items", "words", "wordlist", "vocabulary", "entries", "list"} {
			if arr, ok := x[key].([]any); ok {
				if txt := jsonValueToText(arr); strings.TrimSpace(txt) != "" {
					return title, txt, nil
				}
			}
		}
		if w := jsonEntry(x); w != "" {
			return title, w, nil
		}
		return "", "", errors.New("JSON 里没有找到文章或单词列表")
	default:
		return "", "", errors.New("JSON 里没有找到文章或单词列表")
	}
}

func firstStringField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func jsonValueToText(arr []any) string {
	var lines []string
	for _, it := range arr {
		switch v := it.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				lines = append(lines, s)
			}
		case map[string]any:
			if s := jsonEntry(v); s != "" {
				lines = append(lines, s)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func jsonEntry(m map[string]any) string {
	en := firstStringField(m, "en", "word", "english", "term", "text", "phrase", "word_en", "English")
	zh := firstStringField(m, "zh", "cn", "meaning", "translation", "definition", "中文", "释义", "translate")
	example := firstStringField(m, "example", "sentence", "sample", "例句")
	if en == "" {
		return firstStringField(m, "body", "content", "passage", "article")
	}
	if example != "" && !strings.Contains(example, en) {
		line := en
		if zh != "" {
			line += " — " + zh
		}
		return line + ". " + example
	}
	if zh != "" && zh != en {
		return en + " — " + zh
	}
	return en
}

// rowsToEntries turns a table into readable lines: a vocabulary sheet
// becomes "word — meaning" lines, a sheet of sentences stays as lines.
func rowsToEntries(rows [][]string) string {
	clean := make([][]string, 0, len(rows))
	for _, r := range rows {
		cells := make([]string, len(r))
		any := false
		for i, c := range r {
			cells[i] = strings.Join(strings.Fields(c), " ")
			if cells[i] != "" {
				any = true
			}
		}
		if any {
			clean = append(clean, cells)
		}
	}
	if len(clean) == 0 {
		return ""
	}
	ncol := 0
	for _, r := range clean {
		ncol = max(ncol, len(r))
	}
	wordCol, meanCol, exCol := -1, -1, -1
	headerRow := -1
	for ri := 0; ri < len(clean) && ri < 3; ri++ {
		for ci, c := range clean[ri] {
			lc := strings.ToLower(strings.TrimSpace(c))
			switch {
			case wordCol < 0 && (lc == "word" || lc == "words" || lc == "english" || lc == "en" || lc == "term" || lc == "vocab" || lc == "vocabulary" || lc == "单词" || lc == "英文" || lc == "词汇" || lc == "词"):
				wordCol, headerRow = ci, ri
			case meanCol < 0 && (lc == "meaning" || lc == "zh" || lc == "cn" || lc == "chinese" || lc == "translation" || lc == "definition" || lc == "释义" || lc == "中文" || lc == "意思" || lc == "翻译"):
				meanCol, headerRow = ci, ri
			case exCol < 0 && (lc == "example" || lc == "sentence" || lc == "例句" || lc == "例"):
				exCol = ci
				if headerRow < 0 {
					headerRow = ri
				}
			}
		}
	}
	body := clean
	if headerRow >= 0 {
		body = clean[headerRow+1:]
	}
	if len(body) == 0 {
		return ""
	}
	if wordCol < 0 || meanCol < 0 {
		lat := make([]int, ncol)
		cjk := make([]int, ncol)
		non := make([]int, ncol)
		sample := min(len(body), 40)
		for _, r := range body[:sample] {
			for ci := 0; ci < len(r) && ci < ncol; ci++ {
				if strings.TrimSpace(r[ci]) == "" {
					continue
				}
				non[ci]++
				lat[ci] += latinLetters(r[ci])
				cjk[ci] += cjkRunes(r[ci])
			}
		}
		if wordCol < 0 {
			best := 0
			for ci := 0; ci < ncol; ci++ {
				if non[ci] == 0 {
					continue
				}
				if lat[ci] > lat[best] {
					best = ci
				}
			}
			wordCol = best
		}
		if meanCol < 0 {
			best, bestN := -1, 0
			for ci := 0; ci < ncol; ci++ {
				if ci == wordCol || non[ci] == 0 {
					continue
				}
				if cjk[ci] > bestN {
					best, bestN = ci, cjk[ci]
				}
			}
			if best >= 0 {
				meanCol = best
			}
		}
	}
	var lines []string
	seen := map[string]bool{}
	for _, r := range body {
		word, meaning, example := "", "", ""
		if wordCol >= 0 && wordCol < len(r) {
			word = r[wordCol]
		}
		if meanCol >= 0 && meanCol < len(r) {
			meaning = r[meanCol]
		}
		if exCol >= 0 && exCol < len(r) {
			example = r[exCol]
		}
		if word == "" {
			continue
		}
		if !hasAnyLatin(word) {
			// A candidate cell without English may be reversed (word in the
			// other column): try the meaning column for Latin text.
			if meaning != "" && hasAnyLatin(meaning) && cjkRunes(meaning) == 0 {
				word, meaning = meaning, ""
			} else {
				continue
			}
		}
		line := word
		if meaning != "" && meaning != word {
			line += " — " + meaning
		}
		if example != "" && hasAnyLatin(example) && !strings.Contains(example, word) {
			line += ". " + example
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		// A single-column sheet is a list of sentences.
		for _, r := range body {
			line := strings.Join(r, " — ")
			if strings.TrimSpace(line) != "" && hasAnyLatin(line) {
				lines = append(lines, line)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// ---- Word, Excel, EPUB, RTF containers ------------------------------------

func openZip(data []byte) (*zip.Reader, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("文件已损坏或不是有效的 Office / EPUB 文档")
	}
	return zr, nil
}

func zipEntryData(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, importReadMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > importReadMaxBytes {
		return nil, errors.New("文档内容太大，请拆分后再导入")
	}
	return b, nil
}

func findZipFold(zr *zip.Reader, names ...string) *zip.File {
	for _, want := range names {
		for _, f := range zr.File {
			if strings.EqualFold(f.Name, want) {
				return f
			}
		}
	}
	return nil
}

// readDOCX extracts the paragraphs and table cell text of a Word file.
func readDOCX(data []byte) (title, body string, err error) {
	zr, err := openZip(data)
	if err != nil {
		return "", "", err
	}
	doc := findZipFold(zr, "word/document.xml")
	if doc == nil {
		return "", "", errors.New("这个 .docx 里没有正文")
	}
	b, err := zipEntryData(doc)
	if err != nil {
		return "", "", err
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	var paras []string
	var cur strings.Builder
	inT := false
	for {
		tok, derr := dec.Token()
		if derr == io.EOF {
			break
		}
		if derr != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				cur.Reset()
			case "t":
				inT = true
			case "tab", "br", "cr":
				cur.WriteByte(' ')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				if s := strings.Join(strings.Fields(cur.String()), " "); s != "" {
					paras = append(paras, s)
				}
				cur.Reset()
				inT = false
			}
		case xml.CharData:
			if inT {
				cur.Write(t)
			}
		}
	}
	title = docxTitle(zr)
	return title, strings.Join(paras, "\n"), nil
}

func docxTitle(zr *zip.Reader) string {
	f := findZipFold(zr, "docProps/core.xml")
	if f == nil {
		return ""
	}
	b, err := zipEntryData(f)
	if err != nil {
		return ""
	}
	var c struct {
		Title string `xml:"title"`
	}
	if xml.Unmarshal(b, &c) == nil {
		return strings.TrimSpace(c.Title)
	}
	return ""
}

type xlsxWorkbook struct {
	Sheets []struct {
		Name string `xml:"name,attr"`
		RID  string `xml:"id,attr"`
	} `xml:"sheets>sheet"`
}

type xlsxRels struct {
	Rels []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

func readXLSX(data []byte) (string, error) {
	zr, err := openZip(data)
	if err != nil {
		return "", err
	}
	var shared []string
	if f := findZipFold(zr, "xl/sharedStrings.xml"); f != nil {
		if b, err := zipEntryData(f); err == nil {
			shared = parseSharedStrings(b)
		}
	}
	// Map sheet order through workbook.xml and its relationships; fall back
	// to every worksheet in the archive when the metadata is missing.
	var sheets []string
	if wb := findZipFold(zr, "xl/workbook.xml"); wb != nil {
		if b, err := zipEntryData(wb); err == nil {
			var w xlsxWorkbook
			if xml.Unmarshal(b, &w) == nil && len(w.Sheets) > 0 {
				rels := map[string]string{}
				if rf := findZipFold(zr, "xl/_rels/workbook.xml.rels"); rf != nil {
					if rb, err := zipEntryData(rf); err == nil {
						var r xlsxRels
						if xml.Unmarshal(rb, &r) == nil {
							for _, rel := range r.Rels {
								t := rel.Target
								if strings.HasPrefix(t, "/") {
									t = strings.TrimPrefix(t, "/")
								} else if !strings.HasPrefix(t, "xl/") {
									t = path.Clean(path.Join("xl", t))
								}
								rels[rel.ID] = t
							}
						}
					}
				}
				for _, sh := range w.Sheets {
					if p := rels[sh.RID]; p != "" {
						sheets = append(sheets, p)
					}
				}
			}
		}
	}
	if len(sheets) == 0 {
		for _, f := range zr.File {
			ln := strings.ToLower(f.Name)
			if strings.HasPrefix(ln, "xl/worksheets/") && strings.HasSuffix(ln, ".xml") {
				sheets = append(sheets, f.Name)
			}
		}
		sort.Strings(sheets)
	}
	var chunks []string
	for _, name := range sheets {
		f := findZipFold(zr, name)
		if f == nil {
			continue
		}
		b, err := zipEntryData(f)
		if err != nil {
			continue
		}
		rows := parseSheetRows(b, shared)
		if len(rows) == 0 {
			continue
		}
		if txt := strings.TrimSpace(rowsToEntries(rows)); txt != "" {
			chunks = append(chunks, txt)
		}
	}
	if len(chunks) == 0 {
		return "", errors.New("这个表格里没有读到单词或句子")
	}
	return strings.Join(chunks, "\n"), nil
}

func parseSharedStrings(b []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(b))
	var out []string
	var cur strings.Builder
	inSI, inT := false, false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "t":
				if inSI {
					inT = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "si":
				if inSI {
					out = append(out, cur.String())
				}
				inSI = false
			}
		case xml.CharData:
			if inT {
				cur.Write(t)
			}
		}
	}
	return out
}

func xlsxColIndex(ref string) int {
	n := 0
	for _, r := range ref {
		switch {
		case r >= 'A' && r <= 'Z':
			n = n*26 + int(r-'A'+1)
		case r >= 'a' && r <= 'z':
			n = n*26 + int(r-'a'+1)
		default:
			if n <= 0 {
				return -1
			}
			return n - 1
		}
	}
	if n <= 0 {
		return -1
	}
	return n - 1
}

func parseSheetRows(b []byte, shared []string) [][]string {
	dec := xml.NewDecoder(bytes.NewReader(b))
	var rows [][]string
	var row []string
	cellType, cellRef := "", ""
	var val, inline strings.Builder
	inV, inInline, inT := false, false, false
	putCell := func() {
		if cellRef == "" && cellType == "" && val.Len() == 0 && inline.Len() == 0 {
			return
		}
		s := strings.TrimSpace(inline.String())
		if s == "" {
			s = strings.TrimSpace(val.String())
			if cellType == "s" {
				if idx, err := strconv.Atoi(s); err == nil && idx >= 0 && idx < len(shared) {
					s = shared[idx]
				}
			}
		}
		if ci := xlsxColIndex(cellRef); ci >= 0 {
			for len(row) <= ci {
				row = append(row, "")
			}
			row[ci] = s
		} else if s != "" {
			row = append(row, s)
		}
		cellType, cellRef = "", ""
		val.Reset()
		inline.Reset()
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				row = nil
			case "c":
				cellType, cellRef = "", ""
				for _, a := range t.Attr {
					if a.Name.Local == "t" {
						cellType = a.Value
					}
					if a.Name.Local == "r" {
						cellRef = a.Value
					}
				}
				val.Reset()
				inline.Reset()
			case "v":
				inV = true
				val.Reset()
			case "is":
				inInline = true
				inline.Reset()
			case "t":
				if inInline {
					inT = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
			case "t":
				inT = false
			case "is":
				inInline = false
			case "c":
				putCell()
			case "row":
				if len(row) > 0 {
					rows = append(rows, row)
				}
				row = nil
			}
		case xml.CharData:
			if inV {
				val.Write(t)
			}
			if inT {
				inline.Write(t)
			}
		}
	}
	return rows
}

func readEPUB(data []byte) (title, body string, err error) {
	zr, err := openZip(data)
	if err != nil {
		return "", "", err
	}
	var opfPath string
	if cf := findZipFold(zr, "META-INF/container.xml"); cf != nil {
		if b, err := zipEntryData(cf); err == nil {
			var c struct {
				Rootfiles []struct {
					FullPath string `xml:"full-path,attr"`
				} `xml:"rootfiles>rootfile"`
			}
			if xml.Unmarshal(b, &c) == nil && len(c.Rootfiles) > 0 {
				opfPath = c.Rootfiles[0].FullPath
			}
		}
	}
	var order []string
	if opfPath != "" {
		if of := findZipFold(zr, opfPath); of != nil {
			if b, err := zipEntryData(of); err == nil {
				title, order = parseOPF(b, path.Dir(opfPath))
			}
		}
	}
	if len(order) == 0 {
		for _, f := range zr.File {
			ln := strings.ToLower(f.Name)
			if strings.HasSuffix(ln, ".xhtml") || strings.HasSuffix(ln, ".html") || strings.HasSuffix(ln, ".htm") {
				if strings.Contains(ln, "nav") || strings.Contains(ln, "toc") {
					continue
				}
				order = append(order, f.Name)
			}
		}
	}
	var chapters []string
	for _, name := range order {
		low := strings.ToLower(name)
		if strings.Contains(low, "nav.") || strings.Contains(low, "toc.") {
			continue
		}
		f := findZipFold(zr, name)
		if f == nil {
			continue
		}
		b, err := zipEntryData(f)
		if err != nil {
			continue
		}
		raw := decodeText(b)
		if title == "" {
			if t := htmlTitle(raw); t != "" {
				title = t
			}
		}
		if txt := strings.TrimSpace(stripHTML(raw)); txt != "" {
			chapters = append(chapters, txt)
		}
	}
	if len(chapters) == 0 {
		return "", "", errors.New("这个 EPUB 里没有读到正文")
	}
	return title, strings.Join(chapters, "\n\n"), nil
}

func parseOPF(b []byte, baseDir string) (title string, order []string) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	manifest := map[string]string{}
	var spine []string
	var inTitle bool
	var titleBuf strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "title":
				inTitle = true
			case "item":
				id, href := "", ""
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "id":
						id = a.Value
					case "href":
						href = a.Value
					}
				}
				if id != "" && href != "" {
					manifest[id] = href
				}
			case "itemref":
				for _, a := range t.Attr {
					if a.Name.Local == "idref" {
						spine = append(spine, a.Value)
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "title" {
				inTitle = false
			}
		case xml.CharData:
			if inTitle {
				titleBuf.Write(t)
			}
		}
	}
	title = strings.TrimSpace(titleBuf.String())
	for _, id := range spine {
		href := manifest[id]
		if href == "" {
			continue
		}
		if i := strings.IndexByte(href, '#'); i >= 0 {
			href = href[:i]
		}
		p := href
		if baseDir != "" && baseDir != "." {
			p = path.Join(baseDir, href)
		}
		order = append(order, p)
	}
	return title, order
}

// parseRTF pulls the visible text out of a Rich Text file: destinations
// such as the font table and pictures are skipped, \par becomes a newline
// and Unicode escapes are kept.
func parseRTF(s string) (title, body string) {
	type group struct {
		skip   bool
		uc     int
		marked bool
	}
	stack := []group{{uc: 1}}
	skipGroup := func() bool {
		g := stack[len(stack)-1]
		return g.skip || g.marked
	}
	var out []rune
	i := 0
	n := len(s)
	for i < n {
		c := s[i]
		switch c {
		case '{':
			stack = append(stack, group{uc: stack[len(stack)-1].uc})
			i++
		case '}':
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			i++
		case '\\':
			i++
			if i >= n {
				break
			}
			ch := s[i]
			if ch == '\\' || ch == '{' || ch == '}' {
				if !skipGroup() {
					out = append(out, rune(ch))
				}
				i++
				continue
			}
			if ch == '\'' && i+2 < n {
				if !skipGroup() {
					if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
						out = append(out, rune(v))
					}
				}
				i += 3
				continue
			}
			if ch == '*' {
				stack[len(stack)-1].marked = true
				i++
				continue
			}
			if ch == '~' {
				if !skipGroup() {
					out = append(out, ' ')
				}
				i++
				continue
			}
			if ch == '\n' || ch == '\r' {
				i++
				continue
			}
			if !unicode.IsLetter(rune(ch)) {
				i++
				continue
			}
			start := i
			for i < n && (s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z') {
				i++
			}
			word := s[start:i]
			param, hasParam := 0, false
			neg := false
			if i < n && s[i] == '-' {
				neg = true
				i++
			}
			ps := i
			for i < n && s[i] >= '0' && s[i] <= '9' {
				i++
			}
			if i > ps {
				param, _ = strconv.Atoi(s[ps:i])
				hasParam = true
				if neg {
					param = -param
				}
			}
			if i < n && s[i] == ' ' {
				i++
			}
			switch word {
			case "fonttbl", "colortbl", "stylesheet", "info", "pict", "object", "header", "headerl", "headerr",
				"footer", "footerl", "footerr", "themedata", "colorschememapping", "latentstyles", "datastore",
				"xmlnstbl", "listtable", "listoverridetable", "rsidtbl", "generator", "revtbl", "filetbl",
				"pgdsctbl", "shppict", "nonshppict", "fldinst":
				stack[len(stack)-1].skip = true
			case "par", "line", "sect", "page":
				if !skipGroup() {
					out = append(out, '\n')
				}
			case "tab":
				if !skipGroup() {
					out = append(out, ' ')
				}
			case "u":
				if hasParam && !skipGroup() {
					v := param
					if v < 0 {
						v += 65536
					}
					out = append(out, rune(v))
					// Skip the fallback character(s) that follow.
					for k := 0; k < stack[len(stack)-1].uc && i < n; k++ {
						if s[i] == '\\' && i+1 < n && s[i+1] == '\'' {
							i += 4
						} else if s[i] == '\\' {
							i++
							for i < n && (s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z' || s[i] >= '0' && s[i] <= '9' || s[i] == '-') {
								i++
							}
							if i < n && s[i] == ' ' {
								i++
							}
						} else {
							_, sz := utf8.DecodeRuneInString(s[i:])
							if sz <= 0 {
								sz = 1
							}
							i += sz
						}
					}
				}
			case "uc":
				if hasParam {
					stack[len(stack)-1].uc = max(0, min(param, 4))
				}
			}
		default:
			if !skipGroup() && c != '\r' && c != '\n' {
				out = append(out, rune(c))
			}
			i++
		}
	}
	txt := string(out)
	if k := strings.Index(txt, "\n"); k >= 0 {
		head := strings.TrimSpace(txt[:k])
		if len([]rune(head)) <= 60 && !strings.ContainsAny(head, ".!?") && hasAnyLatin(head) {
			title = head
			txt = txt[k+1:]
		}
	}
	return title, txt
}
