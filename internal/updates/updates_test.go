package updates

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in   string
		want string
		pre  bool
		err  bool
	}{
		{"1.2.3", "1.2.3", false, false},
		{"v0.2.0", "0.2.0", false, false},
		{"V1.0.0", "1.0.0", false, false},
		{" 0.2.0\n", "0.2.0", false, false},
		{"0.1.0-dev", "0.1.0-dev", true, false},
		{"v1.0.0-rc.1", "1.0.0-rc.1", true, false},
		{"1.0.0+42", "1.0.0+42", false, false},
		{"1.0.0-beta.2+exp.sha.5114f85", "1.0.0-beta.2+exp.sha.5114f85", true, false},
		{"v2", "2.0.0", false, false},
		{"1.4", "1.4.0", false, false},
		{"", "", false, true},
		{"v", "", false, true},
		{"dev", "", false, true},
		{"1.2.3.4", "", false, true},
		{"1..3", "", false, true},
		{"1.2.x", "", false, true},
		{"1.2.3-", "", false, true},
		{"1.2.3-rc..1", "", false, true},
		{"-1.2.3", "", false, true},
	}
	for _, tt := range tests {
		v, err := ParseVersion(tt.in)
		if (err != nil) != tt.err {
			t.Errorf("ParseVersion(%q) error = %v, want error %v", tt.in, err, tt.err)
			continue
		}
		if err != nil {
			continue
		}
		if got := v.String(); got != tt.want {
			t.Errorf("ParseVersion(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if v.IsPrerelease() != tt.pre {
			t.Errorf("ParseVersion(%q).IsPrerelease() = %v, want %v", tt.in, v.IsPrerelease(), tt.pre)
		}
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"v1.0.0", "1.0.0", 0},
		{"1.0.0+1", "1.0.0+2", 0}, // build metadata is ignored
		{"0.2.0", "0.1.9", 1},
		{"0.10.0", "0.9.0", 1}, // numeric, not lexical
		{"1.0.0", "0.99.99", 1},
		{"0.2.1", "0.2.0", 1},
		{"0.2.0", "0.2.0-dev", 1}, // a release is newer than its pre-release
		{"0.2.0-dev", "0.1.0", 1}, // but a later dev build is newer than an older release
		{"0.1.0-dev", "0.2.0", -1},
		// The ordering example from semver.org §11.
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", -1},
		{"1.0.0-alpha.beta", "1.0.0-beta", -1},
		{"1.0.0-beta", "1.0.0-beta.2", -1},
		{"1.0.0-beta.2", "1.0.0-beta.11", -1},
		{"1.0.0-beta.11", "1.0.0-rc.1", -1},
		{"1.0.0-rc.1", "1.0.0", -1},
	}
	for _, tt := range tests {
		a, err := ParseVersion(tt.a)
		if err != nil {
			t.Fatal(err)
		}
		b, err := ParseVersion(tt.b)
		if err != nil {
			t.Fatal(err)
		}
		if got := Compare(a, b); got != tt.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := Compare(b, a); got != -tt.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tt.b, tt.a, got, -tt.want)
		}
	}
}

func TestCompute(t *testing.T) {
	rel := Release{TagName: "v0.3.0", Name: "Sheetsmith v0.3.0", HTMLURL: "https://example.test/v0.3.0", Body: "## What's Changed\n* Things"}
	tests := []struct {
		current               string
		tag                   string
		available, ahead, dev bool
	}{
		{"0.2.0", "v0.3.0", true, false, false},
		{"0.3.0", "v0.3.0", false, false, false},
		{"0.4.0", "v0.3.0", false, true, false},
		{"0.1.0-dev", "v0.3.0", true, false, true},
		{"0.3.0-dev", "v0.3.0", true, false, true},
		{"0.4.0-dev", "v0.3.0", false, true, true},
		{"0.3.0", "v0.3.1-rc.1", true, false, false},
		{"0.3.1", "v0.3.1-rc.1", false, true, false},
		{"unknown", "v0.3.0", true, false, true}, // unparseable local build
	}
	for _, tt := range tests {
		r := rel
		r.TagName = tt.tag
		res, err := Compute(tt.current, r)
		if err != nil {
			t.Fatalf("Compute(%q, %q): %v", tt.current, tt.tag, err)
		}
		if res.Available != tt.available || res.Ahead != tt.ahead || res.DevBuild != tt.dev {
			t.Errorf("Compute(%q, %q) = available %v ahead %v dev %v, want %v %v %v",
				tt.current, tt.tag, res.Available, res.Ahead, res.DevBuild, tt.available, tt.ahead, tt.dev)
		}
		if res.Latest != strings.TrimPrefix(tt.tag, "v") || res.URL != rel.HTMLURL || res.Name != rel.Name {
			t.Errorf("Compute(%q, %q) = %+v", tt.current, tt.tag, res)
		}
	}
	if _, err := Compute("0.1.0", Release{TagName: "nightly"}); !errors.Is(err, ErrBadResponse) {
		t.Errorf("non-version tag: err = %v, want ErrBadResponse", err)
	}
}

