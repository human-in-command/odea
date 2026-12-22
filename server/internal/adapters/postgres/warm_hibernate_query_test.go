package postgres

import (
	"strings"
	"testing"
)

// squashSQL collapses every run of whitespace, so the checks do not depend on
// how the query is indented.
func squashSQL(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// The last message of a session ignores soft-deleted messages: the message
// index is partial on deleted_at IS NULL, so the subquery must repeat it.
func TestWarmHibernateCandidatesQueryIgnoresDeletedMessages(t *testing.T) {
	t.Parallel()
	q := squashSQL(listWarmHibernateCandidatesSQL)
	want := "FROM messages m WHERE m.author_session = s.id AND m.deleted_at IS NULL ) AS last_message_at"
	if !strings.Contains(q, want) {
		t.Fatalf("last_message_at subquery must skip soft-deleted messages: missing %q", want)
	}
}

// launched_by_agora is three separate EXISTS branches, each using its own index,
// and the session_key lookup runs only when the two others find nothing.
func TestWarmHibernateCandidatesQueryLaunchBranchesAreSeparate(t *testing.T) {
	t.Parallel()
	q := squashSQL(listWarmHibernateCandidatesSQL)
	start := strings.Index(q, "CASE WHEN EXISTS (")
	end := strings.Index(q, ") END AS launched_by_agora")
	if start < 0 || end < start {
		t.Fatalf("launched_by_agora must be a CASE over EXISTS branches")
	}
	parts := strings.Split(q[start:end+1], " THEN TRUE ")
	if len(parts) != 3 {
		t.Fatalf("launched_by_agora must have two WHEN branches and one ELSE, got %d parts", len(parts))
	}

	const shared = "la.type IN ('odea/host.session.spawn', 'spawn') AND la.state IN ('done', 'in_progress')"
	for i, part := range parts {
		if !strings.Contains(part, shared) {
			t.Fatalf("launch branch %d lost the shared type and state filters", i)
		}
	}

	if !strings.Contains(parts[0], "la.id = s.spawn_action_id") || strings.Contains(parts[0], "session_key") {
		t.Fatalf("first WHEN must be the spawn action lookup only, got %q", parts[0])
	}
	if !strings.Contains(parts[1], "la.target_session_id = s.id") || strings.Contains(parts[1], "session_key") {
		t.Fatalf("second WHEN must be the target session lookup only, got %q", parts[1])
	}
	if !strings.HasPrefix(parts[2], "ELSE EXISTS (") {
		t.Fatalf("session_key lookup must sit in the ELSE branch, got %q", parts[2])
	}
	if !strings.Contains(parts[2], "s.session_key IS NOT NULL") || !strings.Contains(parts[2], "li.machine_id = ag.machine_id") {
		t.Fatalf("ELSE branch must keep the session_key and machine checks")
	}
	if strings.Contains(q, "OR la.target_session_id = s.id") {
		t.Fatalf("target session lookup must not be OR-ed with the other launch lookups")
	}
}
