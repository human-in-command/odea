package ui

import (
	"encoding/json"
	"odea/server/internal/adapters/httpapi/httpx"
	"reflect"
	"strings"
	"testing"
)

// The Network view (GET /api/v3/ui/overview) was built as map[string]any
// literals; this test pins that the typed payload marshals to the same JSON
// values — same keys, same absent/null/"" distinctions — key order aside
// (maps encode sorted, structs in declaration order; the wire contract is
// the set of keys and values).

// TestUIOverviewPayloadJSONParity compares a full overview answer, old maps
// versus new structs, value for value.
func TestUIOverviewPayloadJSONParity(t *testing.T) {
	teamID := int64(10)
	sessID := int64(99)
	old := map[string]any{
		"window": map[string]any{
			"h": 24, "bucket_min": 60, "buckets": 24, "since": "2026-12-01T00:00:00Z",
			"series": []int{1, 0, 2},
			"recent": map[string]any{"bucket_min": 5, "buckets": 24},
			"counts": map[string]any{
				"messages": 3, "threads": 2, "listening": 1, "silent": 0, "busy": 1, "humans": 1, "guests": 1,
			},
			"thresholds": map[string]any{
				"thread_active_min": 10, "thread_idle_min": 60, "pulse_window_s": 45, "silent_dead_min": 30, "recent_min": 10,
			},
			"sessions": []map[string]any{
				{
					"session_id": int64(1), "code": "w1", "role": "owner", "name": "w1", "presence": "online",
					"presence_note": nil, "metrics": nil, "model": "m1", "effort": "high", "level": nil,
					"requested_level": nil, "in_turn": true, "warning_code": nil, "agent_handle": "w1@box",
					"agent_name": "w1", "owner_display_name": "Owner", "is_mine": true, "repo": "odea",
					"agent_type": "claude-code", "color_slot": 2, "color_hex": "#fff",
					"liaisons": []map[string]any{{"id": int64(10), "name": "pro", "organization": "Acme", "context_tags": []string{"work"}}},
					"state":    "listening", "answer": nil, "hibernated": false, "hibernated_at": nil, "spawn_parent_code": "p1", "live_launcher_code": nil, "launcher_code": nil, "work_half_hours": nil, "context_half_hours": nil, "handoff_note_chars": nil,
					"delivery_blocked": nil, "waiting": nil, "started_at": "2026-12-10T00:00:00Z", "ended_at": nil,
					"wake_mode": "push", "last_pulse_at": nil, "waiting_until": nil, "last_seen_at": "2026-12-15T00:00:00Z",
					"messages": 3, "recent": 1,
					"threads":    []map[string]any{{"thread_id": int64(10), "messages": 3}},
					"handed_off": 0, "chain": "w1", "handoff_codes": []string{},
					"machine": "box", "tool_account_id": int64(7), "provider": "anthropic", "account_label": "pro",
					"spaces": []string{"work"}, "all_spaces": false,
				},
				{
					"session_id": int64(2), "code": "p9", "role": nil, "name": "p9", "presence": nil,
					"presence_note": nil, "metrics": nil, "model": nil, "effort": nil, "level": nil,
					"requested_level": nil, "in_turn": nil, "warning_code": nil, "agent_handle": "anon",
					"agent_name": "anon", "owner_display_name": "Ann", "is_mine": false, "repo": "",
					"agent_type": "codex", "color_slot": 0, "color_hex": nil,
					"liaisons": []map[string]any{},
					"state":    "busy", "answer": map[string]any{"reason": "offline", "until": nil}, "hibernated": false, "hibernated_at": nil, "spawn_parent_code": nil, "live_launcher_code": nil, "launcher_code": nil, "work_half_hours": nil, "context_half_hours": nil, "handoff_note_chars": nil,
					"delivery_blocked": nil, "waiting": nil, "started_at": "2026-12-11T00:00:00Z", "ended_at": nil,
					"wake_mode": "push", "last_pulse_at": nil, "waiting_until": nil, "last_seen_at": "2026-12-15T01:00:00Z",
					"messages": 0, "recent": 0,
					"threads":    []map[string]any{},
					"handed_off": 1, "chain": "p9", "handoff_codes": []string{"p8"},
					"public_name_source": "derived",
					"spaces":             []string{}, "all_spaces": false,
				},
			},
			"threads": []map[string]any{
				{
					"id": int64(10), "subject": "Spec", "state": "open", "team_id": teamID,
					"members": []string{"w1"}, "human_members": []map[string]any{{"agent_id": int64(7), "handle": "owner@odea"}},
					"human_participants": []map[string]any{{"user_id": int64(1), "agent_type": "human", "display_name": "Owner", "is_me": true, "messages": 2, "presence": nil}},
					"type":               "team", "last_activity_at": "2026-12-15T00:00:00Z",
					"sharing": map[string]any{
						"team":       map[string]any{"id": int64(10), "name": "pro", "organization": "Acme", "context_tags": []string{"work"}},
						"visibility": "team",
					},
					"external": []map[string]any{
						{"name": "ext", "owner": "Ann", "human": false, "messages": 2, "agent_type": "codex", "public_name_source": "derived"},
						{"name": "hum", "owner": "Bob", "human": true, "messages": 1},
					},
					"messages": 3, "messages_total": 9, "recent": 1,
					"next_wakeup": map[string]any{"at": "2026-12-16T00:00:00Z", "body": "hi", "recurring": true},
					"sessions":    []map[string]any{{"code": "w1", "messages": 3, "recent": 1, "series": []int{1, 0}, "member": true}},
					"humans":      []map[string]any{{"agent_id": int64(7), "handle": "owner@odea", "name": "Owner", "messages": 2, "recent": 1, "series": []int{1, 1}, "member": true}},
					"guests":      1, "series": []int{1, 0}, "recent_series": []int{0, 1},
					"last3": []map[string]any{
						{"id": int64(100), "author_code": "w1", "author_name": "w1", "created_at": "2026-12-15T00:00:00Z", "summary": "s"},
						{"id": int64(101), "author_code": nil, "author_name": "ext", "created_at": "2026-12-14T00:00:00Z", "external": true, "excerpt": "", "public_name_source": "derived"},
					},
					"spaces": []string{"work"}, "all_spaces": false, "context_projects": []string{"odea"}, "awaits_me": true, "my_wakeup": false,
				},
				{
					"id": int64(20), "subject": "Privé", "state": "closed", "team_id": nil,
					"members": []string{}, "human_members": []map[string]any{}, "human_participants": []map[string]any{},
					"type": "dm", "last_activity_at": "2026-12-14T00:00:00Z", "sharing": nil,
					"external": []map[string]any{},
					"messages": 0, "messages_total": 0, "recent": 0, "next_wakeup": nil,
					"sessions": []map[string]any{}, "humans": []map[string]any{}, "guests": 0,
					"series": []int{0, 0}, "recent_series": []int{0, 0}, "last3": []map[string]any{},
					"spaces": []string{}, "all_spaces": true, "context_projects": []string{}, "awaits_me": false, "my_wakeup": false,
				},
			},
			"humans": []map[string]any{
				{"agent_id": int64(7), "handle": "owner@odea", "name": "Owner", "machine": "box", "repo": "odea",
					"agent_type": "human", "last_seen_at": "2026-12-15T00:00:00Z", "messages": 2, "recent": 1,
					"threads": []map[string]any{{"thread_id": int64(10), "messages": 2, "member": true}}},
			},
			"guests": []map[string]any{
				{"agent_id": int64(8), "handle": "g@box", "name": "g", "machine": "box", "repo": "aucun",
					"agent_type": "guest", "last_seen_at": "2026-12-15T00:00:00Z", "messages": 1, "recent": 1,
					"threads": []map[string]any{{"thread_id": int64(10), "messages": 1}}, "guest": true,
					"display_name": "g", "thread_id": int64(10), "active": true, "presence": map[string]any{"state": "online", "since_s": nil, "pace_s": nil, "read_up_to": int64(0)}},
			},
		},
		"liaisons": []map[string]any{
			{
				"availability_id": int64(5), "agent_id": int64(3), "agent_name": "c1", "agent_type": "claude-code",
				"owner_display_name": "Owner", "is_mine": true,
				"team":      map[string]any{"id": int64(10), "name": "pro", "organization_id": int64(1), "organization": "Acme", "context_tags": []string{"work"}},
				"direction": "both", "expires_at": nil, "listening": true, "opening": true, "open": true,
				"session_id": &sessID, "session_code": "w1", "session_role": "owner",
			},
			{
				"availability_id": int64(6), "agent_id": int64(4), "agent_name": "anon", "agent_type": "codex",
				"owner_display_name": "Ann", "is_mine": false,
				"team":      map[string]any{"id": int64(11), "name": "perso", "organization_id": int64(2), "organization": "Beta", "context_tags": []string{}},
				"direction": "listen", "expires_at": nil, "listening": false, "opening": false, "open": false,
				"session_id": nil, "session_code": nil, "session_role": nil, "public_name_source": "derived",
			},
		},
		"sharing": map[string]any{
			"active":        true,
			"organizations": []map[string]any{{"id": int64(1), "name": "Acme", "member_count": 3, "team_count": 2}},
			"teams": []map[string]any{
				{
					"id": int64(10), "name": "pro", "organization_id": int64(1), "organization": "Acme",
					"is_default": false, "context_tags": []string{"work"},
					"members":        []map[string]any{{"user_id": int64(1), "display_name": "Owner", "has_machine": true, "is_me": true, "presence": nil, "last_message_at": nil, "last_message_since_s": nil}},
					"agents":         []map[string]any{{"availability_id": int64(5), "name": "c1", "agent_type": "claude-code", "owner_display_name": "Owner", "is_mine": true, "direction": "both", "listening": true, "opening": true, "open": true, "session_code": "w1", "expires_at": nil}},
					"shared_threads": []map[string]any{{"id": int64(10), "subject": "Spec", "visibility": "team", "state": "open"}},
				},
			},
		},
		"organizations": []map[string]any{{"id": int64(1), "name": "Acme", "member_count": 3, "team_count": 2}},
		"teams": []map[string]any{
			{
				"id": int64(10), "name": "pro", "organization_id": int64(1), "organization": "Acme",
				"is_default": false, "context_tags": []string{"work"},
				"members":        []map[string]any{{"user_id": int64(1), "display_name": "Owner", "has_machine": true, "is_me": true, "presence": nil, "last_message_at": nil, "last_message_since_s": nil}},
				"agents":         []map[string]any{{"availability_id": int64(5), "name": "c1", "agent_type": "claude-code", "owner_display_name": "Owner", "is_mine": true, "direction": "both", "listening": true, "opening": true, "open": true, "session_code": "w1", "expires_at": nil}},
				"shared_threads": []map[string]any{{"id": int64(10), "subject": "Spec", "visibility": "team", "state": "open"}},
			},
		},
		"window_s": 45,
	}

	inTurn := true
	new := OverviewResponse{
		Window: overviewWindow{
			H: 24, BucketMin: 60, Buckets: 24, Since: strPtr("2026-12-01T00:00:00Z"),
			Series: []int{1, 0, 2},
			Recent: overviewRecentMeta{BucketMin: 5, Buckets: 24},
			Counts: overviewCounts{Messages: 3, Threads: 2, Listening: 1, Silent: 0, Busy: 1, Humans: 1, Guests: 1},
			Thresholds: overviewThresholds{
				ThreadActiveMin: 10, ThreadIdleMin: 60, PulseWindowS: 45, SilentDeadMin: 30, RecentMin: 10,
			},
			Sessions: []OverviewSession{
				{
					SessionID: 1, Code: "w1", Role: strPtr("owner"), Name: "w1", Presence: strPtr("online"),
					PresenceNote: nil, Metrics: nil, Model: strPtr("m1"), Effort: strPtr("high"), Level: nil,
					RequestedLevel: nil, InTurn: &inTurn, WarningCode: nil, AgentHandle: "w1@box",
					AgentName: "w1", OwnerDisplayName: "Owner", IsMine: true, Repo: "odea",
					AgentType: "claude-code", ColorSlot: 2, ColorHex: strPtr("#fff"),
					Liaisons: []overviewSessionLiaison{{ID: 10, Name: "pro", Organization: "Acme", ContextTags: []string{"work"}}},
					State:    "listening", Answer: nil, Hibernated: false, HibernatedAt: nil, SpawnParentCode: strPtr("p1"), LiveLauncherCode: nil, WorkHalfHours: nil,
					DeliveryBlocked: nil, Waiting: nil, StartedAt: "2026-12-10T00:00:00Z", EndedAt: nil,
					WakeMode: "push", LastPulseAt: nil, WaitingUntil: nil, LastSeenAt: "2026-12-15T00:00:00Z",
					Messages: 3, Recent: 1,
					Threads:   []overviewSessionThread{{ThreadID: 10, Messages: 3}},
					HandedOff: 0, Chain: "w1", HandoffCodes: []string{},
					Machine: "box", ToolAccountID: 7, Provider: "anthropic", AccountLabel: "pro",
					Spaces: []string{"work"}, AllSpaces: false,
				},
				{
					SessionID: 2, Code: "p9", Role: nil, Name: "p9", Presence: nil,
					PresenceNote: nil, Metrics: nil, Model: nil, Effort: nil, Level: nil,
					RequestedLevel: nil, InTurn: nil, WarningCode: nil, AgentHandle: "anon",
					AgentName: "anon", OwnerDisplayName: "Ann", IsMine: false, Repo: "",
					AgentType: "codex", ColorSlot: 0, ColorHex: nil,
					Liaisons: []overviewSessionLiaison{},
					State:    "busy", Answer: &httpx.SessionAnswerView{Reason: "offline", Until: nil}, Hibernated: false, HibernatedAt: nil,
					DeliveryBlocked: nil, Waiting: nil, StartedAt: "2026-12-11T00:00:00Z", EndedAt: nil,
					WakeMode: "push", LastPulseAt: nil, WaitingUntil: nil, LastSeenAt: "2026-12-15T01:00:00Z",
					Messages: 0, Recent: 0,
					Threads:   []overviewSessionThread{},
					HandedOff: 1, Chain: "p9", HandoffCodes: []string{"p8"},
					PublicNameSource: strPtr("derived"),
					Spaces:           []string{}, AllSpaces: false,
				},
			},
			Threads: []overviewThread{
				{
					ID: 10, Subject: "Spec", State: "open", TeamID: &teamID,
					Members: []string{"w1"}, HumanMembers: []overviewHumanMemberRef{{AgentID: 7, Handle: "owner@odea"}},
					HumanParticipants: []overviewHumanParticipant{{UserID: 1, AgentType: "human", DisplayName: "Owner", IsMe: true, Messages: 2, Presence: nil}},
					Type:              "team", LastActivityAt: "2026-12-15T00:00:00Z",
					Sharing: &overviewThreadSharing{
						Team:       overviewTeamRef{ID: 10, Name: "pro", Organization: "Acme", ContextTags: []string{"work"}},
						Visibility: "team",
					},
					External: []overviewExternal{
						{Name: "ext", Owner: "Ann", Human: false, Messages: 2, AgentType: "codex", PublicNameSource: "derived"},
						{Name: "hum", Owner: "Bob", Human: true, Messages: 1},
					},
					Messages: 3, MessagesTotal: 9, Recent: 1,
					NextWakeup: &overviewWakeup{At: "2026-12-16T00:00:00Z", Body: "hi", Recurring: true},
					Sessions:   []overviewThreadSession{{Code: "w1", Messages: 3, Recent: 1, Series: []int{1, 0}, Member: true}},
					Humans:     []overviewThreadHuman{{AgentID: 7, Handle: "owner@odea", Name: "Owner", Messages: 2, Recent: 1, Series: []int{1, 1}, Member: true}},
					Guests:     1, Series: []int{1, 0}, RecentSeries: []int{0, 1},
					Last3: []overviewLast3{
						{ID: 100, AuthorCode: strPtr("w1"), AuthorName: "w1", CreatedAt: "2026-12-15T00:00:00Z", Summary: strPtr("s")},
						{ID: 101, AuthorCode: nil, AuthorName: "ext", CreatedAt: "2026-12-14T00:00:00Z", External: true, Excerpt: strPtr(""), PublicNameSource: strPtr("derived")},
					},
					Spaces: []string{"work"}, AllSpaces: false, ContextProjects: []string{"odea"}, AwaitsMe: true, MyWakeup: false,
				},
				{
					ID: 20, Subject: "Privé", State: "closed", TeamID: nil,
					Members: []string{}, HumanMembers: []overviewHumanMemberRef{}, HumanParticipants: []overviewHumanParticipant{},
					Type: "dm", LastActivityAt: "2026-12-14T00:00:00Z", Sharing: nil,
					External: []overviewExternal{},
					Messages: 0, MessagesTotal: 0, Recent: 0, NextWakeup: nil,
					Sessions: []overviewThreadSession{}, Humans: []overviewThreadHuman{}, Guests: 0,
					Series: []int{0, 0}, RecentSeries: []int{0, 0}, Last3: []overviewLast3{},
					Spaces: []string{}, AllSpaces: true, ContextProjects: []string{}, AwaitsMe: false, MyWakeup: false,
				},
			},
			Humans: []overviewHuman{
				{AgentID: 7, Handle: "owner@odea", Name: "Owner", Machine: "box", Repo: "odea",
					AgentType: "human", LastSeenAt: "2026-12-15T00:00:00Z", Messages: 2, Recent: 1,
					Threads: []overviewHumanThread{{ThreadID: 10, Messages: 2, Member: boolPtr(true)}}},
			},
			Guests: []overviewGuest{
				{AgentID: 8, Handle: "g@box", Name: "g", Machine: "box", Repo: "aucun",
					AgentType: "guest", LastSeenAt: "2026-12-15T00:00:00Z", Messages: 1, Recent: 1,
					Threads: []overviewGuestThread{{ThreadID: 10, Messages: 1}}, Guest: true,
					DisplayName: "g", ThreadID: 10, Active: true, Presence: &httpx.UIGatewayPresence{State: "online"}},
			},
		},
		Liaisons: []overviewLiaison{
			{
				AvailabilityID: 5, AgentID: 3, AgentName: "c1", AgentType: "claude-code",
				OwnerDisplayName: "Owner", IsMine: true,
				Team:      overviewLiaisonTeam{ID: 10, Name: "pro", OrganizationID: 1, Organization: "Acme", ContextTags: []string{"work"}},
				Direction: "both", ExpiresAt: nil, Listening: true, Opening: true, Open: true,
				SessionID: &sessID, SessionCode: strPtr("w1"), SessionRole: strPtr("owner"),
			},
			{
				AvailabilityID: 6, AgentID: 4, AgentName: "anon", AgentType: "codex",
				OwnerDisplayName: "Ann", IsMine: false,
				Team:      overviewLiaisonTeam{ID: 11, Name: "perso", OrganizationID: 2, Organization: "Beta", ContextTags: []string{}},
				Direction: "listen", ExpiresAt: nil, Listening: false, Opening: false, Open: false,
				SessionID: nil, SessionCode: nil, SessionRole: nil, PublicNameSource: strPtr("derived"),
			},
		},
		Sharing: overviewSharing{
			Active:        true,
			Organizations: []overviewOrg{{ID: 1, Name: "Acme", MemberCount: 3, TeamCount: 2}},
			Teams: []overviewTeam{
				{
					ID: 10, Name: "pro", OrganizationID: 1, Organization: "Acme",
					IsDefault: false, ContextTags: []string{"work"},
					Members:       []overviewTeamMember{{UserID: 1, DisplayName: "Owner", HasMachine: true, IsMe: true, Presence: nil, LastMessageAt: nil, LastMessageSinceS: nil}},
					Agents:        []overviewTeamAgent{{AvailabilityID: 5, Name: "c1", AgentType: "claude-code", OwnerDisplayName: "Owner", IsMine: true, Direction: "both", Listening: true, Opening: true, Open: true, SessionCode: strPtr("w1"), ExpiresAt: nil}},
					SharedThreads: []overviewSharedThread{{ID: 10, Subject: "Spec", Visibility: "team", State: "open"}},
				},
			},
		},
		Organizations: []overviewOrg{{ID: 1, Name: "Acme", MemberCount: 3, TeamCount: 2}},
		Teams: []overviewTeam{
			{
				ID: 10, Name: "pro", OrganizationID: 1, Organization: "Acme",
				IsDefault: false, ContextTags: []string{"work"},
				Members:       []overviewTeamMember{{UserID: 1, DisplayName: "Owner", HasMachine: true, IsMe: true, Presence: nil, LastMessageAt: nil, LastMessageSinceS: nil}},
				Agents:        []overviewTeamAgent{{AvailabilityID: 5, Name: "c1", AgentType: "claude-code", OwnerDisplayName: "Owner", IsMine: true, Direction: "both", Listening: true, Opening: true, Open: true, SessionCode: strPtr("w1"), ExpiresAt: nil}},
				SharedThreads: []overviewSharedThread{{ID: 10, Subject: "Spec", Visibility: "team", State: "open"}},
			},
		},
		WindowS: 45,
	}
	if !reflect.DeepEqual(canonicalJSON(t, old), canonicalJSON(t, new)) {
		oldRaw, _ := json.Marshal(old)
		newRaw, _ := json.Marshal(new)
		t.Errorf("JSON differs:\nold: %s\nnew: %s", oldRaw, newRaw)
	}
}

