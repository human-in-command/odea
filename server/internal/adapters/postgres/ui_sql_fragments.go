package postgres

import "strings"

// uiUserSeesThreadAliasSQL returns uiUserSeesThreadSQL rewritten for a threads table alias other than t.
func uiUserSeesThreadAliasSQL(alias string) string {
	return strings.ReplaceAll(uiUserSeesThreadSQL, "t.", alias+".")
}

// uiUserSeesThreadUserParamSQL returns uiUserSeesThreadSQL rewritten for a positional user parameter other than $1.
func uiUserSeesThreadUserParamSQL(userParam string) string {
	return strings.ReplaceAll(uiUserSeesThreadSQL, "$1", userParam)
}

// uiSessionRepoSQLExpr resolves the repository name for a session joined with its agent (aliases s and a).
func uiSessionRepoSQLExpr(defaultLiteral string) string {
	return `COALESCE(` +
		`CASE WHEN a.name <> a.agent_type THEN NULLIF(a.repo, '') END, ` +
		`NULLIF(regexp_replace(regexp_replace(COALESCE(s.repo_root, ''), '[/\\]+$', ''), '^.*[/\\]', ''), ''), ` +
		`NULLIF(regexp_replace(regexp_replace(COALESCE(s.cwd, ''), '[/\\]+$', ''), '^.*[/\\]', ''), ''), ` +
		`NULLIF(a.repo, ''), ` +
		defaultLiteral +
		`)`
}