func TestSummarize(t *testing.T) {
	// GitHub's generated release notes, as published for v0.2.0.
	gh := "## What's Changed\n* print settings by @mr0xb in https://github.com/mr0xb/sheetsmith/pull/5\n" +
		"* Bump deps by @dependabot[bot] in https://github.com/mr0xb/sheetsmith/pull/7\n\n\n" +
		"**Full Changelog**: https://github.com/mr0xb/sheetsmith/compare/v0.1.0...v0.2.0"
	tests := []struct {
		name, body, want string
		lines, chars     int
		truncated        bool
	}{
		{"generated", gh, "What's Changed\n• print settings (#5)\n• Bump deps (#7)", 12, 900, false},
		{"empty", "", "", 12, 900, false},
		{"markdown", "Fixes **printing** on [Fedora](https://fedoraproject.org).\r\n\r\n- one\n+ two\n<!-- hidden -->",
			"Fixes printing on Fedora.\n\n• one\n• two", 12, 900, false},
		{"blank runs", "a\n\n\n\nb\n\n", "a\n\nb", 12, 900, false},
		{"too many lines", "1\n2\n3\n4", "1\n2", 2, 900, true},
		{"too long", "aaaa\nbbbb\ncccc", "aaaa\nbbbb", 12, 10, true},
	}
	for _, tt := range tests {
		got, trunc := Summarize(tt.body, tt.lines, tt.chars)
		if got != tt.want || trunc != tt.truncated {
			t.Errorf("%s: Summarize = %q, %v; want %q, %v", tt.name, got, trunc, tt.want, tt.truncated)
		}
	}
}

const releaseJSON = `{
  "html_url": "https://github.com/mr0xb/sheetsmith/releases/tag/v0.3.0",
  "tag_name": "v0.3.0",
  "name": "Sheetsmith v0.3.0",
  "draft": false,
  "prerelease": false,
  "published_at": "2026-12-01T10:00:00Z",
  "assets": [{"name": "sheetsmith-linux-amd64"}],
  "body": "## What's Changed\n* Update check by @mr0xb in https://github.com/mr0xb/sheetsmith/pull/9\n\n**Full Changelog**: https://github.com/mr0xb/sheetsmith/compare/v0.2.0...v0.3.0"
}`

func TestClientCheck(t *testing.T) {
	var gotUA, gotAccept, gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotAccept, gotCookie = r.UserAgent(), r.Header.Get("Accept"), r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(releaseJSON))
	}))
	defer srv.Close()

	c := &Client{URL: srv.URL, UserAgent: "Sheetsmith/0.2.0"}
	res, err := c.Check(context.Background(), "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != "Sheetsmith/0.2.0" || gotAccept != "application/vnd.github+json" || gotCookie != "" {
		t.Errorf("request headers: UA %q, Accept %q, Cookie %q", gotUA, gotAccept, gotCookie)
	}
	want := Result{
		Current: "0.2.0", Latest: "0.3.0", Available: true, Name: "Sheetsmith v0.3.0",
		URL:         "https://github.com/mr0xb/sheetsmith/releases/tag/v0.3.0",
		Notes:       "What's Changed\n• Update check (#9)",
		PublishedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}
	if res != want {
		t.Errorf("Check =\n %+v\nwant\n %+v", res, want)
	}
}

func TestClientErrors(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{"rate limited 403", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", "1795884692")
			http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
		}, ErrRateLimited},
		{"rate limited 429", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "slow down", http.StatusTooManyRequests)
		}, ErrRateLimited},
		{"secondary limit", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "30")
			http.Error(w, "abuse", http.StatusForbidden)
		}, ErrRateLimited},
		{"no releases", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		}, ErrNoRelease},
		{"forbidden", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "no", http.StatusForbidden)
		}, ErrBadResponse},
		{"server error", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "oops", http.StatusBadGateway)
		}, ErrBadResponse},
		{"bad json", func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("<html>captive portal</html>"))
		}, ErrBadResponse},
		{"no tag", func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`{"name": "x"}`))
		}, ErrBadResponse},
	}
	for _, tt := range tests {
		srv := httptest.NewServer(tt.handler)
		_, err := (&Client{URL: srv.URL}).Check(context.Background(), "0.2.0")
		srv.Close()
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestMessage(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{nil, ""},
		{fmt.Errorf("%w (dial tcp: no such host)", ErrOffline), "Couldn't reach GitHub. Check your internet connection and try again."},
		{fmt.Errorf("%w; try again after 15:04", ErrRateLimited), "GitHub's rate limit for update checks was reached; try again after 15:04."},
		{ErrNoRelease, "No Sheetsmith release has been published yet."},
		{fmt.Errorf("%w (HTTP 502)", ErrBadResponse), "GitHub sent an unexpected response. Try again later, or check the releases page."},
		{errors.New("boom"), "The update check failed: boom"},
	}
	for _, tt := range tests {
		if got := Message(tt.err); got != tt.want {
			t.Errorf("Message(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestClientOffline(t *testing.T) {
	// A closed server: connection refused.
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	if _, err := (&Client{URL: url}).Check(context.Background(), "0.2.0"); !errors.Is(err, ErrOffline) {
		t.Errorf("closed server: err = %v, want ErrOffline", err)
	}

	// A server that never answers: the client timeout applies.
	block := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(block)
	c := &Client{URL: slow.URL, HTTP: &http.Client{Timeout: 50 * time.Millisecond}}
	start := time.Now()
	if _, err := c.Check(context.Background(), "0.2.0"); !errors.Is(err, ErrOffline) {
		t.Errorf("timeout: err = %v, want ErrOffline", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("timeout took %v", d)
	}
}
