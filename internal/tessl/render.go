package tessl

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Renderer prints launch run events as readable lines, roughly as the run
// page in Tessl shows them: the recipe's tasks, then the agent's messages,
// tool calls and their results.
type Renderer struct {
	Out io.Writer
	// Full prints tool input and results whole instead of their first lines.
	Full bool
}

// previewLines is how much of a tool result is shown unless Full is set.
const previewLines = 3

type event struct {
	Type      string          `json:"type"`
	Subtype   string          `json:"subtype"`
	Timestamp string          `json:"timestamp"`
	Message   *agentMessage   `json:"message"`
	Raw       json.RawMessage `json:"-"`

	// Recipe (atlas) event fields.
	Task          string   `json:"task"`
	Attempt       int      `json:"attempt"`
	Status        string   `json:"status"`
	DurationMs    int64    `json:"durationMs"`
	Reason        string   `json:"reason"`
	RecipeName    string   `json:"recipeName"`
	RecipeVersion string   `json:"recipeVersion"`
	Success       *bool    `json:"success"`
	Completed     int      `json:"completed"`
	Failed        int      `json:"failed"`
	Skipped       int      `json:"skipped"`
	TotalCostUsd  *float64 `json:"totalCostUsd"`
	DroppedFrom   int      `json:"droppedFromLine"`
	DroppedTo     int      `json:"droppedThroughLine"`

	// Agent stream fields.
	Model        string   `json:"model"`
	Result       string   `json:"result"`
	NumTurns     int      `json:"num_turns"`
	TotalCostUSD *float64 `json:"total_cost_usd"`
	IsError      bool     `json:"is_error"`
}

type agentMessage struct {
	Content json.RawMessage `json:"content"`
}

type contentBlock struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Thinking string          `json:"thinking"`
	Name     string          `json:"name"`
	Input    json.RawMessage `json:"input"`
	Content  json.RawMessage `json:"content"`
	IsError  bool            `json:"is_error"`
}

// Render prints one event.
func (r *Renderer) Render(raw json.RawMessage) {
	var e event
	if err := json.Unmarshal(raw, &e); err != nil {
		r.line("", "? "+string(raw))
		return
	}
	ts := clock(e.Timestamp)

	switch e.Type {
	case "atlas":
		r.renderRecipe(ts, &e, raw)
	case "system":
		if e.Subtype == "init" {
			r.line(ts, fmt.Sprintf("agent session started (model %s)", orUnknown(e.Model)))
			return
		}
		r.line(ts, fmt.Sprintf("system %s", e.Subtype))
	case "assistant":
		for _, b := range blocks(e.Message) {
			switch b.Type {
			case "text":
				r.block(ts, "", strings.TrimSpace(b.Text), true)
			case "thinking":
				// The run page doesn't show thinking either.
			case "tool_use":
				r.line(ts, "⏺ "+b.Name+": "+r.toolInput(b.Input))
			}
		}
	case "user":
		for _, b := range blocks(e.Message) {
			if b.Type != "tool_result" {
				continue
			}
			prefix := "  ⎿ "
			if b.IsError {
				prefix = "  ⎿ error: "
			}
			r.block(ts, prefix, toolResultText(b.Content), r.Full)
		}
	case "result":
		cost := ""
		if e.TotalCostUSD != nil {
			cost = fmt.Sprintf(", $%.2f", *e.TotalCostUSD)
		}
		r.line(ts, fmt.Sprintf("agent finished: %s, %d turns%s", e.Subtype, e.NumTurns, cost))
	default:
		r.line(ts, fmt.Sprintf("%s %s", e.Type, compact(raw)))
	}
}

