package speecher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"time"
)

// The reading page's pronunciation check speaks the same protocol as the
// site's own 检查发音 button: the text is cut into tokens once, recorded
// chunks are sent while the learner reads so the client learns how far the
// recogniser has followed, and at the end the whole recording goes through
// one full alignment that returns the verdict on every word plus the time
// each word was spoken for replaying it. A short slice endpoint finds exact
// word times inside one chunk when the full pass is unavailable, and a free
// probe tells a queued client when the full alignment slot opens again.

// PronOp is the verdict on one word of the text. T is "ok", "variant",
// "wrong" or "miss"; Want is the expected token (empty for an operation
// carrying no word, which alignment emits for extra spoken words); Got is
// what the recogniser heard, when it heard something.
type PronOp struct {
	T    string `json:"t"`
	Want string `json:"want"`
	Got  string `json:"got"`
}

// PronResult is one check response. read_check returns the part of the
// text reached so far (plus the running score), read_full returns the
// final verdict on the whole text.
type PronResult struct {
	Total   int         `json:"total"`
	Correct int         `json:"correct"`
	Wrong   int         `json:"wrong"`
	Missing int         `json:"missing"`
	Extra   int         `json:"extra"`
	Ops     []PronOp    `json:"ops"`
	Said    string      `json:"said"`
	Reached int         `json:"reached"`
	Times   [][]float64 `json:"times"`
}

// WordTime is one word's place in the recording, in seconds.
type WordTime struct {
	Index int
	Start float64
	End   float64
}

// ParseTimes reads the [word, start, end] triples of a check or slice
// response. Rows that are not triples with a non-negative word index are
// skipped rather than breaking the whole result.
func ParseTimes(raw [][]float64) []WordTime {
	out := make([]WordTime, 0, len(raw))
	for _, r := range raw {
		if len(r) < 3 {
			continue
		}
		i := int(r[0])
		if i < 0 {
			continue
		}
		out = append(out, WordTime{Index: i, Start: r[1], End: r[2]})
	}
	return out
}

// ErrBusy reports that the full-recheck queue has no free slot right now.
// The client may poll ReadFullFree and try again, the way the site waits in
// its queue instead of showing a failure.
var ErrBusy = errors.New("speecher 的完整检查队列正忙")

// HTTPError is a non-success answer that is not a rate limit or the busy
// queue. Status is the HTTP code.
type HTTPError struct{ Status int }

func (e *HTTPError) Error() string { return fmt.Sprintf("speecher 返回 %d", e.Status) }

// RateLimitError is a 429 answer. Locked is true when the rejection is the
// shared hourly reading budget (no scope, or scope "read_check"): only then
// does it stop the reader and lock further attempts until RetryAfter has
// passed. A per-endpoint ceiling such as the full pass's own scope leaves
// the streaming check free.
type RateLimitError struct {
	Scope      string
	RetryAfter time.Duration
	Locked     bool
}

func (e *RateLimitError) Error() string {
	if e.Locked {
		return "朗读检查的次数已达上限"
	}
	return "这次检查暂时被限流，稍后再试"
}

// parseRateLimit reads a 429 body and Retry-After header the way the site
// does: a scope that is not read_check means this ceiling belongs only to
// that endpoint and must not lock the reader's shared budget, and a delay
// longer than an hour is clamped to the hourly window.
func parseRateLimit(body []byte, header http.Header) *RateLimitError {
	var j struct {
		Scope      string `json:"scope"`
		RetryAfter int    `json:"retry_after"`
	}
	_ = json.Unmarshal(body, &j)
	sec := j.RetryAfter
	if sec <= 0 && header != nil {
		sec, _ = strconv.Atoi(header.Get("Retry-After"))
	}
	locked := !(j.Scope != "" && j.Scope != "read_check")
	if sec > 3600 {
		sec = 3600
	}
	if sec < 0 {
		sec = 0
	}
	out := &RateLimitError{Scope: j.Scope, RetryAfter: time.Duration(sec) * time.Second}
	if locked && sec > 0 {
		out.Locked = true
	}
	return out
}

// pronClient lets the full pass wait as long as the site's own request
// does; the streaming requests share its transport.
var pronClient = &http.Client{
	Timeout:       130 * time.Second,
	CheckRedirect: client.CheckRedirect,
	Transport:     client.Transport,
}

func pronReferer(referer string) string {
	if referer == "" {
		return siteReferer
	}
	return referer
}

// pronRequest sends one check request and returns the body, status and
// headers. Errors the site wraps around its content (a human check page or
// a 403 wall) are returned as errors; ordinary status codes are left for
// the caller so 429/503 can be told apart.
func pronRequest(ctx context.Context, method, url, referer, contentType string, body []byte) ([]byte, int, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, nil, err
	}
	applyHeaders(req, pronReferer(referer))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method == http.MethodGet {
		req.Header.Set("Cache-Control", "no-store")
	}
	resp, err := pronClient.Do(req)
	if err != nil {
		return nil, 0, nil, err
	}
	defer resp.Body.Close()
	out, rerr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if rerr != nil && resp.StatusCode == http.StatusOK {
		return out, resp.StatusCode, resp.Header, rerr
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if loc := resp.Header.Get("Location"); isCheckLoc(loc) {
			return out, resp.StatusCode, resp.Header, &HumanCheckError{URL: resolveSiteURL(url, loc)}
		}
	}
	if resp.StatusCode == http.StatusForbidden {
		return out, resp.StatusCode, resp.Header, errors.New("speecher.org 拒绝了这次访问，稍后再试一次")
	}
	if resp.StatusCode == http.StatusOK && !isCheckLoc(url) && isCheckPage(out) {
		return out, resp.StatusCode, resp.Header, &HumanCheckError{URL: checkURLFromBody(out)}
	}
	return out, resp.StatusCode, resp.Header, nil
}

