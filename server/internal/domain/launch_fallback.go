package domain

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

type LaunchRefusalKind string

const (
	LaunchRefusalKindHibernateWake LaunchRefusalKind = "hibernate_wake"
	LaunchRefusalKindAutoHandoff   LaunchRefusalKind = "auto_handoff"
	LaunchRefusalKindAutoLaunch    LaunchRefusalKind = "auto_launch"
)

func AllLaunchRefusalKinds() []LaunchRefusalKind {
	return []LaunchRefusalKind{
		LaunchRefusalKindHibernateWake,
		LaunchRefusalKindAutoHandoff,
		LaunchRefusalKindAutoLaunch,
	}
}

func (k LaunchRefusalKind) Valid() bool {
	return slices.Contains(AllLaunchRefusalKinds(), k)
}

type LaunchRefusal struct {
	ID            int64
	OwnerUserID   int64
	Kind          LaunchRefusalKind
	MachineID     int64
	MachineName   string
	SessionID     *int64
	SessionCode   string
	SessionName   string
	HandoffID     *int64
	ActionID      *int64
	ThreadID      *int64
	ThreadSubject string
	Repo          string
	ReasonCode    string
	Reason        string
	TriedTools    []string
	OccurredAt    time.Time
	SeenAt        *time.Time
}

const LaunchRefusalMaxReasonRunes = 400

func AppendTriedTool(tried []string, tool string) []string {
	norm := strings.ToLower(strings.TrimSpace(NormalizeToolAlias(tool)))
	if norm == "" {
		return slices.Clone(tried)
	}
	out := make([]string, 0, len(tried)+1)
	seen := false
	for _, existing := range tried {
		n := strings.ToLower(strings.TrimSpace(NormalizeToolAlias(existing)))
		if n == "" {
			continue
		}
		if slices.Contains(out, n) {
			continue
		}
		if n == norm {
			seen = true
		}
		out = append(out, n)
	}
	if !seen {
		out = append(out, norm)
	}
	return out
}

func TriedToolsOfParams(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var payload struct {
		TriedTools []string `json:"tried_tools"`
	}
	if json.Unmarshal(raw, &payload) != nil || len(payload.TriedTools) == 0 {
		return nil
	}
	var out []string
	for _, tool := range payload.TriedTools {
		out = AppendTriedTool(out, tool)
	}
	return out
}

func FilterInstallationsForTriedTools(installations []Installation, triedTools []string) []Installation {
	if len(triedTools) == 0 || len(installations) == 0 {
		return installations
	}
	blocked := make(map[string]struct{}, len(triedTools))
	for _, t := range triedTools {
		if norm := strings.ToLower(strings.TrimSpace(NormalizeToolAlias(t))); norm != "" {
			blocked[norm] = struct{}{}
		}
	}
	if len(blocked) == 0 {
		return installations
	}
	out := make([]Installation, 0, len(installations))
	for _, inst := range installations {
		norm := strings.ToLower(strings.TrimSpace(NormalizeToolAlias(inst.Tool)))
		if _, skip := blocked[norm]; skip {
			continue
		}
		out = append(out, inst)
	}
	return out
}

func FilterInstallationsForProjectApproval(
	installations []Installation,
	allMachineInstallations []Installation,
	repo, folder string,
	choices []InventoryChoice,
) []Installation {
	if len(installations) == 0 {
		return installations
	}
	all := allMachineInstallations
	if len(all) == 0 {
		all = installations
	}
	out := make([]Installation, 0, len(installations))
	for _, inst := range installations {
		if RepositoryToApprove(inst.Tool, all, repo, folder, choices) != nil {
			continue
		}
		out = append(out, inst)
	}
	return out
}

func HandoffAllowsToolFallback(triggerKind, choice string, toolNamed bool, explicitAccountID int64) bool {
	if toolNamed {
		return false
	}
	if explicitAccountID > 0 && choice != ChoiceOdea {
		return false
	}
	if choice == ChoiceOdea {
		return true
	}
	trigger := strings.TrimSpace(triggerKind)
	return strings.EqualFold(trigger, HandoffTriggerHibernate) ||
		strings.EqualFold(trigger, HandoffTriggerAuto)
}

func HandoffRefusalAllowsToolFallback(err error) bool {
	if err == nil || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrOutsideLevels) {
		return false
	}
	var ref *Refusal
	if !errors.As(err, &ref) {
		return false
	}
	switch ref.Code {
	case CodeHumanApprovalRequired,
		CodeApprovalNotFound,
		CodeApprovalNotHuman,
		CodeApprovalNotOwner,
		CodeApprovalWithdrawn,
		CodeApprovalBeforeJoining,
		CodeApprovalExpired,
		CodeApprovalAlreadyUsed,
		apiv3.CodeAccessDenied,
		apiv3.CodeOutOfScope,
		apiv3.CodeForeignSession,
		apiv3.CodeUnknownSession,
		apiv3.CodeSessionEnded,
		apiv3.CodeHandoffInProgress,
		apiv3.CodeHandoffCompleted:
		return false
	default:
		return true
	}
}

func LaunchRefusalReasonCode(err error) string {
	var ref *Refusal
	if errors.As(err, &ref) {
		return strings.TrimSpace(string(ref.Code))
	}
	return ""
}

func LaunchRefusalReasonText(err error) string {
	if err == nil {
		return ""
	}
	text := strings.TrimSpace(err.Error())
	var ref *Refusal
	if errors.As(err, &ref) && strings.TrimSpace(ref.Why) != "" {
		text = strings.TrimSpace(ref.Why)
	}
	return BoundLaunchRefusalReason(text)
}

func BoundLaunchRefusalReason(reason string) string {
	text := strings.TrimSpace(reason)
	if utf8.RuneCountInString(text) <= LaunchRefusalMaxReasonRunes {
		return text
	}
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:LaunchRefusalMaxReasonRunes-1])) + "…"
}
