package book

import (
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	md "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/PuerkitoBio/goquery"
	epub "github.com/go-shiori/go-epub"
	"github.com/microcosm-cc/bluemonday"
)

// Filename turns a (remote, page-controlled) book title into a safe file
// name in the current directory. Path separators are dropped so a title
// like `..\..\evil` cannot write outside it on Windows, characters that
// are illegal in Windows file names and control characters are dropped,
// leading/trailing dots and underscores are trimmed, Windows reserved
// device names are defused, and the result is capped well under the
// 255-byte file name limit. An empty result falls back to "untitled".
func Filename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == ' ':
			b.WriteRune('_')
		case strings.ContainsRune(`/\:*?"<>|`, r):
			// path separator or Windows-illegal: drop
		case r < 0x20 || r == 0x7f:
			// control character: drop
		default:
			b.WriteRune(r)
		}
	}

	filename := strings.Trim(b.String(), "._")
	if filename == "" {
		return "untitled"
	}

	const maxFilenameBytes = 100
	truncate := func(s string) string {
		if len(s) <= maxFilenameBytes {
			return s
		}
		s = s[:maxFilenameBytes]
		for len(s) > 0 && !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
		return s
	}

	filename = strings.Trim(truncate(filename), "._")
	if filename == "" {
		return "untitled"
	}

	// Defuse reserved names last: truncating and trimming above can
	// recreate one (e.g. "CON" followed by underscores and a letter
	// truncates and trims back to "CON"). Windows also reserves the
	// superscript variants COM\u00b9/COM\u00b2/COM\u00b3 and
	// LPT\u00b9/LPT\u00b2/LPT\u00b3. Inserting "_" can push the result
	// back over the cap, and re-truncating can expose a trailing dot
	// or space (invalid on Windows, e.g. "CON."+94 letters+".x"
	// would end in "."), so trim those and re-check the reserved
	// name and length until stable. Trailing underscores are kept
	// here: trimming them would undo the defusing ("CON_" -> "CON").
	for {
		base, _, _ := strings.Cut(filename, ".")
		switch strings.ToUpper(base) {
		case "CON", "PRN", "AUX", "NUL",
			"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
			"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
			"COM\u00b9", "COM\u00b2", "COM\u00b3", "LPT\u00b9", "LPT\u00b2", "LPT\u00b3":
			filename = base + "_" + filename[len(base):]
		default:
			return filename
		}
		filename = strings.TrimRight(truncate(filename), ". ")
		if filename == "" {
			return "untitled"
		}
	}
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

	AppendToEpub(e, c)

	err = e.Write(filename)
	if err != nil {
		log.Fatal(err)
	}

	return filename
}

func AppendToEpub(e *epub.Epub, c chapter) {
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

		// download images and replace src in img tags of content
		doc.Find("img").Each(func(i int, s *goquery.Selection) {
			src, _ := s.Attr("src")
			src = strings.Split(src, "?")[0] // remove query part

			// prepare request
			req, err := http.NewRequest("GET", src, nil)
			if err != nil {
				log.Fatal(err)
			}
			req.Header.Set("User-Agent", "papeer")

			// make request
			client := &http.Client{Timeout: 60 * time.Second}
			response, err := client.Do(req)
			if err != nil {
				log.Fatal(err)
			}
			defer response.Body.Close()

			// create temp file
			file, err := os.CreateTemp("", "papeer-image*.jpg") // works for jpg and png
			if err != nil {
				log.Fatal(err)
			}
			defer file.Close()

			// store image in temp file
			_, err = io.Copy(file, response.Body)
			if err != nil {
				log.Fatalln(err)
			}

			imagePath, _ := e.AddImage(file.Name(), "")

			// Remove or fix invalid width/height attributes
			s.RemoveAttr("width")
			s.RemoveAttr("height")

			if c.config.ImagesOnly {
				imageTag, _ := goquery.OuterHtml(s)
				content += strings.ReplaceAll(imageTag, src, imagePath)
			} else {
				content = strings.ReplaceAll(content, src, imagePath)
			}
		})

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
		AppendToEpub(e, sc)
	}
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
