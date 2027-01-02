package v1

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/opencode/driver"
)

const (
	freeProvider     = "openrouter"
	keylessProvider  = "opencode"
	kiloProvider     = "kilo"
	requestyProvider = "requesty"
)

type Driver struct{}

func New() driver.Driver { return Driver{} }

func (Driver) Major() string { return "1" }

var placedOptions = []string{"--format", "--dir", "--auto", "--session", "-s", "--model", "-m", "--variant",
	"--continue", "-c", "--fork", "--attach", "--interactive", "-i"}

var placedTakesValue = map[string]bool{
	"--format": true, "--dir": true, "--session": true, "-s": true,
	"--model": true, "-m": true, "--variant": true, "--attach": true,
}

func (Driver) RunArgs(spec driver.TurnSpec) []string {
	args := []string{"run", "--format", "json", "--print-logs", "--log-level", "ERROR", "--dir", spec.Folder, "--auto"}
	if spec.Resumption != "" {
		args = append(args, "--session", spec.Resumption)
	}
	if spec.Model != "" {
		args = append(args, "--model", spec.Model)
	}
	if spec.Variant != "" {
		args = append(args, "--variant", spec.Variant)
	}
	return append(args, driver.FilterPlacedOptions(spec.ExtraArgs, placedOptions, placedTakesValue)...)
}

func (Driver) AttachArgs(runArgs []string, serverURL string) []string {
	if len(runArgs) == 0 {
		return runArgs
	}
	attached := []string{runArgs[0], "--attach", serverURL}
	return append(attached, runArgs[1:]...)
}

func (Driver) ServeArgs() []string {
	return []string{"serve", "--hostname", "127.0.0.1", "--port", "0", "--print-logs", "--log-level", "ERROR"}
}

func (Driver) ServerProbePath() string { return "/session" }

func (Driver) PromptPath(sessionID string) string {
	return "/session/" + sessionID + "/prompt_async"
}

func (Driver) MessagePath(sessionID, messageID string) string {
	return "/session/" + sessionID + "/message/" + messageID
}

func (Driver) MessagesPath(sessionID string, limit int) string {
	target := "/session/" + sessionID + "/message"
	if limit > 0 {
		target += "?limit=" + strconv.Itoa(limit)
	}
	return target
}

type promptPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type promptModel struct {
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
}

type promptPayload struct {
	MessageID string       `json:"messageID"`
	Parts     []promptPart `json:"parts"`
	Model     *promptModel `json:"model,omitempty"`
	Variant   string       `json:"variant,omitempty"`
}

func (Driver) PromptBody(messageID, text, model, variant string) []byte {
	body := promptPayload{
		MessageID: messageID,
		Parts:     []promptPart{{Type: "text", Text: text}},
		Variant:   variant,
	}
	if provider, id, ok := strings.Cut(model, "/"); ok && provider != "" && id != "" {
		body.Model = &promptModel{ProviderID: provider, ModelID: id}
	}
	encoded, _ := json.Marshal(body)
	return encoded
}

func (Driver) ParseMessages(raw []byte) ([]driver.SessionMessage, int, error) {
	var list []struct {
		Info struct {
			ID       string `json:"id"`
			Role     string `json:"role"`
			ParentID string `json:"parentID"`
			Time     struct {
				Completed *float64 `json:"completed"`
			} `json:"time"`
		} `json:"info"`
		Parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"parts"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, 0, err
	}
	messages := make([]driver.SessionMessage, 0, len(list))
	for _, item := range list {
		var textParts []string
		for _, part := range item.Parts {
			if part.Type == "text" && part.Text != "" {
				textParts = append(textParts, part.Text)
			}
		}
		messages = append(messages, driver.SessionMessage{
			ID:       item.Info.ID,
			Role:     item.Info.Role,
			ParentID: item.Info.ParentID,
			Text:     strings.Join(textParts, "\n"),
			Done:     item.Info.Time.Completed != nil,
		})
	}
	return messages, len(list), nil
}

func (Driver) AnsweredUsers(messages []driver.SessionMessage) []driver.SessionMessage {
	var lastParent string
	for _, msg := range messages {
		if msg.Role == "assistant" && msg.ParentID > lastParent {
			lastParent = msg.ParentID
		}
	}
	var out []driver.SessionMessage
	for _, msg := range messages {
		if msg.Role == "user" && lastParent >= msg.ID {
			out = append(out, msg)
		}
	}
	return out
}

func (d Driver) Settled(messages []driver.SessionMessage, ownHand func(driver.SessionMessage) bool) bool {
	first := ""
	answered := map[string]bool{}
	for _, msg := range d.AnsweredUsers(messages) {
		answered[msg.ID] = true
	}
	for _, msg := range messages {
		if msg.Role != "user" || !ownHand(msg) {
			continue
		}
		if first == "" {
			first = msg.ID
		}
		if !answered[msg.ID] {
			return false
		}
	}
	for _, msg := range messages {
		if first != "" && msg.Role == "assistant" && msg.ID > first && !msg.Done {
			return false
		}
	}
	return true
}

