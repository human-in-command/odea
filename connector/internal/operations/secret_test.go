package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

func TestSecretEntrustDefaultTTL(t *testing.T) {
	const secretValue = "sk-live-never-echo-me-12345"
	var gotMethod, gotPath string
	var gotBody *pyjson.Object
	g := testOps(t, func(method, path string, body any) (any, error) {
		gotMethod = method
		gotPath = path
		gotBody = asBody(body)
		return pyjson.O(
			"id", int64(42),
			"thread_id", int64(35),
			"label", "Staging API key",
			"for_human", true,
			"ttl_minutes", int64(15),
			"message_id", int64(900),
		), nil
	})
	val := secretValue
	out, err := Table["secret"](g, A{"thread": grammar.Int64(35), "label": grammar.Str("Staging API key")}, &val)
	if err != nil {
		t.Fatalf("secret operation failed: %v", err)
	}
	want := `ok secret #42 "Staging API key" entrusted for human · thread 35 · expires in 15 min`
	if out.Text != want {
		t.Fatalf("output text = %q, want %q", out.Text, want)
	}
	if strings.Contains(out.Text, secretValue) {
		t.Fatal("output text must never echo the secret value")
	}
	if gotMethod != "POST" || gotPath != "/api/v3/threads/35/secrets" {
		t.Fatalf("unexpected request: %s %s", gotMethod, gotPath)
	}
	if gotBody == nil {
		t.Fatal("expected non-nil request body")
	}
	if ttl, ok := pyjson.Int(gotBody.Get("ttl_minutes")); !ok || gotBody.Get("label") != "Staging API key" || gotBody.Get("value") != secretValue || gotBody.Get("for_human") != true || ttl != 15 {
		t.Fatalf("unexpected request body: %v", gotBody)
	}
}

func TestSecretEntrustCustomTTL(t *testing.T) {
	const secretValue = "temp-db-pass-9876"
	var gotBody *pyjson.Object
	g := testOps(t, func(method, path string, body any) (any, error) {
		gotBody = asBody(body)
		return pyjson.O(
			"id", int64(77),
			"thread_id", int64(12),
			"label", "Temporary DB password",
			"for_human", true,
			"ttl_minutes", int64(30),
			"message_id", int64(901),
		), nil
	})
	val := secretValue
	out, err := Table["secret"](g, A{"thread": grammar.Int64(12), "label": grammar.Str("Temporary DB password"), "ttl": grammar.Int64(30)}, &val)
	if err != nil {
		t.Fatalf("secret operation failed: %v", err)
	}
	want := `ok secret #77 "Temporary DB password" entrusted for human · thread 12 · expires in 30 min`
	if out.Text != want {
		t.Fatalf("output text = %q, want %q", out.Text, want)
	}
	if strings.Contains(out.Text, secretValue) {
		t.Fatal("output text must never echo the secret value")
	}
	if gotBody == nil {
		t.Fatal("expected non-nil request body")
	}
	if ttl, ok := pyjson.Int(gotBody.Get("ttl_minutes")); !ok || ttl != 30 {
		t.Fatalf("ttl_minutes = %v, want 30", gotBody)
	}
}

func TestSecretEmptyValueRefused(t *testing.T) {
	called := false
	g := testOps(t, func(method, path string, body any) (any, error) {
		called = true
		return pyjson.O(), nil
	})
	empty := ""
	if _, err := Table["secret"](g, A{"thread": grammar.Int64(12), "label": grammar.Str("API key")}, &empty); err == nil {
		t.Fatal("expected usage error for empty secret value")
	}
	if called {
		t.Fatal("expected 0 HTTP calls on empty value")
	}
}

func TestSecretToSessionEntrustsOneSessionNotTheHuman(t *testing.T) {
	const secretValue = "to-session-value-55"
	var gotPath string
	var sent any
	ops := testOps(t, func(method, path string, body any) (any, error) {
		gotPath = path
		sent = body
		return pyjson.O("id", int64(81), "thread_id", int64(35), "message_id", int64(902), "recipient_count", int64(1)), nil
	})
	val := secretValue
	out, err := Table["secret"](ops, A{"thread": grammar.Int64(35), "label": grammar.Str("Staging API key"), "to": grammar.Int64(61), "ttl": grammar.Int64(30)}, &val)
	if err != nil {
		t.Fatalf("secret --to failed: %v", err)
	}
	want := "ok secret #81 entrusted to session 61 · thread 35 · expires in 30 min"
	if out.Text != want {
		t.Fatalf("output text = %q, want %q", out.Text, want)
	}
	if strings.Contains(out.Text, secretValue) {
		t.Fatal("output text must never echo the secret value")
	}
	if gotPath != "/api/v3/threads/35/secrets" {
		t.Fatalf("unexpected path: %s", gotPath)
	}
	body, ok := sent.(secretSessionRequest)
	if !ok {
		t.Fatalf("request body type = %T, want the session request", sent)
	}
	if body.ForHuman || body.TTLSeconds != 1800 || body.Value != secretValue || body.Label != "Staging API key" || len(body.RecipientSessionIDs) != 1 || body.RecipientSessionIDs[0] != 61 {
		t.Fatalf("unexpected request body: %+v", body)
	}
}

func TestSecretToAnotherOwnerSaysItWaitsForApproval(t *testing.T) {
	ops := testOps(t, func(string, string, any) (any, error) {
		return pyjson.O("approval", "pending", "thread_id", int64(35), "recipient_session_id", int64(61)), nil
	})
	val := "held-value-31"
	out, err := Table["secret"](ops, A{"thread": grammar.Int64(35), "label": grammar.Str("Staging API key"), "to": grammar.Int64(61)}, &val)
	if err != nil {
		t.Fatalf("secret --to failed: %v", err)
	}
	want := "ok secret held for your owner's approval in For you · session 61 gets nothing until then · thread 35 · destroyed without an answer in 15 min · do not send it again, you are told the outcome"
	if out.Text != want {
		t.Fatalf("output text = %q, want %q", out.Text, want)
	}
}

func TestSecretGrammarAcceptsStdinAndFileOnly(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatalf("Embedded grammar: %v", err)
	}
	res, err := g.Parse([]string{"secret", "35", "--label", "API key", "--ttl", "20", "--file", "secret.txt"})
	if err != nil {
		t.Fatalf("Parse secret: %v", err)
	}
	thread, ok1 := res.Args.Int64("thread")
	ttl, ok2 := res.Args.Int64("ttl")
	if res.Command != "secret" || !ok1 || thread != 35 || res.Args.String("label") != "API key" || !ok2 || ttl != 20 || res.Args.String("file") != "secret.txt" {
		t.Fatalf("unexpected parsed args: %+v", res)
	}
	// Passing a secret value as an extra positional argument MUST be rejected.
	if _, err := g.Parse([]string{"secret", "35", "--label", "API key", "leaked-value"}); err == nil {
		t.Fatal("expected usage error when passing secret value as positional CLI argument")
	}
}
