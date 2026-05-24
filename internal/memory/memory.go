// Package memory manages conversation history — in-session and persistent.
package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Role constants match the LLM API role field.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleSystem    = "system"
)

// Message is a single turn in the conversation.
type Message struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
	Sources   []string  `json:"sources,omitempty"`
}

// Session holds the full conversation for the current run.
type Session struct {
	ID       string    `json:"id"`
	Created  time.Time `json:"created"`
	Messages []Message `json:"messages"`
	path     string    // file path for persistence
}

// New creates or loads a session from ~/.websearch/history.json.
func New() (*Session, error) {
	dir, err := sessionDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "history.json")

	// Try to load existing session
	if data, err := os.ReadFile(path); err == nil {
		var s Session
		if json.Unmarshal(data, &s) == nil {
			s.path = path
			fmt.Printf("  \033[90m↑ Loaded %d messages from previous session\033[0m\n\n",
				len(s.Messages))
			return &s, nil
		}
	}

	// Create fresh session
	s := &Session{
		ID:      fmt.Sprintf("%d", time.Now().Unix()),
		Created: time.Now(),
		path:    path,
	}
	return s, nil
}

// Add appends a message and saves to disk.
func (s *Session) Add(role, content string, sources ...string) {
	s.Messages = append(s.Messages, Message{
		Role:      role,
		Content:   content,
		Timestamp: time.Now(),
		Sources:   sources,
	})
	_ = s.save()
}

// Last returns the last N messages for context window management.
// Always keeps the system message if present.
func (s *Session) Last(n int) []Message {
	msgs := s.Messages
	if len(msgs) <= n {
		return msgs
	}
	// Keep system message + last n-1
	if len(msgs) > 0 && msgs[0].Role == RoleSystem {
		return append(msgs[:1], msgs[len(msgs)-n+1:]...)
	}
	return msgs[len(msgs)-n:]
}

// Clear wipes the session history.
func (s *Session) Clear() {
	s.Messages = nil
	_ = s.save()
	fmt.Println("  \033[90mHistory cleared.\033[0m")
}

// PrintHistory shows recent conversation turns.
func (s *Session) PrintHistory(n int) {
	msgs := s.Messages
	if len(msgs) == 0 {
		fmt.Println("  \033[90mNo history yet.\033[0m")
		return
	}
	if len(msgs) > n {
		msgs = msgs[len(msgs)-n:]
		fmt.Printf("  \033[90m(showing last %d messages)\033[0m\n\n", n)
	}
	for _, m := range msgs {
		switch m.Role {
		case RoleUser:
			fmt.Printf("  \033[1;34mYou:\033[0m %s\n\n", m.Content)
		case RoleAssistant:
			fmt.Printf("  \033[1;32mAI:\033[0m %s\n\n", m.Content)
		}
	}
}

func (s *Session) save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0600)
}

func sessionDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".websearch")
	return dir, os.MkdirAll(dir, 0700)
}
