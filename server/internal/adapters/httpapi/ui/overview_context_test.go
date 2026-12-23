package ui

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func overviewFixture() *OverviewResponse {
	return &OverviewResponse{
		Window: overviewWindow{
			Series: []int{3, 4},
			Counts: overviewCounts{Messages: 7, Threads: 3, Listening: 3, Busy: 0, Silent: 0, Humans: 1, Guests: 2},
			Sessions: []OverviewSession{
				{SessionID: 1, Code: "w1", IsMine: true, State: "listening", Spaces: []string{"work"},
					Threads: []overviewSessionThread{{ThreadID: 10}, {ThreadID: 20}}},
				{SessionID: 2, Code: "p1", IsMine: true, State: "listening", Spaces: []string{"personal"},
					HandoffCodes: []string{"p0"}, Threads: []overviewSessionThread{{ThreadID: 20}}},
				{SessionID: 3, Code: "u1", IsMine: true, State: "listening", Spaces: []string{}},
			},
			Threads: []overviewThread{
				{ID: 10, State: "open", Messages: 3, Series: []int{1, 2}, Spaces: []string{"work"},
					Sessions: []overviewThreadSession{{Code: "w1"}, {Code: "p1"}}, Members: []string{"w1", "p1", "p0"},
					Humans: []overviewThreadHuman{{Handle: "op@h", Recent: 1, Member: false}}},
				{ID: 20, State: "open", Messages: 4, Series: []int{2, 2}, Spaces: []string{"personal"}},
				{ID: 30, State: "open", Messages: 0, Series: []int{0, 0}, Spaces: []string{}},
			},
			Humans: []overviewHuman{
				{Handle: "op@h", Messages: 5, Recent: 3, Threads: []overviewHumanThread{
					{ThreadID: 10, Messages: 2, Member: boolPtr(false)}, {ThreadID: 20, Messages: 3, Member: boolPtr(true)}}},
			},
			Guests: []overviewGuest{{ThreadID: 10}, {ThreadID: 20}},
		},
		Liaisons: []overviewLiaison{{SessionCode: strPtr("w1")}, {SessionCode: strPtr("p1")}},
		Teams: []overviewTeam{
			{ID: 1, OrganizationID: 5, Agents: []overviewTeamAgent{{SessionCode: strPtr("p1")}}, SharedThreads: []overviewSharedThread{}},
			{ID: 2, OrganizationID: 6, Agents: []overviewTeamAgent{}, SharedThreads: []overviewSharedThread{{ID: 10, State: "open"}}},
			{ID: 3, OrganizationID: 6, Agents: []overviewTeamAgent{}, SharedThreads: []overviewSharedThread{}},
		},
		Organizations: []overviewOrg{{ID: 5}, {ID: 6}},
		Sharing:       overviewSharing{Active: true},
	}
}

