package connector

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func TestReadConfigDecodeTolerance(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		wantMachine string
		wantTools   map[string]string
		wantRepos   map[string]string
		wantPubKey  string
		wantVersion configVersion
	}{
		{
			name:        "canonical_with_extra_and_unknown_choice_state",
			raw:         `{"machine":"sentinel","account":"alice","version":"9","tools":{"claude-code":"confirmed","codex":"future_state"},"roots":{"/repo":"confirmed"},"tool_accounts":{"anthropic:1":"excluded"},"repositories":{"/Repo/A":"confirmed"},"trusted_roots":{"/repo":"confirmed"},"choices":{"tools":{"claude-code":"confirmed"}},"folders":["/repo/a"],"installations":[{"id":1,"machine_id":2,"machine":"sentinel","tool":"claude-code","version":"2.1.0","compat_status":"supported","accounts":[{"tool_account_id":5,"models":["opus"],"status":"ready"}]}],"publication_key":"pk-test-1","served_version":"1.2.3","confirmed":true,"extra":1}`,
			wantMachine: "sentinel",
			wantTools:   map[string]string{"claude-code": "confirmed"},
			wantRepos:   map[string]string{"/Repo/A": "confirmed"},
			wantPubKey:  "pk-test-1",
			wantVersion: configVersionFromString("9"),
		},
		{
			name:        "empty_object",
			raw:         `{}`,
			wantMachine: "",
			wantTools:   map[string]string{},
			wantRepos:   map[string]string{},
			wantVersion: configVersion{},
		},
		{
			name:        "null_fields",
			raw:         `{"machine":null,"version":null,"tools":null,"roots":null,"tool_accounts":null,"repositories":null,"trusted_roots":null,"publication_key":null}`,
			wantMachine: "",
			wantTools:   map[string]string{},
			wantRepos:   map[string]string{},
			wantVersion: configVersion{},
		},
		{
			name:        "wrong_types_fall_back_to_pyjson",
			raw:         `{"machine":42,"version":7,"tools":{"claude-code":"confirmed","bad":123},"repositories":{"/repo/b":"excluded"},"publication_key":99}`,
			wantMachine: "42",
			wantTools:   map[string]string{"claude-code": "confirmed"},
			wantRepos:   map[string]string{"/repo/b": "excluded"},
			wantVersion: newConfigVersion([]byte("7")),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatalf("pyjson.Load: %v", err)
			}
			oldChoices, oldName, oldVer, oldPK := decodeConnectorConfig(nil, parsed)
			newChoices, newName, newVer, newPK := decodeConnectorConfig([]byte(tc.raw), parsed)
			if !reflect.DeepEqual(newChoices, oldChoices) || newName != oldName || newPK != oldPK || !newVer.Equal(oldVer) {
				t.Fatalf("parity mismatch: new=(%v,%q,%#v,%q) old=(%v,%q,%#v,%q)",
					newChoices, newName, newVer, newPK, oldChoices, oldName, oldVer, oldPK)
			}
			if !newVer.Equal(tc.wantVersion) {
				t.Fatalf("version = %q, want %q", newVer.String(), tc.wantVersion.String())
			}
			if newName != tc.wantMachine {
				t.Fatalf("machine = %q, want %q", newName, tc.wantMachine)
			}
			if !reflect.DeepEqual(newChoices["tools"], tc.wantTools) {
				t.Fatalf("tools = %v, want %v", newChoices["tools"], tc.wantTools)
			}
			if !reflect.DeepEqual(newChoices["repositories"], tc.wantRepos) {
				t.Fatalf("repositories = %v, want %v", newChoices["repositories"], tc.wantRepos)
			}
			if newPK != tc.wantPubKey {
				t.Fatalf("publication_key = %q, want %q", newPK, tc.wantPubKey)
			}

			withMemoryConnectorEndpoint(t, http.MethodGet, "/api/v3/connector/config", tc.raw, func(c *Connector, _ *[]string) {
				c.Machine = machine.LocalePath()
				c.ConfigFile = filepath.Join(t.TempDir(), "config.json")
				if err := os.WriteFile(c.ConfigFile, []byte(`{"url":"https://odea.invalid"}`), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := c.ReadConfig(); err != nil {
					t.Fatalf("ReadConfig: %v", err)
				}
				if c.MachineName() != tc.wantMachine {
					t.Fatalf("MachineName = %q, want %q", c.MachineName(), tc.wantMachine)
				}
			})
		})
	}
}