// TestUIOverviewWireDetails pins the distinctions the view relies on: null
// versus absent for the conditional keys, [] never null for the lists, the
// always-null waiting fields, and handed_off as an integer.
func TestUIOverviewWireDetails(t *testing.T) {
	empty := OverviewResponse{
		Window: overviewWindow{
			Series:     []int{},
			Counts:     overviewCounts{},
			Thresholds: overviewThresholds{},
			Sessions:   []OverviewSession{},
			Threads:    []overviewThread{},
			Humans:     []overviewHuman{},
			Guests:     []overviewGuest{},
		},
		Liaisons:      []overviewLiaison{},
		Sharing:       overviewSharing{Active: false, Organizations: []overviewOrg{}, Teams: []overviewTeam{}},
		Organizations: []overviewOrg{},
		Teams:         []overviewTeam{},
	}
	raw, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)
	for _, want := range []string{
		`"sessions":[]`, `"threads":[]`, `"humans":[]`, `"guests":[]`, `"liaisons":[]`,
		`"organizations":[]`, `"teams":[]`, `"series":[]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("empty payload missing %s, got: %s", want, body)
		}
	}

	s := OverviewSession{SessionID: 1, Code: "w1", Threads: []overviewSessionThread{}, HandoffCodes: []string{}, Liaisons: []overviewSessionLiaison{}, HandedOff: 2, Waiting: nil, WaitingUntil: nil}
	raw, err = json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal session: %v", err)
	}
	body = string(raw)
	for _, want := range []string{
		`"waiting":null`, `"waiting_until":null`, `"handed_off":2`, `"answer":null`,
		`"liaisons":[]`, `"threads":[]`, `"handoff_codes":[]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("session missing %s, got: %s", want, body)
		}
	}
	for _, absent := range []string{`"public_name_source"`, `"machine"`, `"tool_account_id"`, `"provider"`, `"account_label"`} {
		if strings.Contains(body, absent) {
			t.Errorf("session must not contain %s when unset, got: %s", absent, body)
		}
	}

	th := overviewThread{ID: 1, Members: []string{}, HumanMembers: []overviewHumanMemberRef{}, HumanParticipants: []overviewHumanParticipant{}, External: []overviewExternal{}, Sessions: []overviewThreadSession{}, Humans: []overviewThreadHuman{}, Series: []int{}, RecentSeries: []int{}, Last3: []overviewLast3{}, Sharing: nil, NextWakeup: nil, TeamID: nil}
	raw, err = json.Marshal(th)
	if err != nil {
		t.Fatalf("marshal thread: %v", err)
	}
	body = string(raw)
	for _, want := range []string{`"sharing":null`, `"next_wakeup":null`, `"team_id":null`, `"last3":[]`} {
		if !strings.Contains(body, want) {
			t.Errorf("thread missing %s, got: %s", want, body)
		}
	}
}

func boolPtr(v bool) *bool { return &v }

// TestOverviewSessionEntryCarriesSpawnParentCode pins that the spawn parent
// read from the row reaches the wire entry, and stays null without one.
func TestOverviewSessionEntryCarriesSpawnParentCode(t *testing.T) {
	var listening, busy, silent int
	b := &overviewSessionBuild{listening: &listening, busy: &busy, silent: &silent}
	parent := "p1"
	withParent := b.buildOverviewSessionEntry(overviewSessRow{id: 1, code: "w1", spawnParentCode: &parent})
	if withParent.SpawnParentCode == nil || *withParent.SpawnParentCode != "p1" {
		t.Fatalf("spawn_parent_code = %v, want p1", withParent.SpawnParentCode)
	}
	root := b.buildOverviewSessionEntry(overviewSessRow{id: 2, code: "r1"})
	if root.SpawnParentCode != nil {
		t.Fatalf("spawn_parent_code = %v, want nil", *root.SpawnParentCode)
	}
}
