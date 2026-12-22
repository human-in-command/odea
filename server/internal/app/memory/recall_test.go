package memory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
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

// fakeRecallRecords remembers the reading points it was asked with.
type fakeRecallRecords struct {
	ids       []int64
	pinned    []domain.MemoryPinnedDocument
	messages  []domain.MemoryRecallMessage
	readsFrom []int64
	calls     int
	err       error
}

func (f *fakeRecallRecords) OpenCards(_ context.Context, _, readsFrom int64) ([]int64, error) {
	f.calls++
	f.readsFrom = append(f.readsFrom, readsFrom)
	return f.ids, f.err
}

func (f *fakeRecallRecords) WaitingRequests(_ context.Context, _ domain.Actor, _, readsFrom int64) ([]int64, error) {
	f.calls++
	f.readsFrom = append(f.readsFrom, readsFrom)
	return f.ids, f.err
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
