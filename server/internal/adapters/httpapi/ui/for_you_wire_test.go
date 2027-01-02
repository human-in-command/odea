package ui

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func setItemSpaces(item map[string]any, set domain.SpaceSet) {
	item["spaces"] = httpx.NonNilStrings(set.Keys)
	item["all_spaces"] = set.AllSpaces
}

func TestToolAccountMarksResponseMatchesFormerMap(t *testing.T) {
	t.Parallel()
	formerAddTo := func(account map[string]any, zdr domain.ZDRMark, supervised bool) {
		account["zdr"] = zdr.Wire()
		account["supervised"] = supervised
	}

	cases := []struct {
		name       string
		accountID  int64
		zdr        domain.ZDRMark
		supervised bool
	}{
		{"both_set", 42, domain.ZDRMarkYes, true},
		{"unmarked", 7, "", false},
		{"explicit_no", 9, domain.ZDRMarkNo, false},
	}

	for _, tc := range cases {
		before := map[string]any{"account_id": tc.accountID}
		formerAddTo(before, tc.zdr, tc.supervised)

		after := toolAccountMarksResponse{
			AccountID:  tc.accountID,
			Supervised: tc.supervised,
			ZDR:        domain.ZDRMark(tc.zdr.Wire()),
		}
		assertSameJSONValue(t, tc.name, before, after)
		if b, a := wireBytes(t, before), wireBytes(t, after); len(b) != len(a) {
			t.Errorf("%s: byte length mismatch\nbefore (%d): %s\n after (%d): %s", tc.name, len(b), b, len(a), a)
		}
	}
}

func TestForYouJoinRequestMatchesFormerMap(t *testing.T) {
	t.Parallel()

	type jrCase struct {
		name       string
		own        bool
		agent      string
		who        string
		agentType  string
		sCode      *string
		sRole      *string
		repo       *string
		ref        string
		reason     string
		reqOn      string
		pubSrc     *string
		ownerDisp  *string
		spaces     domain.SpaceSet
		threadID   int64
		threadSubj string
		id         int64
	}

	strPtr := func(s string) *string { return &s }

	cases := []jrCase{
		{
			name:       "own_with_repo_and_html",
			own:        true,
			id:         11,
			threadID:   100,
			threadSubj: "Review <script> & deploy",
			who:        "claude@box",
			agent:      "claude",
			agentType:  "claude-code",
			sCode:      strPtr("ab12"),
			sRole:      strPtr("dev & reviewer"),
			repo:       strPtr("odea"),
			ref:        "claude@box#ab12",
			reason:     "Check <tags> & diff",
			reqOn:      "2026-12-19T17:00:00Z",
			spaces:     domain.SpaceSet{Keys: []string{"work"}},
		},
		{
			name:       "own_null_fields",
			own:        true,
			id:         12,
			threadID:   101,
			threadSubj: "Empty fields",
			who:        "gemini@box",
			agent:      "gemini",
			agentType:  "gemini",
			sCode:      nil,
			sRole:      nil,
			repo:       nil,
			ref:        "gemini@box",
			reason:     "",
			reqOn:      "2026-12-19T17:05:00Z",
			spaces:     domain.SpaceSet{Keys: nil, AllSpaces: true},
		},
		{
			name:       "foreign_with_public_name_and_owner",
			own:        false,
			id:         13,
			threadID:   102,
			threadSubj: "External join",
			who:        "Odea · Claude",
			agent:      "Odea · Claude",
			agentType:  "claude-code",
			sCode:      nil,
			sRole:      strPtr("auditor"),
			repo:       nil,
			ref:        "agent#55",
			reason:     "Audit",
			reqOn:      "2026-12-19T17:10:00Z",
			pubSrc:     strPtr(domain.PublicNameSourceSheet),
			ownerDisp:  strPtr("Alice"),
			spaces:     domain.SpaceSet{Keys: []string{}},
		},
		{
			name:       "foreign_without_owner",
			own:        false,
			id:         14,
			threadID:   103,
			threadSubj: "External no owner",
			who:        "external agent",
			agent:      "external agent",
			agentType:  "codex",
			sCode:      nil,
			sRole:      nil,
			repo:       nil,
			ref:        "agent#56",
			reason:     "Help",
			reqOn:      "2026-12-19T17:15:00Z",
			pubSrc:     strPtr(domain.PublicNameSourceFallback),
			ownerDisp:  nil,
			spaces:     domain.SpaceSet{},
		},
	}

	for _, tc := range cases {
		var repoOut any
		if tc.own && tc.repo != nil && *tc.repo != "" {
			repoOut = *tc.repo
		}
		before := map[string]any{
			"color_hex":      nil,
			"color_slot":     nil,
			"project_name":   nil,
			"id":             tc.id,
			"thread_id":      tc.threadID,
			"thread_subject": tc.threadSubj,
			"who":            tc.who,
			"agent":          tc.agent,
			"agent_type":     tc.agentType,
			"session_code":   tc.sCode,
			"session_role":   tc.sRole,
			"repository":     repoOut,
			"ref":            tc.ref,
			"reason":         tc.reason,
			"requested_on":   tc.reqOn,
		}
		if !tc.own {
			before["external"] = true
		}
		if tc.pubSrc != nil {
			before["public_name_source"] = *tc.pubSrc
		}
		if tc.ownerDisp != nil {
			before["owner_display_name"] = *tc.ownerDisp
		}
		setItemSpaces(before, tc.spaces)

		after := ForYouJoinRequestJSON{
			Agent:             tc.agent,
			AgentType:         tc.agentType,
			External:          !tc.own,
			ID:                tc.id,
			OwnerDisplayName:  tc.ownerDisp,
			PublicNameSource:  tc.pubSrc,
			Reason:            tc.reason,
			Ref:               tc.ref,
			Repository:        tc.repo,
			RequestedOn:       tc.reqOn,
			SessionCode:       tc.sCode,
			SessionRole:       tc.sRole,
			ForYouItemContext: httpx.ThreadItemContext(tc.threadID, tc.threadSubj),
			Who:               tc.who,
		}
		after.SetSpaces(tc.spaces)

		assertSameJSONValue(t, tc.name, before, after)
		if b, a := wireBytes(t, before), wireBytes(t, after); len(b) != len(a) {
			t.Errorf("%s: byte length mismatch\nbefore (%d): %s\n after (%d): %s", tc.name, len(b), b, len(a), a)
		}
	}
}

