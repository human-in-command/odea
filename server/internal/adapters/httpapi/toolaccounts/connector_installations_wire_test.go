package toolaccounts

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

// declarationWire is the first payload of the connector's own wire fixture: a
// PUT /api/v3/connector/installations body, as the connector sends it.
const declarationWire = "../../../../../connector/internal/connector/testdata/declaration-wire.json"

func readDeclarationWire(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(declarationWire)
	if err != nil {
		t.Fatalf("read the connector's wire fixture: %v", err)
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	return first
}

type wireInstallationRepo struct {
	toolaccountsports.InstallationRepository
	saved []domain.Installation
}

func (r *wireInstallationRepo) UpsertInstallation(_ context.Context, inst domain.Installation) (domain.Installation, error) {
	r.saved = append(r.saved, inst)
	inst.ID = int64(len(r.saved))
	return inst, nil
}

type wireAccountsRepo struct {
	toolaccountsports.InstallationAccountsRepository
}

func (wireAccountsRepo) SyncInstallationAccounts(context.Context, int64, []domain.InstallationAccount) error {
	return nil
}

func putConnectorInstallations(t *testing.T, body []byte) map[string]domain.Installation {
	t.Helper()
	repo := &wireInstallationRepo{}
	svc := toolaccountsapp.NewService(stubTxManager{}, toolaccountsapp.Stores{
		Installations:   repo,
		InstallAccounts: wireAccountsRepo{},
	}, nil, nil, nil, stubClock{now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)})
	h := NewHandler(Deps{
		Clock:        stubClock{now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)},
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		ToolAccounts: svc,
	})
	mux := http.NewServeMux()
	h.registerRoutes(mux)

	actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 7, MachineName: "poste"}
	req := httptest.NewRequest(http.MethodPut, "/api/v3/connector/installations", bytes.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT installations = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	out := make(map[string]domain.Installation, len(repo.saved))
	for _, inst := range repo.saved {
		out[inst.Tool] = inst
	}
	return out
}

func TestConnectorWireLaunchConsentReachesTheInstallation(t *testing.T) {
	t.Parallel()
	insts := putConnectorInstallations(t, readDeclarationWire(t))

	want := &apiv3.LaunchConsent{Kind: apiv3.LaunchConsentUnpromptedActions, State: apiv3.LaunchConsentRequired}
	got := insts["t"].LaunchConsent
	if got == nil || *got != *want {
		t.Fatalf("installation t: launch_consent = %+v, want %+v", got, want)
	}
	if dup := domain.ReadCapabilities(insts["t"].Capabilities).LaunchConsent; dup != nil {
		t.Fatalf("installation t: launch_consent must not be duplicated in capabilities, got %+v", dup)
	}
	if insts["bare"].LaunchConsent != nil {
		t.Fatalf("installation bare declares no consent, stored %+v", insts["bare"].LaunchConsent)
	}
}

func TestLaunchConsentIgnoresValuesOutsideTheClosedLists(t *testing.T) {
	t.Parallel()
	body := []byte(`{"installations":[
		{"tool":"t","version":"1.0","permission":"bypassPermissions","launch_consent":{"kind":"unprompted_actions","state":"maybe"}},
		{"tool":"u","version":"1.0","launch_consent":{"kind":"prompted_everything","state":"required"}},
		{"tool":"v","version":"1.0","launch_consent":{"kind":"unprompted_actions","state":"given"}}
	]}`)
	insts := putConnectorInstallations(t, body)

	if got := insts["t"].LaunchConsent; got != nil {
		t.Fatalf("unknown state stored as %+v", got)
	}
	if got := insts["u"].LaunchConsent; got != nil {
		t.Fatalf("unknown kind stored as %+v", got)
	}
	if got := insts["v"].LaunchConsent; got == nil || got.State != apiv3.LaunchConsentGiven {
		t.Fatalf("a known consent next to unknown ones = %+v, want given", got)
	}
	if got := domain.ReadCapabilities(insts["t"].Capabilities).Permission; got != "bypassPermissions" {
		t.Fatalf("the declaration of t lost its other fields: permission = %q", got)
	}
}

func TestLaunchConsentIsGoneWhenNoLongerDeclared(t *testing.T) {
	t.Parallel()
	insts := putConnectorInstallations(t, []byte(`{"installations":[
		{"tool":"t","version":"1.0","launch_consent":{"kind":"unprompted_actions","state":"required"}}]}`))
	if insts["t"].LaunchConsent == nil {
		t.Fatal("the first declaration must store the consent")
	}

	insts = putConnectorInstallations(t, []byte(`{"installations":[{"tool":"t","version":"1.0"}]}`))
	if got := insts["t"].LaunchConsent; got != nil {
		t.Fatalf("a declaration without consent still stores %+v", got)
	}
}

// The connector's wire is decoded strictly: a field the server does not read
// fails the build, so a field added on one side only is seen at once. The
// route itself keeps ignoring such fields (a newer connector still declares).
func TestConnectorWireHoldsOnlyFieldsTheServerReads(t *testing.T) {
	t.Parallel()
	wire := readDeclarationWire(t)
	dec := json.NewDecoder(bytes.NewReader(wire))
	dec.DisallowUnknownFields()
	var body connectorInstallationsBody
	if err := dec.Decode(&body); err != nil {
		t.Fatalf("the connector declares a field the server does not read: %v", err)
	}
	if !strings.Contains(string(wire), `"launch_consent"`) {
		t.Fatal("the fixture must keep a launch consent, the field this test guards")
	}
}

type wireRoutingRepo struct {
	caps []byte
}

func (r *wireRoutingRepo) UpdateMachineDeclaration(_ context.Context, _ int64, capabilities, _ []byte) error {
	r.caps = capabilities
	return nil
}

func TestConnectorWireLingerPersistence(t *testing.T) {
	t.Parallel()
	run := func(body []byte) apiv3.LingerState {
		t.Helper()
		routing := &wireRoutingRepo{}
		svc := toolaccountsapp.NewService(stubTxManager{}, toolaccountsapp.Stores{
			Installations:   &wireInstallationRepo{},
			InstallAccounts: wireAccountsRepo{},
			Routing:         routing,
		}, nil, nil, nil, stubClock{now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)})
		h := NewHandler(Deps{
			DBReady:      true,
			Clock:        stubClock{now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)},
			Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
			ToolAccounts: svc,
		})
		mux := http.NewServeMux()
		h.registerRoutes(mux)

		actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 7, MachineName: "poste"}
		req := httptest.NewRequest(http.MethodPut, "/api/v3/connector/installations", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT installations = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		return domain.ReadCapabilities(routing.caps).Linger
	}

	if got := run(readDeclarationWire(t)); got != apiv3.LingerInactive {
		t.Fatalf("wire linger = %q, want %q", got, apiv3.LingerInactive)
	}
	if got := run([]byte(`{"contract":3,"installations":[]}`)); got != "" {
		t.Fatalf("absent linger stored %q", got)
	}
	if got := run([]byte(`{"contract":3,"linger":"maybe","installations":[]}`)); got != "" {
		t.Fatalf("unknown linger stored %q", got)
	}
}