func (r *Renderer) renderRecipe(ts string, e *event, raw json.RawMessage) {
	switch e.Subtype {
	case "job_start":
		r.line(ts, fmt.Sprintf("▶ %s %s", e.RecipeName, e.RecipeVersion))
	case "task_start":
		r.line(ts, fmt.Sprintf("→ %s (attempt %d)", e.Task, e.Attempt))
	case "task_complete":
		mark := "✓"
		if e.Status != "completed" {
			mark = "✗"
		}
		r.line(ts, fmt.Sprintf("%s %s %s in %s", mark, e.Task, e.Status, ms(e.DurationMs)))
	case "task_skipped":
		r.line(ts, fmt.Sprintf("– %s skipped: %s", e.Task, e.Reason))
	case "agent_process_started":
		r.line(ts, fmt.Sprintf("agent started in %s", e.Task))
	case "job_complete":
		outcome := "finished"
		if e.Success != nil && *e.Success {
			outcome = "succeeded"
		} else if e.Success != nil {
			outcome = "failed"
		}
		cost := ""
		if e.TotalCostUsd != nil {
			cost = fmt.Sprintf(", $%.2f", *e.TotalCostUsd)
		}
		r.line(ts, fmt.Sprintf("■ job %s: %d completed, %d failed, %d skipped in %s%s",
			outcome, e.Completed, e.Failed, e.Skipped, ms(e.DurationMs), cost))
	case "live_event_gap":
		r.line(ts, fmt.Sprintf("… lines %d–%d left out (%s)", e.DroppedFrom, e.DroppedTo, e.Reason))
	default:
		r.line(ts, fmt.Sprintf("%s %s", e.Subtype, compact(raw)))
	}
}

// toolInput summarizes a tool call's input: a shell command or a file path
// when it has one, otherwise its JSON.
func (r *Renderer) toolInput(input json.RawMessage) string {
	var fields map[string]any
	if json.Unmarshal(input, &fields) == nil {
		for _, key := range []string{"command", "file_path", "path", "pattern", "url", "description"} {
			if s, ok := fields[key].(string); ok && s != "" {
				return r.oneLine(s)
			}
		}
	}
	return r.oneLine(compact(input))
}

func (r *Renderer) oneLine(s string) string {
	if r.Full {
		return s
	}
	first, _, more := strings.Cut(s, "\n")
	if len(first) > 160 {
		return first[:160] + "…"
	}
	if more {
		return first + " …"
	}
	return first
}

func (r *Renderer) block(ts, prefix, text string, whole bool) {
	if text == "" {
		return
	}
	lines := strings.Split(text, "\n")
	shown := lines
	if !whole && len(lines) > previewLines {
		shown = lines[:previewLines]
	}
	for i, l := range shown {
		if i == 0 {
			r.line(ts, prefix+l)
		} else {
			r.line("", strings.Repeat(" ", len([]rune(prefix)))+l)
		}
	}
	if len(shown) < len(lines) {
		r.line("", fmt.Sprintf("%s… %s (--full shows them)", strings.Repeat(" ", len([]rune(prefix))), moreLines(len(lines)-len(shown))))
	}
}

func (r *Renderer) line(ts, text string) {
	if ts == "" {
		ts = strings.Repeat(" ", 8)
	}
	fmt.Fprintf(r.Out, "%s  %s\n", ts, text)
}

func blocks(m *agentMessage) []contentBlock {
	if m == nil {
		return nil
	}
	var bs []contentBlock
	if json.Unmarshal(m.Content, &bs) == nil {
		return bs
	}
	var text string
	if json.Unmarshal(m.Content, &text) == nil {
		return []contentBlock{{Type: "text", Text: text}}
	}
	return nil
}

// toolResultText reads a tool result's content: a string, or text blocks.
func toolResultText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return strings.TrimRight(s, "\n")
	}
	var bs []contentBlock
	if json.Unmarshal(content, &bs) == nil {
		var parts []string
		for _, b := range bs {
			if b.Type == "text" {
				parts = append(parts, b.Text)
			} else {
				parts = append(parts, "["+b.Type+"]")
			}
		}
		return strings.TrimRight(strings.Join(parts, "\n"), "\n")
	}
	return compact(content)
}

func clock(ts string) string {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return ""
	}
	return t.Local().Format("15:04:05")
}

func ms(d int64) string {
	return (time.Duration(d) * time.Millisecond).Round(100 * time.Millisecond).String()
}

func compact(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	if m, ok := v.(map[string]any); ok {
		delete(m, "type")
		delete(m, "subtype")
		delete(m, "timestamp")
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func moreLines(n int) string {
	if n == 1 {
		return "1 more line"
	}
	return fmt.Sprintf("%d more lines", n)
}
