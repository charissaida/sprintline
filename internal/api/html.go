package api

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
)

// htmlPolicy hanya mengizinkan elemen yang dihasilkan editor. Daftar ini pasangan dari
// ekstensi di web/src/lib/Editor.svelte dan PageEditor.svelte.
var htmlPolicy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "br", "strong", "em", "s", "u", "code", "pre", "blockquote", "ul", "ol", "li", "h2", "h3", "hr", "table", "tbody", "tr", "th", "td")
	p.AllowAttrs("colspan", "rowspan").Matching(regexp.MustCompile(`^\d{1,3}$`)).OnElements("th", "td")
	p.AllowAttrs("start").Matching(regexp.MustCompile(`^\d{1,6}$`)).OnElements("ol")
	p.AllowAttrs("data-mention").Matching(regexp.MustCompile(`^[0-9a-f-]{36}$`)).OnElements("span")
	p.AllowAttrs("href").OnElements("a")
	p.AllowURLSchemes("http", "https", "mailto")
	p.RequireParseableURLs(true)
	p.RequireNoFollowOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	return p
}()

var textOnly = bluemonday.StrictPolicy()

// cleanHTML membuang semua yang tidak diizinkan. Isi tanpa teks dianggap kosong.
func cleanHTML(s string) string {
	s = htmlPolicy.Sanitize(s)
	if strings.TrimSpace(html.UnescapeString(textOnly.Sanitize(s))) == "" {
		return ""
	}
	return s
}

const maxHTML = 50000

func tooLong(s string) bool { return utf8.RuneCountInString(s) > maxHTML }
