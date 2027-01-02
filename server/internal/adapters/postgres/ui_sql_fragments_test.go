package postgres

import (
	"strings"
	"testing"
)

func TestUIUserSeesThreadSQLFragments(t *testing.T) {
	t.Parallel()

	if got := uiUserSeesThreadAliasSQL("t"); got != uiUserSeesThreadSQL {
		t.Fatalf("uiUserSeesThreadAliasSQL(\"t\") differs from uiUserSeesThreadSQL")
	}
	if got := uiUserSeesThreadUserParamSQL("$1"); got != uiUserSeesThreadSQL {
		t.Fatalf("uiUserSeesThreadUserParamSQL(\"$1\") differs from uiUserSeesThreadSQL")
	}

	thSQL := uiUserSeesThreadAliasSQL("th")
	if strings.Contains(thSQL, "t.") {
		t.Fatalf("uiUserSeesThreadAliasSQL(\"th\") still contains \"t.\": %s", thSQL)
	}
	for _, want := range []string{
		"(th.scope = 'personal' AND th.owner_user_id = $1)",
		"th.scope = 'team'",
		"AND th.team_id IS NOT NULL",
		"WHERE tp.thread_id = th.id",
		"WHERE cth.thread_id = th.id",
		"tm.team_id = th.team_id",
	} {
		if !strings.Contains(thSQL, want) {
			t.Fatalf("uiUserSeesThreadAliasSQL(\"th\") missing %q", want)
		}
	}

	p3SQL := uiUserSeesThreadUserParamSQL("$3")
	if strings.Contains(p3SQL, "$1") {
		t.Fatalf("uiUserSeesThreadUserParamSQL(\"$3\") still contains \"$1\": %s", p3SQL)
	}
	for _, want := range []string{
		"t.owner_user_id = $3",
		"AND tm.user_id = $3",
		"AND pa.user_id = $3",
		"AND pm.owner_user_id = $3",
		"AND str.owner_user_id = $3",
	} {
		if !strings.Contains(p3SQL, want) {
			t.Fatalf("uiUserSeesThreadUserParamSQL(\"$3\") missing %q", want)
		}
	}
}

func TestForYouMainLaunchRefusalSQLScopesThreadVisibility(t *testing.T) {
	t.Parallel()

	wantJoin := "LEFT JOIN threads t ON t.id = lr.thread_id AND " + uiUserSeesThreadSQL
	if !strings.Contains(forYouMainLaunchRefusalSQL, wantJoin) {
		t.Fatalf("forYouMainLaunchRefusalSQL must scope thread join with uiUserSeesThreadSQL")
	}
	if !strings.Contains(forYouMainLaunchRefusalSQL, "COALESCE(t.id::text, '') AS thread_id_text") {
		t.Fatalf("forYouMainLaunchRefusalSQL must project thread_id_text from scoped t.id")
	}
	if strings.Contains(forYouMainLaunchRefusalSQL, "lr.thread_id::text") {
		t.Fatalf("forYouMainLaunchRefusalSQL must not project raw lr.thread_id::text")
	}
}
