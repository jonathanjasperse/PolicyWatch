package update

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseAndOrder(t *testing.T) {
	order := []string{"0.9.9", "1.0.0-alpha", "1.0.0-alpha.2", "v1.0.0-beta", "1.0.0-beta.1", "1.0.0-beta.2", "1.0.0-beta.10",
		"1.0.0-rc.1", "1.0.0", "1.0.1", "1.1.0", "2.0.0-beta.1", "2.0.0"}
	var vs []Version
	for _, s := range order {
		v, ok := Parse(s)
		if !ok {
			t.Fatalf("%q did not parse", s)
		}
		vs = append(vs, v)
	}
	for i := range vs {
		for j := range vs {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := vs[i].Compare(vs[j]); got != want {
				t.Errorf("%s vs %s = %d, want %d", order[i], order[j], got, want)
			}
		}
	}
	for _, bad := range []string{"1.0.0-test", "1.0", "beta", "1.0.0-beta.1-with-model", ""} {
		if _, ok := Parse(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
	v, _ := Parse("v1.0.0-BETA-2")
	if v.String() != "1.0.0-beta.2" || v.Label() != "1.0.0 beta 2" {
		t.Errorf("string %q label %q", v.String(), v.Label())
	}
	if v, _ := Parse("1.2.0-rc.1"); v.Label() != "1.2.0 release candidate 1" {
		t.Errorf("rc label %q", v.Label())
	}
}

// releasesJSON is GitHub's answer in the shape it has: newest first, a beta
// whose Mac build is not out yet, the old test release and a draft.
const releasesJSON = `[
 {"tag_name":"v1.1.0","draft":true,"prerelease":false,"html_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/tag/untagged-1",
  "assets":[{"name":"PolicyWatch-1.1.0-windows-setup.exe","browser_download_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/download/v1.1.0/PolicyWatch-1.1.0-windows-setup.exe","size":1}]},
 {"tag_name":"v1.0.0-beta.2","draft":false,"prerelease":true,"published_at":"2026-12-20T15:00:00Z",
  "html_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/tag/v1.0.0-beta.2",
  "assets":[
   {"name":"PolicyWatch-1.0.0-beta.2-windows-setup.exe.sha256","browser_download_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/download/v1.0.0-beta.2/PolicyWatch-1.0.0-beta.2-windows-setup.exe.sha256","size":110},
   {"name":"PolicyWatch-1.0.0-beta.2-windows-setup.exe","browser_download_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/download/v1.0.0-beta.2/PolicyWatch-1.0.0-beta.2-windows-setup.exe","size":8345470}]},
 {"tag_name":"v1.0.0-beta.1","draft":false,"prerelease":true,"published_at":"2026-12-08T00:03:43Z",
  "html_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/tag/v1.0.0-beta.1",
  "assets":[
   {"name":"PolicyWatch-1.0.0-beta.1-windows-setup.exe","browser_download_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/download/v1.0.0-beta.1/PolicyWatch-1.0.0-beta.1-windows-setup.exe","size":8345470},
   {"name":"PolicyWatch-1.0.0-beta.1-macos-universal-with-model.dmg","browser_download_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/download/v1.0.0-beta.1/PolicyWatch-1.0.0-beta.1-macos-universal-with-model.dmg","size":1400000000},
   {"name":"PolicyWatch-1.0.0-beta.1-macos-universal.dmg","browser_download_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/download/v1.0.0-beta.1/PolicyWatch-1.0.0-beta.1-macos-universal.dmg","size":30000000}]},
 {"tag_name":"v1.0.0-test","draft":false,"prerelease":true,"published_at":"2026-12-06T00:40:15Z",
  "html_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/tag/v1.0.0-test",
  "assets":[{"name":"PolicyWatch-1.0.0-windows-setup.exe","browser_download_url":"https://github.com/jonathanjasperse/PolicyWatch/releases/download/v1.0.0-test/PolicyWatch-1.0.0-windows-setup.exe","size":1}]}
]`

func checkerFor(t *testing.T, current, goos string) *Checker {
	t.Helper()
	v, ok := Parse(current)
	if !ok {
		t.Fatalf("bad version %q", current)
	}
	c := NewChecker(v, goos, func(context.Context, string, map[string]string) ([]byte, error) { return []byte(releasesJSON), nil })
	if err := c.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewest(t *testing.T) {
	cases := []struct {
		current, goos string
		betas         bool
		want          string // the file offered, "" for none
	}{
		// a beta user hears of the next beta; the draft and the test release never count
		{"1.0.0-beta.1", "windows", false, "PolicyWatch-1.0.0-beta.2-windows-setup.exe"},
		// beta 2 has no Mac build yet, so a Mac on beta 1 has nothing new
		{"1.0.0-beta.1", "darwin", false, ""},
		// on the Mac, the installer without the model is the one offered
		{"1.0.0-alpha.1", "darwin", false, "PolicyWatch-1.0.0-beta.1-macos-universal.dmg"},
		// nothing newer than what is running
		{"1.0.0-beta.2", "windows", false, ""},
		// a full release only hears of betas when asked to
		{"0.9.0", "windows", false, ""},
		{"0.9.0", "windows", true, "PolicyWatch-1.0.0-beta.2-windows-setup.exe"},
		// no installers for Linux
		{"1.0.0-beta.1", "linux", true, ""},
	}
	for _, c := range cases {
		r := checkerFor(t, c.current, c.goos).Newest(c.betas)
		got := ""
		if r != nil {
			got = r.File
		}
		if got != c.want {
			t.Errorf("%s on %s (betas %v): got %q, want %q", c.current, c.goos, c.betas, got, c.want)
		}
	}

	r := checkerFor(t, "1.0.0-beta.1", "windows").Newest(false)
	if r.Version != "1.0.0-beta.2" || r.Label != "1.0.0 beta 2" || !r.Prerelease || r.Size != 8345470 ||
		r.Page != "https://github.com/jonathanjasperse/PolicyWatch/releases/tag/v1.0.0-beta.2" || r.Published != "2026-12-20T15:00:00Z" {
		t.Errorf("release = %+v", r)
	}
}

func TestOnlyThisRepositorysLinksAreOffered(t *testing.T) {
	odd := strings.ReplaceAll(releasesJSON, "https://github.com/jonathanjasperse/PolicyWatch/releases/download/v1.0.0-beta.2/", "https://example.com/")
	v, _ := Parse("1.0.0-beta.1")
	c := NewChecker(v, "windows", func(context.Context, string, map[string]string) ([]byte, error) { return []byte(odd), nil })
	if err := c.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := c.Newest(false); r != nil {
		t.Errorf("offered %s", r.Download)
	}
}

func TestFetchAsksGitHub(t *testing.T) {
	var path, accept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, accept = r.URL.RequestURI(), r.Header.Get("Accept")
		_, _ = io.WriteString(w, releasesJSON)
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()

	get := func(ctx context.Context, url string, h map[string]string) ([]byte, error) {
		req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
		for k, v := range h {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		return io.ReadAll(resp.Body)
	}
	v, _ := Parse("1.0.0-beta.1")
	c := NewChecker(v, "windows", get)
	if !c.Fetched().IsZero() {
		t.Error("fetched before asking")
	}
	if err := c.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if path != "/repos/jonathanjasperse/PolicyWatch/releases?per_page=30" || accept != "application/vnd.github+json" {
		t.Errorf("asked %s with Accept %q", path, accept)
	}
	if c.Fetched().IsZero() || c.Newest(false) == nil {
		t.Error("no release found")
	}

	bad := NewChecker(v, "windows", func(context.Context, string, map[string]string) ([]byte, error) {
		return []byte(`{"message":"API rate limit exceeded"}`), nil
	})
	if err := bad.Fetch(context.Background()); err != ErrNoAnswer {
		t.Errorf("err = %v", err)
	}
}
