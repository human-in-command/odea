package testpg

import (
	"fmt"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"odea/server/db/migrations"
)

func TestSortedMigrationNames(t *testing.T) {
	fakeFS := fstest.MapFS{
		"000010_ten.sql":   &fstest.MapFile{Data: []byte("SELECT 10;")},
		"000002_two.sql":   &fstest.MapFile{Data: []byte("SELECT 2;")},
		"000001_one.sql":   &fstest.MapFile{Data: []byte("SELECT 1;")},
		"README.md":        &fstest.MapFile{Data: []byte("ignore me")},
		"sub/000003_a.sql": &fstest.MapFile{Data: []byte("ignore nested")},
	}
	got, err := sortedMigrationNames(fakeFS)
	if err != nil {
		t.Fatalf("sortedMigrationNames: %v", err)
	}
	want := []string{"000001_one.sql", "000002_two.sql", "000010_ten.sql"}
	if !slices.Equal(got, want) {
		t.Fatalf("sortedMigrationNames = %v, want %v", got, want)
	}
}

func TestMilestoneIndexFor(t *testing.T) {
	names := make([]string, 50)
	for idx := range names {
		names[idx] = fmt.Sprintf("%06d_mig.sql", idx+1)
	}

	cases := []struct {
		name          string
		prefix        string
		step          int
		wantMilestone int
		wantTarget    int
	}{
		{name: "before first", prefix: "000001_", step: 15, wantMilestone: 0, wantTarget: 0},
		{name: "below first milestone", prefix: "000015_", step: 15, wantMilestone: 0, wantTarget: 14},
		{name: "exact first milestone", prefix: "000016_", step: 15, wantMilestone: 15, wantTarget: 15},
		{name: "between milestones", prefix: "000023_", step: 15, wantMilestone: 15, wantTarget: 22},
		{name: "exact third milestone", prefix: "000046_", step: 15, wantMilestone: 45, wantTarget: 45},
		{name: "past end", prefix: "000999_", step: 15, wantMilestone: 45, wantTarget: 50},
		{name: "non-positive step falls back to zero", prefix: "000035_", step: 0, wantMilestone: 0, wantTarget: 34},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotMilestone, gotTarget := milestoneIndexFor(names, tc.prefix, tc.step)
			if gotMilestone != tc.wantMilestone || gotTarget != tc.wantTarget {
				t.Fatalf("milestoneIndexFor(%q, %d) = (%d, %d), want (%d, %d)",
					tc.prefix, tc.step, gotMilestone, gotTarget, tc.wantMilestone, tc.wantTarget)
			}
		})
	}
}

func TestMilestoneIndexForWithGaps(t *testing.T) {
	names := []string{
		"000001_a.sql",
		"000002_b.sql",
		"000005_c.sql",
		"000008_d.sql",
		"000012_e.sql",
	}
	gotMilestone, gotTarget := milestoneIndexFor(names, "000006_", 2)
	if gotMilestone != 2 || gotTarget != 3 {
		t.Fatalf("milestoneIndexFor(gap) = (%d, %d), want (2, 3)", gotMilestone, gotTarget)
	}
}

func TestMigrationSliceFS(t *testing.T) {
	baseFS := fstest.MapFS{
		"000001_a.sql": &fstest.MapFile{Data: []byte("SQL 1")},
		"000002_b.sql": &fstest.MapFile{Data: []byte("SQL 2")},
		"000003_c.sql": &fstest.MapFile{Data: []byte("SQL 3")},
		"000004_d.sql": &fstest.MapFile{Data: []byte("SQL 4")},
	}
	names := []string{"000001_a.sql", "000002_b.sql", "000003_c.sql", "000004_d.sql"}

	sliceFS, err := migrationSliceFS(baseFS, names, 1, 3)
	if err != nil {
		t.Fatalf("migrationSliceFS(1, 3): %v", err)
	}
	gotNames, err := sortedMigrationNames(sliceFS)
	if err != nil {
		t.Fatalf("sortedMigrationNames(slice): %v", err)
	}
	wantNames := []string{"000002_b.sql", "000003_c.sql"}
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("slice names = %v, want %v", gotNames, wantNames)
	}
	data, err := fs.ReadFile(sliceFS, "000002_b.sql")
	if err != nil || string(data) != "SQL 2" {
		t.Fatalf("read 000002_b.sql = (%q, %v), want (%q, nil)", string(data), err, "SQL 2")
	}

	emptyFS, err := migrationSliceFS(baseFS, names, 2, 2)
	if err != nil {
		t.Fatalf("migrationSliceFS(2, 2): %v", err)
	}
	emptyNames, err := sortedMigrationNames(emptyFS)
	if err != nil || len(emptyNames) != 0 {
		t.Fatalf("empty slice = (%v, %v), want empty", emptyNames, err)
	}

	for _, bounds := range [][2]int{{-1, 1}, {3, 2}, {0, 5}} {
		if _, err := migrationSliceFS(baseFS, names, bounds[0], bounds[1]); err == nil {
			t.Fatalf("expected error for invalid bounds %v", bounds)
		}
	}
}

func TestEmbeddedMigrationsSlicing(t *testing.T) {
	names, err := sortedMigrationNames(migrations.FS)
	if err != nil {
		t.Fatalf("sortedMigrationNames(migrations.FS): %v", err)
	}
	if len(names) < milestoneStep {
		t.Fatalf("expected at least %d embedded migrations, got %d", milestoneStep, len(names))
	}
	milestoneIdx, targetIdx := milestoneIndexFor(names, names[milestoneStep+2], milestoneStep)
	if milestoneIdx != milestoneStep || targetIdx != milestoneStep+2 {
		t.Fatalf("milestoneIndexFor = (%d, %d), want (%d, %d)", milestoneIdx, targetIdx, milestoneStep, milestoneStep+2)
	}
	remFS, err := migrationSliceFS(migrations.FS, names, milestoneIdx, targetIdx)
	if err != nil {
		t.Fatalf("migrationSliceFS: %v", err)
	}
	gotRem, err := sortedMigrationNames(remFS)
	if err != nil {
		t.Fatalf("sortedMigrationNames(remFS): %v", err)
	}
	wantRem := names[milestoneIdx:targetIdx]
	if !slices.Equal(gotRem, wantRem) {
		t.Fatalf("remainder = %v, want %v", gotRem, wantRem)
	}
}

func TestMilestoneTemplateNameAndSortedKeys(t *testing.T) {
	if got := milestoneTemplateName("template_agora", 45); got != "template_agora_m0045" {
		t.Fatalf("milestoneTemplateName = %q, want %q", got, "template_agora_m0045")
	}
	keys := sortedMilestoneKeysDesc(map[int]string{
		15: "t15",
		60: "t60",
		30: "t30",
	})
	if !slices.Equal(keys, []int{60, 30, 15}) {
		t.Fatalf("sortedMilestoneKeysDesc = %v, want [60 30 15]", keys)
	}
}
