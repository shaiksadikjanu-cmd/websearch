// Package ai provides a multi-key rotating AI client.
// Supports multiple Groq keys and multiple Gemini keys with automatic
// failover. Drop this package into any future project — zero changes needed.
//
// Environment variables it reads automatically:
//
//	GROQ_API_KEY          — primary Groq key
//	GROQ_API_KEY_1 .. _9  — additional Groq keys
//	GEMINI_API_KEY         — primary Gemini key
//	GEMINI_API_KEY_1 .. _9 — additional Gemini keys
package ai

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

// ─── Types ────────────────────────────────────────────────────────────────────

// Request is a model-agnostic completion request.
type Request struct {
	Prompt      string
	System      string  // optional system prompt
	MaxTokens   int     // default 1024
	Temperature float64 // default 0.3
}

// Response is a model-agnostic completion response.
type Response struct {
	Text  string
	Model string // e.g. "Groq/llama-3.3-70b-versatile" or "Gemini/gemini-2.0-flash"
	Key   string // masked key that produced this response
}

// keyState tracks usage of a single API key.
type keyState struct {
	key       string
	callCount int
	lastError error
	lastUsed  time.Time
}

// pool manages a set of API keys with round-robin rotation.
type pool struct {
	mu     sync.Mutex
	keys   []*keyState
	index  int
	name   string // "Groq" or "Gemini"
}

// Client is the multi-key AI client.
type Client struct {
	groq   *pool
	gemini *pool
	http   *http.Client
}

// ─── Constructor ──────────────────────────────────────────────────────────────

// New creates a Client, loading all keys from environment automatically.
func New() *Client {
	c := &Client{
		groq:   newPool("Groq", loadKeys("GROQ_API_KEY")),
		gemini: newPool("Gemini", loadKeys("GEMINI_API_KEY")),
		http:   &http.Client{Timeout: 30 * time.Second},
	}
	c.printLoadedKeys()
	return c
}

// NewWithKeys creates a Client with explicitly provided keys.
// Useful for testing or when you don't want env vars.
func NewWithKeys(groqKeys, geminiKeys []string) *Client {
	return &Client{
		groq:   newPool("Groq", groqKeys),
		gemini: newPool("Gemini", geminiKeys),
		http:   &http.Client{Timeout: 30 * time.Second},
	}
}

// ─── Public API ───────────────────────────────────────────────────────────────

// Complete sends a prompt and returns a response.
// Tries all Groq keys first, then all Gemini keys.
func (c *Client) Complete(req Request) (*Response, error) {
	if req.MaxTokens == 0 {
		req.MaxTokens = 1024
	}
	if req.Temperature == 0 {
		req.Temperature = 0.3
	}

	// Try Groq pool
	if c.groq.size() > 0 {
		resp, err := c.tryPool(c.groq, req, c.callGroq)
		if err == nil {
			return resp, nil
		}
		fmt.Printf("  \033[90m[Groq pool exhausted: %v — trying Gemini]\033[0m\n", err)
	}

	// Try Gemini pool
	if c.gemini.size() > 0 {
		resp, err := c.tryPool(c.gemini, req, c.callGemini)
		if err == nil {
			return resp, nil
		}
		return nil, fmt.Errorf("all AI providers failed — Gemini: %w", err)
	}

	return nil, fmt.Errorf("no AI keys configured — set GROQ_API_KEY or GEMINI_API_KEY")
}

// Stats prints usage info for all pools and keys.
func (c *Client) Stats() {
	fmt.Println()
	fmt.Println("  \033[1;34mAI Key Usage\033[0m")
	fmt.Println()
	printPoolStats(c.groq)
	printPoolStats(c.gemini)
}

// ─── Pool logic ───────────────────────────────────────────────────────────────

func newPool(name string, keys []string) *pool {
	states := make([]*keyState, len(keys))
	for i, k := range keys {
		states[i] = &keyState{key: k}
	}
	return &pool{name: name, keys: states}
}

func (p *pool) size() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.keys)
}

// next returns the next key in round-robin order.
func (p *pool) next() (*keyState, int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.keys) == 0 {
		return nil, 0, false
	}
	idx := p.index
	p.index = (p.index + 1) % len(p.keys)
	return p.keys[idx], idx, true
}

func (p *pool) recordSuccess(ks *keyState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ks.callCount++
	ks.lastUsed = time.Now()
	ks.lastError = nil
}

func (p *pool) recordFailure(ks *keyState, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ks.lastError = err
}

// tryPool attempts a call against every key in the pool.
type callFn func(key string, req Request) (string, string, error)

func (c *Client) tryPool(p *pool, req Request, fn callFn) (*Response, error) {
	tried := 0
	start := p.index

	for tried < p.size() {
		ks, idx, ok := p.next()
		if !ok {
			break
		}
		tried++

		text, model, err := fn(ks.key, req)
		if err == nil {
			p.recordSuccess(ks)
			return &Response{
				Text:  text,
				Model: fmt.Sprintf("%s/%s", p.name, model),
				Key:   maskKey(ks.key),
			}, nil
		}

		p.recordFailure(ks, err)
		fmt.Printf("  \033[90m[%s key %d failed: %v — trying next]\033[0m\n",
			p.name, idx+1, err)

		// If we've looped all the way around, stop
		if p.index == start {
			break
		}
	}

	return nil, fmt.Errorf("all %d %s keys failed", p.size(), p.name)
}

