package speecher

import (
	"context"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseTimesKeepsTriples(t *testing.T) {
	got := ParseTimes([][]float64{{0, 0.1, 0.3}, {2}, {-1, 0, 1}, {1, 0.4, 0.8}})
	want := []WordTime{{0, 0.1, 0.3}, {1, 0.4, 0.8}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseTimes = %+v, want %+v", got, want)
	}
}

func TestParseRateLimitScopes(t *testing.T) {
	// Shared hourly ceiling: no scope, locks the reader.
	r := parseRateLimit([]byte(`{"retry_after":120}`), nil)
	if !r.Locked || r.RetryAfter != 2*time.Minute {
		t.Fatalf("shared limit: %+v", r)
	}
	// The full pass's own ceiling must not lock the streaming check.
	r = parseRateLimit([]byte(`{"scope":"read_full","retry_after":120}`), nil)
	if r.Locked {
		t.Fatalf("read_full scope should not lock: %+v", r)
	}
	// Retry-After header is used when the body has no delay, capped at 1h.
	h := http.Header{}
	h.Set("Retry-After", "86400")
	r = parseRateLimit([]byte(`{}`), h)
	if !r.Locked || r.RetryAfter != time.Hour {
		t.Fatalf("header cap: %+v", r)
	}
	// Explicit read_check scope is still the shared reading budget.
	r = parseRateLimit([]byte(`{"scope":"read_check","retry_after":30}`), nil)
	if !r.Locked || r.RetryAfter != 30*time.Second {
		t.Fatalf("read_check scope: %+v", r)
	}
}

func TestPronAudioFormCarriesFieldsAndAudio(t *testing.T) {
	audio := []byte("RIFFfakewav")
	body, ctype, err := pronAudioForm([][2]string{
		{"lang", "en"}, {"text", "a b"}, {"prev", ""},
	}, audio)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ctype, "multipart/form-data; boundary=") {
		t.Fatalf("content type %q", ctype)
	}
	s := string(body)
	for _, want := range []string{`name="lang"`, "en", `name="text"`, "a b", `name="prev"`, `name="audio"; filename="a.wav"`, "audio/wav", string(audio)} {
		if !strings.Contains(s, want) {
			t.Fatalf("form missing %q:\n%s", want, s)
		}
	}
}

func TestRateLimitErrorMessage(t *testing.T) {
	if (&RateLimitError{Locked: true}).Error() == "" || (&RateLimitError{}).Error() == "" {
		t.Fatal("rate limit error should carry a message")
	}
}

func TestLiveReadTokens(t *testing.T) {
	if os.Getenv("LILT_LIVE") != "1" {
		t.Skip("set LILT_LIVE=1 to call speecher.org")
	}
	text := "I live in a block of flats in Swansea. It is not big."
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	toks, err := ReadTokens(ctx, text, "en", "https://speecher.org/zh/english/reading/a-bench-in-the-yard")
	if err != nil {
		t.Fatalf("ReadTokens: %v", err)
	}
	if !reflect.DeepEqual(toks, strings.Fields(text)) {
		t.Fatalf("tokens = %v", toks)
	}
}