func TestForYouPayloadMatchesFormerMap(t *testing.T) {
	t.Parallel()

	beforeEmpty := map[string]any{
		"questions":               []ForYouQuestionJSON{},
		"threads":                 []forYouThreadJSON{},
		"documents":               []DeckInboxItemJSON{},
		"decks":                   []DeckInboxItemJSON{},
		"compactions":             []ForYouCompactionJSON{},
		"context_sessions":        []ForYouContextSessionJSON{},
		"join_requests":           []ForYouJoinRequestJSON{},
		"abandoned_handoffs":      []forYouHandoffJSON{},
		"permissions":             []httpx.PermissionCard{},
		"disconnections":          []forYouDisconnectionJSON{},
		"project_alerts":          []forYouProjectAlertJSON{},
		"badge":                   0,
		"new_logins":              []forYouLoginJSON{},
		"short_code":              false,
		"enrollments":             []httpx.EnrollmentJSON{},
		"factor_changes":          []ForYouFactorChangeJSON{},
		"pending_agent_invites":   []forYouAgentInviteJSON{},
		"gateway_proposals":       []forYouGatewayProposalJSON{},
		"guide":                   (*domain.NewcomerGuide)(nil),
		"unapproved_repositories": []map[string]any{},
		"launch_consents":         []apiv3.LaunchConsentCard{},
		"launch_refusals":         []ForYouLaunchRefusalJSON{},
		"agreements":              []apiv3.Agreement{},
		"secret_approvals":        []ForYouSecretApprovalJSON{},
		"subscription_requests":   []ForYouSubscriptionRequestJSON{},
		"session_ends":            []ForYouSessionEndJSON{},
		"structure_requests":      []httpx.ForYouStructureRequestJSON{},
	}
	afterEmpty := ForYouPayloadJSON{
		AbandonedHandoffs:      []forYouHandoffJSON{},
		Badge:                  0,
		Compactions:            []ForYouCompactionJSON{},
		ContextSessions:        []ForYouContextSessionJSON{},
		Decks:                  []DeckInboxItemJSON{},
		Disconnections:         []forYouDisconnectionJSON{},
		Documents:              []DeckInboxItemJSON{},
		Enrollments:            []httpx.EnrollmentJSON{},
		FactorChanges:          []ForYouFactorChangeJSON{},
		GatewayProposals:       []forYouGatewayProposalJSON{},
		Guide:                  nil,
		JoinRequests:           []ForYouJoinRequestJSON{},
		LaunchConsents:         []apiv3.LaunchConsentCard{},
		LaunchRefusals:         []ForYouLaunchRefusalJSON{},
		NewLogins:              []forYouLoginJSON{},
		PendingAgentInvites:    []forYouAgentInviteJSON{},
		Permissions:            []httpx.PermissionCard{},
		ProjectAlerts:          []forYouProjectAlertJSON{},
		Questions:              []ForYouQuestionJSON{},
		Refs:                   nil,
		Agreements:             []apiv3.Agreement{},
		SecretApprovals:        []ForYouSecretApprovalJSON{},
		SubscriptionRequests:   []ForYouSubscriptionRequestJSON{},
		SessionEnds:            []ForYouSessionEndJSON{},
		StructureRequests:      []httpx.ForYouStructureRequestJSON{},
		ShortCode:              false,
		Threads:                []forYouThreadJSON{},
		UnapprovedRepositories: []httpx.ForYouUnapprovedRepoJSON{},
	}
	assertSameWire(t, "empty_for_you", beforeEmpty, afterEmpty)

	qs := []ForYouQuestionJSON{{RequestID: 1, ThreadID: 10, Content: "A < B & C"}}
	refs := &httpx.TextRefsResponse{Threads: map[string]httpx.TextRefThread{"10": {Title: "S & T"}}}
	guide := &domain.NewcomerGuide{Machine: "box", Agents: []domain.GuideAgent{}, Others: []domain.GuideTool{}}
	unapprovedBefore := []map[string]any{
		withItemContextNulls(map[string]any{
			"all_spaces":   false,
			"key":          "/srv/work/repo",
			"machine":      "box",
			"machine_id":   int64(1),
			"name":         "repo & co",
			"path":         "/srv/work/repo",
			"requested_at": "2026-12-20T09:00:00Z",
			"spaces":       []string{"work"},
			"tools":        []string{"claude"},
		}),
	}
	unapprovedAfter := []httpx.ForYouUnapprovedRepoJSON{
		{
			AllSpaces:   false,
			Key:         "/srv/work/repo",
			Machine:     "box",
			MachineID:   1,
			Name:        "repo & co",
			Path:        "/srv/work/repo",
			RequestedAt: "2026-12-20T09:00:00Z",
			Spaces:      []string{"work"},
			Tools:       []string{"claude"},
		},
	}

	beforeFull := map[string]any{
		"questions":               qs,
		"threads":                 []forYouThreadJSON{},
		"documents":               []DeckInboxItemJSON{},
		"decks":                   []DeckInboxItemJSON{},
		"compactions":             []ForYouCompactionJSON{},
		"context_sessions":        []ForYouContextSessionJSON{},
		"join_requests":           []ForYouJoinRequestJSON{},
		"abandoned_handoffs":      []forYouHandoffJSON{},
		"permissions":             []httpx.PermissionCard{},
		"disconnections":          []forYouDisconnectionJSON{},
		"project_alerts":          []forYouProjectAlertJSON{},
		"badge":                   2,
		"new_logins":              []forYouLoginJSON{},
		"short_code":              false,
		"enrollments":             []httpx.EnrollmentJSON{},
		"factor_changes":          []ForYouFactorChangeJSON{},
		"pending_agent_invites":   []forYouAgentInviteJSON{},
		"gateway_proposals":       []forYouGatewayProposalJSON{},
		"guide":                   guide,
		"refs":                    refs,
		"unapproved_repositories": unapprovedBefore,
		"launch_consents":         []apiv3.LaunchConsentCard{},
		"launch_refusals":         []ForYouLaunchRefusalJSON{},
		"agreements":              []apiv3.Agreement{},
		"secret_approvals":        []ForYouSecretApprovalJSON{},
		"subscription_requests":   []ForYouSubscriptionRequestJSON{},
		"session_ends":            []ForYouSessionEndJSON{},
		"structure_requests":      []httpx.ForYouStructureRequestJSON{},
	}
	afterFull := afterEmpty
	afterFull.Questions = qs
	afterFull.Refs = refs
	afterFull.Guide = guide
	afterFull.Badge = 2
	afterFull.UnapprovedRepositories = unapprovedAfter

	assertSameJSONValue(t, "full_for_you", beforeFull, afterFull)
}

