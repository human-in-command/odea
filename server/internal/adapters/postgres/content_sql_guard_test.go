package postgres_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

// Closed allowlist of legacy plain-text search repos (#1839), excluded from #1840 guard.
var contentSQLGuardAllowlist = map[string]string{
	"memory_search_repo.go":    "legacy plain-text search guarded by content_key_id IS NULL (#1839)",
	"memory_decisions_repo.go": "legacy plain-text decision search guarded by content_key_id IS NULL (#1839)",
}

type inventoryCatalog struct {
	contentText   map[string]map[string]bool
	contentJSONB  map[string]map[string]map[string]bool
	allTableCols  map[string]map[string]bool
	contentTables map[string][]string
}

func loadContentInventoryCatalog(t *testing.T) inventoryCatalog {
	t.Helper()
	cat := inventoryCatalog{
		contentText:   make(map[string]map[string]bool),
		contentJSONB:  make(map[string]map[string]map[string]bool),
		allTableCols:  make(map[string]map[string]bool),
		contentTables: make(map[string][]string),
	}
	for _, col := range domain.StoredTextInventory() {
		if cat.allTableCols[col.Table] == nil {
			cat.allTableCols[col.Table] = make(map[string]bool)
		}
		cat.allTableCols[col.Table][col.Column] = true
		if col.Class != domain.ColumnClassContent {
			continue
		}
		cat.contentTables[col.Column] = append(cat.contentTables[col.Column], col.Table)
		if col.SQLType == domain.StoredColumnJSONB {
			if cat.contentJSONB[col.Table] == nil {
				cat.contentJSONB[col.Table] = make(map[string]map[string]bool)
			}
			keys := make(map[string]bool, len(col.ClearKeys))
			for _, k := range col.ClearKeys {
				keys[k] = true
			}
			cat.contentJSONB[col.Table][col.Column] = keys
			continue
		}
		if cat.contentText[col.Table] == nil {
			cat.contentText[col.Table] = make(map[string]bool)
		}
		cat.contentText[col.Table][col.Column] = true
	}
	return cat
}

type sqlSnippet struct {
	file string
	line int
	sql  string
}

func TestPostgresSQLDoesNotReadContentColumns(t *testing.T) {
	t.Parallel()

	cat := loadContentInventoryCatalog(t)
	apiv3Consts := loadAPIV3StringConsts(t)

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read postgres dir: %v", err)
	}

	fset := token.NewFileSet()
	pkgConsts := make(map[string]ast.Expr)
	parsedFiles := make(map[string]*ast.File)

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		parsedFiles[name] = f
		collectPackageStringExprs(f, pkgConsts)
	}

	var fileNames []string
	for name := range parsedFiles {
		fileNames = append(fileNames, name)
	}
	sort.Strings(fileNames)

	var violations []string
	for _, name := range fileNames {
		if _, allowed := contentSQLGuardAllowlist[name]; allowed {
			continue
		}
		snippets := extractSQLSnippets(fset, name, parsedFiles[name], pkgConsts, apiv3Consts)
		for _, stmtNode := range snippets {
			violations = append(violations, checkSQLSnippet(stmtNode, cat)...)
		}
	}

	if len(violations) > 0 {
		t.Fatalf("found SQL text/JSONB operations on ColumnClassContent columns:\n%s", strings.Join(violations, "\n"))
	}
}

