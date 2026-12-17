package speecher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// speecher.org puts a short page in front of its library that asks a
// visitor to click the numbers in a picture, smallest first. The page
// sets an "hc" cookie that lasts thirty days and is tied to the browser's
// user agent, so the app keeps one user agent and saves the cookie beside
// the learner's other data. This file carries the request that opens the
// check, the picture it shows, and the answer the visitor clicks back.

// HumanCheckError reports that a page asked for the quick human check
// rather than serving its content. URL is the address of that check page.
type HumanCheckError struct{ URL string }

func (e *HumanCheckError) Error() string { return "speecher.org 需要完成一次人机验证" }

type sessionFile struct {
	HC      string    `json:"hc"`
	Expires time.Time `json:"expires"`
}

var (
	sessMu     sync.Mutex
	sessLoaded bool
	sessHC     string
	sessExp    time.Time
)

// resetSession drops the in-memory copy of the check cookie, so a new data
// folder starts without one.
func resetSession() {
	sessMu.Lock()
	sessLoaded, sessHC, sessExp = false, "", time.Time{}
	sessMu.Unlock()
}

func sessionPath() string {
	dir := CacheDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "speecher_session.json")
}

// loadSessionLocked reads the saved cookie once; the caller holds sessMu.
func loadSessionLocked() {
	if sessLoaded {
		return
	}
	sessLoaded = true
	path := sessionPath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var s sessionFile
	if json.Unmarshal(data, &s) != nil || s.HC == "" {
		return
	}
	if !s.Expires.IsZero() && time.Now().After(s.Expires) {
		return
	}
	sessHC, sessExp = s.HC, s.Expires
}

// sessionCookie is the Cookie header to send, or "" when no check has
// been passed (or the one saved has expired).
func sessionCookie() string {
	sessMu.Lock()
	defer sessMu.Unlock()
	loadSessionLocked()
	if sessHC == "" {
		return ""
	}
	if !sessExp.IsZero() && time.Now().After(sessExp) {
		sessHC, sessExp = "", time.Time{}
		return ""
	}
	return "hc=" + sessHC
}

func saveSession(hc string, expires time.Time) {
	sessMu.Lock()
	defer sessMu.Unlock()
	sessLoaded = true
	sessHC, sessExp = hc, expires
	path := sessionPath()
	if path == "" {
		return
	}
	data, err := json.Marshal(sessionFile{HC: hc, Expires: expires})
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// HumanCheck is one picture waiting for the visitor's four clicks.
type HumanCheck struct {
	PageURL  string
	ImageURL string
	T, R, K  string
	Image    []byte
	Width    int
	Height   int
}

// HumanCheckClick is one click, in the picture's own pixels and in
// milliseconds since the picture appeared.
type HumanCheckClick struct {
	X  int    `json:"x"`
	Y  int    `json:"y"`
	T  int    `json:"t"`
	TR int    `json:"tr"`
	PT string `json:"pt"`
}

var (
	checkTokenRE = regexp.MustCompile(`name="t" value="([^"]+)"`)
	checkRRE     = regexp.MustCompile(`name="r" value="([^"]+)"`)
	checkKRE     = regexp.MustCompile(`name="k" value="([^"]+)"`)
	checkImgRE   = regexp.MustCompile(`src="([^"]*action=check_img[^"]*)"`)
)

func submatch(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); len(m) > 1 {
		return html.UnescapeString(m[1])
	}
	return ""
}

// checkReferer is the page a check page is fetched from: the page that
// asked for it, so the site sees an ordinary in-site navigation.
func checkReferer(pageURL string) string {
	if u, err := url.Parse(pageURL); err == nil {
		if r := u.Query().Get("r"); strings.HasPrefix(r, "/") {
			return siteURL + r
		}
	}
	return siteReferer
}

