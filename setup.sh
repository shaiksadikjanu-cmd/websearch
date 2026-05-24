#!/bin/bash
# websearch setup script
# Run this once inside the websearch/ folder

set -e

echo ""
echo "  ⌕  Building websearch..."
echo ""

# Install dependencies
echo "  → Installing dependencies..."
go get github.com/PuerkitoBio/goquery@v1.9.2
go get github.com/charmbracelet/bubbles@v0.18.0
go get github.com/charmbracelet/bubbletea@v0.26.4
go get github.com/charmbracelet/lipgloss@v0.11.0
go get github.com/spf13/cobra@v1.8.1
go mod tidy

echo "  → Building binary..."
go build -o websearch ./cmd/websearch

echo ""
echo "  ✓ Built successfully!"
echo ""
echo "  Usage:"
echo "    ./websearch \"your query\"              # CLI search"
echo "    ./websearch -i                         # interactive TUI"
echo "    ./websearch fetch https://example.com  # fetch a URL"
echo "    ./websearch \"query\" --open             # search + read top result"
echo ""
echo "  Set your SerpAPI key (optional, 100 free/day):"
echo "    export SERPAPI_KEY=your_key_here"
echo "    ./websearch \"query\""
echo ""
echo "  Without a key, DuckDuckGo is used automatically — no signup needed."
echo ""

# Optional: install globally
read -p "  Install globally to /usr/local/bin? [y/N] " yn
case $yn in
    [Yy]* ) sudo mv websearch /usr/local/bin/ && echo "  ✓ Installed! Run: websearch" ;;
    * ) echo "  Run with: ./websearch" ;;
esac