func TestSQLGuardCatchesViolations(t *testing.T) {
	t.Parallel()

	cat := loadContentInventoryCatalog(t)

	badQueries := []struct {
		name string
		sql  string
	}{
		{"left on content", `SELECT LEFT(m.content, 160) FROM messages m`},
		{"equals on content", `SELECT 1 FROM messages m WHERE m.content = $4`},
		{"ltrim like on content", `SELECT 1 FROM blocks b WHERE ltrim(b.content) LIKE '#%'`},
		{"not empty on handoff_note", `SELECT (handoff_note IS NOT NULL AND handoff_note <> '') FROM handoffs`},
		{"order by lower title", `SELECT id FROM presets ORDER BY lower(title) ASC`},
		{"non-clear jsonb key", `SELECT act.result->>'error' FROM actions act`},
		{"nullif on reason", `UPDATE handoffs SET reason = COALESCE(NULLIF(reason, ''), 'ended') WHERE id = $1`},
	}
	for _, tc := range badQueries {
		if got := checkSQLSnippet(sqlSnippet{file: "probe.go", line: 1, sql: tc.sql}, cat); len(got) == 0 {
			t.Errorf("%s: expected guard violation, got none for %q", tc.name, tc.sql)
		}
	}

	okQueries := []struct {
		name string
		sql  string
	}{
		{"launch brief fingerprint", `SELECT id FROM messages m WHERE m.launch_brief_fingerprint = ANY($4::text[])`},
		{"clear name on machines", `SELECT lower(m.name) FROM machines m WHERE m.name = $1`},
		{"structural jsonb_array_length", `SELECT 1 FROM blocks b WHERE jsonb_array_length(b.choices) > 0`},
		{"clear jsonb key with lower", `SELECT lower(COALESCE(m.event_data->'credit'->>'provider', '')) FROM messages m`},
		{"update set clear empty", `UPDATE messages SET content = '', summary = NULL WHERE id = $1`},
	}
	for _, tc := range okQueries {
		if got := checkSQLSnippet(sqlSnippet{file: "probe.go", line: 1, sql: tc.sql}, cat); len(got) > 0 {
			t.Errorf("%s: unexpected guard violation(sqlText) %v for %q", tc.name, got, tc.sql)
		}
	}
}

func loadAPIV3StringConsts(t *testing.T) map[string]string {
	t.Helper()
	apiv3Dir := filepath.Join("..", "..", "..", "..", "shared", "apiv3")
	entries, err := os.ReadDir(apiv3Dir)
	if err != nil {
		t.Fatalf("read apiv3 dir: %v", err)
	}
	out := make(map[string]string)
	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(apiv3Dir, entry.Name()), nil, 0)
		if err != nil {
			t.Fatalf("parse apiv3 %s: %v", entry.Name(), err)
		}
		collectStringConstDecls(f, out)
	}
	return out
}

func collectStringConstDecls(f *ast.File, out map[string]string) {
	for _, decl := range f.Decls {
		guard, ok := decl.(*ast.GenDecl)
		if !ok || guard.Tok != token.CONST {
			continue
		}
		for _, spec := range guard.Specs {
			vals, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			collectStringValueSpec(vals, out)
		}
	}
}

func collectStringValueSpec(vals *ast.ValueSpec, out map[string]string) {
	for i, ident := range vals.Names {
		if i >= len(vals.Values) {
			continue
		}
		lit, ok := vals.Values[i].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		if sqlText, err := strconv.Unquote(lit.Value); err == nil {
			out[ident.Name] = sqlText
		}
	}
}

func collectPackageStringExprs(f *ast.File, out map[string]ast.Expr) {
	for _, decl := range f.Decls {
		guard, ok := decl.(*ast.GenDecl)
		if !ok || (guard.Tok != token.CONST && guard.Tok != token.VAR) {
			continue
		}
		for _, spec := range guard.Specs {
			vals, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, ident := range vals.Names {
				if i < len(vals.Values) {
					out[ident.Name] = vals.Values[i]
				}
			}
		}
	}
}

func evalStringExpr(expr ast.Expr, pkgConsts map[string]ast.Expr, apiv3 map[string]string, seen map[string]bool) string {
	switch entry := expr.(type) {
	case *ast.BasicLit:
		if entry.Kind == token.STRING {
			sqlText, err := strconv.Unquote(entry.Value)
			if err == nil {
				return sqlText
			}
		}
	case *ast.ParenExpr:
		return evalStringExpr(entry.X, pkgConsts, apiv3, seen)
	case *ast.BinaryExpr:
		if entry.Op == token.ADD {
			return evalStringExpr(entry.X, pkgConsts, apiv3, seen) + evalStringExpr(entry.Y, pkgConsts, apiv3, seen)
		}
	case *ast.Ident:
		if seen[entry.Name] {
			return ""
		}
		if sub, ok := pkgConsts[entry.Name]; ok {
			seen[entry.Name] = true
			res := evalStringExpr(sub, pkgConsts, apiv3, seen)
			delete(seen, entry.Name)
			return res
		}
	case *ast.SelectorExpr:
		if pkg, ok := entry.X.(*ast.Ident); ok && pkg.Name == "apiv3" {
			return apiv3[entry.Sel.Name]
		}
	}
	return ""
}

var sqlLooksLikeQueryRe = regexp.MustCompile(`(?is)\b(?:SELECT|UPDATE|DELETE\s+FROM|INSERT\s+INTO)\b`)

