package runtime

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	runtimeports "odea/server/internal/ports/runtime"
)

func TestSessionCapabilitiesGolden(t *testing.T) {
	for _, c := range []struct {
		name, present, missing string
		kinds                  map[string]string
		want                   string
	}{
		{"nested", `{"b":{"z":1,"a":[2.5,null]},"a":true}`, `{"c":"why"}`, map[string]string{"c": "unsupported", "d": "?"}, `{"missing":{"c":"why"},"missing_kinds":{"c":"unsupported"},"present":{"a":true,"b":{"a":[2.5,null],"z":1}},"version":"2.1"}`},
		{"present only", `{"a":{}}`, `null`, nil, `{"missing":null,"present":{"a":{}},"version":"2.1"}`},
		{"empty", `{}`, `{}`, nil, ""},
	} {
		var it ConnectorSessionMetricInput
		if err := json.Unmarshal([]byte(c.present), &it.Present); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(c.missing), &it.Missing); err != nil {
			t.Fatal(err)
		}
		if got := string(marshalSessionCapabilities(it.Present, it.Missing, c.kinds, "2.1")); got != c.want {
			t.Errorf("%s: capabilities changed:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
}

type auditRecorder struct {
	runtimeports.PermissionRepository
	details []string
	request domain.PermissionRequest
}

func (r *auditRecorder) RecordAuditLog(_ context.Context, e domain.AuditLogEntry) error {
	r.details = append(r.details, string(e.Details))
	return nil
}

func (r *auditRecorder) GetPermissionOwner(context.Context, string) (int64, error) {
	return 1, nil
}

func (r *auditRecorder) ClosePermissionRequest(context.Context, string, int64, string, string, time.Time) (bool, error) {
	return true, nil
}

func (r *auditRecorder) DecidePermissionRequest(context.Context, string, string, string, string, string, time.Time) (domain.PermissionRequest, error) {
	return r.request, nil
}

func (r *auditRecorder) GetPermissionRequest(context.Context, string) (domain.PermissionRequest, error) {
	return r.request, nil
}

type openRequests struct {
	runtimeports.PermissionRequestLifecycleRepository
	requests []domain.PermissionRequest
}

func (r *openRequests) ListOpenPermissionRequestsBatch(_ context.Context, sessionIDs []int64) (map[int64][]domain.PermissionRequest, error) {
	out := make(map[int64][]domain.PermissionRequest, len(sessionIDs))
	for _, sid := range sessionIDs {
		out[sid] = r.requests
	}
	return out, nil
}

func TestPermissionAuditDetailsGolden(t *testing.T) {
	ctx, now, sessionID := context.Background(), time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC), int64(601)
	pr := domain.PermissionRequest{ID: 3, RequestID: "req-1", SessionID: sessionID, MachineID: 10, Tool: "Bash",
		InputSHA256: "abc", State: "open", ExpiresOn: now.Add(-time.Minute)}
	rec := &auditRecorder{request: pr}
	svc := NewService(stubTxManager{}, Stores{Permissions: rec}, stubSessions{sessionID: {OwnerUserID: 1, MachineID: 10}}, nil,
		&recordingEventBus{}, &stubClock{now: now}, quietNeighbours{}, quietNeighbours{})
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10}

	svc.recordPermissionRefusal(ctx, owner, pr, "allow", "def", now, "expired", true)
	if _, err := svc.decidePermissionInTx(ctx, owner, pr, "denied", "deny", "", "abc", now); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteConnectorPermission(ctx, machine, "req-1", " Withdrawn "); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.closeDuePermissionRequest(ctx, pr); err != nil {
		t.Fatal(err)
	}
	svc.stores.PermissionLifecycle = &openRequests{requests: []domain.PermissionRequest{pr}}
	since := now
	if _, err := svc.closeAnsweredPermissionRequests(ctx, []domain.PermissionRequest{pr}, &since, now); err != nil {
		t.Fatal(err)
	}
	want := []string{`{"decision":"allow","input_sha256":"abc","input_sha256_seen":"def","refusal":"expired","request_id":"req-1","session_id":601,"tool":"Bash"}`, `{"by":"server","request_id":"req-1","state":"expired"}`, `{"decision":"deny","input_sha256":"abc","input_sha256_seen":"abc","reason":"","request_id":"req-1","session_id":601,"state":"denied","tool":"Bash"}`, `{"by":"connector","reason":"withdrawn","request_id":"req-1","state":"cancelled"}`, `{"by":"odea","reason":"expired","request_id":"req-1","state":"expired"}`, `{"by":"activity","request_id":"req-1","state":"answered_elsewhere"}`}
	if len(rec.details) != len(want) {
		t.Fatalf("audit lines = %d %v, want %d", len(rec.details), rec.details, len(want))
	}
	for i := range want {
		if rec.details[i] != want[i] {
			t.Errorf("audit %d changed:\n got  %s\n want %s", i, rec.details[i], want[i])
		}
	}
}
