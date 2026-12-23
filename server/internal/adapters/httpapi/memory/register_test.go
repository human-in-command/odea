package memory

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	memoryapp "odea/server/internal/app/memory"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestRegisterWithoutServiceReturnsNil(t *testing.T) {
	t.Parallel()
	if Register(http.NewServeMux(), nil, nil, nil, nil) != nil {
		t.Fatal("Register without service must return nil")
	}
	if Register(nil, memoryapp.NewService(nil, nil), nil, nil, nil) != nil {
		t.Fatal("Register without mux must return nil")
	}
}

func TestRegisterMountsTheRecallAndTheSearchOnlyWithOne(t *testing.T) {
	t.Parallel()
	svc := memoryapp.NewService(nil, nil)
	for want, search := range map[string]*memoryapp.Search{
		"":                              nil,
		"GET " + apiv3.MemorySearchPath: memoryapp.NewSearch(svc, nil, nil),
	} {
		mux := http.NewServeMux()
		if Register(mux, svc, search, nil, nil) == nil {
			t.Fatal("Register with a service must return its handler")
		}
		if _, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, apiv3.MemorySearchPath, nil)); pattern != want {
			t.Errorf("search mounted as %q, want %q", pattern, want)
		}
		recall := strings.Replace(apiv3.MemoryRecallPath, "{thread_id}", "7", 1)
		if _, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, recall, nil)); pattern != "GET "+apiv3.MemoryRecallPath {
			t.Errorf("recall is mounted as %q", pattern)
		}
	}
}

func TestSearchResponseLeavesOutAnUnknownAuthor(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	next := domain.MemoryCursor{At: at, Kind: domain.MemoryResultKindMessage, ID: 4}
	raw, err := json.Marshal(searchResponse(domain.MemorySearchPage{
		Matches: []domain.MemoryMatch{
			{Kind: domain.MemoryResultKindMessage, ID: 5, ThreadID: 7, ThreadSubject: "Plan", At: at, AuthorAgentID: 1, Text: "le bilan"},
			{Kind: domain.MemoryResultKindMessage, ID: 4, ThreadID: 7, ThreadSubject: "Plan", At: at, AuthorAgentID: 2, Text: "bilan"},
		},
		Joinable: []domain.MemoryJoinable{{ThreadID: 8, Subject: "Open", Matches: 3}},
		Next:     &next,
	}, map[int64]string{1: "helper@host"}))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"results":[` +
		`{"kind":"message","id":5,"thread_id":7,"thread_subject":"Plan","at":"2026-12-01T09:00:00Z","author":"helper@host","excerpt":"le bilan","open":"odea read 7 --since 4"},` +
		`{"kind":"message","id":4,"thread_id":7,"thread_subject":"Plan","at":"2026-12-01T09:00:00Z","excerpt":"bilan","open":"odea read 7 --since 3"}],` +
		`"joinable":[{"thread_id":8,"subject":"Open","matches":3,"join":"odea join 8 \"\u003cwhy\u003e\""}],` +
		`"next":"message:4:1796115600000"}`
	if string(raw) != want {
		t.Errorf("response = %s\nwant %s", raw, want)
	}
}

func TestSearchResponseIsNeverNull(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(searchResponse(domain.MemorySearchPage{}, nil))
	if err != nil || string(raw) != `{"results":[],"joinable":[]}` {
		t.Errorf("response = %s, err %v", raw, err)
	}
}

func TestSearchResponseCarriesDecisionFieldsOnlyOnDecisions(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	card := domain.MemoryMatchFromDecision(domain.MemoryDecision{
		Source: domain.MemoryDecisionSourceCard, ID: 9, ThreadID: 7, At: at,
		Question: "Which storage?", Answer: "Keep the table — ok", Choice: "Keep the table", Words: "ok", Automatic: true,
	})
	register := domain.MemoryMatchFromDecision(domain.MemoryDecision{
		Source: domain.MemoryDecisionSourceRegister, ID: 4, ThreadID: 7, At: at,
		Answer: "Ship it", Choice: "Ship it",
	})
	raw, err := json.Marshal(searchResponse(domain.MemorySearchPage{
		Matches: []domain.MemoryMatch{card, register, {Kind: domain.MemoryResultKindMessage, ID: 5, ThreadID: 7, At: at, Text: "bilan"}},
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"results":[` +
		`{"kind":"decision","id":9,"thread_id":7,"thread_subject":"","at":"2026-12-01T09:00:00Z","excerpt":"Which storage? → Keep the table — ok","open":"odea show-request 9","question":"Which storage?","answer":"Keep the table","answer_text":"ok","automatic":true},` +
		`{"kind":"decision","id":4,"thread_id":7,"thread_subject":"","at":"2026-12-01T09:00:00Z","excerpt":"Ship it","open":"odea decisions 7","answer":"Ship it"},` +
		`{"kind":"message","id":5,"thread_id":7,"thread_subject":"","at":"2026-12-01T09:00:00Z","excerpt":"bilan","open":"odea read 7 --since 4"}],` +
		`"joinable":[]}`
	if string(raw) != want {
		t.Errorf("response = %s\nwant %s", raw, want)
	}
}

// The rendering takes no actor: an agent and the person who reads the same
// decision get the same automatic mark.
func TestSearchResponseMarksAutomaticForEveryReader(t *testing.T) {
	t.Parallel()
	m := domain.MemoryMatchFromDecision(domain.MemoryDecision{
		Source: domain.MemoryDecisionSourceCard, ID: 9, ThreadID: 7, At: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		Question: "Which storage?", Choice: "Keep the table", Automatic: true,
	})
	raw, err := json.Marshal(searchResponse(domain.MemorySearchPage{Matches: []domain.MemoryMatch{m}}, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"automatic":true`) {
		t.Errorf("an automatic decision must carry automatic:true for every reader: %s", raw)
	}
}