func (Driver) ModelsArgs(provider string) []string {
	if provider == "" {
		provider = keylessProvider
	}
	return []string{"models", provider, "--verbose"}
}

type verboseModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Cost *struct {
		Input  float64 `json:"input"`
		Output float64 `json:"output"`
	} `json:"cost"`
	Limit struct {
		Context int `json:"context"`
	} `json:"limit"`
	Capabilities struct {
		ToolCall bool `json:"toolcall"`
	} `json:"capabilities"`
}

func (model verboseModel) usable(zeroCost bool) bool {
	if !model.Capabilities.ToolCall {
		return false
	}
	return !zeroCost || model.Cost != nil && model.Cost.Input == 0 && model.Cost.Output == 0
}

func (model verboseModel) catalogModel(id string) contract.CatalogModel {
	window := model.Limit.Context
	if window < 0 || window > contract.MaxModelWindow {
		window = 0
	}
	label := strings.Join(strings.Fields(model.Name), " ")
	return contract.CatalogModel{
		ID:     id,
		Label:  strings.TrimSpace(contract.Truncate(label, contract.MaxModelLabel)),
		Window: window,
	}
}

func (Driver) ParseModels(provider, output string, freeOnly bool, allow func(string, bool) error) ([]contract.CatalogModel, error) {
	if provider == "" {
		provider = freeProvider
	}
	zeroCost := freeOnly && (provider == freeProvider || provider == kiloProvider ||
		provider == requestyProvider || provider == keylessProvider)
	var out []contract.CatalogModel
	seen := map[string]bool{}
	lines := strings.Split(output, "\n")
	for index := 0; index < len(lines); index++ {
		id := strings.TrimSpace(lines[index])
		if !strings.HasPrefix(id, provider+"/") || strings.ContainsAny(id, " {") {
			continue
		}
		block, end, closed := verboseBlock(lines, index)
		index = end
		var parsed verboseModel
		if !closed || json.Unmarshal([]byte(block), &parsed) != nil {
			if !closed || !hasNonBlankLine(lines[end+1:]) {
				return nil, fmt.Errorf("truncated output: incomplete JSON block for %s", id)
			}
			continue
		}
		if seen[id] || (allow != nil && allow(id, freeOnly) != nil) || !parsed.usable(zeroCost) {
			continue
		}
		seen[id] = true
		out = append(out, parsed.catalogModel(id))
	}
	if last := lastNonBlankLine(lines); last != "" && last != "}" {
		return nil, fmt.Errorf("truncated output: listing does not end with a closed JSON block")
	}
	return driver.WidestFirst(out), nil
}

func verboseBlock(lines []string, start int) (string, int, bool) {
	var block strings.Builder
	end := start + 1
	for ; end < len(lines); end++ {
		block.WriteString(lines[end])
		block.WriteByte('\n')
		if strings.HasPrefix(lines[end], "}") {
			return block.String(), end, true
		}
	}
	return block.String(), end, false
}

func hasNonBlankLine(lines []string) bool {
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			return true
		}
	}
	return false
}

func lastNonBlankLine(lines []string) string {
	for index := len(lines) - 1; index >= 0; index-- {
		if trimmed := strings.TrimSpace(lines[index]); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func (Driver) ParseErrorEvent(raw []byte, now time.Time) (driver.ErrorEvent, bool) {
	var envelope struct {
		Type  string `json:"type"`
		Error *struct {
			Name string `json:"name"`
			Data struct {
				Message         string            `json:"message"`
				StatusCode      int               `json:"statusCode"`
				ResponseHeaders map[string]string `json:"responseHeaders"`
			} `json:"data"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Type != "error" || envelope.Error == nil {
		return driver.ErrorEvent{}, false
	}
	message := strings.TrimSpace(envelope.Error.Data.Message)
	if message == "" {
		message = strings.TrimSpace(envelope.Error.Name)
	}
	if message == "" && envelope.Error.Data.StatusCode == 0 {
		return driver.ErrorEvent{}, false
	}
	return driver.ErrorEvent{
		Message:    message,
		Status:     envelope.Error.Data.StatusCode,
		RetryAfter: driver.ParseRetryAfterHeaders(envelope.Error.Data.ResponseHeaders, now),
	}, true
}

func (Driver) RefusalSource() driver.RefusalSource { return driver.RefusalStderr }

func (Driver) ExtractRefusal(line string) (string, bool) {
	if !strings.Contains(line, "level=ERROR") || !strings.Contains(line, `message="stream error"`) ||
		strings.Contains(line, "small=true") {
		return "", false
	}
	_, quoted, found := strings.Cut(line, "error.error=")
	if !found {
		return "", false
	}
	if unquoted, err := strconv.QuotedPrefix(quoted); err == nil {
		quoted, _ = strconv.Unquote(unquoted)
	}
	return quoted, true
}

func (Driver) UpdateUnavailableReason() string { return "" }
