package dictionary

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

// TestVoiceURL pins the Youdao pronunciation endpoint: American is type=2,
// British is type=1, and a multi-word entry is escaped and trimmed.
func TestVoiceURL(t *testing.T) {
	if got := VoiceURL("hello", true); got != "https://dict.youdao.com/dictvoice?audio=hello&type=2" {
		t.Errorf("US voice = %q", got)
	}
	if got := VoiceURL("hello", false); got != "https://dict.youdao.com/dictvoice?audio=hello&type=1" {
		t.Errorf("UK voice = %q", got)
	}
	if got := VoiceURL("  look forward to ", true); !strings.Contains(got, "audio=look+forward+to") ||
		!strings.HasSuffix(got, "&type=2") {
		t.Errorf("phrase voice = %q", got)
	}
}

// TestChunkText checks that a long passage is cut into pieces no larger than
// the limit, prefers punctuation or a space as the cut, and loses nothing
// but whitespace at the seams.
func TestChunkText(t *testing.T) {
	short := "Hello, how are you?"
	if got := chunkText(short, 450); len(got) != 1 || got[0] != short {
		t.Errorf("short text was cut: %q", got)
	}
	long := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 20)
	pieces := chunkText(long, 120)
	if len(pieces) < 2 {
		t.Fatalf("long text stayed in %d pieces", len(pieces))
	}
	for _, p := range pieces {
		if n := utf8.RuneCountInString(p); n > 120 {
			t.Errorf("piece has %d runes, limit 120: %q", n, p)
		}
		if p == "" {
			t.Error("empty piece")
		}
	}
	// No cut may land in the middle of a word when a space was available.
	for _, p := range pieces[:len(pieces)-1] {
		if strings.HasSuffix(p, "qu") || strings.HasSuffix(p, "bro") {
			t.Errorf("piece ends mid-word: %q", p)
		}
	}
	joined := strings.Join(strings.Fields(strings.Join(pieces, " ")), " ")
	if joined != strings.Join(strings.Fields(long), " ") {
		t.Error("pieces do not reassemble into the original text")
	}

	zh := strings.Repeat("这是一段很长的中文，用来测试按标点切分。", 10)
	for _, p := range chunkText(zh, 50) {
		if utf8.RuneCountInString(p) > 50 {
			t.Errorf("Chinese piece too long: %q", p)
		}
	}
}

// TestCollectTranslations covers the response shapes the free translate
// endpoint returns: rows of [translation, source language], a list of such
// rows, and a bare string.
func TestCollectTranslations(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want []string
	}{
		{"row", []any{[]any{"你好", "en"}}, []string{"你好"}},
		{"rows", []any{[]any{"你好", "en"}, []any{"世界", "en"}}, []string{"你好", "世界"}},
		{"nested", []any{[]any{[]any{"Hello", "zh-CN"}}}, []string{"Hello"}},
		{"bare", []any{"solo"}, []string{"solo"}},
		{"empty", []any{}, nil},
		{"not-a-list", "x", nil},
	}
	for _, c := range cases {
		var out []string
		collectTranslations(c.v, &out)
		if strings.Join(out, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: got %v, want %v", c.name, out, c.want)
		}
	}
}

// TestIsLine separates a single word or phrase from a sentence or passage:
// punctuation or length means "translate this as a line" rather than "look
// this up as a word".
func TestIsLine(t *testing.T) {
	cases := []struct {
		q    string
		want bool
	}{
		{"hello", false},
		{"look forward to", false},
		{"Hello, how are you?", true},
		{"I love you", false},           // three words still go through phrase lookup
		{"I am very happy today", true}, // four words read as a sentence
		{"脆弱", false},
		{"你好吗？", true},
		{"我今天很高兴", false},   // six characters are still a short phrase
		{"我今天真的非常高兴", true}, // more than eight characters
		{"", false},
	}
	for _, c := range cases {
		if got := isLine(c.q); got != c.want {
			t.Errorf("isLine(%q) = %v, want %v", c.q, got, c.want)
		}
	}
}

// TestTranslateKeepsParagraphShape proves a paragraph is translated one
// sentence at a time — so a long request is not cut short — and then put back
// together as the single line the reading page started with.
func TestTranslateKeepsParagraphShape(t *testing.T) {
	oldSpeecher, oldGoogle := speecherTranslateURL, googleTranslateURL
	t.Cleanup(func() {
		speecherTranslateURL, googleTranslateURL = oldSpeecher, oldGoogle
	})
	var calls int64
	answers := map[string]string{
		"The sun was warm.":       "阳光温暖。",
		"The river moved slowly.": "河水慢慢流淌。",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		q := r.URL.Query().Get("q")
		tr, ok := answers[q]
		if !ok {
			t.Errorf("unexpected chunk %q", q)
			tr = "?"
		}
		fmt.Fprintf(w, `{"translation":%q}`, tr)
	}))
	defer srv.Close()
	speecherTranslateURL = srv.URL + "/index.php?action=translate"
	googleTranslateURL = srv.URL + "/google"

	got, err := translate(context.Background(), "The sun was warm. The river moved slowly.")
	if err != nil {
		t.Fatalf("translate paragraph: %v", err)
	}
	if want := "阳光温暖。河水慢慢流淌。"; got != want {
		t.Fatalf("paragraph translation = %q, want %q", got, want)
	}
	if n := atomic.LoadInt64(&calls); n != 2 {
		t.Fatalf("paragraph sent in %d requests, want one per sentence", n)
	}
}

// TestSpeecherIsDefaultAndGoogleIsFallback pins the order translators are
// tried in: an ordinary connection never has to reach Google, and a failed
// domestic request still falls through to the browser endpoint.
func TestSpeecherIsDefaultAndGoogleIsFallback(t *testing.T) {
	oldSpeecher, oldGoogle := speecherTranslateURL, googleTranslateURL
	t.Cleanup(func() {
		speecherTranslateURL, googleTranslateURL = oldSpeecher, oldGoogle
	})
	var sCalls, gCalls int64
	speecher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&sCalls, 1)
		if r.URL.Query().Get("q") == "fallback-only" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"translation":"国内译文"}`)
	}))
	defer speecher.Close()
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&gCalls, 1)
		fmt.Fprint(w, `[["备用译文","en"]]`)
	}))
	defer google.Close()
	speecherTranslateURL = speecher.URL + "/index.php?action=translate"
	googleTranslateURL = google.URL + "/translate_a/t"

	if got, err := translateChunk(context.Background(), "domestic-first", "zh-CN"); err != nil || got != "国内译文" {
		t.Fatalf("default translation = %q, %v; want speecher answer", got, err)
	}
	if atomic.LoadInt64(&gCalls) != 0 {
		t.Fatal("Google was called even though speecher answered")
	}
	if got, err := translateChunk(context.Background(), "fallback-only", "zh-CN"); err != nil || got != "备用译文" {
		t.Fatalf("fallback translation = %q, %v; want Google answer", got, err)
	}
	if atomic.LoadInt64(&sCalls) != 2 || atomic.LoadInt64(&gCalls) != 1 {
		t.Fatalf("calls: speecher=%d google=%d, want 2 and 1", sCalls, gCalls)
	}
}