// BeginHumanCheck opens a check page and downloads its picture.
func BeginHumanCheck(ctx context.Context, pageURL string) (*HumanCheck, error) {
	pageURL = strings.TrimSpace(pageURL)
	if pageURL == "" {
		return nil, errors.New("没有验证地址")
	}
	body, err := fetchBytesReferer(ctx, pageURL, checkReferer(pageURL), nil)
	// The check page sometimes redirects once to itself with an extra
	// parameter; the loader stops at that redirect on purpose, so follow it
	// here by hand.
	for i := 0; i < 2; i++ {
		var again *HumanCheckError
		if !errors.As(err, &again) || again.URL == "" || again.URL == pageURL {
			break
		}
		pageURL = again.URL
		body, err = fetchBytesReferer(ctx, pageURL, checkReferer(pageURL), nil)
	}
	if err != nil {
		return nil, err
	}
	page := string(body)
	t := submatch(checkTokenRE, page)
	r := submatch(checkRRE, page)
	k := submatch(checkKRE, page)
	imgURL := submatch(checkImgRE, page)
	if t == "" || imgURL == "" {
		return nil, errors.New("验证页格式不对")
	}
	if strings.HasPrefix(imgURL, "/") {
		imgURL = siteURL + imgURL
	}
	img, err := fetchBytesReferer(ctx, imgURL, pageURL, nil)
	if err != nil {
		return nil, err
	}
	w, h := 400, 170
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(img)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		w, h = cfg.Width, cfg.Height
	}
	return &HumanCheck{
		PageURL: pageURL, ImageURL: imgURL,
		T: t, R: r, K: k,
		Image: img, Width: w, Height: h,
	}, nil
}

// SubmitHumanCheck posts the four clicks back. A right answer sets the hc
// cookie, which is saved for later pages; a wrong one comes back as an
// error so the caller can show a fresh picture.
func SubmitHumanCheck(ctx context.Context, ch *HumanCheck, clicks []HumanCheckClick, moves, first int) error {
	if ch == nil {
		return errors.New("验证已经失效，请重新获取")
	}
	if len(clicks) == 0 {
		return errors.New("还没有点选数字")
	}
	cjson, err := json.Marshal(clicks)
	if err != nil {
		return err
	}
	mjson, err := json.Marshal(map[string]int{"mv": moves, "wd": 0, "first": first})
	if err != nil {
		return err
	}
	form := url.Values{}
	form.Set("t", ch.T)
	form.Set("r", ch.R)
	form.Set("k", ch.K)
	form.Set("c", string(cjson))
	form.Set("m", string(mjson))
	form.Set("website", "")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, siteURL+"/?action=check", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	applyHeaders(req, ch.PageURL)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	noRedirect := &http.Client{
		Timeout:       25 * time.Second,
		Transport:     client.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := noRedirect.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == "hc" && c.Value != "" {
			exp := c.Expires
			if exp.IsZero() {
				exp = time.Now().Add(30 * 24 * time.Hour)
			}
			saveSession(c.Value, exp)
			return nil
		}
	}
	if loc := resp.Header.Get("Location"); strings.Contains(loc, "e=1") {
		return fmt.Errorf("没有点对，重新试一次")
	}
	return fmt.Errorf("验证没有通过，重新试一次")
}

// isCheckLoc reports whether a redirect target is the human check page
// rather than a piece of content.
func isCheckLoc(loc string) bool {
	return strings.Contains(loc, "action=check") && !strings.Contains(loc, "action=check_img")
}

// isCheckPage reports whether a response body is the check page itself,
// which the site sometimes answers with a 200 instead of a redirect.
func isCheckPage(body []byte) bool {
	return bytes.Contains(body, []byte("action=check_img")) && bytes.Contains(body, []byte(`id="fc"`))
}

func checkURLFromBody(body []byte) string {
	if r := submatch(checkRRE, string(body)); r != "" {
		return siteURL + "/?action=check&r=" + url.QueryEscape(r) + "&k=1"
	}
	return siteURL + "/?action=check"
}

func resolveSiteURL(base, loc string) string {
	if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		return loc
	}
	if strings.HasPrefix(loc, "/") {
		return siteURL + loc
	}
	if bu, err := url.Parse(base); err == nil {
		if lu, err := url.Parse(loc); err == nil {
			return bu.ResolveReference(lu).String()
		}
	}
	return siteURL + "/" + loc
}
