package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestMachineLoadRepoStoresEachMinuteOnce(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email) VALUES ('loadowner', 'Owner', 'loadowner@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	machines := map[string]int64{}
	for _, name := range []string{"loadbox-a", "loadbox-b", "loadbox-c"} {
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, $2, 'machine') RETURNING id
		`, userID, name).Scan(&id); err != nil {
			t.Fatalf("seed machine %s: %v", name, err)
		}
		machines[name] = id
	}
	machineA, machineB, machineC := machines["loadbox-a"], machines["loadbox-b"], machines["loadbox-c"]

	repo := postgres.NewMachineLoadRepo(pool)
	cpu := 42.0
	count := 8
	used := int64(1 << 30)
	total := int64(4 << 30)
	minute := time.Date(2026, 12, 22, 20, 13, 0, 0, time.UTC)
	batch := []domain.MachineLoadSample{{
		Minute: minute, CPUPercent: &cpu, CPUCount: &count, MemoryUsedBytes: &used, MemoryTotalBytes: &total,
		GPUs: []apiv3.MachineLoadGPU{{Index: 0, Name: "RTX", MemoryUsedBytes: &used}},
	}}

	if n, err := repo.AddMachineLoad(ctx, machineA, batch); err != nil || n != 1 {
		t.Fatalf("first write: accepted=%d err=%v", n, err)
	}
	if n, err := repo.AddMachineLoad(ctx, machineA, batch); err != nil || n != 0 {
		t.Fatalf("same minute twice: accepted=%d err=%v, want 0", n, err)
	}
	if n, err := repo.AddMachineLoad(ctx, machineB, []domain.MachineLoadSample{{Minute: minute}}); err != nil || n != 1 {
		t.Fatalf("machine B write: accepted=%d err=%v", n, err)
	}
	old := domain.MachineLoadSample{Minute: minute.Add(-6 * time.Hour), CPUPercent: &cpu}
	if n, err := repo.AddMachineLoad(ctx, machineA, []domain.MachineLoadSample{old}); err != nil || n != 1 {
		t.Fatalf("old minute of A: accepted=%d err=%v", n, err)
	}
	if n, err := repo.AddMachineLoad(ctx, machineC, []domain.MachineLoadSample{old}); err != nil || n != 1 {
		t.Fatalf("machine C old minute: accepted=%d err=%v", n, err)
	}

	got, err := repo.ListMachineLoad(ctx, []int64{machineA, machineB, machineC}, minute.Add(-10*time.Minute))
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	a := got[machineA]
	if len(a) != 1 || !a[0].Minute.Equal(minute) {
		t.Fatalf("machine A minutes = %+v, want only the window minute", a)
	}
	if a[0].CPUCount == nil || *a[0].CPUCount != 8 || len(a[0].GPUs) != 1 || a[0].GPUs[0].Name != "RTX" {
		t.Fatalf("figures did not round-trip: %+v", a[0])
	}
	if a[0].GPUs[0].Percent != nil || a[0].GPUs[0].MemoryTotalBytes != nil {
		t.Fatalf("an unread GPU figure must stay nil: %+v", a[0].GPUs[0])
	}
	if c := got[machineC]; len(c) != 1 || !c[0].Minute.Equal(minute.Add(-6*time.Hour)) {
		t.Fatalf("machine C minutes = %+v, want its only (latest, old) minute", c)
	}
	if b := got[machineB]; len(b) != 1 || b[0].CPUPercent != nil || b[0].CPUCount != nil {
		t.Fatalf("machine B minutes = %+v, an unread figure must stay nil", b)
	}
}