func extractSQLSnippets(fset *token.FileSet, fileName string, f *ast.File, pkgConsts map[string]ast.Expr, apiv3 map[string]string) []sqlSnippet {
	var out []sqlSnippet
	seenPos := make(map[token.Pos]bool)

	var visit func(node ast.Node)
	visit = func(node ast.Node) {
		if node == nil {
			return
		}
		switch node := node.(type) {
		case *ast.BinaryExpr:
			if node.Op == token.ADD && !seenPos[node.Pos()] {
				sqlText := evalStringExpr(node, pkgConsts, apiv3, map[string]bool{})
				if sqlLooksLikeQueryRe.MatchString(sqlText) {
					out = append(out, sqlSnippet{
						file: fileName,
						line: fset.Position(node.Pos()).Line,
						sql:  sqlText,
					})
					markSubtreeSeen(node, seenPos)
					return
				}
			}
		case *ast.BasicLit:
			if node.Kind == token.STRING && !seenPos[node.Pos()] {
				if sqlText, err := strconv.Unquote(node.Value); err == nil && sqlLooksLikeQueryRe.MatchString(sqlText) {
					out = append(out, sqlSnippet{
						file: fileName,
						line: fset.Position(node.Pos()).Line,
						sql:  sqlText,
					})
				}
			}
		}
		ast.Inspect(node, func(child ast.Node) bool {
			if child == nil || child == node {
				return true
			}
			visit(child)
			return false
		})
	}
	visit(f)
	return out
}

func markSubtreeSeen(n ast.Node, seen map[token.Pos]bool) {
	ast.Inspect(n, func(child ast.Node) bool {
		if child != nil {
			seen[child.Pos()] = true
		}
		return true
	})
}

var (
	guardBlockCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	guardLineCommentRe  = regexp.MustCompile(`--[^\n]*`)
	guardStringLitRe    = regexp.MustCompile(`'(?:[^']|'')*'`)
	guardTableRefRe     = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|UPDATE|INTO)\s+(?:ONLY\s+)?(?:public\.)?([a-z_][a-z0-9_]*)(?:\s+(?:AS\s+)?([a-z_][a-z0-9_]*))?`)
	guardJSONBKeyRe     = regexp.MustCompile(`(?i)(?:([a-z_][a-z0-9_]*)\.)?([a-z_][a-z0-9_]*)\s*(?:->>|->)\s*'([^']*)'`)
	guardJSONBChainRe   = regexp.MustCompile(`(?i)(?:([a-z_][a-z0-9_]*)\.)?([a-z_][a-z0-9_]*)\s*(?:->\s*'([^']*)'\s*)*->>\s*'([^']*)'`)
	guardTextFuncRe     = regexp.MustCompile(`(?i)\b(left|right|substring|substr|ltrim|rtrim|btrim|trim|lower|upper|initcap|regexp_replace|regexp_match|regexp_matches|regexp_split_to_array|regexp_split_to_table|split_part|position|strpos|length|char_length|character_length|octet_length|bit_length|replace|translate|overlay|reverse|repeat|lpad|rpad|nullif|to_tsvector|string_to_array|concat|concat_ws|format)\s*\(`)
	guardPatternOpRe    = regexp.MustCompile(`(?i)(?:([a-z_][a-z0-9_]*)\.)?([a-z_][a-z0-9_]*)\s*(?:NOT\s+(?:LIKE|ILIKE|SIMILAR\s+TO)|LIKE|ILIKE|SIMILAR\s+TO|~\*|!~\*|~|!~)\b`)
	guardCompareOpRe    = regexp.MustCompile(`(?i)(?:([a-z_][a-z0-9_]*)\.)?([a-z_][a-z0-9_]*)\s*(?:<>|!=|<=|>=|=|<|>|\bIN\s*\(|\bIS\s+(?:NOT\s+)?DISTINCT\s+FROM\b)`)
	guardRHSCompareOpRe = regexp.MustCompile(`(?i)(?:'[^']*'|\$[0-9]+(?:::[a-z0-9_]+)?)\s*(?:<>|!=|<=|>=|=|<|>)\s*(?:([a-z_][a-z0-9_]*)\.)?([a-z_][a-z0-9_]*)`)
	guardOrderByRe      = regexp.MustCompile(`(?is)\bORDER\s+BY\s+(.*?)(?:\bLIMIT\b|\bOFFSET\b|\bFOR\b|\bUNION\b|\bEXCEPT\b|\bINTERSECT\b|;|\)|$)`)
	guardUpdateSetRe    = regexp.MustCompile(`(?is)\bSET\b.*?(?:\bWHERE\b|\bRETURNING\b|\bFROM\b|$)`)
	guardColRefRe       = regexp.MustCompile(`(?i)(?:([a-z_][a-z0-9_]*)\.)?([a-z_][a-z0-9_]*)`)
)