func TestCompactionNotesEdgeCases(t *testing.T) {
	t.Parallel()
	former := func(paramsRaw []byte) (why, humanLine *string) {
		if len(paramsRaw) == 0 {
			return nil, nil
		}
		var p map[string]any
		if json.Unmarshal(paramsRaw, &p) != nil {
			return nil, nil
		}
		for _, k := range []string{"why", "reason"} {
			if s, ok := p[k].(string); ok && s != "" {
				why = &s
				break
			}
		}
		if s, ok := p["human_line"].(string); ok && s != "" {
			humanLine = &s
		}
		return why, humanLine
	}

	inputs := []string{
		"",
		"not-json",
		`{}`,
		`{"why": "context < 80% & full", "human_line": "Compact <now>"}`,
		`{"reason": "fallback reason"}`,
		`{"why": 123, "human_line": "still read"}`,
		`{"Why": "case mismatch", "Reason": "case mismatch", "Human_Line": "case mismatch"}`,
	}
	for _, raw := range inputs {
		bw, bh := former([]byte(raw))
		aw, ah := compactionNotes([]byte(raw))
		if (bw == nil) != (aw == nil) || (bw != nil && *bw != *aw) {
			t.Errorf("raw=%s: why got %v, want %v", raw, aw, bw)
		}
		if (bh == nil) != (ah == nil) || (bh != nil && *bh != *ah) {
			t.Errorf("raw=%s: humanLine got %v, want %v", raw, ah, bh)
		}
	}
}

