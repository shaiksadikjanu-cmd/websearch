package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/shaiksadikjanu-cmd/websearch/internal/ai"
	"github.com/shaiksadikjanu-cmd/websearch/internal/browserless"
	"github.com/shaiksadikjanu-cmd/websearch/internal/chat"
	"github.com/shaiksadikjanu-cmd/websearch/internal/extract"
	"github.com/shaiksadikjanu-cmd/websearch/internal/fetch"
	"github.com/shaiksadikjanu-cmd/websearch/internal/memory"
	"github.com/shaiksadikjanu-cmd/websearch/internal/reason"
	"github.com/shaiksadikjanu-cmd/websearch/internal/render"
	"github.com/shaiksadikjanu-cmd/websearch/internal/search"
	"github.com/shaiksadikjanu-cmd/websearch/internal/synthesize"
	"github.com/shaiksadikjanu-cmd/websearch/tui"
	"github.com/spf13/cobra"
)

var (
	serpKey     string
	maxResults  int
	useAI       bool
	forceSearch bool
	useBIO      bool // browserless.io deep research mode
	useCode     bool // return raw source code
)

func main() {
	root := &cobra.Command{
		Use:                "websearch [query]",
		Short:              "AI-powered web search — search, chat, remember, deep research",
		Args:               cobra.ArbitraryArgs,
		DisableSuggestions: true,
		Long: `websearch — AI-powered web search from your terminal.

Modes:
  websearch <query>          quick search
  websearch <query> --ai     AI synthesized answer
  websearch <query> --bio    deep research (Browserless + layered AI reasoning)
  websearch chat             conversational AI with memory
  websearch interactive      TUI browser
  websearch fetch <url>      extract any page
  websearch fetch <url> --bio  fetch JS-rendered page via Browserless

API keys (set in ~/.bashrc):
  SERPAPI_KEY / SERPAPI_KEY_1..9
  GROQ_API_KEY / GROQ_API_KEY_1..9
  GEMINI_API_KEY / GEMINI_API_KEY_1..9
  BROWSERLESS_KEY / BROWSERLESS_KEY_1..9`,
		RunE: runSearch,
	}

	root.PersistentFlags().StringVar(&serpKey, "key", "", "SerpAPI key")
	root.Flags().IntVarP(&maxResults, "results", "n", 8, "Number of search results")
	root.Flags().BoolVar(&useAI, "ai", false, "AI synthesized answer")
	root.Flags().BoolVar(&useBIO, "bio", false, "Deep research via Browserless + layered AI reasoning")
	root.Flags().BoolVar(&useCode, "code", false, "Return raw HTML source code of a URL")
	root.Flags().BoolVar(&forceSearch, "search", false, "Force web search in chat mode")

	chatCmd := &cobra.Command{
		Use:   "chat",
		Short: "Conversational AI with memory and smart web search",
		Args:  cobra.NoArgs,
		RunE:  runChat,
	}
	chatCmd.Flags().BoolVar(&forceSearch, "search", false, "Always search web")
	chatCmd.Flags().BoolVar(&useBIO, "bio", false, "Use Browserless for fetching in chat")

	interactiveCmd := &cobra.Command{
		Use:   "interactive",
		Short: "TUI browser mode",
		Args:  cobra.NoArgs,
		RunE:  runInteractive,
	}

	fetchCmd := &cobra.Command{
		Use:   "fetch <url>",
		Short: "Fetch and extract clean text from a URL",
		Args:  cobra.ExactArgs(1),
		RunE:  runFetch,
	}
	fetchCmd.Flags().BoolVar(&useBIO, "bio", false, "Fetch via Browserless (JS-rendered sites)")
	fetchCmd.Flags().BoolVar(&useCode, "code", false, "Return raw HTML source code")

	historyCmd := &cobra.Command{
		Use:  "history",
		Short: "Show saved conversation history",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			sess, err := memory.New()
			if err != nil {
				return err
			}
			sess.PrintHistory(20)
			return nil
		},
	}

	statsCmd := &cobra.Command{
		Use:   "stats",
		Short: "Show API key usage and cache stats",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			search.New(serpKey).Stats()
			ai.New().Stats()
			browserless.New().Stats()
		},
	}

	guideCmd := &cobra.Command{
		Use:   "guide",
		Short: "Show full usage guide",
		Args:  cobra.NoArgs,
		Run:   func(cmd *cobra.Command, args []string) { render.Help() },
	}

	root.AddCommand(chatCmd, interactiveCmd, fetchCmd, historyCmd, statsCmd, guideCmd)

	root.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		if serpKey == "" {
			serpKey = os.Getenv("SERPAPI_KEY")
		}
	}

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