func TestFilterOverviewByContext(t *testing.T) {
	all := overviewFixture()
	filterOverviewByContext(all, domain.SpaceKeyAll, nil)
	if !reflect.DeepEqual(all, overviewFixture()) {
		t.Fatalf("no filter: payload changed")
	}

	p := overviewFixture()
	filterOverviewByContext(p, "work", nil)
	w := &p.Window
	sessionCodes := func(list []OverviewSession) []any {
		out := []any{}
		for _, it := range list {
			out = append(out, it.Code)
		}
		return out
	}
	threadIDs := func(list []overviewThread) []any {
		out := []any{}
		for _, it := range list {
			out = append(out, it.ID)
		}
		return out
	}
	if got := sessionCodes(w.Sessions); !reflect.DeepEqual(got, []any{"w1", "u1"}) {
		t.Errorf("sessions = %v", got)
	}
	if got := threadIDs(w.Threads); !reflect.DeepEqual(got, []any{int64(10), int64(30)}) {
		t.Errorf("threads = %v", got)
	}
	s1 := w.Sessions[0]
	gotThreadIDs := []any{}
	for _, th := range s1.Threads {
		gotThreadIDs = append(gotThreadIDs, th.ThreadID)
	}
	if !reflect.DeepEqual(gotThreadIDs, []any{int64(10)}) {
		t.Errorf("session w1 threads = %v", gotThreadIDs)
	}
	t10 := w.Threads[0]
	codes := []any{}
	for _, s := range t10.Sessions {
		codes = append(codes, s.Code)
	}
	if !reflect.DeepEqual(codes, []any{"w1"}) {
		t.Errorf("thread 10 sessions = %v", codes)
	}
	if !reflect.DeepEqual(t10.Members, []string{"w1"}) {
		t.Errorf("thread 10 members = %v (handoff code of a hidden session must leave too)", t10.Members)
	}
	hum := w.Humans[0]
	if hum.Messages != 2 || hum.Recent != 1 {
		t.Errorf("human: messages %v recent %v, want 2 and 1", hum.Messages, hum.Recent)
	}
	if got := len(w.Guests); got != 1 {
		t.Errorf("guests = %d, want 1", got)
	}
	c := w.Counts
	want := overviewCounts{Messages: 3, Threads: 2, Listening: 2, Busy: 0, Silent: 0, Humans: 1, Guests: 1}
	if c != want {
		t.Errorf("counts = %+v, want %+v", c, want)
	}
	if !reflect.DeepEqual(w.Series, []int{1, 2}) {
		t.Errorf("series = %v", w.Series)
	}
	gotLiaisons := []any{}
	for _, l := range p.Liaisons {
		gotLiaisons = append(gotLiaisons, httpx.DerefStrPtr(l.SessionCode))
	}
	if !reflect.DeepEqual(gotLiaisons, []any{"w1"}) {
		t.Errorf("liaisons = %v", gotLiaisons)
	}
	// Team 1's only activity was the hidden session: it leaves; team 3 had none: it stays.
	teamIDs := []any{}
	for _, team := range p.Teams {
		teamIDs = append(teamIDs, team.ID)
	}
	if !reflect.DeepEqual(teamIDs, []any{int64(2), int64(3)}) {
		t.Errorf("teams = %v", teamIDs)
	}
	orgIDs := []any{}
	for _, o := range p.Organizations {
		orgIDs = append(orgIDs, o.ID)
	}
	if !reflect.DeepEqual(orgIDs, []any{int64(6)}) {
		t.Errorf("organizations = %v", orgIDs)
	}
	if !p.Sharing.Active {
		t.Errorf("sharing.active: want true (a liaison stays)")
	}
}

// The `member` flag of a human line (`threads[].humans[]`, `humans[].threads[]`) is a fact
// about the line: the context filter drops whole threads and copies the rest as is, so both
// lists keep saying the same thing about a line that stays.
func TestFilterOverviewByContextKeepsHumanMemberFlags(t *testing.T) {
	p := overviewFixture()
	filterOverviewByContext(p, "work", nil)
	w := &p.Window
	// The human left thread 10 (kept) and still takes part in thread 20 (hidden).
	t10 := w.Threads[0]
	if got := t10.Humans[0].Member; got != false {
		t.Errorf("thread 10 humans[0].member = %v, want false (kept as is)", got)
	}
	threads := w.Humans[0].Threads
	want := []overviewHumanThread{{ThreadID: 10, Messages: 2, Member: boolPtr(false)}}
	if !reflect.DeepEqual(threads, want) {
		t.Errorf("human threads = %v, want %v", threads, want)
	}
}

