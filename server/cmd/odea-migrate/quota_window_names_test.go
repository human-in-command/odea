package main

import (
	"database/sql"
	"slices"
	"testing"

	_ "modernc.org/sqlite"
)

// A legacy database that holds a window under both names is imported with one
// row, the most recent, under the English name.
func TestImportedQuotaWindowsTakeTheirEnglishName(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	for _, statement := range []string{
		`CREATE TABLE quotas (id INTEGER PRIMARY KEY, compte_id INTEGER, scope TEXT, fenetre TEXT, utilisation REAL, remise_le TEXT, mesure_le TEXT)`,
		`INSERT INTO quotas (id, compte_id, scope, fenetre, mesure_le) VALUES
			(1, 7, '', 'semaine', '2026-12-01T10:00:00Z'), (2, 7, '', 'week', '2026-12-01T11:00:00Z'),
			(3, 7, 'other', 'week', '2026-12-01T10:00:00Z'), (4, 7, 'other', 'Semaine', '2026-12-01T11:00:00Z'),
			(5, 7, '', 'jour', '2026-12-01T10:00:00Z'), (6, 8, '', 'semaine', '2026-12-01T09:00:00Z'),
			(7, 7, '', '5h', '2026-12-01T10:00:00Z')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	spec := quotasTables()[0]
	cols := map[string]bool{"id": true, "compte_id": true, "scope": true, "fenetre": true, "mesure_le": true}
	rows, err := db.Query(sqliteSelectQuery(spec, "quotas", cols))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	names, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		values := make([]any, len(names))
		pointers := make([]any, len(names))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			t.Fatal(err)
		}
		row, err := convertSQLiteRow(nil, spec, names, values)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, row[2].(string)+":"+row[3].(string))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if want := []string{":week", "other:week", ":day", ":week", ":5h"}; !slices.Equal(got, want) {
		t.Fatalf("imported windows = %v, want %v", got, want)
	}
}
