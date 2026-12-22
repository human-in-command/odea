package session

import (
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// ExtractSystemOS returns the lowercased OS field from a JSON system blob.
func ExtractSystemOS(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	if v, ok := m["os"].(string); ok {
		return strings.ToLower(strings.TrimSpace(v))
	}
	return ""
}

// ResolveSessionTool extracts the declared tool slug from session capabilities, falling back to agentType.
func ResolveSessionTool(capsRaw []byte, agentType string) string {
	if tool := strings.TrimSpace(domain.ReadCapabilities(capsRaw).Tool); tool != "" {
		return tool
	}
	return agentType
}

// BuildWelcomeBirth builds the birth descriptor for a welcome sheet.
func BuildWelcomeBirth(act *sessionports.WelcomeLaunchAction, extras sessionports.WelcomeSessionExtras, relaunchState string) domain.WelcomeBirth {
	if act != nil {
		return buildLaunchedWelcomeBirth(act)
	}
	if birth, ok := buildResumedWelcomeBirth(extras, relaunchState); ok {
		return birth
	}
	return domain.WelcomeBirth{Kind: "manual"}
}

func buildLaunchedWelcomeBirth(act *sessionports.WelcomeLaunchAction) domain.WelcomeBirth {
	var params map[string]any
	if len(act.Parameters) > 0 {
		_ = json.Unmarshal(act.Parameters, &params)
	}
	aid := act.ActionID
	out := domain.WelcomeBirth{
		Kind:   "launched",
		Action: &aid,
		Signer: act.RequesterHandle,
	}
	if v := jsonInt64(params, "brief_msg", "brief_message_id"); v != nil {
		out.BriefMessageID = v
	}
	if v := shared.JSONString(params, "modele", "model"); v != "" {
		out.Model = &v
	}
	if v := shared.JSONString(params, "modele_source", "model_source"); v != "" {
		norm := domain.LaunchModelSource(NormalizeModelSource(v))
		out.ModelSource = &norm
	} else if out.Model == nil {
		src := domain.LaunchModelSourceTool
		out.ModelSource = &src
	}
	out.LevelFallback = shared.LevelFallbackOf(params)
	if params != nil && (params["relais"] != nil || params["handoff"] != nil) {
		out.Kind = "successor"
		if prev := shared.JSONString(params, "ancienne", "previous"); prev != "" {
			out.Previous = &prev
		}
		if first := jsonFirstThreadID(params, "fils", "threads"); first != nil {
			out.FirstThread = first
		}
	}
	if act.OriginThreadID != nil {
		out.Thread = &domain.WelcomeBirthThread{
			ID:          *act.OriginThreadID,
			Subject:     act.OriginSubject,
			Participant: act.IsParticipant,
		}
	}
	return out
}

func buildResumedWelcomeBirth(extras sessionports.WelcomeSessionExtras, relaunchState string) (domain.WelcomeBirth, bool) {
	if extras.RelaunchOf == nil || (relaunchState != "restarted" && relaunchState != "relance") {
		return domain.WelcomeBirth{}, false
	}
	var name *string
	if extras.RelaunchOfRole != nil && *extras.RelaunchOfRole != "" {
		n := *extras.RelaunchOfRole
		name = &n
	} else if extras.RelaunchOfCode != nil && *extras.RelaunchOfCode != "" {
		n := *extras.RelaunchOfCode
		name = &n
	}
	return domain.WelcomeBirth{
		Kind:       "resumed",
		RelaunchOf: extras.RelaunchOf,
		Name:       name,
	}, true
}

// NormalizeModelSource normalizes legacy values stored in historical
// actions.parameters rows ("agora", "demande", "arbitrage", "outil") to the
// current LaunchModelSource codes. Only reads stored launch parameters.
func NormalizeModelSource(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "agora", "odea":
		return "odea"
	case "demande", "requested":
		return "requested"
	case "arbitrage", "arbitration":
		return "arbitration"
	case "outil", "tool":
		return "tool"
	default:
		return raw
	}
}

