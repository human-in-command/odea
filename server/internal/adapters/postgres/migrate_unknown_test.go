package postgres

import (
	"reflect"
	"testing"

	"odea/server/db/migrations"
)

func TestUnknownVersions(t *testing.T) {
	carried := []string{"000001_a.sql", "000002_b.sql"}
	cases := []struct {
		name     string
		recorded []string
		want     []string
	}{
		{"same version", []string{"000001_a.sql", "000002_b.sql"}, nil},
		{"older database", []string{"000001_a.sql"}, nil},
		{"empty database", nil, nil},
		{"newer database", []string{"000004_d.sql", "000001_a.sql", "000003_c.sql"}, []string{"000003_c.sql", "000004_d.sql"}},
	}
	for _, tc := range cases {
		if got := unknownVersions(tc.recorded, carried); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: unknownVersions = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCarriedMigrationsAreNotUnknown(t *testing.T) {
	carried, err := migrationFiles(migrations.FS)
	if err != nil || len(carried) == 0 {
		t.Fatalf("migrationFiles = %v, %v", carried, err)
	}
	if got := unknownVersions(carried, carried); len(got) != 0 {
		t.Fatalf("unknown = %v", got)
	}
}
