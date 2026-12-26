package postgres_test

import (
	"context"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestStoredTextInventoryMatchesPostgresSchema(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	actual, err := querySchemaTextColumns(ctx, pool)
	if err != nil {
		t.Fatalf("query schema text columns: %v", err)
	}
	inv := domain.StoredTextInventory()
	if err := domain.ValidateStoredTextInventory(inv); err != nil {
		t.Fatalf("ValidateStoredTextInventory: %v", err)
	}
	if diff := domain.DiffStoredTextInventory(actual, inv); !diff.Empty() {
		t.Fatalf("stored text inventory does not match PostgreSQL schema: %s", diff.Error())
	}

	if _, err := pool.Exec(ctx, `ALTER TABLE threads ADD COLUMN undeclared_probe_note TEXT`); err != nil {
		t.Fatalf("add probe column: %v", err)
	}
	withProbe, err := querySchemaTextColumns(ctx, pool)
	if err != nil {
		t.Fatalf("re-query schema text columns: %v", err)
	}
	diff := domain.DiffStoredTextInventory(withProbe, inv)
	if len(diff.Missing) != 1 || diff.Missing[0].Table != "threads" || diff.Missing[0].Column != "undeclared_probe_note" || diff.Missing[0].SQLType != domain.StoredColumnText {
		t.Fatalf("expected missing threads.undeclared_probe_note (text), got %+v", diff.Missing)
	}
}

func querySchemaTextColumns(ctx context.Context, pool *pgxpool.Pool) ([]domain.SchemaTextColumn, error) {
	rows, err := pool.Query(ctx, `
		SELECT c.table_name, c.column_name, c.data_type
		FROM information_schema.columns c
		JOIN information_schema.tables t
		  ON t.table_schema = c.table_schema
		 AND t.table_name = c.table_name
		WHERE c.table_schema = current_schema()
		  AND t.table_type = 'BASE TABLE'
		  AND c.data_type IN ('text', 'jsonb')
		ORDER BY c.table_name, c.column_name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []domain.SchemaTextColumn
	for rows.Next() {
		var table, column, dataType string
		if err := rows.Scan(&table, &column, &dataType); err != nil {
			return nil, err
		}
		cols = append(cols, domain.SchemaTextColumn{
			Table:   table,
			Column:  column,
			SQLType: domain.StoredColumnType(dataType),
		})
	}
	return cols, rows.Err()
}

func TestStoredTextInventoryMatchesMigrationSQL(t *testing.T) {
	t.Parallel()

	actual, err := parseMigrationTextColumns(migrations.FS)
	if err != nil {
		t.Fatalf("parseMigrationTextColumns: %v", err)
	}
	inv := domain.StoredTextInventory()
	if err := domain.ValidateStoredTextInventory(inv); err != nil {
		t.Fatalf("ValidateStoredTextInventory: %v", err)
	}
	if diff := domain.DiffStoredTextInventory(actual, inv); !diff.Empty() {
		t.Fatalf("stored text inventory does not match embedded migrations: %s", diff.Error())
	}
}

var (
	sqlBlockCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	sqlLineCommentRe  = regexp.MustCompile(`--[^\n]*`)
	sqlDollarTagRe    = regexp.MustCompile(`^\$[A-Za-z_0-9]*\$`)
	sqlDoBlockRe      = regexp.MustCompile(`(?is)^DO\s+\$([A-Za-z_0-9]*)\$(.*)\$[A-Za-z_0-9]*\$$`)
	sqlDoLeadRe       = regexp.MustCompile(`(?is)^(?:BEGIN|IF\b.*?\bTHEN|ELSE|ELSIF\b.*?\bTHEN)\s+`)
	sqlCreateTableRe  = regexp.MustCompile(`(?is)^CREATE\s+(?:UNLOGGED\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(?:public\.)?"?([a-zA-Z_][a-zA-Z0-9_]*)"?\s*\((.*)\)\s*$`)
	sqlDropTableRe    = regexp.MustCompile(`(?i)^DROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:public\.)?"?([a-zA-Z_][a-zA-Z0-9_]*)"?`)
	sqlAlterTableRe   = regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:public\.)?"?([a-zA-Z_][a-zA-Z0-9_]*)"?\s+(.*)$`)
	sqlRenameTableRe  = regexp.MustCompile(`(?i)^RENAME\s+TO\s+"?([a-zA-Z_][a-zA-Z0-9_]*)"?$`)
	sqlRenameColRe    = regexp.MustCompile(`(?i)^RENAME\s+(?:COLUMN\s+)?"?([a-zA-Z_][a-zA-Z0-9_]*)"?\s+TO\s+"?([a-zA-Z_][a-zA-Z0-9_]*)"?$`)
	sqlAddColRe       = regexp.MustCompile(`(?is)^ADD\s+(?:COLUMN\s+)?(?:IF\s+NOT\s+EXISTS\s+)?(.*)$`)
	sqlDropColRe      = regexp.MustCompile(`(?i)^DROP\s+(?:COLUMN\s+)?(?:IF\s+EXISTS\s+)?"?([a-zA-Z_][a-zA-Z0-9_]*)"?`)
	sqlAlterColTypeRe = regexp.MustCompile(`(?is)^ALTER\s+(?:COLUMN\s+)?"?([a-zA-Z_][a-zA-Z0-9_]*)"?\s+(?:SET\s+DATA\s+)?TYPE\s+(.*)$`)
	sqlConstraintRe   = regexp.MustCompile(`(?i)^(?:PRIMARY\s+KEY|UNIQUE|CHECK|FOREIGN\s+KEY|CONSTRAINT|EXCLUDE)\b`)
	sqlColHeadRe      = regexp.MustCompile(`(?s)^"?([a-zA-Z_][a-zA-Z0-9_]*)"?\s+(.*)$`)
	sqlColTypeRe      = regexp.MustCompile(`(?i)^(TEXT|JSONB)(\s*\[\])?(?:$|[\s,;)])`)
)

func parseMigrationTextColumns(fsys fs.FS) ([]domain.SchemaTextColumn, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	tables := map[string]map[string]domain.StoredColumnType{
		"schema_migrations": {"version": domain.StoredColumnText},
	}
	for _, name := range files {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		clean := sqlLineCommentRe.ReplaceAllString(sqlBlockCommentRe.ReplaceAllString(string(raw), " "), "")
		for _, stmt := range splitSQLStatements(clean) {
			applyMigrationDDL(tables, stmt)
		}
	}

	var out []domain.SchemaTextColumn
	for table, cols := range tables {
		for col, typ := range cols {
			out = append(out, domain.SchemaTextColumn{
				Table:   table,
				Column:  col,
				SQLType: typ,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Table != out[j].Table {
			return out[i].Table < out[j].Table
		}
		return out[i].Column < out[j].Column
	})
	return out, nil
}

func applyMigrationDDL(tables map[string]map[string]domain.StoredColumnType, stmt string) {
	stmt = strings.TrimSpace(stmt)
	if m := sqlDoBlockRe.FindStringSubmatch(stmt); m != nil {
		for _, sub := range splitSQLStatements(m[2]) {
			sub = strings.TrimSpace(sub)
			for sqlDoLeadRe.MatchString(sub) {
				sub = strings.TrimSpace(sqlDoLeadRe.ReplaceAllString(sub, ""))
			}
			applyMigrationDDL(tables, sub)
		}
		return
	}
	if m := sqlCreateTableRe.FindStringSubmatch(stmt); m != nil {
		table := strings.ToLower(m[1])
		cols := ensureTableMap(tables, table)
		for _, item := range splitTopLevelCommas(m[2]) {
			if col, typ, ok := parseSQLTextOrJSONBCol(item); ok {
				cols[col] = typ
			}
		}
		return
	}
	if m := sqlDropTableRe.FindStringSubmatch(stmt); m != nil {
		delete(tables, strings.ToLower(m[1]))
		return
	}
	if m := sqlAlterTableRe.FindStringSubmatch(stmt); m != nil {
		applyAlterTableDDL(tables, strings.ToLower(m[1]), m[2])
	}
}

func applyAlterTableDDL(tables map[string]map[string]domain.StoredColumnType, table, body string) {
	for _, action := range splitTopLevelCommas(body) {
		action = strings.TrimSpace(action)
		if m := sqlRenameTableRe.FindStringSubmatch(action); m != nil {
			next := strings.ToLower(m[1])
			tables[next] = tables[table]
			delete(tables, table)
			table = next
			continue
		}
		if m := sqlRenameColRe.FindStringSubmatch(action); m != nil {
			oldCol, newCol := strings.ToLower(m[1]), strings.ToLower(m[2])
			if cols, ok := tables[table]; ok {
				if typ, exists := cols[oldCol]; exists {
					cols[newCol] = typ
					delete(cols, oldCol)
				}
			}
			continue
		}
		if m := sqlAddColRe.FindStringSubmatch(action); m != nil {
			if sqlConstraintRe.MatchString(strings.TrimSpace(m[1])) {
				continue
			}
			if col, typ, ok := parseSQLTextOrJSONBCol(m[1]); ok {
				ensureTableMap(tables, table)[col] = typ
			}
			continue
		}
		if strings.HasPrefix(strings.ToUpper(action), "DROP CONSTRAINT") {
			continue
		}
		if m := sqlDropColRe.FindStringSubmatch(action); m != nil {
			if cols, ok := tables[table]; ok {
				delete(cols, strings.ToLower(m[1]))
			}
			continue
		}
		if m := sqlAlterColTypeRe.FindStringSubmatch(action); m != nil {
			col := strings.ToLower(m[1])
			cols := ensureTableMap(tables, table)
			if _, typ, ok := parseSQLTextOrJSONBCol(col + " " + m[2]); ok {
				cols[col] = typ
			} else {
				delete(cols, col)
			}
		}
	}
}

func ensureTableMap(tables map[string]map[string]domain.StoredColumnType, table string) map[string]domain.StoredColumnType {
	cols, ok := tables[table]
	if !ok {
		cols = make(map[string]domain.StoredColumnType)
		tables[table] = cols
	}
	return cols
}

func parseSQLTextOrJSONBCol(defn string) (string, domain.StoredColumnType, bool) {
	defn = strings.TrimSpace(defn)
	if sqlConstraintRe.MatchString(defn) {
		return "", "", false
	}
	m := sqlColHeadRe.FindStringSubmatch(defn)
	if m == nil {
		return "", "", false
	}
	tm := sqlColTypeRe.FindStringSubmatch(strings.TrimSpace(m[2]))
	if tm == nil || strings.TrimSpace(tm[2]) != "" {
		return "", "", false
	}
	return strings.ToLower(m[1]), domain.StoredColumnType(strings.ToLower(tm[1])), true
}

func splitSQLStatements(sql string) []string {
	var stmts []string
	var cur strings.Builder
	inQuote := false
	dollarTag := ""
	for i := 0; i < len(sql); {
		if dollarTag != "" {
			if strings.HasPrefix(sql[i:], dollarTag) {
				cur.WriteString(dollarTag)
				i += len(dollarTag)
				dollarTag = ""
				continue
			}
			cur.WriteByte(sql[i])
			i++
			continue
		}
		c := sql[i]
		if inQuote {
			cur.WriteByte(c)
			if c == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					cur.WriteByte('\'')
					i += 2
					continue
				}
				inQuote = false
			}
			i++
			continue
		}
		if c == '\'' {
			inQuote = true
			cur.WriteByte(c)
			i++
			continue
		}
		if c == '$' {
			if tag := sqlDollarTagRe.FindString(sql[i:]); tag != "" {
				dollarTag = tag
				cur.WriteString(tag)
				i += len(tag)
				continue
			}
		}
		if c == ';' {
			if s := strings.TrimSpace(cur.String()); s != "" {
				stmts = append(stmts, s)
			}
			cur.Reset()
			i++
			continue
		}
		cur.WriteByte(c)
		i++
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		stmts = append(stmts, s)
	}
	return stmts
}

func splitTopLevelCommas(s string) []string {
	var parts []string
	var cur strings.Builder
	depth := 0
	inQuote := false
	for i := 0; i < len(s); {
		c := s[i]
		if inQuote {
			cur.WriteByte(c)
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					cur.WriteByte('\'')
					i += 2
					continue
				}
				inQuote = false
			}
			i++
			continue
		}
		switch c {
		case '\'':
			inQuote = true
			cur.WriteByte(c)
		case '(':
			depth++
			cur.WriteByte(c)
		case ')':
			depth--
			cur.WriteByte(c)
		case ',':
			if depth == 0 {
				if p := strings.TrimSpace(cur.String()); p != "" {
					parts = append(parts, p)
				}
				cur.Reset()
			} else {
				cur.WriteByte(c)
			}
		default:
			cur.WriteByte(c)
		}
		i++
	}
	if p := strings.TrimSpace(cur.String()); p != "" {
		parts = append(parts, p)
	}
	return parts
}
