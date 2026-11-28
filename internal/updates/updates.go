// Package updates checks GitHub for a newer Sheetsmith release. It only
// runs when the user asks (Help › Check for Updates…): there is no
// background or startup check. The request carries no user data, just a
// generic "Sheetsmith/<version>" User-Agent.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// LatestReleaseURL is GitHub's "latest release" endpoint for the project.
// It never returns drafts or pre-releases.
const LatestReleaseURL = "https://api.github.com/repos/mr0xb/sheetsmith/releases/latest"

// DefaultTimeout bounds the whole request.
const DefaultTimeout = 10 * time.Second

// Errors returned by Check, wrapped with details; test with errors.Is.
var (
	ErrOffline     = errors.New("couldn't reach GitHub; check your internet connection")
	ErrRateLimited = errors.New("GitHub's rate limit for update checks was reached")
	ErrNoRelease   = errors.New("no published release was found")
	ErrBadResponse = errors.New("GitHub sent an unexpected response")
)

// Message turns a Check error into one sentence for the UI. The full error
// (with the underlying network or HTTP detail) belongs in the log.
func Message(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrOffline):
		return "Couldn't reach GitHub. Check your internet connection and try again."
	case errors.Is(err, ErrRateLimited):
		// Keep the "try again after …" part.
		s := err.Error()
		return strings.ToUpper(s[:1]) + s[1:] + "."
	case errors.Is(err, ErrNoRelease):
		return "No Sheetsmith release has been published yet."
	case errors.Is(err, ErrBadResponse):
		return "GitHub sent an unexpected response. Try again later, or check the releases page."
	}
	return "The update check failed: " + err.Error()
}

// Release is the part of GitHub's release JSON that the check uses.
type Release struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
}

// Result is what the UI shows after a check.
type Result struct {
	Current     string    `json:"current"`     // running version, as built
	Latest      string    `json:"latest"`      // latest release version, without "v"
	Available   bool      `json:"available"`   // Latest is newer than Current
	Ahead       bool      `json:"ahead"`       // Current is newer than any release (a local build)
	DevBuild    bool      `json:"devBuild"`    // Current is a pre-release/development build
	Name        string    `json:"name"`        // release title, e.g. "Sheetsmith v0.3.0"
	URL         string    `json:"url"`         // release page
	Notes       string    `json:"notes"`       // plain-text summary of the release notes
	Truncated   bool      `json:"truncated"`   // Notes were shortened; the release page has the rest
	PublishedAt time.Time `json:"publishedAt"` // zero if unknown
}

// Client queries the releases API.
type Client struct {
	URL       string       // defaults to LatestReleaseURL
	UserAgent string       // e.g. "Sheetsmith/0.2.0"
	HTTP      *http.Client // defaults to one with DefaultTimeout
}

// Latest fetches the latest published release.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	url := c.URL
	if url == "" {
		url = LatestReleaseURL
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: DefaultTimeout}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	ua := c.UserAgent
	if ua == "" {
		ua = "Sheetsmith"
	}
	req.Header.Set("User-Agent", ua)

	resp, err := hc.Do(req)
	if err != nil {
		// DNS failures, refused connections, timeouts, TLS errors: all mean
		// GitHub couldn't be reached from here.
		return Release{}, fmt.Errorf("%w (%v)", ErrOffline, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Release{}, fmt.Errorf("%w (%v)", ErrOffline, err)
	}

	switch {
	case resp.StatusCode == http.StatusOK:
	case isRateLimited(resp):
		msg := "try again later"
		if reset := resetTime(resp); !reset.IsZero() {
			msg = "try again after " + reset.Local().Format("15:04")
		}
		return Release{}, fmt.Errorf("%w; %s", ErrRateLimited, msg)
	case resp.StatusCode == http.StatusNotFound:
		return Release{}, ErrNoRelease
	default:
		return Release{}, fmt.Errorf("%w (HTTP %d)", ErrBadResponse, resp.StatusCode)
	}

	var r Release
	if err := json.Unmarshal(body, &r); err != nil {
		return Release{}, fmt.Errorf("%w (%v)", ErrBadResponse, err)
	}
	if r.TagName == "" {
		return Release{}, fmt.Errorf("%w (no tag_name)", ErrBadResponse)
	}
	return r, nil
}

