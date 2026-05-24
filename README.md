# wsearch

> AI-powered web search from your terminal — search, research, chat, and fetch any website.

Built in Go. Single binary. No Python. No pip. Just `wsearch`.

---

## What it does

```
wsearch "query"                     → search + results
wsearch "query" --ai                → AI synthesized answer with citations
wsearch "query" --bio               → deep research (Browserless + layered AI reasoning)
wsearch fetch <url>                 → extract clean readable text from any page
wsearch fetch <url> --bio           → fetch JS-rendered pages via Browserless
wsearch fetch <url> --code          → get raw HTML source code
wsearch fetch <url> --bio --code    → full JS-rendered source → save to file
wsearch chat                        → conversational AI with memory + smart web search
wsearch interactive                 → TUI browser with keyboard navigation
wsearch stats                       → API key usage across all providers
wsearch guide                       → full help with examples
```

---

## Pipeline

```
Query
  ↓
SerpAPI (primary) → DuckDuckGo (fallback)
  ↓
Normal fetch → Browserless (JS sites, --bio)
  ↓
Text extraction
  ↓
Groq llama-3.3-70b (primary) → Gemini 2.0 Flash (fallback)
  ↓
Answer / Deep reasoning (2-4 layers, adaptive)
```

---

## Install

```bash
git clone https://github.com/shaiksadikjanu-cmd/websearch
cd websearch
chmod +x setup.sh && ./setup.sh
```

Or manually:

```bash
go mod tidy
go build -o websearch ./cmd/websearch
sudo cp websearch /usr/local/bin/wsearch
```

---

## API Keys

Set once in `~/.bashrc` — never paste in chat or code:

```bash
# Search (100 free searches/month each)
export SERPAPI_KEY=your_key
export SERPAPI_KEY_1=second_key
export SERPAPI_KEY_2=third_key      # up to SERPAPI_KEY_9

# AI — Groq primary (console.groq.com — free)
export GROQ_API_KEY=your_key
export GROQ_API_KEY_1=second_key    # up to GROQ_API_KEY_9

# AI — Gemini fallback (aistudio.google.com — free)
export GEMINI_API_KEY=your_key
export GEMINI_API_KEY_1=second_key  # up to GEMINI_API_KEY_9

# Browserless — JS rendering (browserless.io — 1000 free/month)
export BROWSERLESS_KEY=your_key
export BROWSERLESS_KEY_1=second_key # up to BROWSERLESS_KEY_9

source ~/.bashrc
```

All keys rotate automatically. If one fails or runs out, the next one takes over. DuckDuckGo is always the final fallback — no key needed.

---

## Free Tier Summary

| Provider | Free Limit | Resets |
|----------|-----------|--------|
| SerpAPI | 100 searches/month | Monthly |
| Groq | ~unlimited (rate limited per min) | Per minute |
| Gemini | 250 requests/day | Daily |
| Browserless | 1000 sessions/month | Monthly |
| DuckDuckGo | Unlimited | Never |

With 3 SerpAPI keys = 300 searches/month. With 9 keys = 900/month.

---

## Examples

```bash
# Quick search
wsearch what is quantum computing

# AI answer with citations
wsearch golang goroutines explained --ai

# Deep research — layered reasoning
wsearch "compare kubernetes vs docker" --bio

# Read any website
wsearch fetch https://go.dev/doc/effective_go

# Read JS-rendered site
wsearch fetch https://react.dev --bio

# Get full HTML source code
wsearch fetch https://yoursite.com --bio --code

# Save source code to file
wsearch fetch https://yoursite.com --bio --code > source.html

# Chat with memory
wsearch chat

# Inside chat — paste any URL
You: describe this https://github.com/yourname/yourrepo
# Reads repo, answers questions about it across the whole session

# View all key usage
wsearch stats
```

---

## Chat Mode Commands

```
/history   show recent conversation
/clear     wipe memory, start fresh
/stats     show API key usage
/quit      exit
```

## TUI Keybinds

| Key | Action |
|-----|--------|
| ↑ ↓ / j k | Navigate results |
| Enter | Open result |
| b / Esc | Go back |
| / | New search |
| q | Quit |

---

## Architecture

```
cmd/websearch/main.go           CLI entry, cobra commands
internal/search/search.go       SerpAPI + DuckDuckGo + key rotation + cache
internal/fetch/fetcher.go       HTTP page fetcher
internal/browserless/           Browserless.io client + key rotation
internal/extract/extractor.go   HTML → clean readable text
internal/ai/client.go           Multi-key AI router (Groq + Gemini)
internal/synthesize/            One-shot AI synthesis
internal/reason/reason.go       Adaptive layered reasoning (2-4 layers)
internal/chat/chat.go           Conversational engine + memory
internal/memory/memory.go       Session + persistent history
internal/render/render.go       Terminal output formatting
tui/tui.go                      Interactive TUI (bubbletea)
```

---

## What makes --bio different

Normal `--ai` mode: search → fetch → one AI call → answer.

`--bio` mode:
1. Browserless renders pages fully (catches JS-heavy sites)
2. AI decides complexity: simple=2 layers, moderate=3, complex=4
3. Layer 1 — **Understand**: reads all sources, identifies key facts
4. Layer 2 — **Reason**: connects information, finds patterns and conflicts
5. Layer 3 — **Verify**: challenges conclusions, assesses confidence
6. Final — **Synthesize**: structured answer with confidence level

Result: deeper, more accurate answers with explicit confidence rating.

---

## Built with

- [bubbletea](https://github.com/charmbracelet/bubbletea) — TUI framework
- [lipgloss](https://github.com/charmbracelet/lipgloss) — terminal styling
- [cobra](https://github.com/spf13/cobra) — CLI framework
- [goquery](https://github.com/PuerkitoBio/goquery) — HTML parsing
- [SerpAPI](https://serpapi.com) — Google search API
- [Groq](https://console.groq.com) — fast LLM inference
- [Gemini](https://aistudio.google.com) — Google AI
- [Browserless](https://browserless.io) — headless Chrome API

---

Made by [@shaiksadikjanu-cmd](https://github.com/shaiksadikjanu-cmd)