// A user alone: no liaison, no team, threads without a team (a nil pointer, as the
// overview builds it). Under a filter, sharing stays inactive.
func TestFilterOverviewByContextSharingAloneStaysInactive(t *testing.T) {
	p := &OverviewResponse{
		Window: overviewWindow{
			Sessions: []OverviewSession{},
			Threads: []overviewThread{
				{ID: 10, State: "open", TeamID: nil, Sharing: nil, Spaces: []string{"work"}},
			},
		},
		Liaisons:      []overviewLiaison{},
		Teams:         []overviewTeam{},
		Organizations: []overviewOrg{},
		Sharing:       overviewSharing{Active: false},
	}
	filterOverviewByContext(p, "work", nil)
	if p.Sharing.Active {
		t.Errorf("sharing.active: want false for a user alone (team_id is nil)")
	}
}

// A team the transitive rule hides leaves with its liaisons, even with visible activity.
func TestFilterOverviewByContextHiddenTeam(t *testing.T) {
	p := overviewFixture()
	filterOverviewByContext(p, "work", map[int64]bool{1: true, 2: false, 3: true})
	ids := []any{}
	for _, team := range p.Teams {
		ids = append(ids, team.ID)
	}
	// The team rule decides: 1 stays although its activity left, 2 is hidden.
	if !reflect.DeepEqual(ids, []any{int64(1), int64(3)}) {
		t.Errorf("teams = %v, want [1 3]", ids)
	}
}

func ptrInt64(v int64) *int64 { return &v }

func TestFilterPeopleByContext(t *testing.T) {
	orgs := []peopleOrgEntry{peopleOrg{
		Teams: []peopleTeam{
			{ID: 1, Name: "pro", Members: []string{"me", "ann", "bob"}},
			{ID: 2, Name: "perso", Members: []string{"me", "bob", "cid"}},
		},
		Members: []peopleMember{
			{Login: "me", IsMe: true}, {Login: "ann"}, {Login: "bob"}, {Login: "cid"}, {Login: "dan"},
		},
		Invitations: []peopleInvitation{
			{ID: 7, TeamID: ptrInt64(2), Team: "perso"},
			{ID: 8, TeamID: nil, Team: "perso"},
			{ID: 9, TeamID: ptrInt64(1), Team: "pro"},
		},
	}}
	org := orgs[0].(peopleOrg)
	defaultTeam := newUIPeopleTeam(4, "Général", true, time.Unix(0, 0).UTC(), 0)
	if !defaultTeam.IsDefault {
		t.Fatalf("newUIPeopleTeam(isDef=true).IsDefault = %v, want true", defaultTeam.IsDefault)
	}
	defaultTeam.Members = []string{"me"}
	org.Teams = append(org.Teams, defaultTeam)
	orgs[0] = org
	filterPeopleByContext(orgs, map[int64]bool{1: true, 2: false, 4: false})
	o := orgs[0].(peopleOrg)
	teamIDs := []any{}
	for _, team := range o.Teams {
		teamIDs = append(teamIDs, team.ID)
	}
	// The hidden team's card leaves; the default team, which holds everyone, never does.
	if !reflect.DeepEqual(teamIDs, []any{int64(1), int64(4)}) {
		t.Errorf("teams = %v, want [1 4]", teamIDs)
	}
	// Members and invitations are access management: never filtered.
	if got := len(o.Members); got != 5 {
		t.Errorf("members = %d, want 5", got)
	}
	if got := len(o.Invitations); got != 3 {
		t.Errorf("invitations = %d, want 3", got)
	}
}

