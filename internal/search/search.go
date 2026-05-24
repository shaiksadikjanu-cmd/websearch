// Package search provides web search via key-rotating SerpAPI with
// DuckDuckGo fallback and a simple query cache.
package search

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Result is a single search result.
type Result struct {
	Title   string
	URL     string
	Snippet string
	Source  string
}

// cacheEntry holds cached results with expiry.
type cacheEntry struct {
	results   []Result
	fetchedAt time.Time
}

// cache TTL — results older than this are re-fetched.
const cacheTTL = 30 * time.Minute

// Engine is the search backend with key rotation and cache.
type Engine struct {
	serpKeys   []string // all available SerpAPI keys
	keyIndex   int      // current key being used
	keyMu      sync.Mutex
	cache      map[string]cacheEntry
	cacheMu    sync.RWMutex
	usageCount map[string]int // per-key usage counter
	client     *http.Client
}

// New creates a new Engine.
// Reads SERPAPI_KEY (single) and SERPAPI_KEY_1, SERPAPI_KEY_2 ... SERPAPI_KEY_9
// from environment automatically.
func New(primaryKey string) *Engine {
	keys := collectKeys(primaryKey)

	e := &Engine{
		serpKeys:   keys,
		cache:      make(map[string]cacheEntry),
		usageCount: make(map[string]int),
		client:     &http.Client{Timeout: 15 * time.Second},
	}

	if len(keys) > 0 {
		fmt.Printf("  \033[90m⚙  Search: %d SerpAPI key(s) loaded + DuckDuckGo fallback\033[0m\n", len(keys))
	} else {
		fmt.Println("  \033[90m⚙  Search: no SerpAPI keys — using DuckDuckGo only\033[0m")
	}

	return e
}

// collectKeys gathers all available SerpAPI keys from environment.
func collectKeys(primary string) []string {
	seen := map[string]bool{}
	var keys []string

	add := func(k string) {
		k = strings.TrimSpace(k)
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}

	// Primary key passed directly or via SERPAPI_KEY
	add(primary)
	add(os.Getenv("SERPAPI_KEY"))

	// Additional keys: SERPAPI_KEY_1 through SERPAPI_KEY_9
	for i := 1; i <= 9; i++ {
		add(os.Getenv(fmt.Sprintf("SERPAPI_KEY_%d", i)))
	}

	return keys
}

// Search runs the query with cache + key rotation + DuckDuckGo fallback.
func (e *Engine) Search(query string, maxResults int) ([]Result, error) {
	// ── Cache check ──────────────────────────────────────────────────────────
	cacheKey := cacheHash(query, maxResults)
	e.cacheMu.RLock()
	if entry, ok := e.cache[cacheKey]; ok && time.Since(entry.fetchedAt) < cacheTTL {
		e.cacheMu.RUnlock()
		fmt.Printf("  \033[90m↳ Cache hit for %q\033[0m\n", query)
		return entry.results, nil
	}
	e.cacheMu.RUnlock()

	// ── Try SerpAPI keys in rotation ─────────────────────────────────────────
	if len(e.serpKeys) > 0 {
		results, err := e.serpWithRotation(query, maxResults)
		if err == nil {
			e.cacheStore(cacheKey, results)
			return results, nil
		}
		fmt.Printf("  \033[90m[All SerpAPI keys failed: %v — falling back to DuckDuckGo]\033[0m\n", err)
	}

	// ── DuckDuckGo fallback ───────────────────────────────────────────────────
	results, err := e.duckSearch(query, maxResults)
	if err != nil {
		return nil, fmt.Errorf("all search providers failed: %w", err)
	}
	e.cacheStore(cacheKey, results)
	return results, nil
}

// Stats returns usage info for all keys.
func (e *Engine) Stats() {
	e.keyMu.Lock()
	defer e.keyMu.Unlock()

	fmt.Println("\n  \033[1;34mSearch Key Usage\033[0m")
	if len(e.serpKeys) == 0 {
		fmt.Println("  No SerpAPI keys configured.")
	}
	for i, k := range e.serpKeys {
		masked := maskKey(k)
		count := e.usageCount[k]
		remaining := 100 - count
		bar := progressBar(count, 100, 20)
		fmt.Printf("  Key %d (%s): %s %d/100 used, ~%d remaining\n",
			i+1, masked, bar, count, remaining)
	}
	fmt.Println()

	e.cacheMu.RLock()
	fmt.Printf("  Cache: %d entries (30 min TTL)\n\n", len(e.cache))
	e.cacheMu.RUnlock()
}

// ─── SerpAPI with key rotation ────────────────────────────────────────────────

type serpResponse struct {
	OrganicResults []struct {
		Title   string `json:"title"`
		Link    string `json:"link"`
		Snippet string `json:"snippet"`
	} `json:"organic_results"`
	Error string `json:"error"`
}

