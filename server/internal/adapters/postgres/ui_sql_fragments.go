package postgres

import "strings"

func uiUserSeesThreadAliasSQL(alias string) string {
	return strings.ReplaceAll(uiUserSeesThreadSQL, "t.", alias+".")
}

func uiUserSeesThreadUserParamSQL(userParam string) string {
	return strings.ReplaceAll(uiUserSeesThreadSQL, "$1", userParam)
}

func uiSessionRepoSQLExpr(defaultLiteral string) string {
	return `COALESCE(` +
		`CASE WHEN a.name <> a.agent_type THEN NULLIF(a.repo, '') END, ` +
		`NULLIF(regexp_replace(regexp_replace(COALESCE(s.repo_root, ''), '[/\\]+$', ''), '^.*[/\\]', ''), ''), ` +
		`NULLIF(regexp_replace(regexp_replace(COALESCE(s.cwd, ''), '[/\\]+$', ''), '^.*[/\\]', ''), ''), ` +
		`NULLIF(a.repo, ''), ` +
		defaultLiteral +
		`)`
}