func TestDeclareDecodeTolerance(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		wantLines   []string
		wantIgnored []string
		wantJournal string
	}{
		{
			name:        "canonical_with_null_and_populated_versions_and_extra",
			raw:         `{"installations":[{"id":1,"machine_id":2,"machine":"m","tool":"claude-code","version":"2.1.0","compat_status":"supported"},{"id":2,"machine_id":2,"machine":"m","tool":"codex","version":null,"compat_status":"future_compat"}],"items":[],"extra":true}`,
			wantLines:   []string{"claude-code 2.1.0 (None, 0 repo(s))", "codex None (None, 0 repo(s))"},
			wantJournal: "declare: claude-code 2.1.0 (None, 0 repo(s)), codex None (None, 0 repo(s))",
		},
		{
			name:        "empty_installations",
			raw:         `{"installations":[],"items":[]}`,
			wantJournal: "declare: no tool",
		},
		{
			name:        "null_installations",
			raw:         `{"installations":null}`,
			wantJournal: "declare: no tool",
		},
		{
			name:        "wrong_type_on_tool_falls_back_to_pyjson",
			raw:         `{"installations":[{"tool":null,"version":123}]}`,
			wantLines:   []string{"None 123 (None, 0 repo(s))"},
			wantJournal: "declare: None 123 (None, 0 repo(s))",
		},
		{
			name:        "wrong_type_version_bool_with_repositories_null",
			raw:         `{"installations":[{"tool":"claude-code","version":true,"state":"confirmed","repositories":null}]}`,
			wantLines:   []string{"claude-code True (confirmed, 0 repo(s))"},
			wantJournal: "declare: claude-code True (confirmed, 0 repo(s))",
		},
		{
			name:        "legacy_state_repositories_and_ignored",
			raw:         `{"installations":[{"tool":"claude-code","version":"1.0","state":"confirmed","repositories":["a","b"]}],"ignored":["system"]}`,
			wantLines:   []string{"claude-code 1.0 (confirmed, 2 repo(s))"},
			wantIgnored: []string{"system"},
			wantJournal: "declare: claude-code 1.0 (confirmed, 2 repo(s))",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatalf("pyjson.Load: %v", err)
			}
			oldLines, oldIgnored := decodeDeclaredInstallations(nil, parsed)
			newLines, newIgnored := decodeDeclaredInstallations([]byte(tc.raw), parsed)
			if !reflect.DeepEqual(newLines, oldLines) || !reflect.DeepEqual(newIgnored, oldIgnored) {
				t.Fatalf("parity mismatch: new=(%v,%v) old=(%v,%v)", newLines, newIgnored, oldLines, oldIgnored)
			}
			if !reflect.DeepEqual(newLines, tc.wantLines) || !reflect.DeepEqual(newIgnored, tc.wantIgnored) {
				t.Fatalf("got (%v,%v), want (%v,%v)", newLines, newIgnored, tc.wantLines, tc.wantIgnored)
			}

			withMemoryConnectorEndpoint(t, http.MethodPut, "/api/v3/connector/installations", tc.raw, func(c *Connector, journal *[]string) {
				c.Machine = machine.LocalePath()
				if err := c.Declare(); err != nil {
					t.Fatalf("Declare: %v", err)
				}
				if len(*journal) == 0 || (*journal)[0] != tc.wantJournal {
					t.Fatalf("journal = %#v, want first %q", *journal, tc.wantJournal)
				}
			})
		})
	}
}

func TestSendAccountsDecodeTolerance(t *testing.T) {
	items := []AccountItem{{Provider: "anthropic", Quotas: []AccountQuotaWindow{}}}
	keys := []string{"anthropic:acct:1"}

	cases := []struct {
		name        string
		raw         string
		wantJournal string
		wantPostp   bool
	}{
		{
			name:        "canonical_with_windows_and_next_read_at_and_extra",
			raw:         `{"tool_accounts":[{"id":10,"provider":"anthropic","label":"Claude","quotas":[{"id":1,"tool_account_id":10,"scope":"all","window":"5h","window_name":"5h","utilization":12,"resets_at":null,"measured_at":"2026-12-20T10:00:00Z","source":"connector","reliability":"official","machine":"sentinel"}],"next_read_at":"2099-01-01T00:00:00Z","error":null}],"extra":1}`,
			wantJournal: "accounts: anthropic 1 window(s)",
			wantPostp:   true,
		},
		{
			name:        "canonical_error_account",
			raw:         `{"tool_accounts":[{"id":10,"provider":"anthropic","label":"Claude","quotas":[],"next_read_at":null,"error":"timeout"}]}`,
			wantJournal: "accounts: anthropic unavailable (timeout)",
		},
		{
			name:        "empty_tool_accounts_falls_back_to_sent_items",
			raw:         `{"tool_accounts":[]}`,
			wantJournal: "accounts: anthropic 0 window(s)",
		},
		{
			name:        "wrong_type_next_read_at_falls_back_to_pyjson",
			raw:         `{"tool_accounts":[{"provider":"anthropic","quotas":[{}],"next_read_at":123,"error":null}]}`,
			wantJournal: "accounts: anthropic 1 window(s)",
		},
		{
			name:        "legacy_ignored_field_falls_back_to_pyjson",
			raw:         `{"tool_accounts":[{"provider":"anthropic","ignored":"duplicate"}]}`,
			wantJournal: "accounts: anthropic skipped (duplicate)",
		},
		{
			name:        "null_tool_accounts_falls_back_to_sent_items",
			raw:         `{"tool_accounts":null}`,
			wantJournal: "accounts: anthropic 0 window(s)",
		},
		{
			name:        "non_string_error_falls_back_to_pyjson",
			raw:         `{"tool_accounts":[{"provider":"anthropic","error":503,"next_read_at":null}]}`,
			wantJournal: "accounts: anthropic unavailable (503)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withMemoryConnectorEndpoint(t, http.MethodPut, "/api/v3/connector/tool-accounts", tc.raw, func(c *Connector, journal *[]string) {
				if err := c.sendAccounts(items, keys, false); err != nil {
					t.Fatalf("sendAccounts: %v", err)
				}
				if len(*journal) != 1 || (*journal)[0] != tc.wantJournal {
					t.Fatalf("journal = %#v, want [%q]", *journal, tc.wantJournal)
				}
				if got := c.postpone(keys[0], time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)); got != tc.wantPostp {
					t.Fatalf("postpone = %v, want %v", got, tc.wantPostp)
				}
			})
		})
	}
}

