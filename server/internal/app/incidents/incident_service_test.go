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
		if existing.SessionCode == inc.SessionCode && existing.Kind == inc.Kind {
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

func (r *stubIncidentRepo) HasRecentStuckAlert(_ context.Context, _, _ string, _ time.Time) (bool, error) {
	return false, nil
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
		t.Fatalf("empty session code RecordOnce = (%v, %v, %v), want (nil, false, nil)", rec, ok, err)
	}

	// Deduplicates per (session_code, kind).
	if _, ok, err := svc.RecordOnceForSession(context.Background(), actor, domain.ConnectorIncident{
		Kind:        domain.IncidentKindConfigDrift,
		SessionCode: "s1",
	}); err != nil || !ok {
		t.Fatalf("first RecordOnce = (%v, %v), want (true, nil)", ok, err)
	}
	if _, ok, err := svc.RecordOnceForSession(context.Background(), actor, domain.ConnectorIncident{
		Kind:        domain.IncidentKindConfigDrift,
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
