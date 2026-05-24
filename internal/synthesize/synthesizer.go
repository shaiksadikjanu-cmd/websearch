// Package synthesize feeds extracted page content to the AI router
// and returns a clean, cited answer.
package synthesize

import (
	"fmt"
	"strings"

	"github.com/shaiksadikjanu-cmd/websearch/internal/ai"
	"github.com/shaiksadikjanu-cmd/websearch/internal/extract"
	"github.com/shaiksadikjanu-cmd/websearch/internal/search"
)

// Answer is the synthesized response.
type Answer struct {
	Text  string
	Model string
}

// Synthesizer wraps the AI client for one-shot search synthesis.
type Synthesizer struct {
	client *ai.Client
}

// New creates a Synthesizer using all available keys from env.
func New() *Synthesizer {
	return &Synthesizer{client: ai.New()}
}

// Synthesize takes search results + fetched pages and produces one clean answer.
func (s *Synthesizer) Synthesize(query string, results []search.Result, pages []*extract.PageContent) (*Answer, error) {
	prompt := buildPrompt(query, results, pages)

	resp, err := s.client.Complete(ai.Request{
		Prompt:    prompt,
		MaxTokens: 1024,
	})
	if err != nil {
		return nil, err
	}

	return &Answer{
		Text:  resp.Text,
		Model: resp.Model,
	}, nil
}

func buildPrompt(query string, results []search.Result, pages []*extract.PageContent) string {
	var sb strings.Builder

	sb.WriteString("You are a precise web research assistant. ")
	sb.WriteString("Based ONLY on the sources below, answer the query clearly.\n")
	sb.WriteString("Rules:\n")
	sb.WriteString("- Synthesize across sources, don't repeat each one\n")
	sb.WriteString("- Cite sources as [1], [2] inline\n")
	sb.WriteString("- If sources conflict, note it\n")
	sb.WriteString("- Lead with the answer, then explain\n\n")
	sb.WriteString(fmt.Sprintf("QUERY: %s\n\nSOURCES:\n%s\n", query, strings.Repeat("─", 60)))

	for i, page := range pages {
		if page == nil {
			continue
		}
		sb.WriteString(fmt.Sprintf("\n[%d] %s\nTitle: %s\n", i+1, page.URL, page.Title))
		body := page.Body
		if len(body) > 1500 {
			body = body[:1500] + "...[truncated]"
		}
		sb.WriteString(body)
		sb.WriteString("\n" + strings.Repeat("─", 60) + "\n")
	}

	fetched := len(pages)
	for i := fetched; i < len(results) && i < fetched+3; i++ {
		sb.WriteString(fmt.Sprintf("\n[%d] %s\nSnippet: %s\n", i+1, results[i].URL, results[i].Snippet))
	}

	sb.WriteString("\nProvide a clear synthesized answer with inline citations:")
	return sb.String()
}
