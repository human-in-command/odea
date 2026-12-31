package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const leaseSample = "test-key-0123456789"

type leaseRepo struct {
	*lot1aOrchRepo
	envelope  domain.SecretEnvelope
	removed   bool
	readErr   error
	reads     int
	states    []string
	lastProbe *time.Time
	action    domain.Action
	models    map[int64]string
}

func (r *leaseRepo) FindToolAccountCredential(context.Context, int64, int64) (domain.LeasableCredential, error) {
	r.reads++
	if r.removed {
		return domain.LeasableCredential{}, domain.ErrNotFound
	}
	return domain.LeasableCredential{Envelope: r.envelope, Fingerprint: "fp-1"}, r.readErr
}

func (r *leaseRepo) RecordCredentialState(_ context.Context, accountID int64, fingerprint string, state domain.CredentialState) error {
	r.states = append(r.states, fmt.Sprintf("%d %s %s", accountID, fingerprint, state))
	return nil
}

func (r *leaseRepo) LastCredentialProbeAt(context.Context, int64) (*time.Time, error) {
	return r.lastProbe, nil
}

func (r *leaseRepo) ListMachinesLastSeen(context.Context, int64) ([]domain.MachineLastSeen, error) {
	return nil, nil
}

func (r *leaseRepo) StoreManagedAccountModels(_ context.Context, _, accountID int64, models []byte, _ time.Time) error {
	if r.models == nil {
		r.models = map[int64]string{}
	}
	r.models[accountID] = string(models)
	return nil
}

func (r *leaseRepo) GetActionByID(_ context.Context, id int64) (domain.Action, error) {
	if id != r.action.ID {
		return domain.Action{}, domain.ErrNotFound
	}
	return r.action, nil
}

func (r *leaseRepo) GetActionOwnership(context.Context, int64) (int64, int64, error) {
	return 10, 1, nil
}

func (r *leaseRepo) ListToolAccountsByOwner(_ context.Context, ownerUserID int64) ([]domain.ToolAccount, error) {
	if ownerUserID != 1 {
		return nil, nil
	}
	return r.toolAccounts, nil
}

func leaseHarness(t *testing.T) (*Service, *leaseRepo, domain.Actor) {
	t.Helper()
	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		t.Fatal(err)
	}
	key, ref := domain.NewAPIKey(leaseSample)
	if ref != nil {
		t.Fatal(ref)
	}
	sealed, err := domain.SealToolAccountCredential(ring, 1, 30, key)
	if err != nil {
		t.Fatal(err)
	}
	accountID := int64(30)
	params, err := json.Marshal(apiv3.SpawnParameters{Tool: "pi"})
	if err != nil {
		t.Fatal(err)
	}
	repo := &leaseRepo{
		lot1aOrchRepo: &lot1aOrchRepo{
			toolAccounts: []domain.ToolAccount{{
				ID: 30, OwnerUserID: 1, Provider: "google", Label: "Work", Key: "google:odea:1", Type: domain.AccountTypeAPI,
				AccessMode: domain.AccessModeAPIKey, CredentialCustody: domain.CredentialCustodyOdeaManaged,
				CredentialState: domain.CredentialStateUnverified,
			}},
			installations: []domain.Installation{{
				ID: 1, MachineID: 10, Tool: "pi",
				Capabilities: []byte(`{"accepted_access":[{"provider":"google","access_mode":"api_key","delivery":"per_process_env"}]}`),
			}},
		},
		envelope: sealed.Envelope,
		action: domain.Action{
			ID: 5, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateInProgress, TargetToolAccountID: &accountID, Parameters: params,
		},
	}
	stores := lot1aStores(repo.lot1aOrchRepo)
	stores.ToolAccounts, stores.Actions, stores.ManagedCredentials = repo, repo, repo
	clock := &stubClock{now: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)}
	svc := NewService(stubTxManager{}, stores, &lot1aMachineRepo{}, &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{
		6: {Session: domain.Session{ID: 6, Adapter: "pi", ToolAccountID: &accountID}, AgentType: "pi", MachineID: 10},
	}}, nil, &recordingEventBus{}, clock)
	svc.SetSecretKeys(ring)
	return svc, repo, domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}
}

