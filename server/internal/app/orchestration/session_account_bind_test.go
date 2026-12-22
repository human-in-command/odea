package orchestration

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type metricBindStubRepo struct {
	orchestrationports.ConnectorBatchRepository
	orchestrationports.ConnectorTelemetryRepository
	orchestrationports.InstallationRepository
	guards        map[int64]orchestrationports.ConnectorSessionGuard
	installations []domain.Installation
	batchRecs     []domain.SessionMetricRecord
}

func (r *metricBindStubRepo) GetUserAutoSuccessorConfig(context.Context, int64) (domain.UserAutoSuccessorConfig, error) {
	return domain.UserAutoSuccessorConfig{}, nil
}

func (r *metricBindStubRepo) GetConnectorSessionGuards(context.Context, []int64) (map[int64]orchestrationports.ConnectorSessionGuard, error) {
	return r.guards, nil
}

func (r *metricBindStubRepo) ListSessionMeasures(_ context.Context, ids []int64) ([]domain.SessionMeasure, error) {
	out := make([]domain.SessionMeasure, 0, len(ids))
	for _, id := range ids {
		used, limit, at := int(id)*1000, 10000, time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
		out = append(out, domain.SessionMeasure{
			SessionID: id, AgentType: "opencode", ContextUsed: &used, ContextMax: &limit, MeasuredAt: &at,
		})
	}
	return out, nil
}

func (r *metricBindStubRepo) UpsertActivityMinutesBatch(context.Context, []domain.ActivityMinuteRecord) error {
	return nil
}

func (r *metricBindStubRepo) ListInstallationsByMachine(context.Context, int64) ([]domain.Installation, error) {
	return r.installations, nil
}

func (r *metricBindStubRepo) UpsertSessionMetricsBatch(_ context.Context, recs []domain.SessionMetricRecord) error {
	r.batchRecs = append(r.batchRecs, recs...)
	return nil
}

func TestPutConnectorSessionMetricsBindsUnboundAccounts(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 5, MachineName: "box"}
	existingAcc := int64(999)
	instID := int64(20)

	repo := &metricBindStubRepo{
		guards: map[int64]orchestrationports.ConnectorSessionGuard{
			1: {SessionID: 1, MachineID: 5, Adapter: "opencode", AgentType: "opencode"},
			2: {SessionID: 2, MachineID: 5, Adapter: "opencode", AgentType: "opencode", InstallationID: &instID, ToolAccountID: &existingAcc},
			3: {SessionID: 3, MachineID: 5, Adapter: "opencode", AgentType: "opencode"},
			4: {SessionID: 4, MachineID: 5, Adapter: "opencode", AgentType: "opencode"},
		},
		installations: []domain.Installation{
			{
				ID:        instID,
				MachineID: 5,
				Tool:      "opencode",
				Accounts: []domain.InstallationAccount{
					{InstallationID: instID, ToolAccountID: 201, Models: []byte(`["opencode/muse-ember-1.1-free"]`)},
					{InstallationID: instID, ToolAccountID: 202, Models: []byte(`[{"id":"openrouter/openrouter/free"},{"id":"shared/model"}]`)},
					{InstallationID: instID, ToolAccountID: 203, Models: []byte(`[{"id":"shared/model"}]`)},
				},
			},
		},
	}

	svc := NewService(stubTxManager{}, Stores{
		ConnectorBatch:     repo,
		ConnectorTelemetry: repo,
		Installations:      repo,
	}, nil, nil, nil, nil, &stubClock{now: now})

	acks, err := svc.PutConnectorSessionMetrics(context.Background(), actor, []ConnectorSessionMetricInput{
		{SessionID: 1, Tool: "opencode", Model: "openrouter/openrouter/free"},
		{SessionID: 2, Tool: "opencode", Model: "opencode/muse-ember-1.1-free"},
		{SessionID: 3, Tool: "opencode", Model: "shared/model"},
		{SessionID: 4, Tool: "opencode", Model: "auto"},
	})
	if err != nil {
		t.Fatalf("PutConnectorSessionMetrics: %v", err)
	}
	if len(acks) != 4 || len(repo.batchRecs) != 4 {
		t.Fatalf("unexpected acks=%d recs=%d", len(acks), len(repo.batchRecs))
	}

	byID := make(map[int64]domain.SessionMetricRecord, len(repo.batchRecs))
	for _, rec := range repo.batchRecs {
		byID[rec.SessionID] = rec
	}

	// Session 1: unbound -> resolved installation 20 and account 202.
	if byID[1].InstallationID == nil || *byID[1].InstallationID != instID || byID[1].ToolAccountID == nil || *byID[1].ToolAccountID != 202 {
		t.Fatalf("session 1 binding = (%v, %v), want (20, 202)", byID[1].InstallationID, byID[1].ToolAccountID)
	}
	// Session 2: already bound -> never proposes overwriting tool_account_id.
	if byID[2].ToolAccountID != nil || byID[2].InstallationID != nil {
		t.Fatalf("session 2 should leave binding nil, got (%v, %v)", byID[2].InstallationID, byID[2].ToolAccountID)
	}
	// Session 3: ambiguous shared model -> resolves installation_id but leaves tool_account_id nil.
	if byID[3].InstallationID == nil || *byID[3].InstallationID != instID || byID[3].ToolAccountID != nil {
		t.Fatalf("session 3 binding = (%v, %v), want (20, nil)", byID[3].InstallationID, byID[3].ToolAccountID)
	}
	// Session 4: "auto" -> leaves both nil.
	if byID[4].InstallationID != nil || byID[4].ToolAccountID != nil {
		t.Fatalf("session 4 binding = (%v, %v), want (nil, nil)", byID[4].InstallationID, byID[4].ToolAccountID)
	}
}
