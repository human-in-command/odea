package vibe

import (
	"strings"

	"odea/connector/internal/tools/turnspine"
)

func (a *Agent) WireWelcomeSheet(read func(sid int64, short bool) (string, error)) {
	a.mu.Lock()
	a.sheet = read
	a.mu.Unlock()
}

func (a *Agent) shortSheet(sid int64) string {
	a.mu.Lock()
	read := a.sheet
	a.mu.Unlock()
	if read == nil || sid <= 0 {
		return ""
	}
	t, err := read(sid, true)
	if err != nil {
		a.journal("session %d: short sheet unreachable (%v)", sid, err)
		return ""
	}
	return strings.TrimSpace(t)
}

func maxPrompt(goos string) int        { return turnspine.MaxPrompt(goos) }
func promptSize(text, goos string) int { return turnspine.PromptSize(text, goos) }
func promptUnit(goos string) string    { return turnspine.PromptUnit(goos) }
func cleanPrompt(text string) string   { return turnspine.CleanPrompt(text) }
func resendBrief(t, b int64) string    { return turnspine.ResendBrief(t, b) }
func batchHeader(name string) string   { return turnspine.BatchHeader(name) }
func batchBudget(goos string) int      { return turnspine.BatchBudget(goos) }

// Fits the welcome and the instruction within the OS prompt limit.
func firstPrompt(welcome string, short func() string, instruction, resend, goos string) (string, string) {
	return turnspine.FirstPrompt(welcome, short, instruction, resend, goos)
}

func batchThatFits(file []entry, budget int, goos string) (batch, rest []entry, note string) {
	b, r, n := turnspine.BatchThatFits(fromEntries(file), budget, goos)
	return toEntries(b), toEntries(r), n
}
