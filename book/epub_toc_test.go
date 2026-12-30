package book

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

// Chapter names are plain text and may contain characters such as "&" or
// "<". They must be escaped in the generated table of contents, otherwise
// the section is not well-formed XHTML and readers refuse to open it.
func TestToEpubEscapesTableOfContents(t *testing.T) {

	c := NewEmptyChapter()
	c.SetName("Book")
	for _, name := range []string{"Q&A", "<Intro>"} {
		sc := chapter{"", "", name, "", "<p>text</p>", []chapter{}, NewScrapeConfigQuiet()}
		c.AppendSubChapter(sc)
	}

	filename := filepath.Join(t.TempDir(), "ebook.epub")
	ToEpub(c, filename)

	r, err := zip.OpenReader(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	toc := ""
	for _, f := range r.File {
		if !strings.HasSuffix(f.Name, ".xhtml") {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}

		d := xml.NewDecoder(strings.NewReader(string(content)))
		for {
			_, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s is not well-formed: %v", f.Name, err)
			}
		}

		if strings.Contains(string(content), "Table of Contents</h1>") {
			toc = string(content)
		}
	}

	for _, want := range []string{"<li>Q&amp;A</li>", "<li>&lt;Intro&gt;</li>"} {
		if !strings.Contains(toc, want) {
			t.Errorf("table of contents does not contain %q:\n%s", want, toc)
		}
	}

}
