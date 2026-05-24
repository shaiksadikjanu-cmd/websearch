// Package reason implements adaptive layered AI reasoning.
// The number of reasoning layers (2, 3, or 4) is chosen automatically
// based on query complexity — not fixed.
package reason

import (
	"fmt"
	"strings"
	"time"

	"github.com/shaiksadikjanu-cmd/websearch/internal/ai"
	"github.com/shaiksadikjanu-cmd/websearch/internal/render"
)

// Layer represents one step of reasoning.
type Layer struct {
	Name   string
	Output string
	Model  string
	Took   time.Duration
}

// Result is the full reasoning chain + final answer.
type Result struct {
	Query  string
	Layers []Layer
	Answer string
	Model  string
}

// Engine runs layered reasoning over provided context.
type Engine struct {
	client *ai.Client
}

// New creates a reasoning Engine.
func New(client *ai.Client) *Engine {
	return &Engine{client: client}
}

// Reason runs adaptive layered reasoning over the given context.
// It first decides how many layers are needed, then runs them.
func (e *Engine) Reason(query, context string) (*Result, error) {
	result := &Result{Query: query}

	// ── Step 0: Decide complexity ────────────────────────────────────────────
	depth, err := e.decideDepth(query, context)
	if err != nil {
		depth = 3 // default to 3 layers if decision fails
	}

	render.Info(fmt.Sprintf("⟳  Deep reasoning — %d layers selected for this query", depth))
	fmt.Println()

	// ── Layer 1: Understand ──────────────────────────────────────────────────
	layer1, err := e.runLayer("Understanding", understandPrompt(query, context))
	if err != nil {
		return nil, fmt.Errorf("layer 1 failed: %w", err)
	}
	result.Layers = append(result.Layers, layer1)
	printLayerProgress(1, depth, layer1)

	if depth == 2 {
		// Simple query — skip to answer directly
		answer, model, err := e.synthesize(query, context, layer1.Output, "", "")
		if err != nil {
			return nil, err
		}
		result.Answer = answer
		result.Model = model
		return result, nil
	}

	// ── Layer 2: Reason ──────────────────────────────────────────────────────
	layer2, err := e.runLayer("Reasoning", reasonPrompt(query, context, layer1.Output))
	if err != nil {
		return nil, fmt.Errorf("layer 2 failed: %w", err)
	}
	result.Layers = append(result.Layers, layer2)
	printLayerProgress(2, depth, layer2)

	if depth == 3 {
		answer, model, err := e.synthesize(query, context, layer1.Output, layer2.Output, "")
		if err != nil {
			return nil, err
		}
		result.Answer = answer
		result.Model = model
		return result, nil
	}

	// ── Layer 3: Verify ──────────────────────────────────────────────────────
	layer3, err := e.runLayer("Verifying", verifyPrompt(query, context, layer1.Output, layer2.Output))
	if err != nil {
		return nil, fmt.Errorf("layer 3 failed: %w", err)
	}
	result.Layers = append(result.Layers, layer3)
	printLayerProgress(3, depth, layer3)

	// ── Final: Synthesize ────────────────────────────────────────────────────
	answer, model, err := e.synthesize(query, context, layer1.Output, layer2.Output, layer3.Output)
	if err != nil {
		return nil, err
	}
	result.Answer = answer
	result.Model = model
	return result, nil
}

// ─── Depth Decision ───────────────────────────────────────────────────────────

func (e *Engine) decideDepth(query, context string) (int, error) {
	prompt := fmt.Sprintf(`You are deciding how many reasoning layers are needed to answer a query well.

Query: %s
Context length: %d characters

Choose ONE number:
2 = Simple factual query, short context, direct answer possible
3 = Moderate complexity, needs synthesis across multiple sources  
4 = Complex research, conflicting sources, needs verification

Reply ONLY with 2, 3, or 4. Nothing else.`, query, len(context))

	resp, err := e.client.Complete(ai.Request{
		Prompt:    prompt,
		MaxTokens: 5,
	})
	if err != nil {
		return 3, err
	}

	text := strings.TrimSpace(resp.Text)
	switch text {
	case "2":
		return 2, nil
	case "4":
		return 4, nil
	default:
		return 3, nil
	}
}

// ─── Layer Runners ────────────────────────────────────────────────────────────

func (e *Engine) runLayer(name, prompt string) (Layer, error) {
	start := time.Now()

	resp, err := e.client.Complete(ai.Request{
		Prompt:    prompt,
		MaxTokens: 800,
	})
	if err != nil {
		return Layer{}, err
	}

	return Layer{
		Name:   name,
		Output: resp.Text,
		Model:  resp.Model,
		Took:   time.Since(start),
	}, nil
}

