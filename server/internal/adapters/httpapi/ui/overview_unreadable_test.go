package ui

import (
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// A thread or a session whose project could not be read stays hidden under a space filter:
// the overview must not show what the filter had to hide.
func TestOverviewFilterHidesAnUnreadableProject(t *testing.T) {
	var thread overviewThread
	thread.ID = 1
	setThreadContextFields(&thread, httpx.ThreadContext{Spaces: domain.SpaceSet{Unreadable: true}})

	var session OverviewSession
	session.SessionID = 2
	session.Code = "s2"
	session.IsMine = true
	setOverviewSessionSpaces(&session, domain.SpaceSet{Unreadable: true})

	payload := &OverviewResponse{}
	payload.Window.Threads = []overviewThread{thread}
	payload.Window.Sessions = []OverviewSession{session}
	filterOverviewByContext(payload, "work", nil)
	if len(payload.Window.Threads) != 0 {
		t.Fatalf("an unreadable thread is shown under the work filter: %+v", payload.Window.Threads)
	}
	if len(payload.Window.Sessions) != 0 {
		t.Fatalf("an unreadable session is shown under the work filter: %+v", payload.Window.Sessions)
	}
}

// Without a filter the same unreadable thread stays in the overview.
func TestOverviewUnfilteredKeepsAnUnreadableProject(t *testing.T) {
	var thread overviewThread
	thread.ID = 1
	setThreadContextFields(&thread, httpx.ThreadContext{Spaces: domain.SpaceSet{Unreadable: true}})
	kept, _, threads := filterOverviewThreads([]overviewThread{thread}, domain.SpaceKeyAll)
	if !kept[1] || len(threads) != 1 {
		t.Fatalf("an unreadable thread leaves the unfiltered overview: kept=%v threads=%d", kept, len(threads))
	}
}
