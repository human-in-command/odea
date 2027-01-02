package driver

import (
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

type Driver interface {
	Major() string
	RunArgs(spec TurnSpec) []string
	AttachArgs(runArgs []string, serverURL string) []string
	ServeArgs() []string
	ServerProbePath() string
	PromptPath(sessionID string) string
	MessagePath(sessionID, messageID string) string
	MessagesPath(sessionID string, limit int) string
	PromptBody(messageID, text, model, variant string) []byte
	ParseMessages(raw []byte) (messages []SessionMessage, rawCount int, err error)
	AnsweredUsers(messages []SessionMessage) []SessionMessage
	Settled(messages []SessionMessage, ownHand func(SessionMessage) bool) bool
	ModelsArgs(provider string) []string
	ParseModels(provider, output string, freeOnly bool, allow func(model string, freeOnly bool) error) ([]contract.CatalogModel, error)
	ParseErrorEvent(raw []byte, now time.Time) (ErrorEvent, bool)
	RefusalSource() RefusalSource
	ExtractRefusal(line string) (message string, ok bool)
	UpdateUnavailableReason() string
}

func FilterPlacedOptions(args, placed []string, takesValue map[string]bool) []string {
	var filtered []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		name, _, hasEqual := strings.Cut(arg, "=")
		if slices.Contains(placed, name) {
			if takesValue[name] && !hasEqual {
				index++
			}
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered
}

func ParseRetryAfterHeaders(headers map[string]string, now time.Time) time.Duration {
	for key, value := range headers {
		if strings.EqualFold(strings.TrimSpace(key), "retry-after") {
			return ParseRetryAfterValue(value, now)
		}
	}
	return 0
}

func ParseRetryAfterValue(value string, now time.Time) time.Duration {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(trimmed); err == nil {
		if seconds > 0 {
			return time.Duration(seconds) * time.Second
		}
		return 0
	}
	if at, err := http.ParseTime(trimmed); err == nil {
		if delay := at.Sub(now); delay > 0 {
			return delay
		}
	}
	return 0
}

func WidestFirst(models []contract.CatalogModel) []contract.CatalogModel {
	sort.SliceStable(models, func(left, right int) bool {
		if models[left].Window != models[right].Window {
			return models[left].Window > models[right].Window
		}
		return models[left].ID < models[right].ID
	})
	if len(models) > contract.MaxModels {
		models = models[:contract.MaxModels]
	}
	if len(models) > 0 {
		models[0].Default = true
	}
	return models
}
