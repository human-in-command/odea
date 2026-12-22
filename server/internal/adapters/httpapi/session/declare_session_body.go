package session

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// declareSessionBody is the body of POST /api/v3/sessions. It may be printed or
// encoded whole: the secrets it carries mask themselves.
type declareSessionBody struct {
	AgentType      string `json:"agent_type"`
	Adapter        string `json:"adapter"`
	Name           string `json:"name"`
	Repo           string `json:"repo"`
	Role           string `json:"role"`
	SessionKey     string `json:"session_key"`
	WakeMode       string `json:"wake_mode"`
	PID            *int   `json:"pid"`
	CWD            string `json:"cwd"`
	Remote         string `json:"remote"`
	RepoRoot       string `json:"repo_root"`
	FolderProof    string `json:"folder_proof"`
	PathCaseInsens bool   `json:"path_case_insensitive"`
	Action         *int64 `json:"action"`
	ActionID       *int64 `json:"action_id"`
	LaunchActionID *int64 `json:"launch_action_id"`

	SessionSecret         maskedSecret `json:"session_secret"`
	PreviousSessionSecret maskedSecret `json:"previous_session_secret"`
}

// input validates the secrets and returns what the application needs. Only
// their hashes leave this function.
func (b declareSessionBody) input() (sessionapp.DeclareSessionInput, error) {
	secretHash, err := b.SessionSecret.hash("session_secret")
	if err != nil {
		return sessionapp.DeclareSessionInput{}, err
	}
	previousHash, err := b.PreviousSessionSecret.hash("previous_session_secret")
	if err != nil {
		return sessionapp.DeclareSessionInput{}, err
	}
	return sessionapp.DeclareSessionInput{
		AgentType:  b.AgentType,
		Adapter:    b.Adapter,
		Name:       b.Name,
		Repo:       b.Repo,
		Role:       b.Role,
		SessionKey: b.SessionKey,
		WakeMode:   b.WakeMode,
		PID:        b.PID,
		CWD:        b.CWD,
		Remote:     b.Remote,
		RepoRoot:   b.RepoRoot,

		FolderProof:         b.FolderProof,
		PathCaseInsensitive: b.PathCaseInsens,
		ActionID:            b.launchAction(),
		SecretHash:          secretHash,
		PreviousSecretHash:  previousHash,
	}, nil
}

func (b declareSessionBody) launchAction() *int64 {
	for _, cand := range []*int64{b.Action, b.ActionID, b.LaunchActionID} {
		if cand != nil && *cand > 0 {
			id := *cand
			return &id
		}
	}
	return nil
}

// maskedSecret is a secret read from a request body. Unlike
// apiv3.SessionSecret, which JSON writes in clear because the sender needs it,
// it shows a placeholder everywhere it is written: JSON, fmt and slog. The
// value sits behind a pointer, so even a printer that skips these methods shows
// an address.
type maskedSecret struct {
	raw *string // nil when the field is absent or null
}

// UnmarshalJSON reads a string or null. Its error never quotes the value.
func (m *maskedSecret) UnmarshalJSON(data []byte) error {
	var raw *string
	if err := json.Unmarshal(data, &raw); err != nil {
		return apiv3.ErrInvalidSessionSecret
	}
	m.raw = raw
	return nil
}

// secret returns the real value, "" when none was sent.
func (m maskedSecret) secret() (apiv3.SessionSecret, error) {
	if m.raw == nil {
		return "", nil
	}
	return apiv3.ParseSessionSecret(*m.raw)
}

// hash returns the hash of the value sent, "" when none was sent. An empty or
// malformed value is refused: it must not pass for "no secret".
func (m maskedSecret) hash(field string) (domain.SessionSecretHash, error) {
	secret, err := m.secret()
	if err != nil {
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("%s is not a valid session secret.", field),
			"Send 32 random bytes in base64url without padding (43 characters), or leave the field out.",
			apiv3.FieldProblem{Name: field, Problem: "must be 32 bytes in base64url without padding"},
		)
	}
	if secret == "" {
		return "", nil
	}
	return domain.HashSessionSecret(secret), nil
}

// String implements fmt.Stringer without the value.
func (maskedSecret) String() string { return apiv3.SessionSecret("").String() }

// Format implements fmt.Formatter: every verb prints the placeholder.
func (m maskedSecret) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, m.String()) // best-effort write to the printer
}

// LogValue implements slog.LogValuer without the value.
func (m maskedSecret) LogValue() slog.Value { return slog.StringValue(m.String()) }

// MarshalJSON writes the placeholder, or null when no secret was sent.
func (m maskedSecret) MarshalJSON() ([]byte, error) {
	if m.raw == nil {
		return []byte("null"), nil
	}
	return json.Marshal(m.String())
}
