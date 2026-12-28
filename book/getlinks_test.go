package book

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	urllib "net/url"
	"testing"
)

func TestGetLinksPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<!doctype html><title>Index</title><article><p>Chapter index</p></article>
<nav><a href="/one">One</a><a href="/two">Two</a></nav>`)
	}))
	defer server.Close()

	base, err := urllib.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name          string
		limit, offset int
		want          int
		wantErr       bool
	}{
		{"past end", -1, 3, 0, false},
		{"at end", -1, 2, 0, false},
		{"large limit", math.MaxInt, 1, 1, false},
		{"zero limit", 0, 0, 0, false},
		{"negative offset", -1, -1, 0, true},
		{"invalid limit", -2, 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			links, _, _, err := GetLinks(base, "nav>a", tc.limit, tc.offset, false, false, false)
			if (err != nil) != tc.wantErr {
				t.Fatalf("GetLinks error = %v, wantErr %v", err, tc.wantErr)
			}
			if len(links) != tc.want {
				t.Fatalf("got %d links, want %d", len(links), tc.want)
			}
		})
	}
}

// A single malformed href on a scraped page must not abort the whole
// scrape: GetLinks should skip it and return the valid links.
func TestGetLinksSkipsMalformedHref(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><head><title>Index</title></head><body>
<article><h1>Index</h1><p>Some article content so readability can parse this page as a chapter with enough text to be meaningful.</p></article>
<nav>
<a href="http://%zz">Broken chapter</a>
<a href="/chapter-1">Chapter one</a>
<a href="/chapter-2">Chapter two</a>
</nav>
</body></html>`)
	}))
	defer server.Close()

	base, err := urllib.Parse(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}

	links, _, _, err := GetLinks(base, "nav>a", -1, 0, false, false, false)
	if err != nil {
		t.Fatalf("GetLinks returned error: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("got %d links, want 2 valid links: %+v", len(links), links)
	}
	if links[0].Href != server.URL+"/chapter-1" || links[1].Href != server.URL+"/chapter-2" {
		t.Errorf("unexpected links: %+v", links)
	}
}

// Same for RSS feeds: one malformed item link must not lose the feed.
func TestGetLinksSkipsMalformedRSSLink(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Feed</title><link>http://example.com/</link><description>d</description>
<item><title>Broken</title><link>http://%zz</link></item>
<item><title>Good</title><link>http://example.com/chapter-1</link></item>
</channel></rss>`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><head><title>Feed home</title></head><body><article><h1>Feed home</h1><p>Some article content so readability can parse this page as a chapter with enough text to be meaningful.</p></article></body></html>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	base, err := urllib.Parse(server.URL + "/feed")
	if err != nil {
		t.Fatal(err)
	}
	links, _, _, err := GetLinks(base, "", -1, 0, false, false, false)
	if err != nil {
		t.Fatalf("GetLinks returned error: %v", err)
	}
	if len(links) != 1 || links[0].Href != "http://example.com/chapter-1" {
		t.Fatalf("unexpected links: %+v", links)
	}
}