func jsonInt64(m map[string]any, keys ...string) *int64 {
	for _, k := range keys {
		if m == nil {
			return nil
		}
		switch v := m[k].(type) {
		case float64:
			n := int64(v)
			return &n
		case int64:
			n := v
			return &n
		}
	}
	return nil
}

func jsonFirstThreadID(m map[string]any, keys ...string) *int64 {
	for _, k := range keys {
		if m == nil {
			return nil
		}
		arr, ok := m[k].([]any)
		if !ok || len(arr) == 0 {
			continue
		}
		if obj, ok := arr[0].(map[string]any); ok {
			if id := jsonInt64(obj, "id"); id != nil {
				return id
			}
		}
	}
	return nil
}

// ParseInstallationCapabilities extracts gaps, stale items, and repo paths from installation capabilities JSON.
func ParseInstallationCapabilities(raw []byte) ([]domain.WelcomeGapItem, []domain.WelcomeStaleItem, map[string]string) {
	caps := domain.ReadCapabilities(raw)
	return parseWelcomeGaps(caps.Gaps), parseWelcomeStale(caps.Stale), parseWelcomeRepoPaths(caps.RepositoriesDetail)
}

func parseWelcomeGaps(items []json.RawMessage) []domain.WelcomeGapItem {
	var gaps []domain.WelcomeGapItem
	for _, item := range items {
		var gap *apiv3.DeclaredGap
		// A field of another type is left empty; a non-object is skipped.
		_ = json.Unmarshal(item, &gap)
		if gap == nil {
			continue
		}
		gaps = append(gaps, domain.WelcomeGapItem{Instruction: strings.TrimSpace(gap.Instruction), Reading: strings.TrimSpace(gap.Reading), When: strings.TrimSpace(gap.When)})
	}
	return gaps
}

func parseWelcomeStale(items []json.RawMessage) []domain.WelcomeStaleItem {
	var stale []domain.WelcomeStaleItem
	for _, item := range items {
		var obj map[string]json.RawMessage
		if json.Unmarshal(item, &obj) != nil || obj == nil {
			continue
		}
		var file apiv3.DeclaredStaleFile
		// A field of another type is left empty, the others are read.
		_ = json.Unmarshal(item, &file)
		entry := domain.WelcomeStaleItem{
			Kind:    domain.CapabilityStaleKind(strings.TrimSpace(file.Kind)),
			Path:    strings.TrimSpace(file.Path),
			Lines:   file.Lines,
			Reasons: file.Reasons,
		}
		if file.Repository != nil {
			entry.Repository = strings.TrimSpace(*file.Repository)
		}
		stale = append(stale, entry)
	}
	return stale
}

func parseWelcomeRepoPaths(items []json.RawMessage) map[string]string {
	repoPaths := make(map[string]string)
	for _, item := range items {
		repo, _ := apiv3.DecodeStoredRepository(item)
		name, path := strings.TrimSpace(repo.Name), strings.TrimSpace(repo.Path)
		if name != "" && path != "" {
			repoPaths[name] = path
		}
	}
	return repoPaths
}

