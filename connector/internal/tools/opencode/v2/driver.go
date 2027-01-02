package v2

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/opencode/driver"
)

const (
	keylessProvider = "opencode"
	freeSuffix      = ":free"
	untriedUpdate   = "updating OpenCode 2 has not been tried yet: update it with OpenCode itself"
)

type Driver struct{}

func New() driver.Driver { return Driver{} }

func (Driver) Major() string { return "2" }

var placedOptions = []string{"--format", "--dir", "--auto", "--session", "-s", "--model", "-m", "--variant",
	"--continue", "-c", "--fork", "--attach", "--server", "--standalone", "--interactive", "-i"}

var placedTakesValue = map[string]bool{
	"--format": true, "--dir": true, "--session": true, "-s": true,
	"--model": true, "-m": true, "--variant": true, "--attach": true, "--server": true,
}

func (Driver) RunArgs(spec driver.TurnSpec) []string {
	args := []string{"run", "--standalone", "--format", "json", "--print-logs", "--log-level", "error", "--auto"}
	if spec.Resumption != "" {
		args = append(args, "-s", spec.Resumption)
	}
	if spec.Model != "" {
		target := spec.Model
		if spec.Variant != "" {
			target += "#" + spec.Variant
		}
		args = append(args, "-m", target)
	}
	return append(args, driver.FilterPlacedOptions(spec.ExtraArgs, placedOptions, placedTakesValue)...)
}

func (Driver) AttachArgs(runArgs []string, serverURL string) []string {
	if len(runArgs) == 0 {
		return runArgs
	}
	attached := []string{runArgs[0], "--server", serverURL}
	for _, arg := range runArgs[1:] {
		if arg == "--standalone" {
			continue
		}
		attached = append(attached, arg)
	}
	return attached
}

func (Driver) ServeArgs() []string {
	return []string{"serve", "--hostname", "127.0.0.1", "--port", "0", "--print-logs", "--log-level", "error"}
}

func (Driver) ServerProbePath() string { return "/api/session" }

func (Driver) PromptPath(sessionID string) string {
	return "/api/session/" + sessionID + "/prompt"
}

func (Driver) MessagePath(sessionID, messageID string) string {
	return "/api/session/" + sessionID + "/message/" + messageID
}

func (Driver) MessagesPath(sessionID string, limit int) string {
	target := "/api/session/" + sessionID + "/message"
	if limit > 0 {
		target += "?limit=" + strconv.Itoa(limit)
	}
	return target
}

type promptPayload struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func (Driver) PromptBody(messageID, text, _, _ string) []byte {
	encoded, _ := json.Marshal(promptPayload{ID: messageID, Text: text})
	return encoded
}