// ─── Search ───────────────────────────────────────────────────────────────────

// extractURLFromArgs finds the first URL in a list of args.
func extractURLFromArgs(args []string) string {
	for _, a := range args {
		a = strings.TrimRight(a, ".,)/")
		if strings.HasPrefix(a, "http://") || strings.HasPrefix(a, "https://") {
			return a
		}
	}
	return ""
}

func runSearch(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return runInteractive(cmd, args)
	}

	query := strings.Join(args, " ")
	fetcher := fetch.New()
	bio := browserless.New()

	// URL detected — fetch directly, no search needed
	if url := extractURLFromArgs(args); url != "" {
		fmt.Println()
		var html string
		var err error

		if useBIO && bio.Available() {
			render.Info(fmt.Sprintf("↳ URL detected — fetching via Browserless: %s", url))
			html, err = bio.Fetch(url)
			if err != nil {
				render.Info(fmt.Sprintf("Browserless failed (%v) — falling back", err))
				html, err = fetcher.Fetch(url)
			}
		} else {
			render.Info(fmt.Sprintf("↳ URL detected — fetching: %s", url))
			html, err = fetcher.Fetch(url)
		}
		if err != nil {
			return err
		}

		content, err := extract.Extract(html, url)
		if err != nil {
			return err
		}

		if useBIO {
			// Run layered reasoning on fetched content
			ctx := fmt.Sprintf("SOURCE: %s\nTITLE: %s\n\n%s", url, content.Title, content.Body)
			question := strings.TrimSpace(strings.ReplaceAll(query, url, ""))
			if question == "" {
				question = fmt.Sprintf("Describe and summarize this website: %s", url)
			}
			aiClient := ai.New()
			reasonEngine := reason.New(aiClient)
			result, err := reasonEngine.Reason(question, ctx)
			if err != nil {
				return err
			}
			reason.PrintResult(result)
			fmt.Printf("  \033[90mSource: %s\033[0m\n\n", url)
		} else {
			fmt.Printf("\033[1;34m# %s\033[0m\n", content.Title)
			fmt.Printf("\033[32m%s\033[0m\n\n", content.URL)
			if content.Description != "" {
				fmt.Printf("\033[90m%s\033[0m\n\n", content.Description)
			}
			fmt.Println(content.Body)
		}
		return nil
	}

	engine := search.New(serpKey)
	render.Searching(query)

	results, err := engine.Search(query, maxResults)
	if err != nil {
		return fmt.Errorf("search failed: %w", err)
	}
	if len(results) == 0 {
		fmt.Println("  No results found.")
		return nil
	}

	// Print results list
	for i, r := range results {
		fmt.Printf("  \033[1;34m%d. %s\033[0m\n", i+1, r.Title)
		fmt.Printf("     \033[32m%s\033[0m\n", r.URL)
		fmt.Printf("     \033[37m%s\033[0m\n", r.Snippet)
		fmt.Printf("     \033[90mvia %s\033[0m\n\n", r.Source)
	}

	// --bio: deep research mode
	if useBIO {
		return runBIOSearch(query, results, fetcher, bio)
	}

	// --ai: standard synthesis
	if useAI {
		return runAISearch(query, results, fetcher)
	}

	render.Info("Tip: --ai for synthesis, --bio for deep research, 'chat' for conversation")
	return nil
}

