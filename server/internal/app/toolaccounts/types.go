package toolaccounts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type InstallationAccountInput struct {
	Provider       string
	AccountKey     string
	AccountLabel   string
	AccountType    string
	BillingTier    domain.BillingTier
	Models         []any
	MaxSlots       *int
	AvailableSlots *int
	Available      *bool
	Status         string
	Warm           *bool
}

type InstallationItemInput struct {
	Tool             string
	ManagedAccounts  []apiv3.ManagedAccountModels
	Version          string
	Provider         string
	AccountKey       string
	AccountLabel     string
	AccountType      string
	Accounts         []InstallationAccountInput
	Capabilities     map[string]json.RawMessage
	LaunchConsent    *domain.LaunchConsent
	ParallelAccounts *bool
	TestedMinVersion string
	TestedMaxVersion string
	CompatStatus     string
	VersionMajor     string
	UntestedMajor    bool

	AvailableVersion   string
	AvailableCheckedAt string
}

type QuotaItemInput struct {
	Provider     string
	AccountKey   string
	AccountLabel string
	Scope        string
	WindowName   string
	Utilization  *float64
	ResetsAt     *time.Time
	MeasuredAt   *time.Time
	Source       string
	Reliability  string
}

// Filling is nil without a reading.
type ScopeFillingView struct {
	Filling   *float64
	Saturated bool
}

type ModelSelectionLevelView struct {
	Rank        int
	Slug        string
	Role        string
	Choice      *domain.ArbitrationChoice
	Fallback    *domain.ArbitrationChoice
	Saturated   bool
	Explanation string
	Candidates  []domain.LevelCandidate
}

// Filling is nil without a reading.
type ToolAccountView struct {
	Account        domain.ToolAccount
	Quotas         []domain.QuotaWindow
	Installations  []domain.Installation
	Filling        *float64
	Saturated      bool
	ActiveSessions int
	IdleSessions   int
	Scopes         map[string]ScopeFillingView
	State          domain.AccountCreditState
}

type ModelSelectionView struct {
	AutoSwitchOnUnavailable bool
	Accounts                []ToolAccountView
	Levels                  []ModelSelectionLevelView
	Choices                 []domain.LevelModelChoice
	EvaluatedAt             time.Time
}

// LevelConfigOf feeds the max-tier guardrail: a failed read is an error,
// never "no setting" (#838).
func (s *Service) LevelConfigOf(ctx context.Context, ownerUserID int64) (choices []domain.LevelModelChoice, legacy []domain.UserLevelOverride, err error) {
	if ownerUserID <= 0 {
		return nil, nil, nil
	}
	if s.stores.LevelOverrides != nil {
		if legacy, err = s.stores.LevelOverrides.ListUserLevelOverrides(ctx, ownerUserID); err != nil {
			return nil, nil, fmt.Errorf("list level overrides of owner %d: %w", ownerUserID, err)
		}
	}
	if s.stores.Levels != nil {
		if choices, err = s.stores.Levels.ListUserLevelModelChoices(ctx, ownerUserID); err != nil {
			return nil, nil, fmt.Errorf("list level model choices of owner %d: %w", ownerUserID, err)
		}
	}
	return choices, legacy, nil
}

// GuardedModelRank ranks the model that will really run: the explicit or arbitrated one, else the
// installation's declared default, with the owner's level settings (an effort may have its own,
// #838). It also returns that model when nobody ranks it.
func GuardedModelRank(tool, model, effort string, inst *domain.Installation, requestedRank int, choices []domain.LevelModelChoice, legacy []domain.UserLevelOverride) (int, string) {
	final := strings.TrimSpace(model)
	if final == "" && inst != nil {
		final = declaredDefaultModel(inst.Capabilities)
	}
	if r, ok := domain.EffortVariantRank(tool, final, effort, choices, legacy); ok {
		return r, ""
	}
	rank := domain.GuardModelRank(tool, final, effort, requestedRank, choices, legacy)
	if _, known := domain.EffectiveModelRank(tool, final, choices, legacy); !known && rank == domain.MaxRank {
		return rank, final
	}
	return rank, ""
}

func declaredDefaultModel(rawCaps []byte) string {
	if len(rawCaps) == 0 {
		return ""
	}
	var capDoc struct {
		Models []json.RawMessage `json:"models"`
	}
	if json.Unmarshal(rawCaps, &capDoc) != nil {
		return ""
	}
	for _, raw := range capDoc.Models {
		var obj struct {
			ID      string `json:"id"`
			Default bool   `json:"default"`
		}
		if json.Unmarshal(raw, &obj) == nil && obj.Default {
			return strings.TrimSpace(obj.ID)
		}
	}
	return ""
}
