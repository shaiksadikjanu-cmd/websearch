// Package tui provides the interactive terminal UI for websearch.
package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/shaiksadikjanu-cmd/websearch/internal/extract"
	"github.com/shaiksadikjanu-cmd/websearch/internal/fetch"
	"github.com/shaiksadikjanu-cmd/websearch/internal/search"
)

// ─── Colors / Styles ─────────────────────────────────────────────────────────

var (
	bg       = lipgloss.Color("#0d1117")
	surface  = lipgloss.Color("#161b22")
	surface2 = lipgloss.Color("#21262d")
	border   = lipgloss.Color("#30363d")
	accent   = lipgloss.Color("#58a6ff")
	green    = lipgloss.Color("#3fb950")
	yellow   = lipgloss.Color("#d29922")
	muted    = lipgloss.Color("#8b949e")
	text     = lipgloss.Color("#e6edf3")
	text2    = lipgloss.Color("#c9d1d9")

	topbarStyle = lipgloss.NewStyle().
			Background(surface).
			Foreground(text).
			Padding(0, 2).
			Bold(true)

	inputBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(0, 1).
			Foreground(text)

	resultStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Padding(0, 1).
			MarginBottom(1)

	selectedResultStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(accent).
				Padding(0, 1).
				MarginBottom(1)

	titleStyle = lipgloss.NewStyle().
			Foreground(accent).
			Bold(true)

	urlStyle = lipgloss.NewStyle().
			Foreground(green)

	snippetStyle = lipgloss.NewStyle().
			Foreground(text2)

	sourceStyle = lipgloss.NewStyle().
			Foreground(muted).
			Italic(true)

	statusStyle = lipgloss.NewStyle().
			Foreground(muted).
			Padding(0, 2)

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#f85149")).
			Bold(true)

	pageStyle = lipgloss.NewStyle().
			Foreground(text2).
			Padding(0, 2)

	keybindStyle = lipgloss.NewStyle().
			Foreground(muted).
			Padding(0, 2)
)

// ─── State ────────────────────────────────────────────────────────────────────

type state int

const (
	stateInput   state = iota // typing a query
	stateLoading              // searching
	stateResults              // showing results list
	stateFetching             // fetching a URL
	statePage                 // showing full page content
)

// ─── Messages ─────────────────────────────────────────────────────────────────

type searchDoneMsg struct {
	results []search.Result
	err     error
}

type fetchDoneMsg struct {
	content *extract.PageContent
	err     error
}

// ─── Model ────────────────────────────────────────────────────────────────────

type Model struct {
	engine    *search.Engine
	fetcher   *fetch.Fetcher
	input     textinput.Model
	spinner   spinner.Model
	viewport  viewport.Model
	state     state
	results   []search.Result
	selected  int
	pageTitle string
	status    string
	err       string
	width     int
	height    int
	ready     bool
}

// New creates a new TUI model.
func New(engine *search.Engine, fetcher *fetch.Fetcher) Model {
	ti := textinput.New()
	ti.Placeholder = "Type a search query and press Enter..."
	ti.Focus()
	ti.CharLimit = 200
	ti.Width = 60
	ti.TextStyle = lipgloss.NewStyle().Foreground(text)
	ti.PlaceholderStyle = lipgloss.NewStyle().Foreground(muted)
	ti.PromptStyle = lipgloss.NewStyle().Foreground(accent)
	ti.Prompt = "⌕  "

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(accent)

	return Model{
		engine:  engine,
		fetcher: fetcher,
		input:   ti,
		spinner: sp,
		state:   stateInput,
		status:  "Ready — enter a query to search the web",
	}
}

// ─── Init ─────────────────────────────────────────────────────────────────────

func (m Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.spinner.Tick)
}

