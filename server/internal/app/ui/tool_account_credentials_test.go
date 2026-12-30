package ui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

const credentialSample = "test-key-0123456789"

type credentialRepo struct {
	owned  map[int64]int64
	sealed []domain.SealedToolAccountCredential
	last   domain.ToolAccount
}

func (r *credentialRepo) seal(acc domain.ToolAccount, write uiports.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error) {
	sealed, err := write.Seal(acc)
	if err != nil {
		return domain.ManagedCredentialStatus{}, err
	}
	r.sealed, r.last = append(r.sealed, sealed), acc
	return domain.ManagedCredentialStatus{AccountID: acc.ID, Fingerprint: sealed.Fingerprint}, nil
}

func (r *credentialRepo) CreateManagedToolAccount(_ context.Context, acc domain.ToolAccount, write uiports.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error) {
	acc.ID = 50
	return r.seal(acc, write)
}

func (r *credentialRepo) StoreToolAccountCredential(_ context.Context, accountID int64, write uiports.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error) {
	if r.owned[accountID] != write.OwnerUserID {
		return domain.ManagedCredentialStatus{}, domain.ErrNotFound
	}
	return r.seal(domain.ToolAccount{ID: accountID}, write)
}

func (r *credentialRepo) RemoveToolAccountCredential(_ context.Context, accountID int64, write uiports.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error) {
	if r.owned[accountID] != write.OwnerUserID {
		return domain.ManagedCredentialStatus{}, domain.ErrNotFound
	}
	return domain.ManagedCredentialStatus{AccountID: accountID, State: domain.CredentialStateAbsent}, nil
}

func credentialService(t *testing.T, state domain.ContentKeyState) (*Service, *credentialRepo, domain.APIKey) {
	t.Helper()
	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		t.Fatal(err)
	}
	key, ref := domain.NewAPIKey(credentialSample)
	if ref != nil {
		t.Fatal(ref)
	}
	repo := &credentialRepo{owned: map[int64]int64{10: 7, 11: 8}}
	svc := NewService(Stores{ToolAccountCredentials: repo}, ports.NewFakeClock(time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)), "test")
	svc.SetSecretKeys(ring)
	svc.SetContentKeyState(state)
	return svc, repo, key
}

func TestCredentialNeedsALastingServerKey(t *testing.T) {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	for _, state := range []domain.ContentKeyState{domain.ContentKeyEphemeral, ""} {
		svc, repo, key := credentialService(t, state)
		_, createErr := svc.CreateAPIKeySubscription(context.Background(), owner, "anthropic", "Work", key)
		_, storeErr := svc.StoreToolAccountCredential(context.Background(), owner, 10, key)
		for name, err := range map[string]error{"create": createErr, "store": storeErr} {
			assertRefusalStatus(t, err, http.StatusConflict)
			var ref *domain.Refusal
			if errors.As(err, &ref) && ref.Code != apiv3.CodeLastingSecretKeyRequired {
				t.Errorf("%s under %q: code = %s", name, state, ref.Code)
			}
		}
		if len(repo.sealed) != 0 {
			t.Errorf("%q: %d keys stored", state, len(repo.sealed))
		}
		if _, err := svc.RemoveToolAccountCredential(context.Background(), owner, 10); err != nil {
			t.Errorf("%q: removing a key needs no lasting key: %v", state, err)
		}
	}
}

func TestCredentialStaysWithItsOwner(t *testing.T) {
	svc, repo, key := credentialService(t, domain.ContentKeyLasting)
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	for _, accountID := range []int64{11, 99} {
		_, storeErr := svc.StoreToolAccountCredential(context.Background(), owner, accountID, key)
		assertRefusalStatus(t, storeErr, http.StatusNotFound)
		_, removeErr := svc.RemoveToolAccountCredential(context.Background(), owner, accountID)
		assertRefusalStatus(t, removeErr, http.StatusNotFound)
	}
	agent := domain.Actor{Kind: domain.ActorSession, UserID: 7}
	_, err := svc.StoreToolAccountCredential(context.Background(), agent, 10, key)
	assertRefusalStatus(t, err, http.StatusForbidden)
	if len(repo.sealed) != 0 {
		t.Fatalf("%d keys stored for others", len(repo.sealed))
	}
}

func TestCreateAPIKeySubscriptionSealsItsKey(t *testing.T) {
	svc, repo, key := credentialService(t, domain.ContentKeyLasting)
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	status, err := svc.CreateAPIKeySubscription(context.Background(), owner, "anthropic", "Work", key)
	if err != nil {
		t.Fatal(err)
	}
	if !repo.last.ManualOnly || repo.last.Type != domain.AccountTypeAPI || status.Fingerprint == "" {
		t.Fatalf("account = %+v, status = %+v", repo.last, status)
	}
	if text := fmt.Sprintf("%+v %+v %+v", status, repo.last, repo.sealed); strings.Contains(text, credentialSample) {
		t.Fatalf("the key shows: %s", text)
	}
	if _, err := svc.CreateAPIKeySubscription(context.Background(), owner, "cursor", "Work", key); err == nil {
		t.Fatal("a provider without API-key access is accepted")
	}
}
