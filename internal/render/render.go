// Package render formats AI answers for terminal or pipe output.
package render

import (
	"fmt"
	"os"
	"strings"
)

// IsTerminal returns true if stdout is a real terminal (not piped).
func IsTerminal() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// Answer prints a synthesized AI answer with proper formatting.
func Answer(text, model string, sources []string) {
	if IsTerminal() {
		printTerminal(text, model, sources)
	} else {
		printMarkdown(text, model, sources)
	}
}

// printTerminal renders clean colored output for interactive use.
func printTerminal(text, model string, sources []string) {
	fmt.Println()
	fmt.Println("  \033[1;34m━━━ Answer ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")
	fmt.Println()

	// Render markdown-ish formatting in terminal
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "### "):
			fmt.Printf("  \033[1;33m%s\033[0m\n", strings.TrimPrefix(trimmed, "### "))
		case strings.HasPrefix(trimmed, "## "):
			fmt.Printf("\n  \033[1;36m%s\033[0m\n", strings.TrimPrefix(trimmed, "## "))
		case strings.HasPrefix(trimmed, "# "):
			fmt.Printf("\n  \033[1;35m%s\033[0m\n", strings.TrimPrefix(trimmed, "# "))
		case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* "):
			content := strings.TrimPrefix(strings.TrimPrefix(trimmed, "- "), "* ")
			fmt.Printf("  \033[90m•\033[0m %s\n", content)
		case strings.HasPrefix(trimmed, "**") && strings.HasSuffix(trimmed, "**"):
			bold := strings.Trim(trimmed, "**")
			fmt.Printf("  \033[1m%s\033[0m\n", bold)
		case trimmed == "":
			fmt.Println()
		default:
			// Inline bold: **word** → bold
			formatted := renderInlineBold(line)
			fmt.Printf("  %s\n", formatted)
		}
	}

	fmt.Println()

	// Sources
	if len(sources) > 0 {
		fmt.Println("  \033[90mSources:\033[0m")
		for i, s := range sources {
			fmt.Printf("  \033[90m[%d] %s\033[0m\n", i+1, s)
		}
		fmt.Println()
	}

	fmt.Printf("  \033[90mModel: %s\033[0m\n", model)
	fmt.Println("  \033[1;34m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")
	fmt.Println()
}

// printMarkdown outputs raw markdown for piped use (e.g. websearch ... > output.md).
func printMarkdown(text, model string, sources []string) {
	fmt.Println(text)
	fmt.Println()
	if len(sources) > 0 {
		fmt.Println("## Sources")
		for i, s := range sources {
			fmt.Printf("%d. %s\n", i+1, s)
		}
		fmt.Println()
	}
	fmt.Printf("*Model: %s*\n", model)
}

// renderInlineBold handles **bold** markers inside a line.
func renderInlineBold(s string) string {
	var result strings.Builder
	parts := strings.Split(s, "**")
	for i, part := range parts {
		if i%2 == 1 {
			result.WriteString("\033[1m" + part + "\033[0m")
		} else {
			result.WriteString(part)
		}
	}
	return result.String()
}

// Searching shows a status line while fetching.
func Searching(query string) {
	fmt.Printf("\n  \033[90m⌕  Searching: %q\033[0m\n\n", query)
}

// Fetching shows which URL is being read.
func Fetching(n int, url string) {
	fmt.Printf("  \033[90m→ Reading [%d] %s\033[0m\n", n, url)
}

// Thinking shows the synthesis step.
func Thinking() {
	fmt.Println("\n  \033[90m⟳  Synthesizing answer...\033[0m\n")
}

// Error prints a formatted error.
func Error(msg string) {
	fmt.Printf("  \033[31m✗ %s\033[0m\n", msg)
}

// Info prints a dim info line.
func Info(msg string) {
	fmt.Printf("  \033[90m%s\033[0m\n", msg)
}

// Results prints the search result list cleanly.
func Results(results []struct {
	Title   string
	URL     string
	Snippet string
	Source  string
}) {
	for i, r := range results {
		fmt.Printf("  \033[1;34m%d. %s\033[0m\n", i+1, r.Title)
		fmt.Printf("     \033[32m%s\033[0m\n", r.URL)
		fmt.Printf("     \033[37m%s\033[0m\n", r.Snippet)
		fmt.Printf("     \033[90mvia %s\033[0m\n\n", r.Source)
	}
}
