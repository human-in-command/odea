package machines

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type inlineTx struct{ ports.TxManager }

func (inlineTx) WithinTx(ctx context.Context, run func(context.Context) error) error { return run(ctx) }

type heldCommands struct {
	sets  []domain.ProjectCommandSet
	lists int
	last  int64
}

func (h *heldCommands) LockMachineForProjectCommands(context.Context, int64) (int64, error) {
	return 1, nil
}

func (h *heldCommands) ListProjectCommandSets(context.Context, int64) ([]domain.ProjectCommandSet, error) {
	h.lists++
	return slices.Clone(h.sets), nil
}

func (h *heldCommands) SaveProjectCommandSet(_ context.Context, set domain.ProjectCommandSet) (int64, error) {
	index := slices.IndexFunc(h.sets, func(held domain.ProjectCommandSet) bool { return held.Folder == set.Folder })
	if index >= 0 {
		h.sets[index] = set
		return set.ID, nil
	}
	h.last++
	set.ID = h.last
	h.sets = append(h.sets, set)
	return set.ID, nil
}

func (h *heldCommands) CountUnapprovedProjectCommands(context.Context, int64) (map[int64]int, error) {
	return nil, nil
}

func (h *heldCommands) DeleteProjectCommandSet(_ context.Context, setID int64) error {
	h.sets = slices.DeleteFunc(h.sets, func(set domain.ProjectCommandSet) bool { return set.ID == setID })
	return nil
}

func TestFoldersOfOneProjectShareOneRecordedSet(t *testing.T) {
	store := &heldCommands{}
	service := &Service{stores: Stores{Tx: inlineTx{}, ProjectCommands: store}}
	actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 7}
	now := time.Unix(0, 0).Add(100 * 24 * time.Hour)
	entry := func(folder, command string) apiv3.ProjectCommandsEntry {
		return apiv3.ProjectCommandsEntry{Project: "/repo", Folder: folder,
			Commands: []apiv3.ProjectCommand{{Server: "tracker", Command: command}}}
	}
	report := func(seenAt time.Time, entries ...apiv3.ProjectCommandsEntry) []apiv3.ProjectCommandsVerdict {
		t.Helper()
		verdicts, err := service.ReportProjectCommands(context.Background(), actor,
			apiv3.ProjectCommandsReport{Projects: entries}, seenAt)
		if err != nil || len(verdicts) != len(entries) {
			t.Fatalf("verdicts = %v, %v", verdicts, err)
		}
		return verdicts
	}
	entries := []apiv3.ProjectCommandsEntry{entry("/repo", "print-key")}
	for index := range 10 {
		entries = append(entries, entry("/repo/tree"+strconv.Itoa(index), "print-key"))
	}
	report(now, entries...)
	if len(store.sets) != 1 || store.lists != 1 {
		t.Fatalf("sets = %d, reads = %d", len(store.sets), store.lists)
	}
	store.sets[0].ApprovedAt = &now

	verdicts := report(now, entry("/repo/other", "print-other"), entry("/repo/again", "print-key"))
	if verdicts[0].State == apiv3.ProjectCommandsApproved || verdicts[1].State != apiv3.ProjectCommandsApproved {
		t.Fatalf("verdicts = %+v", verdicts)
	}
	if len(store.sets) != 2 || store.sets[0].State() != apiv3.ProjectCommandsApproved {
		t.Fatalf("sets = %+v", store.sets)
	}

	report(now.Add(31*24*time.Hour), entry("/repo", "print-key"))
	if len(store.sets) != 1 || store.sets[0].Folder != "/repo" {
		t.Fatalf("after a month = %+v", store.sets)
	}
}