var sqlReservedAfterTable = map[string]bool{
	"as": true, "on": true, "where": true, "set": true, "join": true,
	"left": true, "right": true, "inner": true, "outer": true, "cross": true,
	"full": true, "group": true, "order": true, "limit": true, "having": true,
	"union": true, "values": true, "returning": true, "using": true, "lateral": true,
	"and": true, "or": true, "select": true, "from": true,
}

func checkSQLSnippet(stmtNode sqlSnippet, cat inventoryCatalog) []string {
	clean := guardLineCommentRe.ReplaceAllString(guardBlockCommentRe.ReplaceAllString(stmtNode.sql, " "), " ")
	aliases, tables := extractAliasesAndTables(clean, cat)
	var violations []string

	violations = append(violations, checkJSONBExtractions(stmtNode, clean, aliases, tables, cat)...)
	stripped := guardStringLitRe.ReplaceAllString(maskClearedJSONBExtractions(clean, aliases, tables, cat), "''")
	violations = append(violations, checkTextFunctionsOnContent(stmtNode, stripped, aliases, tables, cat)...)
	violations = append(violations, checkPatternOpsOnContent(stmtNode, stripped, aliases, tables, cat)...)
	violations = append(violations, checkComparisonsOnContent(stmtNode, stripped, aliases, tables, cat)...)
	violations = append(violations, checkOrderByOnContent(stmtNode, stripped, aliases, tables, cat)...)
	return violations
}

func checkJSONBExtractions(stmtNode sqlSnippet, clean string, aliases map[string]string, tables map[string]bool, cat inventoryCatalog) []string {
	var violations []string
	for _, m := range guardJSONBKeyRe.FindAllStringSubmatch(clean, -1) {
		alias, col, key := strings.ToLower(m[1]), strings.ToLower(m[2]), m[3]
		for _, tbl := range resolveCandidateTables(alias, col, aliases, tables, cat) {
			if clearKeys, ok := cat.contentJSONB[tbl][col]; ok && !clearKeys[key] {
				violations = append(violations, formatGuardViolation(stmtNode, "non-clear JSONB key %q on %s.%s", key, tbl, col))
			}
		}
	}
	return violations
}

func maskClearedJSONBExtractions(clean string, aliases map[string]string, tables map[string]bool, cat inventoryCatalog) string {
	return guardJSONBChainRe.ReplaceAllStringFunc(clean, func(expr string) string {
		m := guardJSONBKeyRe.FindStringSubmatch(expr)
		if len(m) < 4 {
			return expr
		}
		alias, col, topKey := strings.ToLower(m[1]), strings.ToLower(m[2]), m[3]
		cands := resolveCandidateTables(alias, col, aliases, tables, cat)
		if len(cands) == 0 {
			return expr
		}
		for _, tbl := range cands {
			if clearKeys, ok := cat.contentJSONB[tbl][col]; ok && !clearKeys[topKey] {
				return expr
			}
		}
		return "''"
	})
}

func checkTextFunctionsOnContent(stmtNode sqlSnippet, stripped string, aliases map[string]string, tables map[string]bool, cat inventoryCatalog) []string {
	var violations []string
	for _, loc := range guardTextFuncRe.FindAllStringSubmatchIndex(stripped, -1) {
		fnName := strings.ToLower(stripped[loc[2]:loc[3]])
		args, ok := extractBalancedParenArgs(stripped, loc[1]-1)
		if !ok {
			continue
		}
		for _, ref := range guardColRefRe.FindAllStringSubmatch(args, -1) {
			alias, col := strings.ToLower(ref[1]), strings.ToLower(ref[2])
			for _, tbl := range resolveCandidateTables(alias, col, aliases, tables, cat) {
				if cat.contentText[tbl][col] || (cat.contentJSONB[tbl] != nil && cat.contentJSONB[tbl][col] != nil) {
					violations = append(violations, formatGuardViolation(stmtNode, "SQL function %s(...) on content column %s.%s", fnName, tbl, col))
				}
			}
		}
	}
	return violations
}

