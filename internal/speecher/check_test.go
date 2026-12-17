package speecher

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const sampleCheckPage = `<html><body>
<form id="fc" method="post" action="/?action=check">
<input type="hidden" name="t" value="tok-1">
<input type="hidden" name="r" value="/zh/english/reading">
<input type="hidden" name="k" value="1">
<img src="/?action=check_img&t=tok-1" width="400" height="170">
</form></body></html>`

func TestHumanCheckPageParsing(t *testing.T) {
	if !isCheckPage([]byte(sampleCheckPage)) {
		t.Fatal("check page body was not recognised")
	}
	if isCheckPage([]byte("<html><body>ordinary page</body></html>")) {
		t.Fatal("ordinary page was taken for a check page")
	}
	if got := submatch(checkTokenRE, sampleCheckPage); got != "tok-1" {
		t.Fatalf("token = %q", got)
	}
	if got := submatch(checkRRE, sampleCheckPage); got != "/zh/english/reading" {
		t.Fatalf("referral = %q", got)
	}
	if got := submatch(checkKRE, sampleCheckPage); got != "1" {
		t.Fatalf("k = %q", got)
	}
	if got := submatch(checkImgRE, sampleCheckPage); !strings.Contains(got, "action=check_img") {
		t.Fatalf("image = %q", got)
	}
	if got := checkURLFromBody([]byte(sampleCheckPage)); !strings.Contains(got, "action=check&r=") {
		t.Fatalf("check url = %q", got)
	}
}

func TestCheckLocationHelpers(t *testing.T) {
	cases := []struct {
		loc  string
		want bool
	}{
		{"/?action=check&r=%2Fzh%2Fenglish&k=1", true},
		{"/?action=check_img&t=abc", false},
		{"/zh/english/reading", false},
	}
	for _, c := range cases {
		if got := isCheckLoc(c.loc); got != c.want {
			t.Fatalf("isCheckLoc(%q) = %v, want %v", c.loc, got, c.want)
		}
	}
	if got := resolveSiteURL("https://speecher.org/zh/english/reading", "/?action=check"); got != "https://speecher.org/?action=check" {
		t.Fatalf("resolve relative = %q", got)
	}
	if got := resolveSiteURL("https://speecher.org/zh/english/reading", "https://speecher.org/?action=check"); got != "https://speecher.org/?action=check" {
		t.Fatalf("resolve absolute = %q", got)
	}
	if got := checkReferer("https://speecher.org/?action=check&r=%2Fzh%2Fenglish%2Freading"); got != "https://speecher.org/zh/english/reading" {
		t.Fatalf("referer from page = %q", got)
	}
	if got := checkReferer("https://speecher.org/?action=check"); got != siteReferer {
		t.Fatalf("default referer = %q", got)
	}
}

func TestSessionCookieRoundTrip(t *testing.T) {
	setTestDir(t, t.TempDir())
	if got := sessionCookie(); got != "" {
		t.Fatalf("fresh session has a cookie: %q", got)
	}
	exp := time.Now().Add(30 * 24 * time.Hour)
	saveSession("hc-value-1", exp)
	if got := sessionCookie(); got != "hc=hc-value-1" {
		t.Fatalf("cookie = %q", got)
	}
	// The cookie outlives the process: reading it back from disk works.
	resetSession()
	if got := sessionCookie(); got != "hc=hc-value-1" {
		t.Fatalf("cookie from disk = %q", got)
	}
	// An expired cookie is not offered.
	saveSession("old", time.Now().Add(-time.Hour))
	if got := sessionCookie(); got != "" {
		t.Fatalf("expired cookie = %q", got)
	}
}

func TestHumanCheckClickKeepsWireFieldNames(t *testing.T) {
	raw, err := json.Marshal(HumanCheckClick{X: 12, Y: 34, T: 500, TR: 200, PT: "mouse"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"x":12,"y":34,"t":500,"tr":200,"pt":"mouse"}`
	if string(raw) != want {
		t.Fatalf("click json = %s, want %s", raw, want)
	}
}