func (e *Engine) serpWithRotation(query string, maxResults int) ([]Result, error) {
	e.keyMu.Lock()
	startIdx := e.keyIndex
	e.keyMu.Unlock()

	// Try each key, starting from current index
	for i := 0; i < len(e.serpKeys); i++ {
		e.keyMu.Lock()
		idx := (startIdx + i) % len(e.serpKeys)
		key := e.serpKeys[idx]
		e.keyMu.Unlock()

		results, err := e.serpSearch(key, query, maxResults)
		if err == nil {
			// Success — record usage, advance index for next call
			e.keyMu.Lock()
			e.usageCount[key]++
			e.keyIndex = (idx + 1) % len(e.serpKeys) // round-robin
			e.keyMu.Unlock()
			return results, nil
		}

		// Key exhausted or error — try next
		fmt.Printf("  \033[90m[Key %d failed: %v — trying next key]\033[0m\n", idx+1, err)
	}

	return nil, fmt.Errorf("all %d SerpAPI keys exhausted or failed", len(e.serpKeys))
}

func (e *Engine) serpSearch(apiKey, query string, maxResults int) ([]Result, error) {
	params := url.Values{}
	params.Set("q", query)
	params.Set("api_key", apiKey)
	params.Set("engine", "google")
	params.Set("num", fmt.Sprintf("%d", maxResults))
	params.Set("hl", "en")

	resp, err := e.client.Get("https://serpapi.com/search?" + params.Encode())
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}

	var sr serpResponse
	if err := json.Unmarshal(body, &sr); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	if sr.Error != "" {
		return nil, fmt.Errorf("%s", sr.Error)
	}

	results := make([]Result, 0, len(sr.OrganicResults))
	for i, r := range sr.OrganicResults {
		if i >= maxResults {
			break
		}
		results = append(results, Result{
			Title:   r.Title,
			URL:     r.Link,
			Snippet: r.Snippet,
			Source:  "SerpAPI",
		})
	}
	return results, nil
}

// ─── DuckDuckGo ───────────────────────────────────────────────────────────────

type ddgResponse struct {
	RelatedTopics []struct {
		Text     string `json:"Text"`
		FirstURL string `json:"FirstURL"`
	} `json:"RelatedTopics"`
	AbstractText   string `json:"AbstractText"`
	AbstractURL    string `json:"AbstractURL"`
	AbstractSource string `json:"AbstractSource"`
}

func (e *Engine) duckSearch(query string, maxResults int) ([]Result, error) {
	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")
	params.Set("no_html", "1")
	params.Set("skip_disambig", "1")

	resp, err := e.client.Get("https://api.duckduckgo.com/?" + params.Encode())
	if err != nil {
		return nil, fmt.Errorf("duckduckgo request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("duckduckgo read: %w", err)
	}

	var dr ddgResponse
	if err := json.Unmarshal(body, &dr); err != nil {
		return nil, fmt.Errorf("duckduckgo parse: %w", err)
	}

	var results []Result

	if dr.AbstractText != "" && dr.AbstractURL != "" {
		results = append(results, Result{
			Title:   dr.AbstractSource,
			URL:     dr.AbstractURL,
			Snippet: dr.AbstractText,
			Source:  "DuckDuckGo",
		})
	}

	for _, t := range dr.RelatedTopics {
		if len(results) >= maxResults {
			break
		}
		if t.Text == "" || t.FirstURL == "" {
			continue
		}
		snippet := t.Text
		if len(snippet) > 200 {
			snippet = snippet[:200] + "..."
		}
		results = append(results, Result{
			Title:   extractTitle(t.FirstURL),
			URL:     t.FirstURL,
			Snippet: snippet,
			Source:  "DuckDuckGo",
		})
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("no results from DuckDuckGo for %q", query)
	}
	return results, nil
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func cacheHash(query string, maxResults int) string {
	h := md5.Sum([]byte(fmt.Sprintf("%s:%d", strings.ToLower(query), maxResults)))
	return fmt.Sprintf("%x", h)
}

func (e *Engine) cacheStore(key string, results []Result) {
	e.cacheMu.Lock()
	e.cache[key] = cacheEntry{results: results, fetchedAt: time.Now()}
	e.cacheMu.Unlock()
}

func maskKey(key string) string {
	if len(key) < 8 {
		return "****"
	}
	return key[:4] + "..." + key[len(key)-4:]
}

func progressBar(used, total, width int) string {
	filled := (used * width) / total
	if filled > width {
		filled = width
	}
	bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
	color := "\033[32m" // green
	if used > 70 {
		color = "\033[31m" // red
	} else if used > 40 {
		color = "\033[33m" // yellow
	}
	return color + bar + "\033[0m"
}

func extractTitle(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		last = strings.ReplaceAll(last, "_", " ")
		last = strings.ReplaceAll(last, "-", " ")
		return last
	}
	return u.Host
}