func checkPatternOpsOnContent(stmtNode sqlSnippet, stripped string, aliases map[string]string, tables map[string]bool, cat inventoryCatalog) []string {
	var violations []string
	for _, m := range guardPatternOpRe.FindAllStringSubmatch(stripped, -1) {
		alias, col := strings.ToLower(m[1]), strings.ToLower(m[2])
		for _, tbl := range resolveCandidateTables(alias, col, aliases, tables, cat) {
			if cat.contentText[tbl][col] {
				violations = append(violations, formatGuardViolation(stmtNode, "pattern comparison on content column %s.%s (%sqlText)", tbl, col, strings.TrimSpace(m[0])))
			}
		}
	}
	return violations
}

func checkComparisonsOnContent(stmtNode sqlSnippet, stripped string, aliases map[string]string, tables map[string]bool, cat inventoryCatalog) []string {
	noSet := guardUpdateSetRe.ReplaceAllStringFunc(stripped, func(seg string) string {
		for _, kw := range []string{"WHERE", "RETURNING", "FROM"} {
			if idx := strings.LastIndex(strings.ToUpper(seg), kw); idx > 0 {
				return " " + seg[idx:]
			}
		}
		return " "
	})
	var violations []string
	for _, re := range []*regexp.Regexp{guardCompareOpRe, guardRHSCompareOpRe} {
		for _, m := range re.FindAllStringSubmatch(noSet, -1) {
			alias, col := strings.ToLower(m[1]), strings.ToLower(m[2])
			for _, tbl := range resolveCandidateTables(alias, col, aliases, tables, cat) {
				if cat.contentText[tbl][col] {
					violations = append(violations, formatGuardViolation(stmtNode, "SQL comparison on content column %s.%s (%sqlText)", tbl, col, strings.TrimSpace(m[0])))
				}
			}
		}
	}
	return violations
}

func checkOrderByOnContent(stmtNode sqlSnippet, stripped string, aliases map[string]string, tables map[string]bool, cat inventoryCatalog) []string {
	var violations []string
	for _, m := range guardOrderByRe.FindAllStringSubmatch(stripped, -1) {
		for _, ref := range guardColRefRe.FindAllStringSubmatch(m[1], -1) {
			alias, col := strings.ToLower(ref[1]), strings.ToLower(ref[2])
			for _, tbl := range resolveCandidateTables(alias, col, aliases, tables, cat) {
				if cat.contentText[tbl][col] {
					violations = append(violations, formatGuardViolation(stmtNode, "ORDER BY on content column %s.%s", tbl, col))
				}
			}
		}
	}
	return violations
}

func extractAliasesAndTables(sql string, cat inventoryCatalog) (map[string]string, map[string]bool) {
	aliases := make(map[string]string)
	tables := make(map[string]bool)
	for _, m := range guardTableRefRe.FindAllStringSubmatch(sql, -1) {
		tbl := strings.ToLower(m[1])
		if cat.allTableCols[tbl] == nil {
			continue
		}
		tables[tbl] = true
		aliases[tbl] = tbl
		if alias := strings.ToLower(m[2]); alias != "" && !sqlReservedAfterTable[alias] {
			aliases[alias] = tbl
		}
	}
	return aliases, tables
}

func resolveCandidateTables(alias, col string, aliases map[string]string, tables map[string]bool, cat inventoryCatalog) []string {
	if alias != "" {
		if tbl, ok := aliases[alias]; ok {
			return []string{tbl}
		}
		return nil
	}
	var out []string
	for tbl := range tables {
		if cat.allTableCols[tbl][col] {
			out = append(out, tbl)
		}
	}
	sort.Strings(out)
	return out
}

func extractBalancedParenArgs(sqlText string, openIdx int) (string, bool) {
	if openIdx < 0 || openIdx >= len(sqlText) || sqlText[openIdx] != '(' {
		return "", false
	}
	depth := 0
	for i := openIdx; i < len(sqlText); i++ {
		switch sqlText[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return sqlText[openIdx+1 : i], true
			}
		}
	}
	return "", false
}

func formatGuardViolation(stmtNode sqlSnippet, msg string, args ...any) string {
	return stmtNode.file + ":" + strconv.Itoa(stmtNode.line) + ": " + strings.ReplaceAll(strings.TrimSpace(fmt.Sprintf(msg, args...)), "\n", " ")
}
