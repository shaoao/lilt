package dictionary

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

// youdaoPage is the shape of the dictionary page the parser reads: the
// machine translation block for an English sentence, or the equivalent list
// for a Chinese phrase.
func youdaoPage(src, zh string) string {
	return `<div id="ydTrans"><div class="trans-container">` +
		`<p>` + src + `</p><p>` + zh + `</p>` +
		`<p>以上为机器翻译结果，长、整句建议使用 人工翻译 。</p>` +
		`</div></div>`
}

func youdaoZHPage(src, en string) string {
	return `<div id="phrsListTab" class="trans-wrapper"><div class="trans-container"><ul><p class="wordGroup">` +
		`<span class="contentTitle"><a class="search-js" href="#">` + en + `</a></span>` +
		`</p></ul><a class="more-example" href="#">在例句中比较</a></div></div>`
}

// TestYoudaoParsers checks both directions of the dictionary page parser:
// an English sentence's translation sits between the source and the
// disclaimer, and a Chinese phrase's English equivalents sit in content
// titles.
func TestYoudaoParsers(t *testing.T) {
	src := "Hello world, this is a test."
	page := youdaoPage(src, "你好，世界，这是一个测试。")
	if got := youdaoChineseFrom(page); got != "你好，世界，这是一个测试。" {
		t.Errorf("English page translation = %q", got)
	}
	zh := youdaoZHPage("今天天气很好", "The weather is good today.")
	if got := youdaoEnglishFrom(zh); got != "The weather is good today." {
		t.Errorf("Chinese page translation = %q", got)
	}
	if got := youdaoChineseFrom(`<html>no translation</html>`); got != "" {
		t.Errorf("missing block gave %q", got)
	}
}

// TestTranslateKeepsParagraphShape proves a paragraph is translated one
// sentence at a time — so a long request is not cut short — and then put back
// together as the single line the reading page started with.
func TestTranslateKeepsParagraphShape(t *testing.T) {
	oldYoudao, oldSpeecher, oldGoogle := youdaoTranslateBase, speecherTranslateURL, googleTranslateURL
	t.Cleanup(func() {
		youdaoTranslateBase, speecherTranslateURL, googleTranslateURL = oldYoudao, oldSpeecher, oldGoogle
	})
	var calls int64
	answers := map[string]string{
		"The sun was warm.":       "阳光温暖。",
		"The river moved slowly.": "河水慢慢流淌。",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		src := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/w/eng/"), "/")
		tr, ok := answers[src]
		if !ok {
			t.Errorf("unexpected chunk %q", src)
			tr = "?"
		}
		fmt.Fprint(w, youdaoPage(src, tr))
	}))
	defer srv.Close()
	youdaoTranslateBase = srv.URL + "/w/eng/"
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

// TestYoudaoIsDefaultAndGoogleIsFallback pins the order translators are
// tried in: Youdao answers ordinary lookups fastest, speecher is the first
// fallback, and Google is only reached when both domestic services cannot
// answer.
func TestYoudaoIsDefaultAndGoogleIsFallback(t *testing.T) {
	oldYoudao, oldSpeecher, oldGoogle := youdaoTranslateBase, speecherTranslateURL, googleTranslateURL
	t.Cleanup(func() {
		youdaoTranslateBase, speecherTranslateURL, googleTranslateURL = oldYoudao, oldSpeecher, oldGoogle
	})
	var yCalls, sCalls, gCalls int64
	youdao := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&yCalls, 1)
		src := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/w/eng/"), "/")
		if src != "youdao-ok" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, youdaoPage(src, "有道译文"))
	}))
	defer youdao.Close()
	speecher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&sCalls, 1)
		if r.URL.Query().Get("q") != "speecher-only" {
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
	youdaoTranslateBase = youdao.URL + "/w/eng/"
	speecherTranslateURL = speecher.URL + "/index.php?action=translate"
	googleTranslateURL = google.URL + "/translate_a/t"

	if got, err := translateChunk(context.Background(), "youdao-ok", "zh-CN"); err != nil || got != "有道译文" {
		t.Fatalf("default translation = %q, %v; want Youdao answer", got, err)
	}
	if atomic.LoadInt64(&sCalls) != 0 || atomic.LoadInt64(&gCalls) != 0 {
		t.Fatal("fallbacks were called even though Youdao answered")
	}
	if got, err := translateChunk(context.Background(), "speecher-only", "zh-CN"); err != nil || got != "国内译文" {
		t.Fatalf("speecher fallback = %q, %v; want speecher answer", got, err)
	}
	if atomic.LoadInt64(&gCalls) != 0 {
		t.Fatal("Google was called even though speecher answered")
	}
	if got, err := translateChunk(context.Background(), "fallback-only", "zh-CN"); err != nil || got != "备用译文" {
		t.Fatalf("google fallback = %q, %v; want Google answer", got, err)
	}
	if y, s, g := atomic.LoadInt64(&yCalls), atomic.LoadInt64(&sCalls), atomic.LoadInt64(&gCalls); y != 3 || s != 2 || g != 1 {
		t.Fatalf("calls: youdao=%d speecher=%d google=%d, want 3, 2 and 1", y, s, g)
	}
}

// TestLiveYoudaoTranslate reaches the real Youdao dictionary pages; it is
// skipped unless LILT_LIVE=1 so the normal run stays offline.
func TestLiveYoudaoTranslate(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1 to reach dict.youdao.com")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := time.Now()
	zh, err := translateChunk(ctx, "The weather is good today and the sky is clear.", "zh")
	if err != nil || !strings.Contains(zh, "天气") {
		t.Fatalf("en->zh = %q, %v", zh, err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("Youdao took %v", d)
	}
	en, err := translateChunk(ctx, "今天天气很好，我们出去走走吧。", "en")
	if err != nil || !strings.Contains(strings.ToLower(en), "weather") {
		t.Fatalf("zh->en = %q, %v", en, err)
	}
	res, err := Quick(ctx, "serendipity")
	if err != nil || res.Word == "" {
		t.Fatalf("Quick = %+v, %v", res, err)
	}
}