func TestOutOfCreditAndTurnDecodeTolerance(t *testing.T) {
	t.Run("out_of_credit", func(t *testing.T) {
		raw := []byte(`{"recorded":true,"provider":"anthropic","scope":"all","window":"5h","session_id":7,"auto_switch_on_unavailable":true,"failover_eligible":false,"extra":1}`)
		resp, ok := decodeOutOfCreditResponse(raw)
		if !ok || !resp.Recorded || !resp.AutoSwitch || resp.SessionID == nil || *resp.SessionID != 7 {
			t.Fatalf("decodeOutOfCreditResponse = (%+v, %v)", resp, ok)
		}
		if _, ok := decodeOutOfCreditResponse([]byte(`{"recorded":"bad"}`)); ok {
			t.Fatal("expected false on malformed OutOfCreditResponse")
		}
	})

	t.Run("turn_success", func(t *testing.T) {
		resp, ok := decodeTurnSuccessResponse([]byte(`{"ok":true,"extra":1}`))
		if !ok || !resp.OK {
			t.Fatalf("decodeTurnSuccessResponse = (%+v, %v)", resp, ok)
		}
		if _, ok := decodeTurnSuccessResponse(nil); ok {
			t.Fatal("expected false on empty TurnSuccessResponse")
		}
	})

	t.Run("turn_failure_wait_parity", func(t *testing.T) {
		cases := []struct {
			name string
			raw  string
			want bool
		}{
			{"canonical_wait_true", `{"said":true,"wait":true,"extra":1}`, true},
			{"canonical_wait_false", `{"said":true,"wait":false}`, false},
			{"null_wait", `{"said":false,"wait":null}`, false},
			{"absent_wait", `{}`, false},
			{"wrong_type_truthy_falls_back_to_pyjson", `{"wait":1}`, true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				parsed, err := pyjson.Load([]byte(tc.raw))
				if err != nil {
					t.Fatal(err)
				}
				oldGot := decodeTurnFailureWait(nil, parsed)
				newGot := decodeTurnFailureWait([]byte(tc.raw), parsed)
				if newGot != oldGot || newGot != tc.want {
					t.Fatalf("got=%v old=%v want=%v", newGot, oldGot, tc.want)
				}
			})
		}

		withMemoryConnectorEndpoint(t, http.MethodPost, "/api/v3/connector/turn-failures", `{"said":true,"wait":true}`, func(c *Connector, journal *[]string) {
			c.NoteTurn("claude-code", contract.TurnResult{Key: "k1", Cause: "exit status 1", First: true})
			if len(*journal) != 0 {
				t.Fatalf("unexpected journal: %v", *journal)
			}
			// Wait=true reset reported=false, so wakeFailures-1 more crashes trigger report.
			if c.turns.due("claude-code|k1", contract.TurnResult{Key: "k1", Cause: "exit status 1"}, time.Now().Add(time.Second)) {
				t.Fatal("first wake-up after wait=true should not report yet")
			}
		})
	})

	t.Run("out_of_credit_http_roundtrip", func(t *testing.T) {
		done := make(chan string, 1)
		before := api.Transport
		api.Transport = &http.Transport{}
		defer func() { api.Transport = before }()
		api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"recorded":true,"provider":"anthropic","scope":"all","window":"5h","session_id":null,"auto_switch_on_unavailable":false,"failover_eligible":true}`)),
			}, nil
		}))
		c := &Connector{
			Journal: func(s string) {
				select {
				case done <- s:
				default:
				}
			},
			token: "tok",
			URL:   "memory://odea.invalid",
		}
		c.ReportOutOfCredit("anthropic", "5h", time.Time{}, "limit hit")
		select {
		case msg := <-done:
			if !strings.Contains(msg, "reported to Odea") {
				t.Fatalf("unexpected journal: %q", msg)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for ReportOutOfCredit")
		}
		_ = apiv3.OutOfCreditResponse{}
	})
}
