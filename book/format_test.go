package book

import (
	"errors"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFilename(t *testing.T) {

	got := Filename("This is a chapter / book")
	want := "This_is_a_chapter__book"

	if got != want {
		t.Errorf("got %q, wanted %q", got, want)
	}

}

func TestFilenameSanitizesRemoteTitle(t *testing.T) {
	cases := map[string]string{
		`..\..\evil`:          "evil",
		`a/b\c:d*e?f"g<h>i|j`: "abcdefghij",
		"  ...hidden...  ":    "hidden",
		"":                    "untitled",
		"...":                 "untitled",
		"CON":                 "CON_",
		"COM\u00b9":           "COM\u00b9_",
		"lpt\u00b2.txt":       "lpt\u00b2_.txt",
		"aux.txt":             "aux_.txt",
		"title\x00\x1fend":    "titleend",
	}
	for in, want := range cases {
		if got := Filename(in); got != want {
			t.Errorf("Filename(%q) = %q, want %q", in, got, want)
		}
	}

	// Truncation + trimming must not recreate a reserved name. The
	// trailing "a" keeps the initial Trim from eating the underscores
	// before the length cap applies, so truncation really happens:
	// "CON"+97 underscores (100 bytes) trims back to "CON".
	if got := Filename("CON" + strings.Repeat("_", 200) + "a"); got != "CON_" {
		t.Errorf("truncated reserved name = %q, want %q", got, "CON_")
	}
	if got := Filename("aux." + strings.Repeat("_", 200) + "a"); got != "aux_" {
		t.Errorf("truncated reserved name with extension = %q, want %q", got, "aux_")
	}

	// Defusing a reserved name inserts "_" and can push the result
	// over the cap; re-truncating must not leave a trailing dot
	// (invalid on Windows): this 100-byte title would otherwise
	// become 100 bytes ending in ".".
	if got, want := Filename("CON."+strings.Repeat("a", 94)+".x"), "CON_."+strings.Repeat("a", 94); got != want {
		t.Errorf("defused+truncated name = %q (%d bytes), want %q (%d bytes)", got, len(got), want, len(want))
	}

	long := Filename(strings.Repeat("é", 200))
	if len(long) > 100 || !utf8.ValidString(long) {
		t.Errorf("long title not capped to valid UTF-8: %d bytes %q", len(long), long)
	}
}

func TestToMarkdownString(t *testing.T) {

	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})

	got := ToMarkdownString(c)
	want := "Example Domain\n==============\n\nThis domain is for use in documentation examples without needing permission. This is not a service; avoid relying on it for testing and monitoring purposes.\n\n\n"

	if got != want {
		t.Errorf("got %q, wanted %q", got, want)
	}

}

func TestToMarkdownPrintURL(t *testing.T) {

	config := NewScrapeConfigQuiet()
	config.PrintURL = true

	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{config}, 0, func(index int, name string) {})

	got := ToMarkdownString(c)
	want := "Example Domain\n==============\n\n_https://example.com/_\n\nThis domain is for use in documentation examples without needing permission. This is not a service; avoid relying on it for testing and monitoring purposes.\n\n\n"

	if got != want {
		t.Errorf("got %v, wanted %v", got, want)
	}

}

func TestToMarkdown(t *testing.T) {

	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})
	ToMarkdown(c, "")

	filename := "Example_Domain.md"
	if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s does not exist: %v", filename, err)
	} else {
		if err := os.Remove(filename); err != nil {
			t.Errorf("cannot remove %v: %v", filename, err)
		}
	}

}

func TestToMarkdownFilename(t *testing.T) {

	filename := "ebook.md"
	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})
	ToMarkdown(c, filename)

	if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s does not exist: %v", filename, err)
	} else {
		if err := os.Remove(filename); err != nil {
			t.Errorf("cannot remove %v: %v", filename, err)
		}
	}

}

func TestToHtmlString(t *testing.T) {

	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})

	got := ToHtmlString(c)
	want := "<h1>Example Domain</h1>\n<p>This domain is for use in documentation examples without needing permission. This is not a service; avoid relying on it for testing and monitoring purposes.</p>\n"

	if got != want {
		t.Errorf("got %q, wanted %q", got, want)
	}

}

func TestToHtmlPrintURL(t *testing.T) {

	config := NewScrapeConfigQuiet()
	config.PrintURL = true

	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{config}, 0, func(index int, name string) {})

	got := ToHtmlString(c)
	want := "<h1>Example Domain</h1>\n<p><i>https://example.com/</i></p>\n<p>This domain is for use in documentation examples without needing permission. This is not a service; avoid relying on it for testing and monitoring purposes.</p>\n"

	if got != want {
		t.Errorf("got %q, wanted %q", got, want)
	}

}

func TestToHtml(t *testing.T) {

	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})
	ToHtml(c, "")

	filename := "Example_Domain.html"
	if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s does not exist: %v", filename, err)
	} else {
		if err := os.Remove(filename); err != nil {
			t.Errorf("cannot remove %v: %v", filename, err)
		}
	}

}

func TestToHtmlFilename(t *testing.T) {

	filename := "ebook.html"
	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})
	ToHtml(c, filename)

	if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s does not exist: %v", filename, err)
	} else {
		if err := os.Remove(filename); err != nil {
			t.Errorf("cannot remove %v: %v", filename, err)
		}
	}

}

func TestToEpub(t *testing.T) {

	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})
	ToEpub(c, "")

	filename := "Example_Domain.epub"
	if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s does not exist: %v", filename, err)
	} else {
		if err := os.Remove(filename); err != nil {
			t.Errorf("cannot remove %v: %v", filename, err)
		}
	}

}

func TestToEpubFilename(t *testing.T) {

	filename := "ebook.epub"
	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})
	ToEpub(c, filename)

	if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s does not exist: %v", filename, err)
	} else {
		if err := os.Remove(filename); err != nil {
			t.Errorf("cannot remove %v: %v", filename, err)
		}
	}

}

func TestToMobi(t *testing.T) {

	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})
	ToMobi(c, "")

	filename := "Example_Domain.mobi"
	if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s does not exist: %v", filename, err)
	} else {
		if err := os.Remove(filename); err != nil {
			t.Errorf("cannot remove %v: %v", filename, err)
		}
	}

}

func TestToMobiFilename(t *testing.T) {

	filename := "ebook.mobi"
	c := NewChapterFromURL("https://example.com/", "", []*ScrapeConfig{NewScrapeConfigQuiet()}, 0, func(index int, name string) {})
	ToMobi(c, filename)

	if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s does not exist: %v", filename, err)
	} else {
		if err := os.Remove(filename); err != nil {
			t.Errorf("cannot remove %v: %v", filename, err)
		}
	}

}
