package incidents

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type stubIncidentRepo struct {
	inserted []domain.ConnectorIncident
	listed   []domain.ConnectorIncident
	lastFilt domain.IncidentFilter
	nextID   int64
}

func (r *stubIncidentRepo) InsertIncidents(_ context.Context, in []domain.ConnectorIncident) ([]domain.ConnectorIncident, error) {
	out := make([]domain.ConnectorIncident, 0, len(in))
	for _, item := range in {
		r.nextID++
		item.ID = r.nextID
		r.inserted = append(r.inserted, item)
		out = append(out, item)
	}
	return out, nil
}

func (r *stubIncidentRepo) InsertIncidentIfAbsentForSession(_ context.Context, inc domain.ConnectorIncident) (*domain.ConnectorIncident, bool, error) {
	for _, existing := range r.inserted {
		if existing.SessionID != nil && *existing.SessionID == *inc.SessionID && existing.Kind == inc.Kind {
			return nil, false, nil
		}
	}
	r.nextID++
	inc.ID = r.nextID
	r.inserted = append(r.inserted, inc)
	saved := inc
	return &saved, true, nil
}

func (r *stubIncidentRepo) ListIncidents(_ context.Context, filter domain.IncidentFilter) ([]domain.ConnectorIncident, error) {
	r.lastFilt = filter
	return r.listed, nil
}

func (r *stubIncidentRepo) CountRecentSessionIncidents(_ context.Context, _ time.Time, _ []string) ([]domain.SessionIncidentCount, error) {
	return nil, nil
}

func (r *stubIncidentRepo) HasRecentStuckAlert(_ context.Context, _ int64, _ string, _ time.Time) (bool, error) {
	return false, nil
}

func (r *stubIncidentRepo) FindReportedSession(_ context.Context, machineID, number int64, reference string) (*domain.IncidentSession, error) {
	if machineID == 7 && (number == 12 || reference == "key-12") {
		return &domain.IncidentSession{ID: 12, Code: "nalvo", Key: "key-12"}, nil
	}
	return nil, nil
}

type stubIncidentMetrics struct {
	calls int
}

func (m *stubIncidentMetrics) IncConnectorIncident(_, _ string) { m.calls++ }
func (m *stubIncidentMetrics) IncStuckSession(_ string)         {}

func TestServiceIngestAndRecordOnce(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	repo := &stubIncidentRepo{}
	metrics := &stubIncidentMetrics{}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	svc := NewService(repo, clk, logger, metrics)

	actor := domain.Actor{
		Kind:        domain.ActorMachine,
		UserID:      42,
		MachineName: "workstation",
	}

	empty, err := svc.Ingest(context.Background(), actor, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty ingest = (%v, %v), want ([], nil)", empty, err)
	}

	saved, err := svc.Ingest(context.Background(), actor, []domain.ConnectorIncident{
		{Kind: domain.IncidentKindShimError, Severity: "error", SessionCode: "s1"},
	})
	if err != nil || len(saved) != 1 {
		t.Fatalf("ingest = (%d, %v), want (1, nil)", len(saved), err)
	}
	if saved[0].Machine != "workstation" || saved[0].OwnerUserID == nil || *saved[0].OwnerUserID != 42 {
		t.Fatalf("unexpected normalized incident: %+v", saved[0])
	}
	if metrics.calls != 1 {
		t.Fatalf("metrics calls = %d, want 1", metrics.calls)
	}

	if rec, ok, err := svc.RecordOnceForSession(context.Background(), actor, domain.ConnectorIncident{Kind: domain.IncidentKindConfigDrift}); err != nil || ok || rec != nil {
		t.Fatalf("no session number RecordOnce = (%v, %v, %v), want (nil, false, nil)", rec, ok, err)
	}

	number := int64(3)
	if _, ok, err := svc.RecordOnceForSession(context.Background(), actor, domain.ConnectorIncident{
		Kind:        domain.IncidentKindConfigDrift,
		SessionID:   &number,
		SessionCode: "s1",
	}); err != nil || !ok {
		t.Fatalf("first RecordOnce = (%v, %v), want (true, nil)", ok, err)
	}
	if _, ok, err := svc.RecordOnceForSession(context.Background(), actor, domain.ConnectorIncident{
		Kind:        domain.IncidentKindConfigDrift,
		SessionID:   &number,
		SessionCode: "s1",
	}); err != nil || ok {
		t.Fatalf("duplicate RecordOnce = (%v, %v), want (false, nil)", ok, err)
	}

	if _, err := svc.List(context.Background(), actor, domain.IncidentFilter{
		Kind:        "  shim_error ",
		Severity:    " error ",
		SessionCode: " s1 ",
	}); err != nil {
		t.Fatalf("List: %v", err)
	}
	if repo.lastFilt.Kind != "shim_error" || repo.lastFilt.Severity != "error" || repo.lastFilt.SessionCode != "s1" {
		t.Fatalf("untrimmed filter: %+v", repo.lastFilt)
	}
	if repo.lastFilt.OwnerUserID == nil || *repo.lastFilt.OwnerUserID != actor.UserID {
		t.Fatalf("expected OwnerUserID=%d, got %v", actor.UserID, repo.lastFilt.OwnerUserID)
	}

	admin := domain.Actor{Kind: domain.ActorOperator, UserID: 99, PlatformAdmin: true}
	if _, err := svc.List(context.Background(), admin, domain.IncidentFilter{}); err != nil {
		t.Fatalf("List as admin: %v", err)
	}
	if repo.lastFilt.OwnerUserID == nil || *repo.lastFilt.OwnerUserID != 99 {
		t.Fatalf("expected admin OwnerUserID=99, got %v", repo.lastFilt.OwnerUserID)
	}
}

func TestIngestAttachesOnlyAVerifiedSession(t *testing.T) {
	t.Parallel()

	svc := NewService(&stubIncidentRepo{}, ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), nil)
	number, foreign := int64(12), int64(99)
	cases := []struct {
		name     string
		reported domain.ConnectorIncident
		want     int64
		code     string
	}{
		{"number", domain.ConnectorIncident{SessionID: &number}, 12, "nalvo"},
		{"number of another machine", domain.ConnectorIncident{SessionID: &foreign, SessionCode: "nalvo"}, 0, "nalvo"},
		{"older wake failure", domain.ConnectorIncident{SessionCode: "key-12", Details: []byte(`{"session_id":12}`)}, 12, "nalvo"},
		{"older empty turn", domain.ConnectorIncident{SessionCode: "key-12"}, 12, "nalvo"},
		{"empty turn", domain.ConnectorIncident{Details: []byte(`{"session_key":"key-12"}`)}, 12, "nalvo"},
		{"no claim", domain.ConnectorIncident{}, 0, ""},
	}
	for _, tc := range cases {
		saved, err := svc.Ingest(context.Background(), domain.Actor{Kind: domain.ActorMachine, MachineID: 7}, []domain.ConnectorIncident{tc.reported})
		if err != nil || len(saved) != 1 {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var got int64
		if saved[0].SessionID != nil {
			got = *saved[0].SessionID
		}
		if got != tc.want || saved[0].SessionCode != tc.code {
			t.Errorf("%s: session %d %q, want %d %q", tc.name, got, saved[0].SessionCode, tc.want, tc.code)
		}
	}
}
