package memory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

type fakeContent struct {
	readsFrom int64
	err       error
}

func (f fakeContent) AuthorizeThreadContent(_ context.Context, _ domain.Actor, threadID int64) (domain.Thread, domain.ThreadReadAccess, error) {
	if f.err != nil {
		return domain.Thread{}, domain.NoThreadReadAccess(), f.err
	}
	return domain.Thread{ID: threadID, Subject: "Subject", Goal: "Goal", State: "open"},
		domain.ThreadReadAccess{Level: domain.ThreadReadParticipant, ReadsFrom: f.readsFrom}, nil
}

type fakeRecallRecords struct {
	ids         []int64
	pinned      []domain.MemoryPinnedDocument
	messages    []domain.MemoryRecallMessage
	readsFrom   []int64
	noteDeposit *time.Time
	noteCalls   []int64
	calls       int
	err         error
}

func (f *fakeRecallRecords) OpenCards(_ context.Context, _, readsFrom int64) ([]int64, error) {
	f.calls++
	f.readsFrom = append(f.readsFrom, readsFrom)
	return f.ids, f.err
}

func (f *fakeRecallRecords) WaitingRequests(_ context.Context, _ domain.Actor, _, readsFrom int64) ([]domain.OpenRequestResume, error) {
	f.calls++
	f.readsFrom = append(f.readsFrom, readsFrom)
	var requests []domain.OpenRequestResume
	for _, id := range f.ids {
		requests = append(requests, domain.OpenRequestResume{ID: id})
	}
	return requests, f.err
}

func (f *fakeRecallRecords) PinnedDocuments(context.Context, domain.Actor, int64) ([]domain.MemoryPinnedDocument, error) {
	f.calls++
	return f.pinned, f.err
}

func (f *fakeRecallRecords) LatestMessages(_ context.Context, _, _, readsFrom int64, _ int) ([]domain.MemoryRecallMessage, error) {
	f.calls++
	f.readsFrom = append(f.readsFrom, readsFrom)
	return f.messages, f.err
}

func (f *fakeRecallRecords) SuccessorNoteDeposit(_ context.Context, sessionID int64) (*time.Time, error) {
	f.noteCalls = append(f.noteCalls, sessionID)
	if f.err != nil {
		return nil, f.err
	}
	return f.noteDeposit, nil
}

// fakeRecallDecisions answers the recall reads; the embedded source covers the rest
// of the port.
type fakeRecallDecisions struct {
	memoryports.DecisionSource
	list []domain.MemoryDecision
	err  error
}

func (f fakeRecallDecisions) ThreadDecisions(context.Context, domain.Actor, int64, int) ([]domain.MemoryDecision, error) {
	return f.list, f.err
}

func (f fakeRecallDecisions) ProjectDecisions(context.Context, domain.Actor, int64, int) ([]domain.MemoryDecision, error) {
	return f.list, f.err
}

func TestRecallStaysUnderTheCap(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("long text é ", 20000)
	records := &fakeRecallRecords{}
	decisions := fakeRecallDecisions{}
	for i := int64(1); i <= 200; i++ {
		records.ids = append(records.ids, i)
		records.pinned = append(records.pinned, domain.MemoryPinnedDocument{ID: i, Title: huge, Version: 1, Runes: 100000})
		records.messages = append(records.messages, domain.MemoryRecallMessage{ID: i, Kind: "message", Author: huge, Content: huge})
		decisions.list = append(decisions.list, domain.MemoryDecision{Source: domain.MemoryDecisionSourceCard, ID: i, Question: huge, Answer: huge})
	}
	svc := NewService(nil, decisions).WithRecall(fakeContent{}, records)
	got, err := svc.Recall(context.Background(), domain.Actor{}, 7)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got.Text); n > domain.MemoryRecallMaxRunes {
		t.Fatalf("recall of %d characters", n)
	}
	if got.ThreadID != 7 || len(got.Cut) == 0 {
		t.Fatalf("recall of thread %d, cut %v", got.ThreadID, got.Cut)
	}
}

func TestRecallReadsFromTheReadingPoint(t *testing.T) {
	t.Parallel()
	records := &fakeRecallRecords{}
	svc := NewService(nil, fakeRecallDecisions{}).WithRecall(fakeContent{readsFrom: 40}, records)
	if _, err := svc.Recall(context.Background(), domain.Actor{}, 7); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(records.readsFrom, []int64{40, 40, 40}) {
		t.Fatalf("reading points %v", records.readsFrom)
	}
}

func TestRecallRefusalReadsNothing(t *testing.T) {
	t.Parallel()
	refusal := domain.NotFound("not_found", "Thread 7 was not found.", "Verify the thread ID and retry.")
	records := &fakeRecallRecords{}
	svc := NewService(nil, fakeRecallDecisions{}).WithRecall(fakeContent{err: refusal}, records)
	if _, err := svc.Recall(context.Background(), domain.Actor{}, 7); !errors.Is(err, refusal) {
		t.Fatalf("error %v, want the refusal of the thread read", err)
	}
	if records.calls != 0 {
		t.Fatalf("%d reads after a refusal", records.calls)
	}
}

