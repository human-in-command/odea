package connector

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/providers"
	"odea/connector/internal/testhome"
	"odea/connector/internal/tools/opencode"
	"odea/connector/internal/tools/pi"
	"odea/shared/apiv3"
)

func TestGoogleAPIKeyDeclarationAndNoLeak(t *testing.T) {
	dir := t.TempDir()
	testhome.Set(t, dir)
	rawKey := "AIza" + "SyConnectorDeclarationSecret001"
	keyPath := filepath.Join(dir, "google-api.key")
	if err := os.WriteFile(keyPath, []byte(rawKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(keyPath, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fakeBin := filepath.Join(dir, "pi")
	if err := os.WriteFile(fakeBin, []byte("fake\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	conf := &config.MachineConfig{
		Tools: map[string]*config.ToolConfig{
			"pi": {
				Binary: fakeBin,
				Models: []config.ModelConfig{
					{ID: "google/gemini-2.5-pro", Label: "Gemini 2.5 Pro", Window: 1048576},
				},
			},
		},
		Accounts: map[string]*config.AccountConfig{
			"google": {
				KeyFile: keyPath,
				Label:   "Google API Key",
			},
		},
	}

	var journals []string
	mach := machine.LocalePath()
	piAgent := pi.New(mach, conf.ToolSection("pi"), func(line string) { journals = append(journals, line) })
	googleProvs := providers.All(conf, "")
	var googleOnly []contract.Provider
	for _, prov := range googleProvs {
		if prov.Name() == "google" {
			googleOnly = append(googleOnly, prov)
		}
	}
	wireAccountSecrets([]contract.Tool{piAgent}, googleOnly)

	conn := &Connector{
		Conf:      conf,
		Machine:   mach,
		Tools:     []contract.Tool{piAgent},
		Providers: googleOnly,
		Journal:   func(line string) { journals = append(journals, line) },
		states:    map[string]string{"pi": "confirmed"},
		installations: map[string]*contract.Installation{
			"pi": {Tool: "pi", Binary: fakeBin, Version: "1.10.0"},
		},
		repos: map[string]repos{},
		rules: &contract.Rules{Roots: []string{dir}},
	}

	wantKey := providers.GoogleAPIKeyFingerprint(rawKey)
	body := conn.DeclarationBody()
	bodyJSON, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal DeclarationBody: %v", err)
	}
	if strings.Contains(string(bodyJSON), rawKey) {
		t.Fatalf("raw API key leaked into DeclarationBody: %s", string(bodyJSON))
	}
	if len(body.Installations) != 1 || len(body.Installations[0].Accounts) != 1 {
		t.Fatalf("expected 1 pi installation with 1 google api account, got %+v", body.Installations)
	}
	declaredAcc := body.Installations[0].Accounts[0]
	if declaredAcc.Provider != "google" ||
		declaredAcc.AccountKey != wantKey ||
		declaredAcc.AccountType != string(apiv3.ToolAccountTypeAPI) ||
		declaredAcc.BillingTier != string(apiv3.BillingTierPaid) ||
		len(declaredAcc.Models) != 1 {
		t.Fatalf("unexpected declared installation account: %+v", declaredAcc)
	}

	items := conn.AccountItems(false)
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		t.Fatalf("marshal AccountItems: %v", err)
	}
	if strings.Contains(string(itemsJSON), rawKey) {
		t.Fatalf("raw API key leaked into AccountItems: %s", string(itemsJSON))
	}
	if len(items) != 1 || items[0].Type != string(apiv3.ToolAccountTypeAPI) ||
		items[0].Identifier == nil || *items[0].Identifier != wantKey ||
		items[0].ErrorCode == nil || *items[0].ErrorCode != string(apiv3.QuotaReadNoEndpoint) {
		t.Fatalf("unexpected AccountItems: %+v", items)
	}

	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	itemsAfterDelete := conn.AccountItems(false)
	if len(itemsAfterDelete) != 1 || itemsAfterDelete[0].Identifier == nil ||
		*itemsAfterDelete[0].Identifier != wantKey || itemsAfterDelete[0].ErrorCode == nil ||
		*itemsAfterDelete[0].ErrorCode != string(apiv3.QuotaReadAuthFailed) {
		t.Fatalf("expected auth_failed with preserved identifier after key removal, got %+v", itemsAfterDelete)
	}
	if bodyAfterDelete := conn.DeclarationBody(); len(bodyAfterDelete.Installations[0].Accounts[0].Models) != 0 {
		t.Fatalf("expected 0 declared models when key is missing, got %+v", bodyAfterDelete.Installations[0].Accounts[0].Models)
	}
	if catalogModelForAccount(piAgent, contract.AccountCatalogSpec{
		Provider: "google", AccountKey: wantKey, AccountType: string(apiv3.ToolAccountTypeAPI), Payer: apiv3.AllowancePayerPaid,
	}, "google/gemini-2.5-pro") {
		t.Fatal("catalogModelForAccount must not fall back to generic catalog when API account catalog is empty")
	}
	for _, line := range journals {
		if strings.Contains(line, rawKey) {
			t.Fatalf("raw API key leaked into journal: %s", line)
		}
	}
}

func TestReportOutOfCreditEventDedupeBySessionID(t *testing.T) {
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()

	var mu sync.Mutex
	var postedSessions []int64
	done := make(chan struct{}, 8)
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		var body outOfCreditBody
		if raw, err := io.ReadAll(r.Body); err == nil {
			_ = json.Unmarshal(raw, &body)
		}
		mu.Lock()
		if body.SessionID != nil {
			postedSessions = append(postedSessions, *body.SessionID)
		} else {
			postedSessions = append(postedSessions, 0)
		}
		mu.Unlock()
		done <- struct{}{}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"recorded":true,"provider":"google","scope":"all","window":"5h","session_id":null,"auto_switch_on_unavailable":false,"failover_eligible":false}`)),
		}, nil
	}))

	conn := &Connector{
		Journal: func(string) {},
		token:   "tok",
		URL:     "memory://odea.invalid",
	}
	conn.ReportOutOfCreditEvent(contract.OutOfCreditEvent{Provider: "google", Tool: "pi", SessionID: 101, Detail: "429 key 1"})
	conn.ReportOutOfCreditEvent(contract.OutOfCreditEvent{Provider: "google", Tool: "pi", SessionID: 101, Detail: "429 key 1 dup"})
	conn.ReportOutOfCreditEvent(contract.OutOfCreditEvent{Provider: "google", Tool: "pi", SessionID: 202, Detail: "429 key 2"})
	conn.ReportOutOfCreditEvent(contract.OutOfCreditEvent{Provider: "google", Tool: "pi", SessionID: 0, Detail: "429 unscoped"})
	conn.ReportOutOfCreditEvent(contract.OutOfCreditEvent{Provider: "google", Tool: "pi", SessionID: 0, Detail: "429 unscoped dup"})

	for idx := 0; idx < 3; idx++ {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("expected 3 out-of-credit POSTs, only received %d", idx)
		}
	}
	mu.Lock()
	gotCount := len(postedSessions)
	mu.Unlock()
	if gotCount != 3 {
		t.Fatalf("expected exactly 3 POSTs (101, 202, 0), got %d: %v", gotCount, postedSessions)
	}
}

func TestGoogleAPIKeyStartupFailureSkippedFromAccountsAndDeclaration(t *testing.T) {
	type startupCase struct {
		name           string
		createBadFile  bool
		badPerm        os.FileMode
		wantReasonPart string
	}
	cases := []startupCase{
		{
			name:           "missing_key_file",
			wantReasonPart: "missing",
		},
	}
	if runtime.GOOS != "windows" {
		cases = append(cases, startupCase{
			name:           "unsafe_permissions_0644",
			createBadFile:  true,
			badPerm:        0o644,
			wantReasonPart: "permission",
		})
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			testhome.Set(t, dir)
			healthyRawKey := "AIza" + "SyHealthyStartupSiblingKey0001"
			badRawKey := "AIza" + "SyBadStartupPermsSecretKey0002"
			healthyPath := filepath.Join(dir, "healthy.key")
			badPath := filepath.Join(dir, "bad.key")
			if err := os.WriteFile(healthyPath, []byte(healthyRawKey+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS != "windows" {
				if err := os.Chmod(healthyPath, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.createBadFile {
				if err := os.WriteFile(badPath, []byte(badRawKey+"\n"), tc.badPerm); err != nil {
					t.Fatal(err)
				}
				if runtime.GOOS != "windows" {
					if err := os.Chmod(badPath, tc.badPerm); err != nil {
						t.Fatal(err)
					}
				}
			}
			fakeBin := filepath.Join(dir, "pi")
			if err := os.WriteFile(fakeBin, []byte("fake\n"), 0o755); err != nil {
				t.Fatal(err)
			}

			conf := &config.MachineConfig{
				Tools: map[string]*config.ToolConfig{
					"pi": {
						Binary: fakeBin,
						Models: []config.ModelConfig{
							{ID: "google/gemini-2.5-pro", Label: "Gemini 2.5 Pro", Window: 1048576},
						},
					},
				},
				Accounts: map[string]*config.AccountConfig{
					"google": {
						KeyFile: badPath,
						Label:   "Google Bad",
						KeyFiles: []*config.AccountConfig{
							{KeyFile: healthyPath, Label: "Google Healthy"},
						},
					},
				},
			}

			var journals []string
			mach := machine.LocalePath()
			piAgent := pi.New(mach, conf.ToolSection("pi"), func(line string) { journals = append(journals, line) })
			var googleOnly []contract.Provider
			for _, prov := range providers.All(conf, "") {
				if prov.Name() == "google" {
					googleOnly = append(googleOnly, prov)
				}
			}
			wireAccountSecrets([]contract.Tool{piAgent}, googleOnly)

			conn := &Connector{
				Conf:      conf,
				Machine:   mach,
				Tools:     []contract.Tool{piAgent},
				Providers: googleOnly,
				Journal:   func(line string) { journals = append(journals, line) },
				states:    map[string]string{"pi": "confirmed"},
				installations: map[string]*contract.Installation{
					"pi": {Tool: "pi", Binary: fakeBin, Version: "1.10.0"},
				},
				repos: map[string]repos{},
				rules: &contract.Rules{Roots: []string{dir}},
			}

			healthyFP := providers.GoogleAPIKeyFingerprint(healthyRawKey)
			items := conn.AccountItems(false)
			if len(items) != 1 {
				t.Fatalf("expected only the 1 healthy account in AccountItems, got %+v", items)
			}
			if items[0].Identifier == nil || *items[0].Identifier != healthyFP || items[0].Type != string(apiv3.ToolAccountTypeAPI) {
				t.Fatalf("healthy sibling account was impacted or malformed: %+v", items[0])
			}

			body := conn.DeclarationBody()
			if len(body.Installations) != 1 || len(body.Installations[0].Accounts) != 1 {
				t.Fatalf("expected only the 1 healthy account in DeclarationBody, got %+v", body.Installations)
			}
			if gotAcc := body.Installations[0].Accounts[0]; gotAcc.AccountKey != healthyFP || gotAcc.AccountKey == "" {
				t.Fatalf("unexpected declared account: %+v", gotAcc)
			}

			sawSkipReason := false
			for _, line := range journals {
				for _, forbidden := range []string{healthyRawKey, badRawKey, healthyPath, badPath} {
					if strings.Contains(line, forbidden) {
						t.Fatalf("journal leaked secret or path %q in %q", forbidden, line)
					}
				}
				lower := strings.ToLower(line)
				if strings.Contains(lower, "google") && strings.Contains(lower, tc.wantReasonPart) &&
					!strings.Contains(lower, "not configured") {
					sawSkipReason = true
				}
			}
			if !sawSkipReason {
				t.Fatalf("expected journal line reporting %q skip without leaking path/key, got %v", tc.wantReasonPart, journals)
			}
		})
	}
}

func TestGoogleAPIKeyMultiToolDeclarationPiAndOpenCode(t *testing.T) {
	dir := t.TempDir()
	testhome.Set(t, dir)
	rawKey := "AIza" + "SyMultiToolDeclarationSecret01"
	keyPath := filepath.Join(dir, "google-api.key")
	if err := os.WriteFile(keyPath, []byte(rawKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(keyPath, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	piBin := filepath.Join(dir, "pi")
	ocBin := filepath.Join(dir, "opencode")
	for _, binPath := range []string{piBin, ocBin} {
		if err := os.WriteFile(binPath, []byte("fake\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	conf := &config.MachineConfig{
		Tools: map[string]*config.ToolConfig{
			"pi": {
				Binary: piBin,
				Models: []config.ModelConfig{
					{ID: "google/gemini-2.5-pro", Label: "Gemini 2.5 Pro", Window: 1048576},
				},
			},
			"opencode": {
				Binary: ocBin,
				Models: []config.ModelConfig{
					{ID: "google/gemini-2.5-flash", Label: "Gemini 2.5 Flash", Window: 1000000},
				},
			},
		},
		Accounts: map[string]*config.AccountConfig{
			"google": {
				KeyFile: keyPath,
				Label:   "Google Multi-Tool",
			},
		},
	}

	var journals []string
	mach := machine.LocalePath()
	piAgent := pi.New(mach, conf.ToolSection("pi"), func(line string) { journals = append(journals, line) })
	ocAgent := opencode.New(mach, conf.ToolSection("opencode"), func(line string) { journals = append(journals, line) })
	googleProvs := providers.All(conf, "")
	var googleOnly []contract.Provider
	for _, prov := range googleProvs {
		if prov.Name() == "google" {
			googleOnly = append(googleOnly, prov)
		}
	}
	toolList := []contract.Tool{piAgent, ocAgent}
	wireAccountSecrets(toolList, googleOnly)

	conn := &Connector{
		Conf:      conf,
		Machine:   mach,
		Tools:     toolList,
		Providers: googleOnly,
		Journal:   func(line string) { journals = append(journals, line) },
		states:    map[string]string{"pi": "confirmed", "opencode": "confirmed"},
		installations: map[string]*contract.Installation{
			"pi":       {Tool: "pi", Binary: piBin, Version: "1.10.0"},
			"opencode": {Tool: "opencode", Binary: ocBin, Version: "1.19.6"},
		},
		repos: map[string]repos{},
		rules: &contract.Rules{Roots: []string{dir}},
	}

	wantKey := providers.GoogleAPIKeyFingerprint(rawKey)
	body := conn.DeclarationBody()
	bodyJSON, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal DeclarationBody: %v", err)
	}
	if strings.Contains(string(bodyJSON), rawKey) {
		t.Fatalf("raw API key leaked into DeclarationBody: %s", string(bodyJSON))
	}
	if len(body.Installations) != 2 {
		t.Fatalf("expected 2 installations (pi + opencode), got %+v", body.Installations)
	}
	seenTools := map[string]bool{}
	for _, inst := range body.Installations {
		seenTools[inst.Tool] = true
		if len(inst.Accounts) != 1 {
			t.Fatalf("expected 1 google api account on %s, got %+v", inst.Tool, inst.Accounts)
		}
		acc := inst.Accounts[0]
		if acc.Provider != "google" || acc.AccountKey != wantKey || acc.AccountType != string(apiv3.ToolAccountTypeAPI) || len(acc.Models) != 1 {
			t.Fatalf("unexpected account on %s: %+v", inst.Tool, acc)
		}
	}
	if !seenTools["pi"] || !seenTools["opencode"] {
		t.Fatalf("expected both pi and opencode in DeclarationBody, got %v", seenTools)
	}
}
