// Package extract converts raw HTML into clean readable text.
package extract

import (
	"strings"
	"unicode"

	"github.com/PuerkitoBio/goquery"
)

// PageContent holds extracted page data.
type PageContent struct {
	Title       string
	Description string
	Body        string // clean readable text
	URL         string
}

// Extract parses HTML and returns clean text — same pipeline I use.
func Extract(html string, sourceURL string) (*PageContent, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}

	pc := &PageContent{URL: sourceURL}

	// Title
	pc.Title = strings.TrimSpace(doc.Find("title").First().Text())

	// Meta description
	doc.Find("meta").Each(func(_ int, s *goquery.Selection) {
		name, _ := s.Attr("name")
		prop, _ := s.Attr("property")
		if strings.EqualFold(name, "description") || strings.EqualFold(prop, "og:description") {
			if content, exists := s.Attr("content"); exists && pc.Description == "" {
				pc.Description = strings.TrimSpace(content)
			}
		}
	})

	// Remove noise elements — navigation, ads, scripts, footers
	doc.Find("script, style, nav, footer, header, aside, iframe, noscript, svg, form").Remove()
	doc.Find("[class*='nav'], [class*='menu'], [class*='footer'], [class*='sidebar'], [class*='ad-'], [class*='cookie'], [id*='nav'], [id*='footer'], [id*='sidebar']").Remove()

	// Extract meaningful content from article/main/body — in priority order
	var bodyText string
	selectors := []string{"article", "main", "[role='main']", ".content", ".post-content", ".entry-content", "body"}
	for _, sel := range selectors {
		text := extractText(doc.Find(sel).First())
		if len(text) > len(bodyText) {
			bodyText = text
		}
	}

	pc.Body = cleanText(bodyText)
	return pc, nil
}

// extractText walks the node tree and collects visible text with structure.
func extractText(s *goquery.Selection) string {
	var sb strings.Builder

	s.Find("h1, h2, h3, h4, p, li, td, th, pre, code, blockquote").Each(func(_ int, el *goquery.Selection) {
		tag := goquery.NodeName(el)
		text := strings.TrimSpace(el.Text())
		if text == "" {
			return
		}
		switch {
		case tag == "h1":
			sb.WriteString("\n\n## " + text + "\n")
		case tag == "h2":
			sb.WriteString("\n\n### " + text + "\n")
		case tag == "h3", tag == "h4":
			sb.WriteString("\n\n#### " + text + "\n")
		case tag == "li":
			sb.WriteString("\n  • " + text)
		case tag == "pre", tag == "code":
			sb.WriteString("\n```\n" + text + "\n```\n")
		case tag == "blockquote":
			sb.WriteString("\n> " + text + "\n")
		default:
			sb.WriteString("\n" + text)
		}
	})

	return sb.String()
}

// cleanText normalizes whitespace and removes garbage characters.
func cleanText(s string) string {
	// Collapse multiple blank lines to max two
	lines := strings.Split(s, "\n")
	var out []string
	blanks := 0
	for _, line := range lines {
		trimmed := strings.TrimRightFunc(line, unicode.IsSpace)
		if trimmed == "" {
			blanks++
			if blanks <= 2 {
				out = append(out, "")
			}
		} else {
			blanks = 0
			out = append(out, trimmed)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// Summarize returns the first N characters of body as a snippet.
func Summarize(pc *PageContent, maxChars int) string {
	if pc.Description != "" && len(pc.Description) > 50 {
		return pc.Description
	}
	body := pc.Body
	if len(body) <= maxChars {
		return body
	}
	// Cut at last word boundary
	cut := body[:maxChars]
	if idx := strings.LastIndex(cut, " "); idx > 0 {
		cut = cut[:idx]
	}
	return cut + "..."
}
