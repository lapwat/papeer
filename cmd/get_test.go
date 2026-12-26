package cmd

import "testing"

// --name and --author were parsed but never used: the book always took the
// scraped page title and byline.
func TestResolveBookNameAuthor(t *testing.T) {
	name, author := resolveBookNameAuthor("My Name", "My Author", "Page Title", "Page Author")
	if name != "My Name" || author != "My Author" {
		t.Errorf("got (%q, %q), wanted the flag values", name, author)
	}

	name, author = resolveBookNameAuthor("", "", "Page Title", "Page Author")
	if name != "Page Title" || author != "Page Author" {
		t.Errorf("got (%q, %q), wanted the scraped values", name, author)
	}
}