func TestLeaseGivesTheKeyForWorkOfTheMachine(t *testing.T) {
	svc, repo, machine := leaseHarness(t)
	for _, request := range []apiv3.CredentialLeaseRequest{
		{Purpose: apiv3.CredentialLeaseLaunch, ActionID: 5, Tool: "pi"},
		{Purpose: apiv3.CredentialLeaseWake, SessionID: 6, Tool: "pi"},
	} {
		lease, err := svc.LeaseToolAccountCredential(context.Background(), machine, 30, request)
		if err != nil || lease.Key.Reveal() != leaseSample || lease.Fingerprint != "fp-1" {
			t.Fatalf("%s = %v, %v", request.Purpose, lease, err)
		}
		if strings.Contains(fmt.Sprintf("%+v", lease), leaseSample) {
			t.Fatal("a printed lease shows the key")
		}
	}
	if repo.reads != 2 {
		t.Errorf("%d reads of the key", repo.reads)
	}
}

func TestLeaseNeedsAReadingSlotForQuotas(t *testing.T) {
	svc, _, machine := leaseHarness(t)
	request := apiv3.CredentialLeaseRequest{Purpose: apiv3.CredentialLeaseQuotaRead}
	_, err := svc.LeaseToolAccountCredential(context.Background(), machine, 30, request)
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeAccountCredentialUnavailable)
	now := svc.clock.Now().UTC()
	svc.quotaSlots.Next(30, "devbox", nil, now, true)
	if _, err := svc.LeaseToolAccountCredential(context.Background(), machine, 30, request); err != nil {
		t.Fatalf("with the slot: %v", err)
	}
	if svc.quotaSlots.Holds(30, "laptop", now) || svc.quotaSlots.Holds(30, "devbox", now.Add(quotaReadSlotDuration)) {
		t.Error("the slot is held by another machine, or for ever")
	}
}

func TestLeaseRefusesBeforeReadingTheKey(t *testing.T) {
	launch := apiv3.CredentialLeaseRequest{Purpose: apiv3.CredentialLeaseLaunch, ActionID: 5, Tool: "pi"}
	svc, repo, machine := leaseHarness(t)
	stranger := machine
	stranger.UserID = 2
	_, err := svc.LeaseToolAccountCredential(context.Background(), stranger, 30, launch)
	assertRefusal(t, err, http.StatusNotFound, apiv3.CodeUnknownAccount)
	_, err = svc.LeaseToolAccountCredential(context.Background(), machine, 99, launch)
	assertRefusal(t, err, http.StatusNotFound, apiv3.CodeUnknownAccount)
	_, err = svc.LeaseToolAccountCredential(context.Background(), domain.Actor{Kind: domain.ActorSession, UserID: 1, MachineID: 10}, 30, launch)
	assertRefusal(t, err, http.StatusForbidden, apiv3.CodeConnectorOnly)
	_, err = svc.LeaseToolAccountCredential(context.Background(), machine, 30, apiv3.CredentialLeaseRequest{Purpose: apiv3.CredentialLeaseLaunch, ActionID: 77, Tool: "pi"})
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeAccountCredentialUnavailable)
	repo.choices = []domain.InventoryChoice{{Kind: "tool_account", Key: "google:odea:1", State: "excluded"}}
	_, err = svc.LeaseToolAccountCredential(context.Background(), machine, 30, launch)
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeAccountCredentialUnavailable)
	if repo.reads != 0 {
		t.Errorf("the key was read %d times for refused leases", repo.reads)
	}
}

func TestLeaseOfAKeyNobodyCanRead(t *testing.T) {
	launch := apiv3.CredentialLeaseRequest{Purpose: apiv3.CredentialLeaseLaunch, ActionID: 5, Tool: "pi"}
	svc, repo, machine := leaseHarness(t)
	repo.removed = true
	_, err := svc.LeaseToolAccountCredential(context.Background(), machine, 30, launch)
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeAccountCredentialUnavailable)
	repo.removed, repo.envelope.KeyID = false, "lost"
	_, err = svc.LeaseToolAccountCredential(context.Background(), machine, 30, launch)
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeAccountCredentialUnavailable)
	repo.readErr = errors.New("database down")
	_, err = svc.LeaseToolAccountCredential(context.Background(), machine, 30, launch)
	var ref *domain.Refusal
	if err == nil || errors.As(err, &ref) {
		t.Fatalf("a failed read = %v, want an error the connector tries again", err)
	}
}

