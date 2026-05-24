// Package chat provides the conversational AI loop with memory and smart
// web search — the AI decides when it needs fresh data.
package chat

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/shaiksadikjanu-cmd/websearch/internal/ai"
	"github.com/shaiksadikjanu-cmd/websearch/internal/extract"
	"github.com/shaiksadikjanu-cmd/websearch/internal/fetch"
	"github.com/shaiksadikjanu-cmd/websearch/internal/memory"
	"github.com/shaiksadikjanu-cmd/websearch/internal/render"
	"github.com/shaiksadikjanu-cmd/websearch/internal/search"
)

// Engine is the conversational chat engine.
type Engine struct {
	ai          *ai.Client
	serpKey     string
	session     *memory.Session
	searcher    *search.Engine
	fetcher     *fetch.Fetcher
	forceSearch bool
	pageContext string
	pageSources []string
}

// New creates a new chat Engine.
func New(serpKey string, forceSearch bool) (*Engine, error) {
	session, err := memory.New()
	if err != nil {
		return nil, fmt.Errorf("memory init: %w", err)
	}

	e := &Engine{
		ai:          ai.New(), // loads all keys from env automatically
		serpKey:     serpKey,
		session:     session,
		searcher:    search.New(serpKey),
		fetcher:     fetch.New(),
		forceSearch: forceSearch,
	}

	if len(session.Messages) == 0 {
		e.session.Add(memory.RoleSystem, systemPrompt())
	}

	return e, nil
}

// Run starts the interactive chat loop.
func (e *Engine) Run() error {
	fmt.Println()
	fmt.Println("  \033[1;34m┌─ WebSearch AI Chat ────────────────────────────────────┐\033[0m")
	fmt.Println("  \033[1;34m│\033[0m  Ask anything. I search the web when I need to.        \033[1;34m│\033[0m")
	fmt.Println("  \033[1;34m│\033[0m  Paste a URL and I read it. Commands: /clear /history  \033[1;34m│\033[0m")
	fmt.Println("  \033[1;34m└────────────────────────────────────────────────────────┘\033[0m")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("  \033[1;34mYou:\033[0m ")
		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		switch strings.ToLower(input) {
		case "/quit", "/exit", "/q":
			fmt.Println("\n  \033[90mGoodbye. History saved to ~/.websearch/history.json\033[0m\n")
			return nil
		case "/clear":
			e.session.Clear()
			e.session.Add(memory.RoleSystem, systemPrompt())
			e.pageContext = ""
			e.pageSources = nil
			fmt.Println("  \033[90mMemory cleared. Starting fresh.\033[0m\n")
			continue
		case "/history":
			fmt.Println()
			e.session.PrintHistory(10)
			continue
		case "/stats":
			e.ai.Stats()
			e.searcher.Stats()
			continue
		}

		if err := e.respond(input); err != nil {
			render.Error(err.Error())
		}
	}

	return nil
}

// extractURL pulls the first http/https URL from a message.
func extractURL(msg string) string {
	for _, word := range strings.Fields(msg) {
		w := strings.TrimRight(word, ".,)")
		if strings.HasPrefix(w, "http://") || strings.HasPrefix(w, "https://") {
			return w
		}
	}
	return ""
}

// truncate cuts a string to maxLen characters.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	cut := s[:maxLen]
	if idx := strings.LastIndex(cut, "\n"); idx > maxLen-200 {
		return cut[:idx] + "\n...[truncated]"
	}
	return cut + "...[truncated]"
}