func TestRecallNeverPassesAFailureOffAsEmpty(t *testing.T) {
	t.Parallel()
	boom := errors.New("storage down")
	for name, svc := range map[string]*Service{
		"no decision source": NewService(nil, nil).WithRecall(fakeContent{}, &fakeRecallRecords{}),
		"no records":         NewService(nil, fakeRecallDecisions{}).WithRecall(fakeContent{}, nil),
		"not wired":          NewService(nil, fakeRecallDecisions{}),
		"decisions failing":  NewService(nil, fakeRecallDecisions{err: boom}).WithRecall(fakeContent{}, &fakeRecallRecords{}),
		"records failing":    NewService(nil, fakeRecallDecisions{}).WithRecall(fakeContent{}, &fakeRecallRecords{err: boom}),
	} {
		if got, err := svc.Recall(context.Background(), domain.Actor{}, 7); err == nil || got.Text != "" {
			t.Errorf("%s: (%q, %v), want an error and no text", name, got.Text, err)
		}
	}
}

// A session that took over another reads, in its recall, which thread
// decisions came after its handoff note; a caller that is not such a session
// reads no such line and the note deposit is not even asked for (#2116).
func TestRecallTellsASuccessorTheDecisionsSinceItsNote(t *testing.T) {
	t.Parallel()
	noteAt := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	decisions := fakeRecallDecisions{list: []domain.MemoryDecision{
		{Source: domain.MemoryDecisionSourceCard, ID: 1, At: noteAt.Add(-48 * time.Hour), Answer: "old"},
		{Source: domain.MemoryDecisionSourceCard, ID: 2, At: noteAt.Add(2 * time.Hour), Answer: "new 2"},
		{Source: domain.MemoryDecisionSourceRegister, ID: 3, At: noteAt.Add(30 * time.Hour), Answer: "new 3"},
	}}
	for name, tc := range map[string]struct {
		actor   domain.Actor
		records *fakeRecallRecords
		want    string
	}{
		"successor session": {
			actor:   domain.Actor{Kind: domain.ActorSession, SessionID: 55},
			records: &fakeRecallRecords{noteDeposit: &noteAt},
			want:    "Since the handoff note: 2 new decisions (#3, #2)",
		},
		"session without a note": {
			actor:   domain.Actor{Kind: domain.ActorSession, SessionID: 55},
			records: &fakeRecallRecords{},
			want:    "",
		},
	} {
		svc := NewService(nil, decisions).WithRecall(fakeContent{}, tc.records)
		got, err := svc.Recall(context.Background(), tc.actor, 7)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got.Text, "Since the handoff note") != (tc.want != "") {
			t.Errorf("%s: since-note line in recall, want %q;\n%s", name, tc.want, got.Text)
		}
		if tc.want != "" && !strings.Contains(got.Text, tc.want) {
			t.Errorf("%s: want line %q in:\n%s", name, tc.want, got.Text)
		}
		if !slices.Equal(tc.records.noteCalls, []int64{55}) {
			t.Errorf("%s: note deposit asked for %v, want [55]", name, tc.records.noteCalls)
		}
	}
	// A caller that is not a session never triggers the note read.
	records := &fakeRecallRecords{noteDeposit: &noteAt}
	svc := NewService(nil, decisions).WithRecall(fakeContent{}, records)
	got, err := svc.Recall(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 7)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Text, "Since the handoff note") {
		t.Errorf("a human reads a since-note line:\n%s", got.Text)
	}
	if len(records.noteCalls) != 0 {
		t.Errorf("note deposit asked for %v, want none", records.noteCalls)
	}
}

// A successor whose every readable decision predates its note reads no line,
// and a failing note read fails the recall rather than passing for empty.
func TestRecallNoteEdgeCases(t *testing.T) {
	t.Parallel()
	noteAt := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	old := fakeRecallDecisions{list: []domain.MemoryDecision{
		{Source: domain.MemoryDecisionSourceCard, ID: 1, At: noteAt.Add(-24 * time.Hour), Answer: "old"},
	}}
	svc := NewService(nil, old).WithRecall(fakeContent{}, &fakeRecallRecords{noteDeposit: &noteAt})
	got, err := svc.Recall(context.Background(), domain.Actor{Kind: domain.ActorSession, SessionID: 55}, 7)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Text, "Since the handoff note") {
		t.Errorf("no decision since the note, yet a line:\n%s", got.Text)
	}
	boom := errors.New("storage down")
	svc = NewService(nil, fakeRecallDecisions{}).WithRecall(fakeContent{}, &fakeRecallRecords{err: boom})
	if got, err := svc.Recall(context.Background(), domain.Actor{Kind: domain.ActorSession, SessionID: 55}, 7); err == nil || got.Text != "" {
		t.Errorf("failing note read: (%q, %v), want an error and no text", got.Text, err)
	}
}