func TestFilterOverviewSessionsPersonalFilterOwnAndNonLeak(t *testing.T) {
	rawThreads := []overviewThread{
		{ID: 10, Spaces: []string{"personal"}, Members: []string{"d1", "h0"}},
		{ID: 20, Spaces: []string{"work"}, Members: []string{"w1", "dw"}},
	}
	rawSessions := []OverviewSession{
		{SessionID: 1, Code: "p1", IsMine: true, Spaces: []string{"personal"}},
		{SessionID: 2, Code: "d1", IsMine: true, Spaces: []string{domain.SpaceKeyDefault}},
		{SessionID: 3, Code: "h1", HandoffCodes: []string{"h0"}, IsMine: true, Spaces: []string{domain.SpaceKeyDefault}},
		{SessionID: 4, Code: "dw", IsMine: true, Spaces: []string{domain.SpaceKeyDefault}},
		{SessionID: 5, Code: "w1", IsMine: true, Spaces: []string{"work"}},
	}
	keptThreads, _, _ := filterOverviewThreads(rawThreads, "personal")
	if !keptThreads[10] || keptThreads[20] {
		t.Fatalf("keptThreads = %v, want only 10", keptThreads)
	}
	sessions, keptCodes, hiddenCodes := filterOverviewSessions(rawSessions, rawThreads, "personal", keptThreads)
	if !keptCodes["p1"] || !keptCodes["d1"] || !keptCodes["h1"] {
		t.Errorf("expected personal, default-in-personal-thread, and handoff-code sessions kept, got keptCodes=%v", keptCodes)
	}
	if keptCodes["dw"] || !hiddenCodes["dw"] {
		t.Errorf("expected default-in-work-only session dw hidden (non-leak), got keptCodes=%v hiddenCodes=%v", keptCodes, hiddenCodes)
	}
	if keptCodes["w1"] || !hiddenCodes["w1"] {
		t.Errorf("expected work-only session w1 hidden (non-leak), got keptCodes=%v hiddenCodes=%v", keptCodes, hiddenCodes)
	}
	if len(sessions) != 3 {
		t.Errorf("sessions len = %d, want 3", len(sessions))
	}
}

func TestSessionChainSpaceSetFoldedUnion(t *testing.T) {
	spacesBySession := map[int64]domain.SpaceSet{
		100: {Keys: []string{domain.SpaceKeyDefault}},
		101: {Keys: []string{"personal"}},
	}
	headOnly := &OverviewSession{SessionID: 100}
	if sp, ok := sessionChainSpaceSet(headOnly, spacesBySession); !ok || domain.SpaceSetVisible(sp, "personal") {
		t.Fatalf("head-only session in default space should not be visible under personal, got (%+v, %v)", sp, ok)
	}
	withFolded := &OverviewSession{SessionID: 100, handoffSessionIDs: []int64{101}}
	if sp, ok := sessionChainSpaceSet(withFolded, spacesBySession); !ok || !domain.SpaceSetVisible(sp, "personal") {
		t.Fatalf("folded chain with personal link should be visible under personal, got (%+v, %v)", sp, ok)
	}
}

func TestBuildOverviewSessionEntryWorktreeAttribution(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	busy, listening, silent := 0, 0, 0
	b := &overviewSessionBuild{
		actor:      domain.Actor{UserID: 7},
		now:        now,
		repoSlots:  map[string]int{"perso": 3, "feat-1459": 7},
		repoColors: map[string]string{"perso": "#112233", "feat-1459": "#445566"},
		resolvedRepos: map[int64]string{
			1: "perso",
			3: "perso",
		},
		fold: domain.FoldResult{
			Root: map[int64]int64{1: 1, 2: 2, 3: 3},
		},
		codeByID:  map[int64]string{1: "wt1", 2: "un1", 3: "ok1"},
		listening: &listening,
		busy:      &busy,
		silent:    &silent,
	}

	wtEntry := b.buildOverviewSessionEntry(overviewSessRow{
		id:          1,
		ownerUserID: 7,
		code:        "wt1",
		repo:        "feat-1459",
		agentType:   "claude",
		startedAt:   now,
		lastSeenAt:  now,
	})
	if wtEntry.Repo != "perso" || wtEntry.ColorSlot != 3 || wtEntry.ColorHex == nil || *wtEntry.ColorHex != "#112233" {
		t.Fatalf("worktree entry = (repo=%q, slot=%d, hex=%v), want (perso, 3, #112233)", wtEntry.Repo, wtEntry.ColorSlot, wtEntry.ColorHex)
	}

	unmatchedEntry := b.buildOverviewSessionEntry(overviewSessRow{
		id:          2,
		ownerUserID: 7,
		code:        "un1",
		repo:        "feat-1459",
		agentType:   "claude",
		startedAt:   now,
		lastSeenAt:  now,
	})
	if unmatchedEntry.Repo != "feat-1459" || unmatchedEntry.ColorSlot != 7 || unmatchedEntry.ColorHex == nil || *unmatchedEntry.ColorHex != "#445566" {
		t.Fatalf("unmatched entry = (repo=%q, slot=%d, hex=%v), want (feat-1459, 7, #445566)", unmatchedEntry.Repo, unmatchedEntry.ColorSlot, unmatchedEntry.ColorHex)
	}

	standardEntry := b.buildOverviewSessionEntry(overviewSessRow{
		id:          3,
		ownerUserID: 7,
		code:        "ok1",
		repo:        "perso",
		agentType:   "claude",
		startedAt:   now,
		lastSeenAt:  now,
	})
	if standardEntry.Repo != "perso" || standardEntry.ColorSlot != 3 || standardEntry.ColorHex == nil || *standardEntry.ColorHex != "#112233" {
		t.Fatalf("standard entry = (repo=%q, slot=%d, hex=%v), want (perso, 3, #112233)", standardEntry.Repo, standardEntry.ColorSlot, standardEntry.ColorHex)
	}
}