func (Driver) ParseMessages(raw []byte) ([]driver.SessionMessage, int, error) {
	var envelope struct {
		Data []struct {
			ID      string `json:"id"`
			Type    string `json:"type"`
			Text    string `json:"text"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			Time struct {
				Completed *float64 `json:"completed"`
			} `json:"time"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, 0, err
	}
	messages := make([]driver.SessionMessage, 0, len(envelope.Data))
	for index := len(envelope.Data) - 1; index >= 0; index-- {
		item := envelope.Data[index]
		switch item.Type {
		case "user":
			messages = append(messages, driver.SessionMessage{
				ID:   item.ID,
				Role: "user",
				Text: item.Text,
			})
		case "assistant":
			var textParts []string
			for _, block := range item.Content {
				if block.Type == "text" && block.Text != "" {
					textParts = append(textParts, block.Text)
				}
			}
			messages = append(messages, driver.SessionMessage{
				ID:   item.ID,
				Role: "assistant",
				Text: strings.Join(textParts, "\n"),
				Done: item.Time.Completed != nil,
			})
		}
	}
	return messages, len(envelope.Data), nil
}

func (Driver) AnsweredUsers(messages []driver.SessionMessage) []driver.SessionMessage {
	lastAssistant := -1
	for index, msg := range messages {
		if msg.Role == "assistant" {
			lastAssistant = index
		}
	}
	if lastAssistant < 0 {
		return nil
	}
	var out []driver.SessionMessage
	for index := 0; index < lastAssistant; index++ {
		if messages[index].Role == "user" {
			out = append(out, messages[index])
		}
	}
	return out
}

func (d Driver) Settled(messages []driver.SessionMessage, ownHand func(driver.SessionMessage) bool) bool {
	firstIndex := -1
	answered := map[string]bool{}
	for _, msg := range d.AnsweredUsers(messages) {
		answered[msg.ID] = true
	}
	for index, msg := range messages {
		if msg.Role != "user" || !ownHand(msg) {
			continue
		}
		if firstIndex < 0 {
			firstIndex = index
		}
		if !answered[msg.ID] {
			return false
		}
	}
	if firstIndex < 0 {
		return true
	}
	for index := firstIndex + 1; index < len(messages); index++ {
		if messages[index].Role == "assistant" && !messages[index].Done {
			return false
		}
	}
	return true
}

func (Driver) ModelsArgs(_ string) []string {
	return []string{"models", "--standalone"}
}

func (Driver) ParseModels(provider, output string, freeOnly bool, allow func(string, bool) error) ([]contract.CatalogModel, error) {
	if provider == "" {
		provider = keylessProvider
	}
	var out []contract.CatalogModel
	seen := map[string]bool{}
	for _, rawLine := range strings.Split(output, "\n") {
		id := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(id, provider+"/") || strings.ContainsAny(id, " \t{") || seen[id] {
			continue
		}
		if allow != nil && allow(id, freeOnly) != nil {
			continue
		}
		if freeOnly && provider == keylessProvider && !strings.HasSuffix(id, "-free") && !strings.HasSuffix(id, freeSuffix) {
			continue
		}
		seen[id] = true
		out = append(out, contract.CatalogModel{ID: id})
	}
	sort.SliceStable(out, func(left, right int) bool { return out[left].ID < out[right].ID })
	if len(out) > contract.MaxModels {
		out = out[:contract.MaxModels]
	}
	if len(out) > 0 {
		out[0].Default = true
	}
	return out, nil
}

func (Driver) ParseErrorEvent(raw []byte, _ time.Time) (driver.ErrorEvent, bool) {
	var envelope struct {
		Type  string `json:"type"`
		Error *struct {
			Type         string `json:"type"`
			Message      string `json:"message"`
			Status       int    `json:"status"`
			RetryAfterMs int64  `json:"retryAfterMs"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Type != "error" || envelope.Error == nil {
		return driver.ErrorEvent{}, false
	}
	message := strings.TrimSpace(envelope.Error.Message)
	if message == "" {
		message = strings.TrimSpace(envelope.Error.Type)
	}
	if message == "" && envelope.Error.Status == 0 {
		return driver.ErrorEvent{}, false
	}
	var retryAfter time.Duration
	if envelope.Error.RetryAfterMs > 0 {
		retryAfter = time.Duration(envelope.Error.RetryAfterMs) * time.Millisecond
	}
	return driver.ErrorEvent{
		Message:    message,
		Status:     envelope.Error.Status,
		RetryAfter: retryAfter,
	}, true
}

func (Driver) RefusalSource() driver.RefusalSource { return driver.RefusalStdout }

func (Driver) ExtractRefusal(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "{") {
		return "", false
	}
	var envelope struct {
		Type  string `json:"type"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(trimmed), &envelope) != nil || envelope.Type != "retry" || envelope.Error == nil {
		return "", false
	}
	message := strings.TrimSpace(envelope.Error.Message)
	if message == "" {
		return "", false
	}
	return message, true
}

func (Driver) UpdateUnavailableReason() string { return untriedUpdate }
