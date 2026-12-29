package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// The fields of both records are in alphabetical order of their JSON keys, the
// order the stored parameters have always been written in.

// handoffParameters is what a handoff stores of the setup of its successor,
// written at the request and read again when the successor is launched.
type handoffParameters struct {
	ApprovedBy        int64                   `json:"approved_by,omitempty"`
	Choice            string                  `json:"choice,omitempty"`
	Confirm           bool                    `json:"confirm,omitempty"`
	CreditSwitch      bool                    `json:"credit_switch,omitempty"`
	Depth             int                     `json:"depth"`
	FallbackCredit    bool                    `json:"fallback_credit,omitempty"`
	Isolation         string                  `json:"isolation,omitempty"`
	Level             string                  `json:"level,omitempty"`
	LevelFallback     *domain.LevelFallback   `json:"level_fallback,omitempty"`
	Model             string                  `json:"model"`
	OriginalBrief     string                  `json:"original_brief,omitempty"`
	OriginalRole      string                  `json:"original_role,omitempty"`
	PromptCacheTTL    string                  `json:"prompt_cache_ttl,omitempty"`
	PromptCacheOrigin apiv3.PromptCacheOrigin `json:"prompt_cache_origin,omitempty"`
	Provider          string                  `json:"provider,omitempty"`
	Reasoning         string                  `json:"reasoning,omitempty"`
	ThreadID          int64                   `json:"thread_id,omitempty"`
	Tool              string                  `json:"tool"`
	ToolAccountID     int64                   `json:"tool_account_id,omitempty"`
	ToolChanged       bool                    `json:"tool_changed"`
}

// readHandoffParameters reads stored parameters field by field: a field of
// another type is left empty, the others are kept.
func readHandoffParameters(raw []byte) handoffParameters {
	var p handoffParameters
	_ = json.Unmarshal(raw, &p)
	return p
}

// levelFallback is the recorded fallback, nil without the level asked for.
func (p handoffParameters) levelFallback() *domain.LevelFallback {
	f := p.LevelFallback
	if f == nil || strings.TrimSpace(f.Requested) == "" {
		return nil
	}
	return &domain.LevelFallback{
		Requested: strings.TrimSpace(f.Requested),
		Obtained:  strings.TrimSpace(f.Obtained),
		Reason:    strings.TrimSpace(f.Reason),
	}
}

// successorLaunch is what differs from one launch path to another; the rest is
// read from the predecessor.
type successorLaunch struct {
	handoffID     int64
	prep          preparedHandoff
	brief         string
	instruction   string
	originalRole  string
	originalBrief string
}

func accountCacheSpec(accounts []domain.ToolAccount, accountID *int64, fallbackProvider string) (string, domain.ToolAccountType, domain.CacheWriteTTL) {
	if accountID != nil && *accountID > 0 {
		for _, acc := range accounts {
			if acc.ID == *accountID {
				return acc.Provider, domain.ToolAccountType(acc.Type), acc.PromptCacheTTL
			}
		}
	}
	return fallbackProvider, "", ""
}

func storedHandoffPromptCacheTTL(requestedRaw, resolved string) string {
	if strings.EqualFold(strings.TrimSpace(requestedRaw), "default") {
		return "default"
	}
	return resolved
}

func resolveHandoffPromptCache(targetTool string, accounts []domain.ToolAccount, accountID *int64, provider, requestedRaw string, previous domain.PromptCacheSelection) (domain.PromptCacheSelection, *domain.Refusal) {
	cacheProv, cacheAccess, cacheDefault := accountCacheSpec(accounts, accountID, provider)
	return domain.ActiveModelCatalog().ResolveHandoffPromptCacheTTL(
		targetTool, cacheProv, cacheAccess, requestedRaw, previous, cacheDefault,
	)
}

func promptCacheSelectionOf(ttl string, origin apiv3.PromptCacheOrigin) domain.PromptCacheSelection {
	choice, _ := domain.ParsePromptCacheChoice(ttl)
	return domain.PromptCacheSelection{TTL: choice, Origin: origin}
}

func reprepareCacheRequest(stored string) string {
	if strings.EqualFold(strings.TrimSpace(stored), "default") {
		return "default"
	}
	return ""
}

func (s *Service) handoffCacheAccounts(ctx context.Context, sess domain.SessionDetail, project handoffProject) ([]domain.ToolAccount, error) {
	if len(project.accounts) > 0 || sess.OwnerUserID <= 0 {
		return project.accounts, nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return nil, domain.ReadFailed(fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err))
	}
	return accounts, nil
}

func (s *Service) settlePromptCache(ctx context.Context, sess domain.SessionDetail, prep *preparedHandoff, stored handoffParameters) error {
	request := reprepareCacheRequest(stored.PromptCacheTTL)
	previous := promptCacheSelectionOf(prep.PromptCacheTTL, prep.PromptCacheOrigin)
	if stored.PromptCacheOrigin == apiv3.PromptCacheOriginSession {
		previous = promptCacheSelectionOf(stored.PromptCacheTTL, stored.PromptCacheOrigin)
	}
	accounts, err := s.handoffCacheAccounts(ctx, sess, prep.Project)
	if err != nil {
		return err
	}
	selection, refusal := resolveHandoffPromptCache(prep.Tool, accounts, prep.TargetAccountID, prep.Provider, request, previous)
	if refusal != nil {
		return refusal
	}
	prep.PromptCacheTTL, prep.PromptCacheOrigin = string(selection.TTL), selection.Origin
	return nil
}

func newSuccessorLaunchParams(sess domain.SessionDetail, l successorLaunch) apiv3.SpawnParameters {
	name := strings.TrimSpace(sess.Role)
	if name == "" {
		name = strings.TrimSpace(sess.AgentName)
	}
	if name == "" {
		name = l.prep.Tool
	}
	return apiv3.SpawnParameters{
		Brief:                &l.brief,
		CWD:                  &sess.CWD,
		Folder:               &sess.CWD,
		HandoffID:            &l.handoffID,
		Instruction:          &l.instruction,
		Machine:              &sess.MachineName,
		MachineID:            &sess.MachineID,
		Name:                 &name,
		OriginalBrief:        strings.TrimSpace(l.originalBrief),
		OriginalRole:         strings.TrimSpace(l.originalRole),
		PredecessorID:        &sess.ID,
		PredecessorSessionID: &sess.ID,
		Repo:                 &sess.Repo,
		Repository:           &sess.Repo,
		Role:                 &sess.Role,
		Tool:                 l.prep.Tool,
	}
}