// BuildWelcomeThreads builds the partitioned thread lists for a session welcome sheet.
func BuildWelcomeThreads(rows []sessionports.WelcomeOpenThreadRow, detail domain.SessionDetail, now time.Time, loc *time.Location) domain.WelcomeThreads {
	freshRows, otherRows := partitionWelcomeThreadRows(rows, now)

	shownFresh := freshRows
	if len(shownFresh) > domain.WelcomeShownThreads {
		shownFresh = shownFresh[:domain.WelcomeShownThreads]
	}
	items := make([]domain.WelcomeFreshThread, 0, len(shownFresh))
	for _, r := range shownFresh {
		items = append(items, welcomeFreshThreadItem(r, detail, now, loc))
	}

	rem := domain.WelcomeShownThreads - len(items)
	if rem < 0 {
		rem = 0
	}
	shownOthers := otherRows
	if len(shownOthers) > rem {
		shownOthers = shownOthers[:rem]
	}
	others := make([]domain.WelcomeCompactThread, 0, len(shownOthers))
	for _, r := range shownOthers {
		others = append(others, domain.WelcomeCompactThread{
			ID:         r.ID,
			Subject:    r.Subject,
			Unreceived: r.Unreceived,
		})
	}

	hidden := len(freshRows) + len(otherRows) - len(items) - len(others)
	unread, unreadMsgs := welcomeUnreadThreads(rows)

	return domain.WelcomeThreads{
		Items:          items,
		Total:          len(freshRows),
		Others:         others,
		OthersTotal:    len(otherRows),
		Hidden:         hidden,
		More:           hidden > 0,
		Unread:         unread,
		UnreadMessages: unreadMsgs,
		UnreadThreads:  len(unread),
	}
}

func partitionWelcomeThreadRows(rows []sessionports.WelcomeOpenThreadRow, now time.Time) ([]sessionports.WelcomeOpenThreadRow, []sessionports.WelcomeOpenThreadRow) {
	var freshRows, otherRows []sessionports.WelcomeOpenThreadRow
	for _, r := range rows {
		ageH := now.Sub(r.LastActivityAt).Hours()
		if ageH < domain.WelcomeFreshAfterHours {
			freshRows = append(freshRows, r)
		} else {
			otherRows = append(otherRows, r)
		}
	}
	return freshRows, otherRows
}

func welcomeFreshThreadItem(r sessionports.WelcomeOpenThreadRow, detail domain.SessionDetail, now time.Time, loc *time.Location) domain.WelcomeFreshThread {
	goalStr := ""
	if r.Goal != nil {
		goalStr = *r.Goal
	}
	var goalDate *string
	if goalStr != "" {
		goalDate = domain.WelcomeGoalShortDate(r.GoalAt, loc)
	}
	return domain.WelcomeFreshThread{
		ID:             r.ID,
		Subject:        r.Subject,
		Type:           r.Type,
		LastActivityAt: r.LastActivityAt,
		Unreceived:     r.Unreceived,
		Goal:           r.Goal,
		GoalStale:      domain.GoalIsStale(goalStr, r.GoalAt, r.MessagesSince, now),
		GoalDate:       goalDate,
		Mandate:        welcomeMandateForRow(r, detail),
	}
}

func welcomeMandateForRow(r sessionports.WelcomeOpenThreadRow, detail domain.SessionDetail) *domain.WelcomeMandate {
	if r.MandateHolder == nil {
		return nil
	}
	holder := ""
	if *r.MandateHolder == detail.AgentID && (r.MandateSession == nil || *r.MandateSession == detail.ID) {
		holder = "you"
	} else if r.HolderName != "" {
		if detail.OwnerUserID > 0 && r.HolderOwnerID > 0 && r.HolderOwnerID != detail.OwnerUserID {
			holder = r.HolderName
		} else if r.HolderMachine != "" {
			holder = r.HolderName + "@" + r.HolderMachine
		} else {
			holder = r.HolderName
		}
	}
	if holder == "" {
		return nil
	}
	return &domain.WelcomeMandate{Holder: holder, Mode: domain.ThreadMandateMode(r.MandateMode)}
}

func welcomeUnreadThreads(rows []sessionports.WelcomeOpenThreadRow) ([]domain.WelcomeCompactThread, int) {
	unread := make([]domain.WelcomeCompactThread, 0)
	unreadMsgs := 0
	for _, r := range rows {
		if r.Unreceived > 0 {
			unread = append(unread, domain.WelcomeCompactThread{
				ID:         r.ID,
				Subject:    r.Subject,
				Unreceived: r.Unreceived,
			})
			unreadMsgs += r.Unreceived
		}
	}
	return unread, unreadMsgs
}