func TestSessionChainSpaceSetUnmatchedNonNilSpaces(t *testing.T) {
	s := &OverviewSession{SessionID: 999}
	sp, _ := sessionChainSpaceSet(s, map[int64]domain.SpaceSet{})
	setOverviewSessionSpaces(s, sp)
	if s.Spaces == nil || len(s.Spaces) != 0 {
		t.Fatalf("s.Spaces = %#v, want non-nil empty slice", s.Spaces)
	}
}

// TestSessionSlotStableWithoutPersistedColor pins the fix for a repository
// color drifting between Network displays: when a repo has no persisted slot,
// the fallback is derived from its island key, so it never depends on which
// unregistered repositories the current display happens to show, and two
// unregistered repositories do not collapse onto the same tint.
func TestSessionSlotStableWithoutPersistedColor(t *testing.T) {
	persisted := map[string]int{"perso": 3, "feat-1459": 7}
	first := &overviewSessionBuild{repoSlots: maps.Clone(persisted)}
	second := &overviewSessionBuild{repoSlots: maps.Clone(persisted)}
	// Another unregistered repo shown before must not shift the answer.
	if got := first.sessionSlot(overviewSessRow{repo: "alpha"}, true); got != domain.RepoColorSlotFromKey("alpha") {
		t.Fatalf("fallback slot of unregistered repo alpha = %d, want %d", got, domain.RepoColorSlotFromKey("alpha"))
	}
	want := domain.RepoColorSlotFromKey("odea")
	if got := first.sessionSlot(overviewSessRow{repo: "odea"}, true); got != want {
		t.Fatalf("fallback slot of odea = %d, want %d", got, want)
	}
	if got := second.sessionSlot(overviewSessRow{repo: "odea"}, true); got != want {
		t.Fatalf("fallback slot of odea moved from %d to %d between displays", want, got)
	}
	if alpha := domain.RepoColorSlotFromKey("alpha"); alpha == want {
		t.Fatalf("unregistered repos alpha and odea share the same derived slot %d", want)
	}
	// A repo absent from the palette key ("aucun") keeps the neutral slot.
	if got := first.sessionSlot(overviewSessRow{repo: "aucun"}, true); got != 0 {
		t.Fatalf("slot of repo-less session = %d, want 0", got)
	}
	// A persisted slot is returned as is, never reallocated.
	if got := first.sessionSlot(overviewSessRow{repo: "perso"}, true); got != 3 {
		t.Fatalf("slot of persisted repo perso = %d, want 3", got)
	}
}