// isFollowup returns true if message is clearly about a previous context.
func isFollowup(msg string) bool {
	lower := strings.ToLower(msg)
	patterns := []string{
		"tell me more", "explain that", "elaborate", "can you clarify",
		"what do you mean", "summarize", "thank you", "thanks",
		"got it", "continue", "point 1", "point 2", "point 3",
		"you mentioned", "earlier you said", "what did you say",
		"what does", "what is", "how to", "how do", "show me",
		"from the", "in the", "about the", "in my", "my repo",
		"my repository", "the repo", "the readme", "installation",
		"describe", "explain the", "tell me about",
	}
	for _, p := range patterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// respond processes one user message.
func (e *Engine) respond(userMsg string) error {
	e.session.Add(memory.RoleUser, userMsg)

	var webContext string
	var sources []string

	// Priority 1: URL in message — fetch directly
	if url := extractURL(userMsg); url != "" {
		render.Info(fmt.Sprintf("↳ Fetching URL: %s", url))
		html, err := e.fetcher.Fetch(url)
		if err != nil {
			render.Info(fmt.Sprintf("Fetch failed (%v) — falling back to search", err))
		} else {
			content, err := extract.Extract(html, url)
			if err == nil {
				e.pageContext = fmt.Sprintf(
					"=== FETCHED PAGE ===\n\nSOURCE: %s\nTITLE: %s\n\n%s\n\n=== END PAGE ===",
					url, content.Title, truncate(content.Body, 4000),
				)
				e.pageSources = []string{url}
				webContext = e.pageContext
				sources = e.pageSources
				render.Info(fmt.Sprintf("✓ Read: %s", content.Title))
			}
		}
	}

	// Priority 2: Reuse stored page context for followups
	if webContext == "" && e.pageContext != "" && isFollowup(userMsg) {
		webContext = e.pageContext
		sources = e.pageSources
		render.Info("↳ Using previously fetched page context")
	}

	// Priority 3: Web search
	if webContext == "" {
		if e.forceSearch || e.shouldSearch(userMsg) {
			render.Searching(userMsg)
			results, err := e.searcher.Search(userMsg, 10)
			if err != nil {
				render.Info(fmt.Sprintf("Search failed (%v) — answering from memory", err))
			} else {
				var pages []*extract.PageContent
				fetchCount := 5
				if len(results) < fetchCount {
					fetchCount = len(results)
				}
				for i := 0; i < fetchCount; i++ {
					render.Fetching(i+1, results[i].URL)
					html, err := e.fetcher.Fetch(results[i].URL)
					if err != nil {
						continue
					}
					content, err := extract.Extract(html, results[i].URL)
					if err != nil {
						continue
					}
					pages = append(pages, content)
					sources = append(sources, results[i].URL)
				}
				for i := fetchCount; i < len(results); i++ {
					sources = append(sources, results[i].URL)
				}
				webContext = buildWebContext(results, pages)
				e.pageContext = webContext
				e.pageSources = sources
			}
		}
	}

	render.Thinking()

	prompt := buildChatPrompt(userMsg, webContext, e.session.Last(12))
	resp, err := e.ai.Complete(ai.Request{
		Prompt: prompt,
		System: systemPrompt(),
	})
	if err != nil {
		return fmt.Errorf("AI call failed: %w", err)
	}

	e.session.Add(memory.RoleAssistant, resp.Text, sources...)
	render.Answer(resp.Text, resp.Model, sources)
	return nil
}

// shouldSearch decides if web search is needed.
func (e *Engine) shouldSearch(msg string) bool {
	lower := strings.ToLower(msg)

	noSearch := []string{
		"yes", "yeah", "yep", "sure", "ok", "okay", "please",
		"yes dig", "yes please", "yes do", "yes show", "yes tell",
		"dig deep", "go ahead", "go on", "and", "also",
		"tell me more", "elaborate", "can you clarify", "what do you mean",
		"thank you", "thanks", "got it", "continue",
		"you mentioned", "earlier you said", "what did you say",
	}
	for _, p := range noSearch {
		if strings.Contains(lower, p) {
			return false
		}
	}

	if e.pageContext != "" && isFollowup(msg) {
		return false
	}

	// Ask AI to decide
	resp, err := e.ai.Complete(ai.Request{
		Prompt: fmt.Sprintf(
			`Does this query need a real-time web search?
Reply ONLY "yes" or "no".

Query: %s

yes = brand new topic, current events, prices, live data, specific product/person/repo
no  = short reply like "yes"/"ok"/"sure", followup question, elaboration request`, msg),
		MaxTokens: 5,
	})
	if err != nil {
		return true
	}
	return strings.Contains(strings.ToLower(strings.TrimSpace(resp.Text)), "yes")
}

func buildWebContext(results []search.Result, pages []*extract.PageContent) string {
	var sb strings.Builder
	sb.WriteString("=== LIVE WEB CONTEXT ===\n\n")
	for i, page := range pages {
		if page == nil {
			continue
		}
		sb.WriteString(fmt.Sprintf("[%d] SOURCE: %s\nTITLE: %s\n\n", i+1, page.URL, page.Title))
		sb.WriteString(truncate(page.Body, 1500))
		sb.WriteString("\n\n" + strings.Repeat("─", 50) + "\n\n")
	}
	fetched := len(pages)
	for i := fetched; i < len(results) && i < fetched+3; i++ {
		sb.WriteString(fmt.Sprintf("[%d] SOURCE: %s\nSnippet: %s\n\n", i+1, results[i].URL, results[i].Snippet))
	}
	return sb.String()
}

func buildChatPrompt(userMsg, webContext string, history []memory.Message) string {
	var sb strings.Builder
	if webContext != "" {
		sb.WriteString(webContext)
		sb.WriteString("\n\nUsing the context above and conversation history, answer the user accurately.\n\n")
	}
	sb.WriteString("=== CONVERSATION HISTORY ===\n")
	for _, msg := range history {
		switch msg.Role {
		case memory.RoleUser:
			sb.WriteString(fmt.Sprintf("User: %s\n", msg.Content))
		case memory.RoleAssistant:
			sb.WriteString(fmt.Sprintf("Assistant: %s\n", msg.Content))
		}
	}
	sb.WriteString("=== END HISTORY ===\n\n")
	sb.WriteString(fmt.Sprintf("User: %s\n\nAssistant:", userMsg))
	return sb.String()
}

func systemPrompt() string {
	return `You are WebSearch AI — a direct, capable research assistant with real web access.

CRITICAL capabilities:
- You have REAL web access. Pages are fetched and provided as context above.
- "FETCHED PAGE" in prompt = real live content of that page. Use it.
- "LIVE WEB CONTEXT" = real search results. Use them.
- NEVER say "I cannot browse the internet" — you can and do.
- For GitHub repos: describe the actual README, structure, features you see.

Behaviour:
- Lead with the direct answer first, then explain
- Use markdown: ## headers, **bold** key terms, bullet points for lists
- Cite sources inline as [1], [2] when web context is provided
- For followups, use the fetched content already in context
- No filler phrases like "Great question!" or "Certainly!"
- End with: "Want me to dig deeper into any part of this?"
`
}