func TestProbeIsAskedOnceForANewKey(t *testing.T) {
	svc, repo, machine := leaseHarness(t)
	now := svc.clock.Now().UTC()
	if err := svc.probePendingCredentials(context.Background(), machine, now); err != nil {
		t.Fatal(err)
	}
	if len(repo.createdActions) != 1 {
		t.Fatalf("%d actions, want one probe", len(repo.createdActions))
	}
	asked := repo.createdActions[0]
	if asked.Type != apiv3.ActionAccountCredentialProbe || asked.TargetToolAccountID == nil || *asked.TargetToolAccountID != 30 {
		t.Fatalf("action = %+v", asked)
	}
	if strings.Contains(string(asked.Parameters), leaseSample) {
		t.Fatal("the action holds the key")
	}
	repo.lastProbe = &now
	if err := svc.probePendingCredentials(context.Background(), machine, now); err != nil || len(repo.createdActions) != 1 {
		t.Fatalf("asked again: %d actions, %v", len(repo.createdActions), err)
	}
}

func TestProbeResultSetsTheStateOfItsKey(t *testing.T) {
	svc, repo, _ := leaseHarness(t)
	accountID := int64(30)
	act := domain.Action{Type: apiv3.ActionAccountCredentialProbe, State: domain.ActionStateDone, TargetToolAccountID: &accountID}
	payload := func(status string) actionResultPayload {
		return actionResultPayload{"status": json.RawMessage(`"` + status + `"`), "fingerprint": json.RawMessage(`"fp-1"`)}
	}
	for _, status := range []string{"valid", "refused", "exhausted", "transient_error", "nonsense"} {
		if err := svc.applyCredentialProbeInTx(context.Background(), act, payload(status)); err != nil {
			t.Fatal(err)
		}
	}
	act.State = domain.ActionStateFailed
	if err := svc.applyCredentialProbeInTx(context.Background(), act, payload("refused")); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(repo.states, ", "); got != "30 fp-1 valid, 30 fp-1 revoked_by_provider, 30 fp-1 exhausted" {
		t.Errorf("states = %s", got)
	}
}

func TestSpawnParametersSayWhoKeepsTheKey(t *testing.T) {
	_, repo, _ := leaseHarness(t)
	accountID := int64(30)
	var params apiv3.SpawnParameters
	PopulateActionAccountParams(&params, &accountID, "google", repo.toolAccounts)
	if params.AccessMode != domain.AccessModeAPIKey || params.CredentialCustody != domain.CredentialCustodyOdeaManaged || !params.Payer.Valid() {
		t.Errorf("params = %+v", params)
	}
	external := repo.toolAccounts[0]
	external.CredentialCustody = domain.CredentialCustodyExternalTool
	params = apiv3.SpawnParameters{}
	PopulateActionAccountParams(&params, &accountID, "google", []domain.ToolAccount{external})
	if params.AccessMode != "" || params.CredentialCustody != "" || params.Payer != "" {
		t.Errorf("a key kept on the machine = %+v", params)
	}
}

func TestManagedAccountModelsAreStored(t *testing.T) {
	svc, repo, _ := leaseHarness(t)
	err := svc.storeManagedAccountModelsInTx(context.Background(), 1, []apiv3.ManagedAccountModels{
		{ToolAccountID: 30, Models: []json.RawMessage{json.RawMessage(`"google/gemini-2.5-pro"`)}},
		{ToolAccountID: 31}, {Models: []json.RawMessage{json.RawMessage(`"x"`)}},
	}, svc.clock.Now())
	if err != nil || len(repo.models) != 1 || repo.models[30] != `["google/gemini-2.5-pro"]` {
		t.Fatalf("models = %v, %v", repo.models, err)
	}
}
