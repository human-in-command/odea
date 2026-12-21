package operations

import (
	"fmt"
	"strings"
)

type feedbackRequestBody struct {
	Category string `json:"category"`
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	Command  string `json:"command,omitempty"`
	ThreadID any    `json:"thread_id,omitempty"`
}

// feedback submits structured agent or operator feedback to POST /api/v3/feedback.
func (g *Operations) feedback(a A, text *string) (Output, error) {
	category := strings.TrimSpace(a.String("category"))
	if category == "" {
		return Output{}, usage(
			"feedback category is required",
			"pass --category <bug|friction|missing|ux|other>",
		)
	}
	title := strings.TrimSpace(a.String("title"))
	if title == "" {
		return Output{}, usage(
			"feedback title is empty",
			"pass --title \"<short summary>\"",
		)
	}

	body := feedbackRequestBody{
		Category: category,
		Title:    title,
	}
	if text != nil {
		if detail := strings.TrimSpace(*text); detail != "" {
			body.Detail = detail
		}
	}
	if cmd := strings.TrimSpace(a.String("command")); cmd != "" {
		body.Command = cmd
	}
	if a.Any("thread") != nil {
		body.ThreadID = a.Any("thread")
	}

	var resp feedbackResponse
	raw, err := g.sendRuntime("POST", "/api/v3/feedback", body, &resp)
	if err != nil {
		return Output{}, err
	}
	id := resp.ID.String()
	cat := resp.Category.String()
	if cat == "" {
		cat = category
	}
	t := resp.Title.String()
	if t == "" {
		t = title
	}
	line := fmt.Sprintf("ok feedback #%s [%s] %q recorded", id, cat, t)
	return Output{Text: line, Raw: raw}, nil
}