func TestFilterForYouByContextUnapprovedRepositories(t *testing.T) {
	t.Parallel()
	payload := &ForYouPayloadJSON{
		UnapprovedRepositories: []httpx.ForYouUnapprovedRepoJSON{
			{Name: "work-repo", Spaces: []string{"work"}, AllSpaces: false},
			{Name: "personal-repo", Spaces: []string{"personal"}, AllSpaces: false},
		},
	}
	filterForYouByContext(payload, "work")
	if len(payload.UnapprovedRepositories) != 1 || payload.UnapprovedRepositories[0].Name != "work-repo" {
		t.Fatalf("work filter: got %+v, want [work-repo]", payload.UnapprovedRepositories)
	}
}

func TestFilterForYouByContextUnapprovedRepos(t *testing.T) {
	t.Parallel()
	payload := &ForYouPayloadJSON{
		UnapprovedRepositories: []httpx.ForYouUnapprovedRepoJSON{
			{MachineID: 1, Key: "/w", Spaces: []string{"work"}},
			{MachineID: 2, Key: "/p", Spaces: []string{"personal"}},
			{MachineID: 3, Key: "/u", Spaces: []string{}},
		},
	}
	filterForYouByContext(payload, "work")
	kept := payload.UnapprovedRepositories
	if len(kept) != 2 || kept[0].Key != "/w" || kept[1].Key != "/u" {
		t.Fatalf("kept = %+v, want /w and /u", kept)
	}
}
