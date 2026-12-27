package domain_test

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/testgolden"
)

var goldenDocuments = []string{
	``,
	`{}`,
	`null`,
	`[1]`,
	`{"trial": {"until": "2026-12-20T13:00:00Z"}, "backoff": {"n": 2}, "keep": {"z": 1, "a": [1.5, "<x>"]}}`,
	`{"trial": null, "read_backoff": {"n": 1}, "present": {"a": {}}, "missing": {"b": "why"}, "missing_codes": {"b": "unmeasured"},
	  "contract": "old", "plan": "free", "provider_label": "P",
	  "machines": {"devbox": {"error": "was", "error_code": "rate_limited", "extra": 1}, "other": "kept as is"}}`,
	`{"machines": "none", "contract": {"v": 1}}`,
}

func TestAccountBackoffWriteGolden(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	states := []*domain.AccountBackoff{
		nil,
		{N: 0, Until: at},
		{N: 3, Until: at.Add(time.Hour), Reason: "usage limit", Stated: true, At: at},
	}
	var got []json.RawMessage
	for _, doc := range goldenDocuments {
		if doc == `null` {
			continue
		}
		for _, st := range states {
			got = append(got, testgolden.Stored(t, domain.WriteAccountBackoff([]byte(doc), "", st)))
		}
	}
	testgolden.Assert(t, "account_backoff_written", got)
}

func TestToolAccountDeclarationMergeGolden(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	declarations := []struct {
		machine, contract, present, missing string
		codes                               map[string]string
		deferred                            bool
	}{
		{machine: "devbox", deferred: true},
		{machine: "devbox", contract: `null`, present: `null`, missing: `{}`},
		{machine: "devbox", contract: `"  "`, present: `{}`, missing: `{"b": 7, "c": null}`, codes: map[string]string{"b": "nonsense"}},
		{machine: " devbox ", contract: `{"v": 2, "a": 1}`, present: `{"a": {"via": "x", "n": 1.50}}`, missing: `{"b": "why"}`, codes: map[string]string{"b": "unmeasured", "c": "nonsense"}},
		{machine: "", contract: `"new"`, missing: `{}`},
		{machine: "", contract: `3`},
	}
	var got []json.RawMessage
	for _, doc := range goldenDocuments {
		for _, d := range declarations {
			decl := domain.ToolAccountDeclaration{
				Machine: d.machine, Key: " k ", ProviderLabel: " Claude ", Tools: []string{"a", "a", " "},
				State: "confirme", MissingCodes: d.codes, Deferred: d.deferred,
			}
			// Read as the connector's request is: the fields' types are not named.
			for _, f := range []struct {
				raw string
				dst any
			}{{d.contract, &decl.Contract}, {d.present, &decl.Present}, {d.missing, &decl.Missing}} {
				if f.raw == "" {
					continue
				}
				if err := json.Unmarshal([]byte(f.raw), f.dst); err != nil {
					t.Fatal(err)
				}
			}
			got = append(got, testgolden.Stored(t, domain.MergeToolAccountDeclaration([]byte(doc), decl, now)))
		}
	}
	testgolden.Assert(t, "tool_account_declaration_merged", got)
}

func TestInstallationCatalogReadsGolden(t *testing.T) {
	t.Parallel()
	docs := []string{``, `{}`, `{"models": null}`, `{"models": []}`, `{"models": "all"}`, `{"models": ["a", {"id": "b", "default": true}]}`, `{"Models": []}`, `[1]`}
	type read struct {
		Declares  bool
		Available []string
		IDs       []string
	}
	var got []read
	for _, doc := range docs {
		inst := domain.Installation{Tool: "claude-code", Capabilities: []byte(doc)}
		got = append(got, read{domain.InstallationDeclaresCatalog(inst), domain.InstallationAvailableModels(inst), domain.ExtractDeclaredModelIDs(inst.Capabilities)})
	}
	testgolden.Assert(t, "installation_catalog", got)
}
