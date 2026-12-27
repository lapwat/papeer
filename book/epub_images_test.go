package book

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	epub "github.com/go-shiori/go-epub"
)

// One broken image must not lose the whole book: a relative src, a 404 and
// an unreachable host used to abort EPUB generation (log.Fatal) or embed the
// error page as if it were the image. A signed image URL also had its query
// stripped before downloading, so the fetch failed and the rewritten src
// kept the dangling "?token=..." suffix.
func TestToEpubSkipsBrokenImagesAndKeepsSignedURLs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/signed.jpg", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "secret" {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, "forbidden")
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		fmt.Fprint(w, "signed-image-bytes")
	})
	mux.HandleFunc("/relative.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		fmt.Fprint(w, "relative-image-bytes")
	})
	mux.HandleFunc("/missing.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, "not here")
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	config := NewScrapeConfigQuiet()
	c := chapter{
		url:    server.URL + "/chapter",
		name:   "Chapter",
		author: "Author",
		content: fmt.Sprintf(`<p>text</p>`+
			`<img src="%s/signed.jpg?token=secret" alt="signed">`+
			`<img src="/relative.jpg" alt="relative">`+
			`<img src="%s/missing.jpg" alt="missing">`+
			`<img src="http://127.0.0.1:1/unreachable.jpg" alt="unreachable">`,
			server.URL, server.URL),
		config: config,
	}

	filename := filepath.Join(t.TempDir(), "book.epub")
	ToEpub(c, filename)

	reader, err := zip.OpenReader(filename)
	if err != nil {
		t.Fatalf("opening epub: %v", err)
	}
	defer reader.Close()

	var section string
	images := 0
	for _, file := range reader.File {
		if strings.Contains(file.Name, "images/") || strings.Contains(file.Name, "image") && strings.HasSuffix(file.Name, ".jpg") {
			images++
		}
		if !strings.HasSuffix(file.Name, ".xhtml") {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		section += string(body)
	}

	if strings.Contains(section, "token=secret") {
		t.Errorf("signed URL query leaked into epub section: %s", section)
	}
	if strings.Contains(section, "missing.jpg") || strings.Contains(section, "unreachable.jpg") {
		t.Errorf("broken images kept in epub section: %s", section)
	}
	if got := strings.Count(section, "<img"); got != 2 {
		t.Errorf("got %d img tags, want the 2 downloadable images: %s", got, section)
	}
	if images != 2 {
		t.Errorf("got %d embedded image files, want 2", images)
	}
}

// The caller logs download failures with the src query redacted, but the
// returned error must not reintroduce it: *url.Error embeds the full URL,
// so a signed URL's token would leak into the log through %v.
func TestDownloadEpubImageErrorRedactsQueryToken(t *testing.T) {
	e, err := epub.NewEpub("test")
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		// Unreachable host: client.Do returns a *url.Error with the full URL.
		"http://127.0.0.1:1/img.jpg?token=secret123",
		// Unparseable host: url.Parse returns a *url.Error with the full URL.
		"http://exa mple.com/img.jpg?token=secret123",
	} {
		_, _, err := downloadEpubImage(e, "http://example.com/chapter", src)
		if err == nil {
			t.Fatalf("downloadEpubImage(%q): expected error", src)
		}
		if strings.Contains(err.Error(), "secret123") || strings.Contains(err.Error(), "token=") {
			t.Errorf("downloadEpubImage(%q): error leaks query token: %v", src, err)
		}
	}
}
