package httpx

import "odea/server/internal/domain"

// ThreadWorkingState summarizes whether an open thread currently has active
// LLM working sessions and/or background job sessions.
type ThreadWorkingState struct {
	HasWorkingAgent     bool
	Direct              bool
	Via                 string
	WorkingAgents       []string
	HasBackgroundJob    bool
	BackgroundJobAgents []string
}

// NullableMessageKindPtr converts a non-empty message kind string to a pointer.
func NullableMessageKindPtr(s string) *domain.MessageKind {
	if s == "" {
		return nil
	}
	k := domain.MessageKind(s)
	return &k
}

// AccountUsageBucket aggregates real observed token/request/session volume.
type AccountUsageBucket struct {
	Tokens             int64
	Input              int64
	Output             int64
	CacheRead          int64
	CacheWrite         int64
	CacheWriteReported bool
	Requests           int64
	RequestsReported   bool
	Sessions           int64
}

// AccountUsageSummary holds 24h and 7d real observed consumption plus 7 daily
// token buckets (oldest to newest).
type AccountUsageSummary struct {
	Last24h AccountUsageBucket
	Last7d  AccountUsageBucket
	Daily7d [7]int64
}

// OwnerAccountUsageSummary indexes account usage summaries by tool_account_id
// and by resolved provider.
type OwnerAccountUsageSummary struct {
	ByAccount  map[int64]AccountUsageSummary
	ByProvider map[string]AccountUsageSummary
	// Unreadable says the summary could not be read: its zeros mean nothing.
	Unreadable bool
}

// AuthSessionUser carries the minimal user attributes needed by UI boot handlers.
type AuthSessionUser struct {
	Login         string
	DisplayName   string
	Email         string
	PlatformAdmin bool
}

// AuthSessionState carries the UI session state resolved by auth without importing app/auth.
type AuthSessionState struct {
	Authenticated bool
	SetupRequired bool
	CodeDefined   bool
	LoginRequired bool
	ShortCode     bool
	User          *AuthSessionUser
}

// OnboardingManifest carries the published connector manifest metadata for UI views.
type OnboardingManifest struct {
	PublicKey string
	Version   string
	Machines  []string
}