// pronAudioForm builds the multipart form the check endpoints expect.
func pronAudioForm(fields [][2]string, audio []byte) (body []byte, contentType string, err error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, f := range fields {
		if f[1] == "" && f[0] == "prev" {
			// prev is always present, even empty: the server treats a
			// missing field differently from an empty transcript.
		}
		if err := mw.WriteField(f[0], f[1]); err != nil {
			return nil, "", err
		}
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="audio"; filename="a.wav"`)
	h.Set("Content-Type", "audio/wav")
	part, err := mw.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(audio); err != nil {
		return nil, "", err
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

// ReadTokens asks the site to cut a text into the tokens it aligns
// pronunciation against. The reading texts are English, where the tokens
// are the whitespace-separated words, but taking the list from the server
// keeps the app's numbering identical to the recogniser's.
func ReadTokens(ctx context.Context, text, lang, referer string) ([]string, error) {
	if lang == "" {
		lang = "en"
	}
	payload, err := json.Marshal(map[string]string{"text": text, "lang": lang})
	if err != nil {
		return nil, err
	}
	body, status, _, err := pronRequest(ctx, http.MethodPost, baseURL+"?action=read_tokens",
		referer, "application/json", payload)
	if err != nil {
		return nil, err
	}
	if status == http.StatusTooManyRequests {
		return nil, parseRateLimit(body, nil)
	}
	if status != http.StatusOK {
		return nil, &HTTPError{Status: status}
	}
	var out struct {
		Tokens []string `json:"tokens"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("发音词表解析失败: %w", err)
	}
	if len(out.Tokens) == 0 {
		return nil, errors.New("发音词表是空的")
	}
	return out.Tokens, nil
}

// ReadCheck sends one recorded chunk for a quick streaming check. prev is
// the transcript of everything checked before this chunk, so the answer
// covers the whole text read so far and Reached says how far into the text
// the recogniser has followed.
func ReadCheck(ctx context.Context, audio []byte, lang, text, prev, referer string) (PronResult, error) {
	var out PronResult
	if len(audio) == 0 {
		return out, errors.New("没有录音内容")
	}
	if lang == "" {
		lang = "en"
	}
	form, ctype, err := pronAudioForm([][2]string{
		{"lang", lang}, {"text", text}, {"prev", prev},
	}, audio)
	if err != nil {
		return out, err
	}
	body, status, hdr, err := pronRequest(ctx, http.MethodPost, baseURL+"?action=read_check", referer, ctype, form)
	if err != nil {
		return out, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return out, parseRateLimit(body, hdr)
	case http.StatusServiceUnavailable:
		return out, &HTTPError{Status: status}
	default:
		return out, &HTTPError{Status: status}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return PronResult{}, fmt.Errorf("发音检查结果解析失败: %w", err)
	}
	return out, nil
}

// ReadFull sends the whole recording for one full alignment. It returns
// ErrBusy for the server's busy answer (JSON {"error":"busy"} on 503) so
// the caller can queue; other 503s are ordinary failures.
func ReadFull(ctx context.Context, audio []byte, lang, text, referer string) (PronResult, error) {
	var out PronResult
	if len(audio) == 0 {
		return out, errors.New("没有录音内容")
	}
	if lang == "" {
		lang = "en"
	}
	form, ctype, err := pronAudioForm([][2]string{
		{"lang", lang}, {"text", text},
	}, audio)
	if err != nil {
		return out, err
	}
	body, status, hdr, err := pronRequest(ctx, http.MethodPost, baseURL+"?action=read_full", referer, ctype, form)
	if err != nil {
		return out, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return out, parseRateLimit(body, hdr)
	case http.StatusServiceUnavailable:
		var j struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &j) == nil && j.Error == "busy" {
			return out, ErrBusy
		}
		return out, &HTTPError{Status: status}
	default:
		return out, &HTTPError{Status: status}
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return PronResult{}, fmt.Errorf("完整发音检查结果解析失败: %w", err)
	}
	return out, nil
}

// ReadSlice finds the exact time of every word inside one chunk for the
// "我的发音" replay when the full pass did not supply word times. The
// indices in the returned WordTimes are relative to this slice's text.
func ReadSlice(ctx context.Context, audio []byte, lang, text, referer string) ([]WordTime, error) {
	if len(audio) == 0 || text == "" {
		return nil, errors.New("没有可定位的录音片段")
	}
	if lang == "" {
		lang = "en"
	}
	form, ctype, err := pronAudioForm([][2]string{
		{"lang", lang}, {"text", text},
	}, audio)
	if err != nil {
		return nil, err
	}
	body, status, hdr, err := pronRequest(ctx, http.MethodPost, baseURL+"?action=read_slice", referer, ctype, form)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return nil, parseRateLimit(body, hdr)
	default:
		return nil, &HTTPError{Status: status}
	}
	var out struct {
		Times [][]float64 `json:"times"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("单词时间解析失败: %w", err)
	}
	return ParseTimes(out.Times), nil
}

// ReadFullFree probes whether the full-alignment queue has a free slot.
func ReadFullFree(ctx context.Context, referer string) (bool, error) {
	body, status, _, err := pronRequest(ctx, http.MethodGet, baseURL+"?action=read_full_free", referer, "", nil)
	if err != nil {
		return false, err
	}
	if status != http.StatusOK {
		return false, &HTTPError{Status: status}
	}
	var out struct {
		Free bool `json:"free"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return false, err
	}
	return out.Free, nil
}
