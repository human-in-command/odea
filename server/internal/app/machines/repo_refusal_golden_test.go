package machines

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/server/internal/testgolden"
)

func TestRepositoryRefusalRecordGolden(t *testing.T) {
	t.Parallel()
	docs := []string{
		``,
		`{}`,
		`[1]`,
		`{"repositories": "none", "keep": {"z": 1}}`,
		`{"repositories": [], "repositories_detail": [{"path": "/srv/app"}]}`,
		`{"repositories": ["/srv/app", null, {"path": 3}, {"name": "kept", "path": "/srv/app/", "extra": 1.50}, {"path": "/srv/app"}]}`,
		`{"repositories": [{"name": "other", "path": "/srv/other"}], "models": ["m"]}`,
	}
	var got []json.RawMessage
	for _, doc := range docs {
		repo := &repoApprovalFakeRepo{
			activeTarget:   machinesports.MachineOwnerTarget{MachineID: 10, MachineName: "devbox", OwnerUserID: 2},
			choiceStateErr: domain.ErrNotFound,
			installRow:     machinesports.MachineInstallationCapsRow{ID: 42, MachineID: 10, Tool: "codex", Capabilities: []byte(doc)},
		}
		svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		if _, err := svc.RecordRepositoryApprovalRefusal(context.Background(), RepoApprovalRefusalInput{
			ActorUserID: 2, ActorMachineID: 10, Tool: "codex", RawPath: "/srv/app",
			Now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
		}); err != nil {
			t.Fatal(err)
		}
		got = append(got, testgolden.Stored(t, repo.updatedCaps))
	}
	testgolden.Assert(t, "repository_refusal_recorded", got)
}
