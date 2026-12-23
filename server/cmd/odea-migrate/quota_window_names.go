package main

import (
	"fmt"

	"odea/server/internal/domain"
)

// The legacy databases hold quota windows under their former names too. They
// are imported under the English ones, as migration 000088 renames them.

// renameQuotaWindow gives the window of an imported row its English name.
func renameQuotaWindow(column int) func(*migrateCtx, map[string]any, []any) error {
	return func(_ *migrateCtx, _ map[string]any, row []any) error {
		if window, ok := row[column].(string); ok {
			row[column] = domain.ConnectorQuotaWindow(window)
		}
		return nil
	}
}

// latestQuotaRows keeps, of the current windows an account holds under both
// names, the most recent measure: the target keeps one row per window.
func latestQuotaRows(table string, cols map[string]bool) string {
	first := func(names ...string) string {
		for _, name := range names {
			if cols[name] {
				return name
			}
		}
		return names[0]
	}
	account := first("tool_account_id", "compte_id")
	window := first("window", "window_name", "fenetre")
	measured := first("measured_at", "mesure_le")
	named := func(row string) string {
		return fmt.Sprintf(`CASE lower(trim(%[1]s."%[2]s", ' ' || char(9, 10, 13)))
			WHEN 'semaine' THEN 'week' WHEN 'jour' THEN 'day' WHEN 'mois' THEN 'month' ELSE %[1]s."%[2]s" END`, row, window)
	}
	rank := func(row string) string {
		return fmt.Sprintf(`%[1]s."%[2]s", %[1]s."%[3]s" = %[4]s, %[1]s.id`, row, measured, window, named(row))
	}
	outer := `"` + table + `"`
	return fmt.Sprintf(`NOT EXISTS (SELECT 1 FROM %s n
		WHERE n."%s" = %s."%s" AND n.scope = %s.scope AND %s = %s AND (%s) > (%s))`,
		outer, account, outer, account, outer, named("n"), named(outer), rank("n"), rank(outer))
}
