package render

import "fmt"

// Help prints the full usage guide with colors.
func Help() {
	fmt.Println()
	fmt.Println("  \033[1;34m┌─────────────────────────────────────────────────────────┐\033[0m")
	fmt.Println("  \033[1;34m│\033[0m  \033[1mWebSearch\033[0m — AI-powered web search from your terminal    \033[1;34m│\033[0m")
	fmt.Println("  \033[1;34m│\033[0m  SerpAPI + DuckDuckGo + Groq + Gemini                    \033[1;34m│\033[0m")
	fmt.Println("  \033[1;34m└─────────────────────────────────────────────────────────┘\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;33mMODES\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;32m1. Quick Search\033[0m  — search and see results instantly")
	fmt.Println("     \033[37m./websearch what is quantum computing\033[0m")
	fmt.Println("     \033[90mReturns: list of results with title, URL, snippet\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;32m2. AI Search\033[0m  — search + AI synthesizes one clean answer")
	fmt.Println("     \033[37m./websearch what is quantum computing --ai\033[0m")
	fmt.Println("     \033[90mReturns: structured answer with citations from top sources\033[0m")
	fmt.Println("     \033[90mModel:   Groq llama-3.3-70b (Gemini fallback if Groq fails)\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;32m3. Chat Mode\033[0m  — conversational AI with memory + web search")
	fmt.Println("     \033[37m./websearch chat\033[0m")
	fmt.Println("     \033[90mAI automatically searches web when needed\033[0m")
	fmt.Println("     \033[90mRemembers full conversation, saves to ~/.websearch/history.json\033[0m")
	fmt.Println("     \033[90mForce web search every message: ./websearch chat --search\033[0m")
	fmt.Println()
	fmt.Println("     \033[90mChat commands:\033[0m")
	fmt.Println("     \033[90m  /history  — show recent conversation\033[0m")
	fmt.Println("     \033[90m  /clear    — wipe memory, start fresh\033[0m")
	fmt.Println("     \033[90m  /quit     — exit chat\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;32m4. Interactive TUI\033[0m  — keyboard-driven browser mode")
	fmt.Println("     \033[37m./websearch interactive\033[0m")
	fmt.Println("     \033[90mType query → navigate results with ↑↓ → Enter to read full page\033[0m")
	fmt.Println()
	fmt.Println("     \033[90mTUI keybinds:\033[0m")
	fmt.Println("     \033[90m  ↑ ↓ / j k  navigate results\033[0m")
	fmt.Println("     \033[90m  Enter       open result and read full page\033[0m")
	fmt.Println("     \033[90m  b / Esc     go back\033[0m")
	fmt.Println("     \033[90m  /           new search\033[0m")
	fmt.Println("     \033[90m  q           quit\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;32m5. Fetch URL\033[0m  — extract clean readable text from any webpage")
	fmt.Println("     \033[37m./websearch fetch https://pkg.go.dev/net/http\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;32m6. History\033[0m  — view saved chat history")
	fmt.Println("     \033[37m./websearch history\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;33mFLAGS\033[0m")
	fmt.Println()
	fmt.Println("  \033[37m--ai\033[0m        enable AI synthesis on search results")
	fmt.Println("  \033[37m--search\033[0m    force web search on every chat message")
	fmt.Println("  \033[37m-n 5\033[0m        number of results (default: 8)")
	fmt.Println("  \033[37m--key\033[0m       SerpAPI key inline (prefer env var)")
	fmt.Println()

	fmt.Println("  \033[1;33mAPI KEYS\033[0m  (set once in ~/.bashrc, never paste in chat)")
	fmt.Println()
	fmt.Println("  \033[37mexport SERPAPI_KEY=...      \033[0m\033[90m# 100 free searches/day  → serpapi.com\033[0m")
	fmt.Println("  \033[37mexport GROQ_API_KEY=...     \033[0m\033[90m# free AI, fastest       → console.groq.com\033[0m")
	fmt.Println("  \033[37mexport GEMINI_API_KEY=...   \033[0m\033[90m# free AI fallback       → aistudio.google.com\033[0m")
	fmt.Println()

	fmt.Println("  \033[1;33mEXAMPLES\033[0m")
	fmt.Println()
	fmt.Println("  \033[37m./websearch golang goroutines explained\033[0m")
	fmt.Println("  \033[37m./websearch \"best laptop 2026\" --ai\033[0m")
	fmt.Println("  \033[37m./websearch chat\033[0m")
	fmt.Println("  \033[37m./websearch fetch https://go.dev/doc/effective_go\033[0m")
	fmt.Println("  \033[37m./websearch interactive\033[0m")
	fmt.Println()

	fmt.Println("  \033[90mPipeline: query → SerpAPI → DuckDuckGo fallback → fetch pages\033[0m")
	fmt.Println("  \033[90m          → extract text → Groq AI → Gemini fallback → answer\033[0m")
	fmt.Println()
}

// KeySetup prints instructions for setting up multiple API keys.
func KeySetup() {
	fmt.Println()
	fmt.Println("  \033[1;33mMULTIPLE KEY SETUP — stretch your free tier\033[0m")
	fmt.Println()
	fmt.Println("  Add to ~/.bashrc:")
	fmt.Println()
	fmt.Println("  \033[37mexport SERPAPI_KEY=your_first_key\033[0m       \033[90m# key 1 — auto-loaded\033[0m")
	fmt.Println("  \033[37mexport SERPAPI_KEY_1=your_second_key\033[0m    \033[90m# key 2\033[0m")
	fmt.Println("  \033[37mexport SERPAPI_KEY_2=your_third_key\033[0m     \033[90m# key 3\033[0m")
	fmt.Println("  \033[37m# ... up to SERPAPI_KEY_9\033[0m")
	fmt.Println()
	fmt.Println("  \033[90mEach SerpAPI free account = 100 searches/month\033[0m")
	fmt.Println("  \033[90m3 keys = 300 searches/month, 9 keys = 900 searches/month\033[0m")
	fmt.Println("  \033[90mKeys rotate automatically. Cache prevents duplicate calls.\033[0m")
	fmt.Println()
	fmt.Println("  \033[37mwsearch stats\033[0m   \033[90m← see usage per key\033[0m")
	fmt.Println()
}