// isRateLimited recognizes GitHub's rate-limit responses: 429, or 403 with
// no requests remaining (or a Retry-After header, for secondary limits).
func isRateLimited(resp *http.Response) bool {
	if resp.StatusCode == http.StatusTooManyRequests {
		return true
	}
	return resp.StatusCode == http.StatusForbidden &&
		(resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "")
}

func resetTime(resp *http.Response) time.Time {
	if s := resp.Header.Get("X-RateLimit-Reset"); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			return time.Unix(n, 0)
		}
	}
	if s := resp.Header.Get("Retry-After"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			return time.Now().Add(time.Duration(n) * time.Second)
		}
	}
	return time.Time{}
}

// Check compares the running version with the latest release. A current
// version that can't be parsed (an odd local build) is treated as older
// than any release, so the user is pointed at the release page.
func (c *Client) Check(ctx context.Context, current string) (Result, error) {
	rel, err := c.Latest(ctx)
	if err != nil {
		return Result{Current: current}, err
	}
	return Compute(current, rel)
}

// Compute builds the Result for a fetched release.
func Compute(current string, rel Release) (Result, error) {
	latest, err := ParseVersion(rel.TagName)
	if err != nil {
		return Result{Current: current}, fmt.Errorf("%w (release tag %q isn't a version)", ErrBadResponse, rel.TagName)
	}
	res := Result{
		Current:     current,
		Latest:      latest.String(),
		Name:        rel.Name,
		URL:         rel.HTMLURL,
		PublishedAt: rel.PublishedAt,
	}
	res.Notes, res.Truncated = Summarize(rel.Body, maxNoteLines, maxNoteChars)
	cur, err := ParseVersion(current)
	if err != nil {
		res.DevBuild = true
		res.Available = true
		return res, nil
	}
	res.DevBuild = cur.IsPrerelease()
	switch Compare(latest, cur) {
	case 1:
		res.Available = true
	case -1:
		res.Ahead = true
	}
	return res, nil
}

const (
	maxNoteLines = 12
	maxNoteChars = 900
)

var (
	// GitHub's generated notes: "* Title by @user in https://github.com/o/r/pull/12".
	prRef     = regexp.MustCompile(` by @[\w-]+(?:\[bot\])? in https://github\.com/[^\s/]+/[^\s/]+/pull/(\d+)`)
	mdLink    = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	mdEmph    = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	htmlTag   = regexp.MustCompile(`<[^>]+>`)
	bulletPfx = regexp.MustCompile(`^\s*[-*+]\s+`)
)

// Summarize turns a Markdown release body into a few plain-text lines for
// the update dialog: headings lose their "#", bullets become "•", links
// keep only their text, pull-request credits shrink to "(#12)", and the
// "Full Changelog" footer and blank runs are dropped. It reports whether
// anything was cut to fit maxLines/maxChars.
func Summarize(body string, maxLines, maxChars int) (string, bool) {
	var out []string
	n := 0
	truncated := false
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.HasPrefix(strings.TrimSpace(line), "**Full Changelog**") || strings.HasPrefix(strings.TrimSpace(line), "<!--") {
			continue
		}
		line = prRef.ReplaceAllString(line, " (#$1)")
		line = mdLink.ReplaceAllString(line, "$1")
		line = mdEmph.ReplaceAllString(line, "$1$2")
		line = htmlTag.ReplaceAllString(line, "")
		if t := strings.TrimLeft(line, "#"); t != line {
			line = strings.TrimSpace(t)
		}
		if bulletPfx.MatchString(line) {
			line = "• " + bulletPfx.ReplaceAllString(line, "")
		}
		if strings.TrimSpace(line) == "" {
			if len(out) == 0 || out[len(out)-1] == "" {
				continue
			}
			line = ""
		}
		if len(out) >= maxLines || n+len(line) > maxChars {
			truncated = true
			break
		}
		out = append(out, line)
		n += len(line) + 1
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n"), truncated
}
