package ui

import (
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func testSpaces(keys ...string) httpx.ForYouSpaces {
	var sp httpx.ForYouSpaces
	sp.SetSpaces(domain.SpaceSet{Keys: keys})
	return sp
}

func TestFilterForYouByContext(t *testing.T) {
	t.Parallel()
	deckWithSpaces := func(id int64, keys ...string) DeckInboxItemJSON {
		d := DeckInboxItemJSON{ID: id}
		d.SetSpaces(domain.SpaceSet{Keys: keys})
		return d
	}
	permSp := testSpaces("work")
	build := func() *ForYouPayloadJSON {
		return &ForYouPayloadJSON{
			Questions: []ForYouQuestionJSON{
				{ForYouSpaces: testSpaces("work"), RequestID: 1},
				{ForYouSpaces: testSpaces("personal"), RequestID: 2},
				{ForYouSpaces: testSpaces("personal", "work"), RequestID: 3},
				{ForYouSpaces: testSpaces(), RequestID: 4},
			},
			Decks: []DeckInboxItemJSON{
				deckWithSpaces(5, "personal"),
			},
			Threads: []forYouThreadJSON{
				{ForYouThreadContext: httpx.ForYouThreadContext{ForYouSpaces: testSpaces("personal")}, ThreadID: 6},
				{ForYouThreadContext: httpx.ForYouThreadContext{ForYouSpaces: testSpaces("work")}, ThreadID: 7},
			},
			NewLogins: []forYouLoginJSON{{ID: 8}},
			Badge:     6, // 4 questions + 1 deck + 1 new login
			ShortCode: false,
			Documents: []DeckInboxItemJSON{},
			Permissions: []httpx.PermissionCard{
				httpx.NewPermissionRequestCard(&httpx.PermissionRequestCard{ForYouSpaces: &permSp, RequestID: "9"}),
			},
		}
	}

	all := build()
	filterForYouByContext(all, domain.SpaceKeyAll)
	if len(all.Questions) != 4 || all.Badge != 6 {
		t.Fatalf("no filter: questions %d badge %d, want 4 questions and badge 6", len(all.Questions), all.Badge)
	}

	work := build()
	filterForYouByContext(work, "work")
	if len(work.Questions) != 3 || work.Questions[0].RequestID != 1 || work.Questions[1].RequestID != 3 || work.Questions[2].RequestID != 4 {
		t.Errorf("work: questions %+v, want [1 3 4]", work.Questions)
	}
	if len(work.Decks) != 0 {
		t.Errorf("work: decks %+v, want none", work.Decks)
	}
	if len(work.Threads) != 1 || work.Threads[0].ThreadID != 7 {
		t.Errorf("work: threads %+v, want [7] (not a badge bucket)", work.Threads)
	}
	if len(work.Permissions) != 1 {
		t.Errorf("work: permissions %+v, want [9]", work.Permissions)
	}
	if len(work.NewLogins) != 1 {
		t.Errorf("work: account alerts must stay, got %+v", work.NewLogins)
	}
	// One personal question and one personal deck leave the badge; the hidden thread does not count.
	if work.Badge != 4 {
		t.Errorf("work: badge %d, want 4", work.Badge)
	}
}

func TestFilterForYouByContextProjectAlerts(t *testing.T) {
	t.Parallel()
	work := []string{"work"}
	personal := []string{"personal"}
	both := []string{"personal", "work"}
	empty := []string{}
	allSpaces := true
	build := func() *ForYouPayloadJSON {
		return &ForYouPayloadJSON{
			ProjectAlerts: []forYouProjectAlertJSON{
				{ID: 1, Spaces: &work},
				{ID: 2, Spaces: &personal},
				{ID: 3, Spaces: &both},
				{ID: 4},
				{ID: 5, Spaces: &personal, AllSpaces: &allSpaces},
				{ID: 6, Spaces: &empty},
			},
			Badge: 6,
		}
	}
	ids := func(payload *ForYouPayloadJSON) []int64 {
		out := make([]int64, 0, len(payload.ProjectAlerts))
		for _, a := range payload.ProjectAlerts {
			out = append(out, a.ID)
		}
		return out
	}
	eq := func(got []int64, want ...int64) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range want {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	all := build()
	filterForYouByContext(all, domain.SpaceKeyAll)
	if got := ids(all); !eq(got, 1, 2, 3, 4, 5, 6) || all.Badge != 6 {
		t.Fatalf("no filter: project_alerts %v badge %d, want all 6 and badge 6", got, all.Badge)
	}

	workPayload := build()
	filterForYouByContext(workPayload, "work")
	if got := ids(workPayload); !eq(got, 1, 3, 4, 5, 6) {
		t.Errorf("work: project_alerts %v, want [1 3 4 5 6] (personal-only alert hidden)", got)
	}
	if workPayload.Badge != 5 {
		t.Errorf("work: badge %d, want 5 (one hidden project alert)", workPayload.Badge)
	}

	personalPayload := build()
	filterForYouByContext(personalPayload, "personal")
	if got := ids(personalPayload); !eq(got, 2, 3, 4, 5, 6) {
		t.Errorf("personal: project_alerts %v, want [2 3 4 5 6] (work-only alert hidden)", got)
	}
	if personalPayload.Badge != 5 {
		t.Errorf("personal: badge %d, want 5 (one hidden project alert)", personalPayload.Badge)
	}
}

func TestFilterSilentThreadsByContext(t *testing.T) {
	t.Parallel()
	spaced := func(keys ...string) httpx.ForYouSpaces {
		var sp httpx.ForYouSpaces
		sp.SetSpaces(domain.SpaceSet{Keys: keys})
		return sp
	}
	session := func(id int64, keys ...string) silentSessionJSON {
		return silentSessionJSON{ForYouSpaces: spaced(keys...), SessionID: id}
	}
	thread := func(id int64, keys []string, sessions ...silentSessionJSON) silentThreadJSON {
		if sessions == nil {
			sessions = []silentSessionJSON{}
		}
		return silentThreadJSON{ForYouSpaces: spaced(keys...), Sessions: sessions, ThreadID: id}
	}
	build := func() []silentThreadJSON {
		return []silentThreadJSON{
			thread(1, []string{"personal"}, session(11, "personal")),
			thread(2, []string{"personal", "work"}, session(21, "personal"), session(22, "work")),
			thread(3, []string{}, session(31, "personal")),
			thread(4, []string{"work"}, session(41)),
		}
	}
	kept, total := filterSilentThreadsByContext(build(), domain.SpaceKeyAll)
	if len(kept) != 4 || total != 5 {
		t.Fatalf("no filter: %d threads, %d sessions; want 4 and 5", len(kept), total)
	}
	kept, total = filterSilentThreadsByContext(build(), "work")
	if len(kept) != 2 || kept[0].ThreadID != 2 || kept[1].ThreadID != 4 {
		t.Errorf("work: threads %+v, want [2 4] (personal thread gone, untagged thread with only a personal session gone)", kept)
	}
	if total != 2 {
		t.Errorf("work: %d sessions, want 2", total)
	}
	if got := kept[0].Sessions; len(got) != 1 || got[0].SessionID != 22 {
		t.Errorf("work: thread 2 sessions %v, want [22]", got)
	}
}

func TestApplyDeckThreadProjectsAndColors(t *testing.T) {
	t.Parallel()
	items := []DeckInboxItemJSON{
		{ID: 1, ThreadID: 10},
		{ID: 2, ThreadID: 20},
		{ID: 3, ThreadID: 30},
	}
	contexts := map[int64]httpx.ThreadContext{
		10: {Projects: []string{"Odea", "Docs"}},
		20: {Projects: []string{"FallbackProj"}},
		30: {},
	}
	repoSlots := map[string]int{"odea": 3}
	repoColors := map[string]string{"odea": "#336699"}

	applyDeckThreadProjectsAndColors(items, contexts, repoSlots, repoColors)

	if items[0].ContextProjects == nil || len(*items[0].ContextProjects) != 2 || (*items[0].ContextProjects)[0] != "Odea" {
		t.Fatalf("item 0 context_projects = %+v, want [Odea Docs]", items[0].ContextProjects)
	}
	if items[0].ColorSlot == nil || *items[0].ColorSlot != 3 || items[0].ColorHex != "#336699" {
		t.Fatalf("item 0 color = (slot=%v, hex=%q), want (3, #336699)", items[0].ColorSlot, items[0].ColorHex)
	}
	if items[1].ContextProjects == nil || (*items[1].ContextProjects)[0] != "FallbackProj" || items[1].ColorSlot == nil {
		t.Fatalf("item 1 fallback = (projects=%v, slot=%v), want project and deterministic slot", items[1].ContextProjects, items[1].ColorSlot)
	}
	if items[2].ContextProjects != nil || items[2].ColorSlot != nil || items[2].ColorHex != "" {
		t.Fatalf("item 2 without projects must stay unset, got projects=%v slot=%v hex=%q", items[2].ContextProjects, items[2].ColorSlot, items[2].ColorHex)
	}
}