// ─── Groq call ────────────────────────────────────────────────────────────────

func (c *Client) callGroq(key string, req Request) (string, string, error) {
	messages := []map[string]string{}
	if req.System != "" {
		messages = append(messages, map[string]string{"role": "system", "content": req.System})
	}
	messages = append(messages, map[string]string{"role": "user", "content": req.Prompt})

	body := map[string]any{
		"model":       "llama-3.3-70b-versatile",
		"messages":    messages,
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
	}

	data, _ := json.Marshal(body)
	httpReq, _ := http.NewRequest("POST",
		"https://api.groq.com/openai/v1/chat/completions",
		bytes.NewReader(data))
	httpReq.Header.Set("Authorization", "Bearer "+key)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	var gr struct {
		Choices []struct {
			Message struct{ Content string } `json:"message"`
		} `json:"choices"`
		Error *struct{ Message string } `json:"error"`
	}
	if err := json.Unmarshal(raw, &gr); err != nil {
		return "", "", err
	}
	if gr.Error != nil {
		return "", "", fmt.Errorf(gr.Error.Message)
	}
	if len(gr.Choices) == 0 {
		return "", "", fmt.Errorf("empty response")
	}
	return strings.TrimSpace(gr.Choices[0].Message.Content), "llama-3.3-70b-versatile", nil
}

// ─── Gemini call ──────────────────────────────────────────────────────────────

func (c *Client) callGemini(key string, req Request) (string, string, error) {
	// Gemini doesn't have a separate system role in this API version
	// — prepend system prompt to user message if present
	prompt := req.Prompt
	if req.System != "" {
		prompt = req.System + "\n\n" + prompt
	}

	body := map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]string{{"text": prompt}}},
		},
		"generationConfig": map[string]any{
			"temperature":     req.Temperature,
			"maxOutputTokens": req.MaxTokens,
		},
	}

	data, _ := json.Marshal(body)
	url := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/gemini-2.0-flash:generateContent?key=%s",
		key,
	)
	httpReq, _ := http.NewRequest("POST", url, bytes.NewReader(data))
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	var gr struct {
		Candidates []struct {
			Content struct {
				Parts []struct{ Text string } `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Error *struct{ Message string } `json:"error"`
	}
	if err := json.Unmarshal(raw, &gr); err != nil {
		return "", "", err
	}
	if gr.Error != nil {
		return "", "", fmt.Errorf(gr.Error.Message)
	}
	if len(gr.Candidates) == 0 || len(gr.Candidates[0].Content.Parts) == 0 {
		return "", "", fmt.Errorf("empty response")
	}
	return strings.TrimSpace(gr.Candidates[0].Content.Parts[0].Text), "gemini-2.0-flash", nil
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

// loadKeys reads PROVIDER_API_KEY and PROVIDER_API_KEY_1 .. _9 from env.
func loadKeys(base string) []string {
	seen := map[string]bool{}
	var keys []string

	add := func(k string) {
		k = strings.TrimSpace(k)
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}

	add(os.Getenv(base))
	for i := 1; i <= 9; i++ {
		add(os.Getenv(fmt.Sprintf("%s_%d", base, i)))
	}
	return keys
}

func maskKey(key string) string {
	if len(key) < 8 {
		return "****"
	}
	return key[:4] + "..." + key[len(key)-4:]
}

func (c *Client) printLoadedKeys() {
	groqN := c.groq.size()
	geminiN := c.gemini.size()
	fmt.Printf("  \033[90m⚙  AI: %d Groq key(s), %d Gemini key(s) loaded\033[0m\n",
		groqN, geminiN)
}

func printPoolStats(p *pool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	fmt.Printf("  \033[1;33m%s (%d keys)\033[0m\n", p.name, len(p.keys))
	if len(p.keys) == 0 {
		fmt.Printf("  No %s keys configured.\n", p.name)
		fmt.Printf("  Set %s_API_KEY, %s_API_KEY_1 .. %s_API_KEY_9\n\n",
			strings.ToUpper(p.name),
			strings.ToUpper(p.name),
			strings.ToUpper(p.name))
		return
	}

	for i, ks := range p.keys {
		status := "\033[32m✓ ok\033[0m"
		if ks.lastError != nil {
			status = fmt.Sprintf("\033[31m✗ %v\033[0m", ks.lastError)
		}
		lastUsed := "never"
		if !ks.lastUsed.IsZero() {
			lastUsed = ks.lastUsed.Format("15:04:05")
		}
		fmt.Printf("  Key %d (%s): %d calls, last used %s — %s\n",
			i+1, maskKey(ks.key), ks.callCount, lastUsed, status)
	}
	fmt.Println()
}
