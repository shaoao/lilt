package speecher

import (
	"strings"
	"unicode"
)

// SplitSentences breaks an article into the sentences a learner hears one
// at a time. It keeps dialogue labels ("Driver: ...") and closing quotes,
// and it does not break after common abbreviations or inside decimals.
func SplitSentences(body string) []string {
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		para = strings.Join(strings.Fields(para), " ")
		if para == "" {
			continue
		}
		out = append(out, splitParagraph(para)...)
	}
	return out
}

// SplitParagraphs is the reading page's paragraph list: one entry per
// non-empty line of the body.
func SplitParagraphs(body string) []string {
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		para = strings.TrimSpace(para)
		if para != "" {
			out = append(out, para)
		}
	}
	if len(out) == 0 && strings.TrimSpace(body) != "" {
		out = append(out, strings.TrimSpace(body))
	}
	return out
}

func splitParagraph(p string) []string {
	r := []rune(p)
	var out []string
	start := 0
	for i := 0; i < len(r); i++ {
		ch := r[i]
		if ch != '.' && ch != '!' && ch != '?' && ch != '…' && ch != '。' && ch != '！' && ch != '？' {
			continue
		}
		// Keep a run of punctuation (? / ! / ...) with the sentence.
		j := i
		for j+1 < len(r) && isTerminal(r[j+1]) {
			j++
		}
		// Closing quotes and brackets belong to the sentence that just ended.
		k := j + 1
		for k < len(r) && (r[k] == '"' || r[k] == '\'' || r[k] == '”' || r[k] == '’' ||
			r[k] == ')' || r[k] == ']') {
			k++
		}
		// A period inside a number or an abbreviation is not a sentence end.
		if r[j] == '.' && !abbrevBefore(r, i) && k < len(r) && unicode.IsDigit(r[k]) {
			i = j
			continue
		}
		if r[j] == '.' && abbrevBefore(r, i) {
			i = j
			continue
		}
		// The next sentence starts with whitespace, or this is the end.
		if k < len(r) && !unicode.IsSpace(r[k]) && r[j] != '。' && r[j] != '！' && r[j] != '？' {
			i = j
			continue
		}
		piece := strings.TrimSpace(string(r[start:k]))
		if piece != "" {
			out = append(out, piece)
		}
		start = k
		for start < len(r) && unicode.IsSpace(r[start]) {
			start++
		}
		i = max(i, start-1)
	}
	if start < len(r) {
		piece := strings.TrimSpace(string(r[start:]))
		if piece != "" {
			out = append(out, piece)
		}
	}
	return out
}

func isTerminal(r rune) bool {
	return r == '.' || r == '!' || r == '?' || r == '…' || r == '。' || r == '！' || r == '？'
}

// abbrevBefore reports whether the dot at index i ends a common abbreviation
// rather than a sentence.
func abbrevBefore(r []rune, i int) bool {
	j := i - 1
	for j >= 0 && (unicode.IsLetter(r[j]) || r[j] == '.') {
		j--
	}
	word := strings.ToLower(strings.TrimLeft(string(r[j+1:i]), "."))
	switch word {
	case "mr", "mrs", "ms", "dr", "st", "prof", "sr", "jr", "vs", "etc", "e.g", "i.e":
		return true
	}
	if len(word) == 1 && unicode.IsUpper(r[j+1]) {
		// An initial: "J. K. Rowling".
		return true
	}
	return false
}
