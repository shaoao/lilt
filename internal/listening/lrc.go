package listening

import (
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Line is one subtitle line: when it starts, the English sentence, and the
// Chinese translation the collection pairs with it.
type Line struct {
	At      time.Duration
	Text    string
	Chinese string
}

// ParseLRC reads a subtitle file into the lines the player shows. It takes
// the plain `[mm:ss.xx]text` form; metadata tags are dropped.
//
// Timestamps are kept exactly as written. An earlier build added a quarter
// of a second to every line, borrowed from a reader that draws its
// highlight slightly early; for playback boundaries it meant a sentence
// ended a quarter second after the next one had started, so 跟读 read the
// opening word of the following sentence. A highlight that is a few
// milliseconds late is a fair price for a pause that lands on the gap.
//
// The collection's files are UTF-8, but a few older rips are GBK, and a
// learner who drops their own file in should not be punished for its
// encoding: anything that is not valid UTF-8 is read as GBK.
func ParseLRC(b []byte) []Line {
	if !utf8.Valid(b) {
		if converted, err := simplifiedchinese.GBK.NewDecoder().Bytes(b); err == nil {
			b = converted
		}
	}
	var out []Line
	for _, raw := range strings.Split(string(b), "\n") {
		raw = strings.TrimRight(raw, "\r")
		ats, text, ok := lrcLine(raw)
		if !ok {
			continue
		}
		english, chinese := splitBilingual(strings.TrimSpace(text))
		if english == "" && chinese == "" {
			continue
		}
		for _, at := range ats {
			out = append(out, Line{At: at, Text: english, Chinese: chinese})
		}
	}
	return out
}

// splitBilingual reads the English and the Chinese from a line written as
// `English | 中文`. A line with no bar is English alone.
func splitBilingual(s string) (english, chinese string) {
	if i := strings.Index(s, "|"); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
	}
	return s, ""
}

// lrcLine reads one line, which may carry more than one timestamp before
// the text: `[00:01.00][00:04.00]the same line twice`.
func lrcLine(raw string) ([]time.Duration, string, bool) {
	var ats []time.Duration
	rest := raw
	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			break
		}
		tag := rest[1:end]
		if d, ok := lrcTime(tag); ok {
			ats = append(ats, d)
		}
		rest = rest[end+1:]
	}
	if len(ats) == 0 {
		return nil, "", false
	}
	return ats, rest, true
}

// lrcTime parses mm:ss.xx, and the mm:ss:xx some writers use.
func lrcTime(tag string) (time.Duration, bool) {
	i := strings.IndexByte(tag, ':')
	if i <= 0 {
		return 0, false
	}
	mm, err := time.ParseDuration(tag[:i] + "m")
	if err != nil {
		return 0, false
	}
	sec := tag[i+1:]
	sec = strings.Replace(sec, ":", ".", 1)
	whole, frac := sec, ""
	if j := strings.IndexByte(sec, '.'); j >= 0 {
		whole, frac = sec[:j], sec[j+1:]
	}
	s, err := time.ParseDuration(whole + "s")
	if err != nil {
		return 0, false
	}
	d := s
	switch len(frac) {
	case 1:
		// A single digit is tenths, not hundredths.
		n, err := time.ParseDuration(frac + "00ms")
		if err == nil {
			d += n
		}
	case 2:
		n, err := time.ParseDuration(frac + "0ms")
		if err == nil {
			d += n
		}
	case 3:
		n, err := time.ParseDuration(frac + "ms")
		if err == nil {
			d += n
		}
	}
	return mm + d, true
}
