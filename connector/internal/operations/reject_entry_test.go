package operations

import (
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"testing"

	"odea/connector/internal/pyjson"
)

func TestRejectEntry(t *testing.T) {
	rep := pyjson.O(
		"thread_id", int64(42),
		"request_id", int64(12),
		"withdrawn", int64(1),
		"warned", "assistant-gemini@host#assist",
		"reason", "Fil perso de Emma",
	)
	g, seenSet := fakeOperations(v3fake.Unserved(rep, "request_id", "withdrawn"), nil)
	out, err := Table["reject-join"](g, A{
		"thread": grammar.Int64(42),
		"target": grammar.Str("assistant-gemini@host"),
		"reason": grammar.Str("Fil perso de Emma")}, nil)
	if err != nil {
		t.Fatalf("erreur inattendue : %v", err)
	}
	if len(*seenSet) != 1 || (*seenSet)[0].method != "POST" || (*seenSet)[0].path != "/api/v3/threads/42/reject-join" {
		t.Fatalf("appels = %+v", *seenSet)
	}
	expected := "ok entry request rejected · thread 42 · assistant-gemini@host#assist notified"
	if out.Text != expected {
		t.Fatalf("sortie = %q, attendu %q", out.Text, expected)
	}
}