// ─── Update ───────────────────────────────────────────────────────────────────

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = m.width - 10
		headerH := 6
		footerH := 3
		vph := m.height - headerH - footerH
		if vph < 1 {
			vph = 1
		}
		if !m.ready {
			m.viewport = viewport.New(m.width-4, vph)
			m.ready = true
		} else {
			m.viewport.Width = m.width - 4
			m.viewport.Height = vph
		}

	case tea.KeyMsg:
		switch m.state {
		case stateInput:
			switch msg.String() {
			case "ctrl+c", "esc":
				return m, tea.Quit
			case "enter":
				q := strings.TrimSpace(m.input.Value())
				if q == "" {
					return m, nil
				}
				m.state = stateLoading
				m.status = fmt.Sprintf("Searching for %q...", q)
				m.err = ""
				return m, tea.Batch(m.spinner.Tick, doSearch(m.engine, q))
			}

		case stateResults:
			switch msg.String() {
			case "ctrl+c", "q":
				return m, tea.Quit
			case "esc", "/":
				m.state = stateInput
				m.input.SetValue("")
				m.input.Focus()
				m.results = nil
				m.selected = 0
			case "up", "k":
				if m.selected > 0 {
					m.selected--
				}
			case "down", "j":
				if m.selected < len(m.results)-1 {
					m.selected++
				}
			case "enter", "o":
				if len(m.results) > 0 {
					m.state = stateFetching
					m.pageTitle = m.results[m.selected].Title
					m.status = fmt.Sprintf("Fetching: %s", m.results[m.selected].URL)
					return m, tea.Batch(m.spinner.Tick, doFetch(m.fetcher, m.results[m.selected].URL))
				}
			}

		case statePage:
			switch msg.String() {
			case "ctrl+c", "q":
				return m, tea.Quit
			case "esc", "b":
				m.state = stateResults
			case "up", "k":
				m.viewport.LineUp(3)
			case "down", "j":
				m.viewport.LineDown(3)
			case "pgup":
				m.viewport.HalfViewUp()
			case "pgdn", " ":
				m.viewport.HalfViewDown()
			}
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)

	case searchDoneMsg:
		if msg.err != nil {
			m.state = stateInput
			m.err = fmt.Sprintf("Search failed: %v", msg.err)
			m.status = "Press Enter to try again"
		} else {
			m.state = stateResults
			m.results = msg.results
			m.selected = 0
			m.status = fmt.Sprintf("%d results — ↑↓ navigate, Enter to open, / new search", len(msg.results))
		}

	case fetchDoneMsg:
		if msg.err != nil {
			m.state = stateResults
			m.err = fmt.Sprintf("Fetch failed: %v", msg.err)
		} else {
			m.state = statePage
			m.err = ""
			content := renderPage(msg.content)
			m.viewport.SetContent(content)
			m.viewport.GotoTop()
			m.status = fmt.Sprintf("Reading: %s — ↑↓/j/k scroll, b back, q quit", msg.content.Title)
		}

	}

	// Update sub-components
	if m.state == stateInput {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		cmds = append(cmds, cmd)
	}
	if m.state == statePage {
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

// ─── View ─────────────────────────────────────────────────────────────────────

func (m Model) View() string {
	if !m.ready {
		return "Initializing..."
	}

	var sections []string

	// Topbar
	topbar := topbarStyle.Width(m.width).Render(
		"  ⌕  WebSearch  " +
			sourceStyle.Render("SerpAPI + DuckDuckGo fallback") +
			strings.Repeat(" ", max(0, m.width-50)) +
			sourceStyle.Render(time.Now().Format("15:04:05")),
	)
	sections = append(sections, topbar)

	// Error banner
	if m.err != "" {
		sections = append(sections, errorStyle.Render("  ✗ "+m.err))
	}

	switch m.state {

	case stateInput:
		sections = append(sections,
			"",
			inputBoxStyle.Width(m.width-4).Render(m.input.View()),
			"",
			statusStyle.Render(m.status),
			keybindStyle.Render("Enter → search   Esc → quit"),
		)

	case stateLoading, stateFetching:
		sections = append(sections,
			"",
			statusStyle.Render(m.spinner.View()+"  "+m.status),
		)

	case stateResults:
		sections = append(sections, "")
		for i, r := range m.results {
			style := resultStyle
			if i == m.selected {
				style = selectedResultStyle
			}
			num := sourceStyle.Render(fmt.Sprintf("%d. ", i+1))
			title := titleStyle.Render(r.Title)
			url := urlStyle.Render(r.URL)
			snippet := snippetStyle.Render(wrapText(r.Snippet, m.width-8))
			src := sourceStyle.Render("via " + r.Source)

			card := fmt.Sprintf("%s%s\n%s\n%s\n%s", num, title, url, snippet, src)
			sections = append(sections, style.Width(m.width-4).Render(card))
		}
		sections = append(sections, keybindStyle.Render(m.status))

	case statePage:
		sections = append(sections,
			pageStyle.Width(m.width).Render(titleStyle.Render("  "+m.pageTitle)),
			lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(border).
				Width(m.width-2).
				Render(m.viewport.View()),
			keybindStyle.Render(m.status),
		)
	}

	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

// ─── Async Commands ───────────────────────────────────────────────────────────

func doSearch(engine *search.Engine, query string) tea.Cmd {
	return func() tea.Msg {
		results, err := engine.Search(query, 8)
		return searchDoneMsg{results: results, err: err}
	}
}

func doFetch(fetcher *fetch.Fetcher, url string) tea.Cmd {
	return func() tea.Msg {
		html, err := fetcher.Fetch(url)
		if err != nil {
			return fetchDoneMsg{err: err}
		}
		content, err := extract.Extract(html, url)
		return fetchDoneMsg{content: content, err: err}
	}
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func renderPage(pc *extract.PageContent) string {
	var sb strings.Builder
	if pc.Title != "" {
		sb.WriteString(titleStyle.Render("# "+pc.Title) + "\n")
	}
	if pc.URL != "" {
		sb.WriteString(urlStyle.Render(pc.URL) + "\n\n")
	}
	if pc.Description != "" {
		sb.WriteString(snippetStyle.Render("> "+pc.Description) + "\n\n")
	}
	sb.WriteString(lipgloss.NewStyle().Foreground(text2).Render(pc.Body))
	return sb.String()
}

func wrapText(s string, width int) string {
	if width <= 0 {
		return s
	}
	words := strings.Fields(s)
	var lines []string
	var line strings.Builder
	for _, w := range words {
		if line.Len()+len(w)+1 > width {
			lines = append(lines, line.String())
			line.Reset()
		}
		if line.Len() > 0 {
			line.WriteByte(' ')
		}
		line.WriteString(w)
	}
	if line.Len() > 0 {
		lines = append(lines, line.String())
	}
	return strings.Join(lines, "\n")
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ─── Run ──────────────────────────────────────────────────────────────────────

// Run starts the interactive TUI.
func Run(engine *search.Engine, fetcher *fetch.Fetcher) error {
	m := New(engine, fetcher)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := p.Run()
	return err
}