// runBIOSearch runs the full Browserless + layered reasoning pipeline.
func runBIOSearch(query string, results []search.Result, fetcher *fetch.Fetcher, bio *browserless.Client) error {
	fmt.Println()
	fmt.Println("  \033[1;35m━━━ BIO Deep Research Mode ━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")

	// Decide fetch count based on query complexity (3 or 5)
	fetchCount := decideFetchCount(query)
	if len(results) < fetchCount {
		fetchCount = len(results)
	}

	fmt.Printf("  \033[90mFetching %d pages (Browserless renders JS, normal for HTML)\033[0m\n\n", fetchCount)

	var contextParts []string
	var sources []string

	for i := 0; i < fetchCount; i++ {
		url := results[i].URL
		render.Info(fmt.Sprintf("→ Fetching [%d] %s", i+1, url))

		// Try normal fetch first
		html, err := fetcher.Fetch(url)
		fetchedVia := "normal"

		// If content is thin and Browserless available — use it
		if err != nil || browserless.IsJSRendered(html) {
			if bio.Available() {
				render.Info("  ↳ JS-rendered detected — using Browserless")
				html, err = bio.Fetch(url)
				fetchedVia = "browserless"
			}
		}

		if err != nil {
			render.Info(fmt.Sprintf("  ↳ skipped: %v", err))
			continue
		}

		content, err := extract.Extract(html, url)
		if err != nil || content.Body == "" {
			continue
		}

		render.Info(fmt.Sprintf("  ✓ Read via %s: %s", fetchedVia, content.Title))
		contextParts = append(contextParts, fmt.Sprintf(
			"[%d] SOURCE: %s\nTITLE: %s\n\n%s",
			i+1, url, content.Title, truncate(content.Body, 2000),
		))
		sources = append(sources, url)
	}

	if len(contextParts) == 0 {
		return fmt.Errorf("could not fetch any pages")
	}

	fullContext := strings.Join(contextParts, "\n\n"+strings.Repeat("─", 50)+"\n\n")

	// Run layered reasoning
	aiClient := ai.New()
	reasonEngine := reason.New(aiClient)

	result, err := reasonEngine.Reason(query, fullContext)
	if err != nil {
		return fmt.Errorf("reasoning failed: %w", err)
	}

	reason.PrintResult(result)

	// Print sources
	fmt.Println("  \033[90mSources:\033[0m")
	for i, s := range sources {
		fmt.Printf("  \033[90m[%d] %s\033[0m\n", i+1, s)
	}
	fmt.Println()

	return nil
}

// decideFetchCount returns 3 for simple queries, 5 for complex ones.
func decideFetchCount(query string) int {
	words := len(strings.Fields(query))
	complexWords := []string{
		"compare", "versus", "vs", "difference", "best", "analyze",
		"research", "explain", "how does", "why does", "deep", "detailed",
	}
	for _, w := range complexWords {
		if strings.Contains(strings.ToLower(query), w) {
			return 5
		}
	}
	if words > 6 {
		return 5
	}
	return 3
}

func runAISearch(query string, results []search.Result, fetcher *fetch.Fetcher) error {
	fmt.Println("  \033[1;34m━━━ AI Synthesis ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")
	render.Info("Fetching top results...")

	var pages []*extract.PageContent
	var sources []string
	fetchCount := 3
	if len(results) < fetchCount {
		fetchCount = len(results)
	}
	for i := 0; i < fetchCount; i++ {
		render.Fetching(i+1, results[i].URL)
		html, err := fetcher.Fetch(results[i].URL)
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

	render.Thinking()
	synth := synthesize.New()
	answer, err := synth.Synthesize(query, results, pages)
	if err != nil {
		render.Error(fmt.Sprintf("AI synthesis failed: %v", err))
		return nil
	}
	render.Answer(answer.Text, answer.Model, sources)
	return nil
}

// ─── Other Commands ───────────────────────────────────────────────────────────

func runChat(cmd *cobra.Command, args []string) error {
	engine, err := chat.New(serpKey, forceSearch)
	if err != nil {
		return err
	}
	return engine.Run()
}

func runInteractive(cmd *cobra.Command, args []string) error {
	return tui.Run(search.New(serpKey), fetch.New())
}

func runFetch(cmd *cobra.Command, args []string) error {
	url := args[0]
	var html string
	var err error

	if useBIO {
		bio := browserless.New()
		if !bio.Available() {
			render.Error("BROWSERLESS_KEY not set — falling back to normal fetch")
		} else {
			render.Info(fmt.Sprintf("↳ Fetching via Browserless: %s", url))
			html, err = bio.Fetch(url)
			if err != nil {
				render.Error(fmt.Sprintf("Browserless failed: %v — falling back", err))
				html = ""
			}
		}
	}

	if html == "" {
		html, err = fetch.New().Fetch(url)
		if err != nil {
			return err
		}
	}

	// --code: return raw HTML source, nothing else
	if useCode {
		fmt.Println(html)
		return nil
	}

	content, err := extract.Extract(html, url)
	if err != nil {
		return err
	}

	fmt.Printf("\033[1;34m# %s\033[0m\n", content.Title)
	fmt.Printf("\033[32m%s\033[0m\n\n", content.URL)
	if content.Description != "" {
		fmt.Printf("\033[90m%s\033[0m\n\n", content.Description)
	}
	fmt.Println(content.Body)
	return nil
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "...[truncated]"
}
