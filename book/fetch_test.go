package book

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// An error page must not be scraped as if it were the chapter: a 404 body
// used to go through readability and either become the book or kill the
// run with a parse error that never mentioned the status.
func TestFetchHTMLStdRejectsErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, "<html><body>not here</body></html>")
	}))
	defer server.Close()

	body, err := fetchHTMLStd(server.URL)
	if err == nil {
		body.Close()
		t.Fatal("fetchHTMLStd returned no error for a 404 response")
	}
}

func TestFetchHTMLStdReturnsOKBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html><body>chapter</body></html>")
	}))
	defer server.Close()

	body, err := fetchHTMLStd(server.URL)
	if err != nil {
		t.Fatalf("fetchHTMLStd returned error: %v", err)
	}
	defer body.Close()

	content, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "<html><body>chapter</body></html>" {
		t.Errorf("got %q", content)
	}
}
