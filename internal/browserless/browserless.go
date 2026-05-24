// Package browserless fetches fully JS-rendered pages via browserless.io API.
// Falls back to normal fetch if no key is configured or credits exhausted.
package browserless

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Client manages browserless.io API keys with rotation.
type Client struct {
	keys   []string
	index  int
	mu     sync.Mutex
	usage  map[string]int
	http   *http.Client
}

// New creates a Client loading all BROWSERLESS_KEY, BROWSERLESS_KEY_1.._9 from env.
func New() *Client {
	keys := loadKeys()
	c := &Client{
		usage: make(map[string]int),
		http:  &http.Client{Timeout: 30 * time.Second},
		keys:  keys,
	}
	if len(keys) > 0 {
		fmt.Printf("  \033[90m⚙  Browserless: %d key(s) loaded\033[0m\n", len(keys))
	}
	return c
}

// Available returns true if at least one key is configured.
func (c *Client) Available() bool {
	return len(c.keys) > 0
}

// Fetch fetches a fully JS-rendered page using browserless.io.
// Returns raw HTML ready for extraction.
func (c *Client) Fetch(url string) (string, error) {
	if len(c.keys) == 0 {
		return "", fmt.Errorf("no BROWSERLESS_KEY configured")
	}

	// Try each key in rotation
	c.mu.Lock()
	start := c.index
	c.mu.Unlock()

	for i := 0; i < len(c.keys); i++ {
		c.mu.Lock()
		idx := (start + i) % len(c.keys)
		key := c.keys[idx]
		c.mu.Unlock()

		html, err := c.fetchWithKey(key, url)
		if err == nil {
			c.mu.Lock()
			c.usage[key]++
			c.index = (idx + 1) % len(c.keys)
			c.mu.Unlock()
			return html, nil
		}

		fmt.Printf("  \033[90m[Browserless key %d failed: %v — trying next]\033[0m\n", idx+1, err)
	}

	return "", fmt.Errorf("all browserless keys failed")
}

// IsJSRendered detects if a page needs browserless by checking content length.
// Returns true if normal fetch returned too little content.
func IsJSRendered(html string) bool {
	// Strip tags and check meaningful text length
	stripped := strings.TrimSpace(html)
	// Less than 1000 chars of actual content = probably JS rendered
	textLen := len(stripped) - strings.Count(stripped, "<")
	return textLen < 1000
}

// Stats prints usage per key.
func (c *Client) Stats() {
	c.mu.Lock()
	defer c.mu.Unlock()
	fmt.Println("\n  \033[1;34mBrowserless Usage\033[0m")
	if len(c.keys) == 0 {
		fmt.Println("  No keys configured. Set BROWSERLESS_KEY.")
		return
	}
	for i, k := range c.keys {
		used := c.usage[k]
		remaining := 1000 - used
		bar := progressBar(used, 1000, 20)
		fmt.Printf("  Key %d (%s): %s %d/1000 used, ~%d remaining\n",
			i+1, maskKey(k), bar, used, remaining)
	}
	fmt.Println()
}

// ─── Internal ─────────────────────────────────────────────────────────────────

func (c *Client) fetchWithKey(key, url string) (string, error) {
	body := map[string]any{
		"url": url,
		"gotoOptions": map[string]any{
			"waitUntil": "networkidle2", // wait for all network requests to finish
			"timeout":   25000,
		},
	}

	data, _ := json.Marshal(body)
	endpoint := fmt.Sprintf("https://chrome.browserless.io/content?token=%s", key)

	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 429 {
		return "", fmt.Errorf("rate limited / credits exhausted")
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read failed: %w", err)
	}

	return string(raw), nil
}

func loadKeys() []string {
	seen := map[string]bool{}
	var keys []string
	add := func(k string) {
		k = strings.TrimSpace(k)
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	add(os.Getenv("BROWSERLESS_KEY"))
	for i := 1; i <= 9; i++ {
		add(os.Getenv(fmt.Sprintf("BROWSERLESS_KEY_%d", i)))
	}
	return keys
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
	color := "\033[32m"
	if used > 700 {
		color = "\033[31m"
	} else if used > 400 {
		color = "\033[33m"
	}
	return color + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "\033[0m"
}
