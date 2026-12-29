package domain

import (
	"strings"
	"time"
)

const PendingRequestExcerptMaxRunes = 160

type PendingRequest struct {
	RequestID        int64
	Recipients       []string
	RecipientDetails []PendingRequestRecipient
	Excerpt          string
	CreatedAt        time.Time
}

func PendingRequestExcerpt(summary *string, content string) string {
	raw := content
	if summary != nil && strings.TrimSpace(*summary) != "" {
		raw = *summary
	}
	collapsed := strings.Join(strings.Fields(raw), " ")
	if collapsed == "" {
		return ""
	}
	runes := []rune(collapsed)
	if len(runes) <= PendingRequestExcerptMaxRunes {
		return collapsed
	}
	return string(runes[:PendingRequestExcerptMaxRunes-3]) + "..."
}
