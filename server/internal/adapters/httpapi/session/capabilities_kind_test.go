package session_test

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
)

func TestBuildSessionEffectiveCapabilitiesKinds(t *testing.T) {
	t.Parallel()

	instCaps, _ := json.Marshal(map[string]any{
		"present": map[string]any{
			"odea/host.session.spawn": map[string]any{"via": "cli", "reliability": "observed"},
			"odea/host.models.list":   map[string]any{"via": "catalogue_modeles", "reliability": "assumed"},
		},
		"missing": map[string]any{
			"odea/host.sessions.list": "only spawned conversations are tracked",
		},
		"missing_kinds": map[string]string{
			"odea/host.sessions.list": "not_applicable",
		},
	})
	accCaps, _ := json.Marshal(map[string]any{
		"missing": map[string]any{
			"odea/account.quota.read": "no recent Codex session rate limit reported",
		},
		"missing_codes": map[string]string{
			"odea/account.quota.read": "no_recent_rate_limit",
		},
	})
	sessCaps, _ := json.Marshal(map[string]any{
		"present": map[string]any{
			"odea/session.context.read": map[string]any{"via": "transcript", "reliability": "observed"},
		},
		"missing": map[string]any{
			"odea/session.permission.answer": "runs in autonomous mode",
			"odea/session.wake.push":         "no deliverer: conversation not held",
			"odea/session.compact.trigger":   "adapter gemini does not implement compacter()",
		},
		"missing_kinds": map[string]string{
			"odea/session.permission.answer": "not_applicable",
			"odea/session.wake.push":         "unavailable",
			"odea/session.compact.trigger":   "unsupported",
		},
	})

	caps, _, _ := httpx.BuildSessionEffectiveCapabilitiesFull(httpx.EffectiveCapabilitiesInput{
		SessionCaps:      sessCaps,
		InstallationCaps: instCaps,
		AccountCaps:      accCaps,
		HasAccount:       true,
	})

	if _, legacy := caps["odea/account.models.list"]; legacy {
		t.Fatalf("legacy odea/account.models.list must not be present")
	}

	wantKinds := map[string]string{
		"odea/host.session.spawn":        "yes",
		"odea/host.models.list":          "yes",
		"odea/host.sessions.list":        "not_applicable",
		"odea/account.quota.read":        "unavailable",
		"odea/session.context.read":      "yes",
		"odea/session.permission.answer": "not_applicable",
		"odea/session.wake.push":         "unavailable",
		"odea/session.compact.trigger":   "unsupported",
		"odea/host.fs.browse":            "unavailable",
	}
	for k, want := range wantKinds {
		entry, ok := caps[k]
		if !ok {
			t.Fatalf("capability %s missing from output", k)
		}
		if got := string(entry.Kind); got != want {
			t.Errorf("%s kind = %q, want %q (entry=%v)", k, got, want, entry)
		}
	}

	// Quota unmeasured maps to unsupported.
	unmeasuredAcc, _ := json.Marshal(map[string]any{
		"missing":       map[string]any{"odea/account.quota.read": "adapter xai does not implement lire_quotas()"},
		"missing_codes": map[string]string{"odea/account.quota.read": "unmeasured"},
	})
	caps2, _, _ := httpx.BuildSessionEffectiveCapabilitiesFull(httpx.EffectiveCapabilitiesInput{
		AccountCaps: unmeasuredAcc,
		HasAccount:  true,
	})
	if got := caps2["odea/account.quota.read"].Kind; got != "unsupported" {
		t.Errorf("unmeasured quota kind = %v, want unsupported", got)
	}
}
