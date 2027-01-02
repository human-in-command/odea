package session_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"odea/server/internal/testhttp"
	"odea/shared/apiv3"
)

func TestHandoffKeepsTheCodePG(t *testing.T) {
	bench := newHandoffBench(t)
	ctx := context.Background()

	post := func(path string, body map[string]any, headers map[string]string, want int) map[string]any {
		t.Helper()
		response, raw := testhttp.RtJSON(t, bench.srv, http.MethodPost, path, body, headers)
		if response.StatusCode != want {
			t.Fatalf("POST %s status=%d body=%s", path, response.StatusCode, raw)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return out
	}
	stored := func(query string, args ...any) int64 {
		t.Helper()
		var value int64
		if err := bench.pool.QueryRow(ctx, query, args...).Scan(&value); err != nil {
			t.Fatalf("read %q: %v", query, err)
		}
		return value
	}
	named := func(code string, secret apiv3.SessionSecret) map[string]string {
		headers := map[string]string{"X-Odea-Token": bench.token, "X-Odea-Session": code}
		if secret != "" {
			headers[apiv3.SessionSecretHeader] = string(secret)
		}
		return headers
	}
	secretOf := func(fill byte) apiv3.SessionSecret {
		t.Helper()
		secret, err := apiv3.GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{fill}, apiv3.SessionSecretBytes)))
		if err != nil {
			t.Fatal(err)
		}
		return secret
	}
	protect := func(secret apiv3.SessionSecret) map[string]any {
		if secret == "" {
			return nil
		}
		return map[string]any{"session_secret": string(secret)}
	}
	launch := func(role, sessionKey string, secret apiv3.SessionSecret) (int64, string) {
		t.Helper()
		out := post("/api/v3/sessions/launch", map[string]any{
			"machine": "workstation-golden", "tool": "gemini", "level": "advanced", "role": role,
			"new_thread": map[string]any{"subject": "shared code " + role},
		}, bench.opHeaders, http.StatusCreated)
		return bench.declare(int64(out["action_id"].(float64)), sessionKey, protect(secret))
	}
	askHandoff := func(predecessor int64, secret apiv3.SessionSecret) int64 {
		t.Helper()
		post(fmt.Sprintf("/api/v3/sessions/%d/handoffs", predecessor), map[string]any{"reason": "shared code"},
			named(fmt.Sprint(predecessor), secret), http.StatusCreated)
		return bench.handoffAction(predecessor, "## In progress\nShared code.\n## Next steps\nGo on.", secret)
	}

	t.Run("two handoffs keep one code and a request reaches the last relay", func(t *testing.T) {
		first, code := launch("relay-chain", "chain-1", "")
		second, secondCode := bench.declare(askHandoff(first, ""), "chain-2", nil)
		third, thirdCode := bench.declare(askHandoff(second, ""), "chain-3", nil)
		if secondCode != code || thirdCode != code {
			t.Fatalf("declared codes = %s, %s, %s, want one", code, secondCode, thirdCode)
		}
		if first == second || second == third {
			t.Fatalf("numbers = %d, %d, %d, want three", first, second, third)
		}
		peer := post("/api/v3/sessions", map[string]any{"name": "peer", "agent_type": "claude-code", "repo": "agora"},
			map[string]string{"X-Odea-Token": bench.token}, http.StatusOK)
		peerHeaders := named(peer["code"].(string), "")
		thread := post("/api/v3/threads", map[string]any{
			"subject": "to the code", "participants": []string{"golden-gemini@workstation-golden#" + code},
		}, peerHeaders, http.StatusCreated)
		request := post(fmt.Sprintf("/api/v3/threads/%d/requests", int64(thread["id"].(float64))), map[string]any{
			"content": "who holds the code?", "recipients": []string{"#" + code},
		}, peerHeaders, http.StatusCreated)
		messageID := int64(request["message"].(map[string]any)["id"].(float64))
		if got := stored(`SELECT session_id FROM request_statuses WHERE message_id = $1`, messageID); got != third {
			t.Fatalf("the request reached session %d, want the last relay %d", got, third)
		}
	})

	t.Run("a successor after an abandoned handoff keeps its own code", func(t *testing.T) {
		first, code := launch("relay-abandoned", "abandoned-1", "")
		late, lateCode := bench.declare(askHandoff(first, ""), "abandoned-2", map[string]any{"name": "moved-away", "repo": "elsewhere"})
		if got := stored(`SELECT count(*) FROM handoffs WHERE session_id = $1 AND state = 'abandoned'`, first); got != 1 {
			t.Fatalf("abandoned handoffs = %d, want 1", got)
		}
		if lateCode == code || lateCode == "" {
			t.Fatalf("session %d declared %q, want a code of its own, not %q", late, lateCode, code)
		}
	})

	t.Run("two open relays each answer to their own secret", func(t *testing.T) {
		formerSecret, currentSecret := secretOf(1), secretOf(2)
		former, code := launch("relay-secrets", "secrets-1", formerSecret)
		current, currentCode := bench.declare(askHandoff(former, formerSecret), "secrets-2", protect(currentSecret))
		if currentCode != code {
			t.Fatalf("declared codes = %s then %s, want one", code, currentCode)
		}
		stored(`UPDATE sessions SET ended_at = NULL, end_reason = NULL WHERE id = $1 RETURNING id`, former)
		witness := post("/api/v3/sessions", map[string]any{"name": "witness", "agent_type": "claude-code", "repo": "agora"},
			map[string]string{"X-Odea-Token": bench.token}, http.StatusOK)
		invited := "witness@workstation-golden#" + witness["code"].(string)
		formerRefused := post("/api/v3/threads", map[string]any{
			"subject": fmt.Sprintf("signed by %d", former), "participants": []string{invited},
		}, named(code, formerSecret), http.StatusConflict)
		if got, _ := formerRefused["error"].(string); got != string(apiv3.CodeHandoffCompleted) {
			t.Fatalf("former relay error = %q, want %q", got, apiv3.CodeHandoffCompleted)
		}
		currentHeaders := named(code, currentSecret)
		thread := post("/api/v3/threads", map[string]any{
			"subject": fmt.Sprintf("signed by %d", current), "participants": []string{invited},
		}, currentHeaders, http.StatusCreated)
		message := post(fmt.Sprintf("/api/v3/threads/%d/messages", int64(thread["id"].(float64))),
			map[string]any{"content": "signed"}, currentHeaders, http.StatusCreated)
		messageID := int64(message["message"].(map[string]any)["id"].(float64))
		if got := stored(`SELECT author_session FROM messages WHERE id = $1`, messageID); got != current {
			t.Errorf("message signed by session %d, want %d", got, current)
		}
		for label, headers := range map[string]map[string]string{
			"shared code":     named(code, secretOf(3)),
			"former relay ID": named(fmt.Sprint(former), secretOf(3)),
		} {
			response, raw := testhttp.RtJSON(t, bench.srv, http.MethodGet, "/api/v3/me", nil, headers)
			if response.StatusCode != http.StatusUnauthorized {
				t.Fatalf("an unknown secret (%s): status=%d body=%s", label, response.StatusCode, raw)
			}
		}
	})
}