func (e *Engine) synthesize(query, context, understand, reason, verify string) (string, string, error) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Query: %s\n\n", query))
	sb.WriteString(fmt.Sprintf("Source context:\n%s\n\n", truncate(context, 3000)))
	sb.WriteString(fmt.Sprintf("Understanding layer:\n%s\n\n", understand))
	if reason != "" {
		sb.WriteString(fmt.Sprintf("Reasoning layer:\n%s\n\n", reason))
	}
	if verify != "" {
		sb.WriteString(fmt.Sprintf("Verification layer:\n%s\n\n", verify))
	}
	sb.WriteString(`Now produce the final answer:
- Lead with direct answer
- Use ## headers and bullet points
- Cite sources as [1][2] inline
- Note any conflicts or uncertainties found during reasoning
- Be thorough but not repetitive
- End with confidence level: High / Medium / Low and why`)

	resp, err := e.client.Complete(ai.Request{
		Prompt:    sb.String(),
		MaxTokens: 1500,
	})
	if err != nil {
		return "", "", err
	}
	return resp.Text, resp.Model, nil
}

// ─── Layer Prompts ────────────────────────────────────────────────────────────

func understandPrompt(query, context string) string {
	return fmt.Sprintf(`You are in the UNDERSTANDING layer of a deep research pipeline.

Query: %s

Source content:
%s

Your job: Read all sources carefully and identify:
1. What information directly answers the query
2. What each source says about the topic
3. Key facts, data points, and claims present
4. What information is missing or unclear

Be thorough. List everything relevant you find.`, query, truncate(context, 3000))
}

func reasonPrompt(query, context, understanding string) string {
	return fmt.Sprintf(`You are in the REASONING layer of a deep research pipeline.

Query: %s

Understanding from previous layer:
%s

Your job: Think critically about what was found:
1. Do sources agree or conflict? Where exactly?
2. What patterns emerge across sources?
3. What is the strongest evidence for the answer?
4. What are the weaknesses or gaps?
5. What conclusions can be drawn with confidence?

Reason carefully. Connect the dots between sources.`, query, understanding)
}

func verifyPrompt(query, context, understanding, reasoning string) string {
	return fmt.Sprintf(`You are in the VERIFICATION layer of a deep research pipeline.

Query: %s

Understanding layer output:
%s

Reasoning layer output:
%s

Your job: Critically verify the reasoning:
1. Are the conclusions actually supported by the sources?
2. Is any reasoning leap unsupported?
3. Are there alternative interpretations?
4. What is the confidence level in the final answer?
5. What caveats should the user know?

Be skeptical. Challenge the reasoning where needed.`,
		query, understanding, reasoning)
}

// ─── Display ──────────────────────────────────────────────────────────────────

func printLayerProgress(current, total int, layer Layer) {
	bar := strings.Repeat("█", current) + strings.Repeat("░", total-current)
	fmt.Printf("  \033[90m[%s] %s (%dms)\033[0m\n\n",
		bar, layer.Name, layer.Took.Milliseconds())
}

// PrintResult displays the full reasoning chain + answer.
func PrintResult(result *Result) {
	fmt.Println()
	fmt.Println("  \033[1;35m━━━ Deep Research Result ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")
	fmt.Println()

	// Show reasoning chain collapsed
	fmt.Printf("  \033[90mReasoning chain (%d layers):\033[0m\n", len(result.Layers))
	for i, layer := range result.Layers {
		// Show first 100 chars of each layer as summary
		summary := strings.ReplaceAll(layer.Output, "\n", " ")
		if len(summary) > 100 {
			summary = summary[:100] + "..."
		}
		fmt.Printf("  \033[90m  %d. %s: %s\033[0m\n", i+1, layer.Name, summary)
	}
	fmt.Println()

	// Full answer
	fmt.Println("  \033[1;34m─── Final Answer ─────────────────────────────────────\033[0m")
	fmt.Println()

	// Render answer with markdown
	lines := strings.Split(result.Answer, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "## "):
			fmt.Printf("\n  \033[1;36m%s\033[0m\n", strings.TrimPrefix(trimmed, "## "))
		case strings.HasPrefix(trimmed, "### "):
			fmt.Printf("\n  \033[1;33m%s\033[0m\n", strings.TrimPrefix(trimmed, "### "))
		case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* "):
			content := strings.TrimPrefix(strings.TrimPrefix(trimmed, "- "), "* ")
			fmt.Printf("  \033[90m•\033[0m %s\n", content)
		case trimmed == "":
			fmt.Println()
		default:
			fmt.Printf("  %s\n", line)
		}
	}

	fmt.Println()
	fmt.Printf("  \033[90mModel: %s\033[0m\n", result.Model)
	fmt.Println("  \033[1;35m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\033[0m")
	fmt.Println()
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "...[truncated]"
}
