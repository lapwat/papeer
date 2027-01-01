package book

import (
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	urllib "net/url"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	md "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/PuerkitoBio/goquery"
	epub "github.com/go-shiori/go-epub"
	"github.com/microcosm-cc/bluemonday"
)

func Filename(name string) string {
	filename := name

	filename = strings.ReplaceAll(filename, " ", "_")
	filename = strings.ReplaceAll(filename, "/", "")

	return filename
}

func ToMarkdownString(c chapter) string {
	markdown := ""

	// chapter content
	if c.config.Include {
		// title
		markdown += fmt.Sprintf("%s\n", c.Name())
		markdown += fmt.Sprintf("%s\n\n", strings.Repeat("=", len(c.Name())))

		// url
		if c.config.PrintURL {
			markdown += fmt.Sprintf("_%s_\n\n", c.URL())
		}

		// convert content to markdown
		content, err := md.ConvertString(c.Content())
		if err != nil {
			log.Fatal(err)
		}
		markdown += fmt.Sprintf("%s\n\n\n", content)
	}

	// subchapters content
	for _, sc := range c.SubChapters() {
		markdown += fmt.Sprintf("%s\n\n\n", ToMarkdownString(sc))
	}

	return markdown
}

func ToMarkdown(c chapter, filename string) string {
	if len(filename) == 0 {
		filename = fmt.Sprintf("%s.md", Filename(c.Name()))
	}

	markdown := ToMarkdownString(c)

	// write to file
	f, err := os.Create(filename)
	if err != nil {
		log.Fatal(err)
	}
	_, err2 := f.WriteString(markdown)
	if err2 != nil {
		log.Fatal(err2)
	}
	f.Close()

	return filename
}

func ToHtmlString(c chapter) string {
	htmlContent := ""

	// chapter content
	if c.config.Include {
		// title
		htmlContent += fmt.Sprintf("<h1>%s</h1>\n", html.EscapeString(c.Name()))

		// url
		if c.config.PrintURL {
			htmlContent += fmt.Sprintf("<p><i>%s</i></p>\n", html.EscapeString(c.URL()))
		}

		// content
		htmlContent += c.Content()
	}

	// subchapters content
	for _, sc := range c.SubChapters() {
		htmlContent += ToHtmlString(sc)
	}

	return htmlContent
}

func ToHtml(c chapter, filename string) string {
	if len(filename) == 0 {
		filename = fmt.Sprintf("%s.html", Filename(c.Name()))
	}

	html := fmt.Sprintf("<html><head></head><body>%s</body></html>", ToHtmlString(c))

	// write to file
	f, err := os.Create(filename)
	if err != nil {
		log.Fatal(err)
	}
	_, err2 := f.WriteString(html)
	if err2 != nil {
		log.Fatal(err2)
	}
	f.Close()

	return filename
}

func ToEpub(c chapter, filename string) string {
	if len(filename) == 0 {
		filename = fmt.Sprintf("%s.epub", Filename(c.Name()))
	}

	// init ebook
	e, err := epub.NewEpub(c.Name())
	if err != nil {
		log.Fatal(err)
	}

	author := c.Author()
	if author == "" {
		author = "Unknown Author"
	}
	e.SetAuthor(author)

	// append table of content
	if len(c.SubChapters()) > 1 {
		toc := "<h1>Table of Contents</h1>"

		toc += "<ol>"
		for _, sc := range c.SubChapters() {
			toc += fmt.Sprintf("<li>%s</li>", html.EscapeString(sc.Name()))
		}
		toc += "</ol>"

		_, err := e.AddSection(toc, "Table of Contents", "", "")
		if err != nil {
			log.Fatal(err)
		}
	}

	// go-epub only records image source paths and reads them back at
	// Write time, so downloaded temp files must live until then.
	var tempImages []string
	appendToEpub(e, c, &tempImages)
	defer func() {
		for _, name := range tempImages {
			os.Remove(name)
		}
	}()

	err = e.Write(filename)
	if err != nil {
		log.Fatal(err)
	}

	return filename
}

func AppendToEpub(e *epub.Epub, c chapter) {
	var tempImages []string
	appendToEpub(e, c, &tempImages)
}

