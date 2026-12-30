package book

import (
	"archive/zip"
	"encoding/xml"
	"path/filepath"
	"slices"
	"testing"
)

func TestToEpubEscapesTableOfContents(t *testing.T) {

	want := []string{"<Suspense>", "Q&A", "Using &amp; in HTML", `"Quotes" and 'apostrophes'`, "Plain title"}

	c := NewEmptyChapter()
	c.SetName("Book")
	for _, name := range want {
		c.AppendSubChapter(chapter{name: name, content: "<p>text</p>", config: NewScrapeConfigQuiet()})
	}

	filename := filepath.Join(t.TempDir(), "book.epub")
	ToEpub(c, filename)

	r, err := zip.OpenReader(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	// the table of contents is the first section
	f, err := r.Open("EPUB/xhtml/section0001.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	var toc struct {
		Items []string `xml:"body>ol>li"`
	}
	if err := xml.NewDecoder(f).Decode(&toc); err != nil {
		t.Fatalf("table of contents is not valid XML: %v", err)
	}

	if !slices.Equal(toc.Items, want) {
		t.Errorf("got %q, wanted %q", toc.Items, want)
	}

}