func appendToEpub(e *epub.Epub, c chapter, tempImages *[]string) {
	content := ""
	p := bluemonday.UGCPolicy()
	safeHTML := p.Sanitize(c.Content())

	// chapter content
	if c.config.Include {

		if c.config.ImagesOnly == false {
			content = safeHTML
		}

		// parse content
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(safeHTML))
		if err != nil {
			log.Fatal(err)
		}

		// Download images and replace src in img tags of content. A single
		// broken image (relative src the readability pass left behind, a
		// 404, an unreachable host, a signed URL) must not lose the whole
		// book, so failures skip that image instead of aborting. The full
		// src, query included, is fetched: stripping the query breaks
		// signed URLs and left a dangling "?token=..." on the rewritten
		// internal path.
		changed := false
		downloaded := map[string]string{}
		failed := map[string]bool{}
		doc.Find("img").Each(func(i int, s *goquery.Selection) {
			src, _ := s.Attr("src")
			src = strings.TrimSpace(src)
			if src == "" || strings.HasPrefix(src, "data:") {
				return
			}

			imagePath, ok := downloaded[src]
			if !ok && !failed[src] {
				var err error
				var tempImage string
				imagePath, tempImage, err = downloadEpubImage(e, c.URL(), src)
				if tempImage != "" {
					*tempImages = append(*tempImages, tempImage)
				}
				if err != nil {
					log.Printf("skipping image %s: %v", redactedImageURL(src), err)
					failed[src] = true
				} else {
					downloaded[src] = imagePath
					ok = true
				}
			}
			if !ok {
				s.Remove()
				changed = true
				return
			}

			// Remove or fix invalid width/height attributes
			s.RemoveAttr("width")
			s.RemoveAttr("height")
			s.SetAttr("src", imagePath)
			changed = true
		})

		if c.config.ImagesOnly {
			content = ""
			doc.Find("img").Each(func(i int, s *goquery.Selection) {
				imageTag, _ := goquery.OuterHtml(s)
				content += imageTag
			})
		} else if changed {
			if body, err := doc.Find("body").Html(); err == nil {
				content = body
			}
		}

		htmlContent := ""
		// add title only if ImagesOnly = false
		if c.config.ImagesOnly == false {
			htmlContent += fmt.Sprintf("<h1>%s</h1>\n", html.EscapeString(c.Name()))
		}

		// url
		if c.config.PrintURL {
			htmlContent += fmt.Sprintf("<p><i>%s</i></p>\n", html.EscapeString(c.URL()))
		}

		// content
		htmlContent += content

		//  write to epub file
		_, err = e.AddSection(htmlContent, c.Name(), "", "")
		if err != nil {
			log.Fatal(err)
		}

	}

	// subchapters content
	for _, sc := range c.SubChapters() {
		appendToEpub(e, sc, tempImages)
	}
}

// maxEpubImageBytes bounds a single downloaded image so a hostile or
// misconfigured server cannot fill the disk through an <img> tag.
const maxEpubImageBytes = 32 << 20

// downloadEpubImage fetches src (resolved against the chapter URL when
// relative) and embeds it in the epub, returning the internal path and the
// temp file backing it. The caller owns the temp file and must keep it
// until the epub has been written.
func downloadEpubImage(e *epub.Epub, chapterURL, src string) (string, string, error) {
	u, err := urllib.Parse(src)
	if err != nil {
		return "", "", redactedURLError(err)
	}
	if !u.IsAbs() {
		base, err := urllib.Parse(chapterURL)
		if err != nil {
			return "", "", redactedURLError(err)
		}
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", "", fmt.Errorf("unsupported image URL scheme %q", u.Scheme)
	}

	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return "", "", redactedURLError(err)
	}
	req.Header.Set("User-Agent", "papeer")

	client := &http.Client{Timeout: 60 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		return "", "", redactedURLError(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("fetching image: %s", response.Status)
	}

	file, err := os.CreateTemp("", "papeer-image*"+epubImageExt(u, response.Header.Get("Content-Type")))
	if err != nil {
		return "", "", redactedURLError(err)
	}

	written, err := io.Copy(file, io.LimitReader(response.Body, maxEpubImageBytes+1))
	if err != nil {
		file.Close()
		os.Remove(file.Name())
		return "", "", redactedURLError(err)
	}
	if written > maxEpubImageBytes {
		file.Close()
		os.Remove(file.Name())
		return "", "", fmt.Errorf("image larger than %d bytes", maxEpubImageBytes)
	}
	// Close before the epub writer reads the file back (required on Windows).
	if err := file.Close(); err != nil {
		os.Remove(file.Name())
		return "", "", redactedURLError(err)
	}

	imagePath, err := e.AddImage(file.Name(), "")
	if err != nil {
		os.Remove(file.Name())
		return "", "", redactedURLError(err)
	}
	return imagePath, file.Name(), nil
}

// redactedImageURL drops the query and fragment for logging: signed image
// URLs carry credentials there.
func redactedImageURL(src string) string {
	u, err := urllib.Parse(src)
	if err != nil {
		return "<unparseable image URL>"
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.Redacted()
}

// redactedURLError strips the query (and any password) from a *url.Error's
// URL: its Error() embeds the full URL, so returning it raw would leak a
// signed image URL's token into the caller's log even though the logged
// src is already redacted. Other errors pass through unchanged.
func redactedURLError(err error) error {
	var urlErr *urllib.Error
	if !errors.As(err, &urlErr) {
		return err
	}
	redacted := *urlErr
	redacted.URL = redactedImageURL(urlErr.URL)
	return &redacted
}

func epubImageExt(u *urllib.URL, contentType string) string {
	switch strings.TrimSpace(strings.Split(contentType, ";")[0]) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	case "image/avif":
		return ".avif"
	}
	switch ext := strings.ToLower(path.Ext(u.Path)); ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".avif":
		return ext
	}
	return ".jpg"
}

func ToMobi(c chapter, filename string) string {
	if len(filename) == 0 {
		filename = fmt.Sprintf("%s.mobi", Filename(c.Name()))
	} else {

		// add .mobi extension if not specified
		if strings.HasSuffix(filename, ".mobi") == false {
			filename = fmt.Sprintf("%s.mobi", filename)
		}

	}

	filenameEPUB := strings.ReplaceAll(filename, ".mobi", ".epub")
	ToEpub(c, filenameEPUB)

	exec.Command("kindlegen", filenameEPUB).Run()
	// exec command always returns status 1 even if it succeed
	// if err != nil {
	// 	log.Fatal(err)
	// }

	err := os.Remove(filenameEPUB)
	if err != nil {
		log.Fatal(err)
	}

	return filename
}
