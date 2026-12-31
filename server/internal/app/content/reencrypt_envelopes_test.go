package content

import (
	"context"
	"testing"

	"odea/server/internal/domain"
)

type credentialStore struct {
	rows []domain.StoredToolAccountCredential
}

func (s *credentialStore) LockToolAccountCredentials(_ context.Context, after int64, limit int) ([]domain.StoredToolAccountCredential, error) {
	var out []domain.StoredToolAccountCredential
	for _, row := range s.rows {
		if row.AccountID > after && len(out) < limit {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *credentialStore) ReplaceToolAccountCredential(_ context.Context, accountID int64, oldKeyID string, env domain.SecretEnvelope) (bool, error) {
	for i := range s.rows {
		if s.rows[i].AccountID == accountID && s.rows[i].Envelope.KeyID == oldKeyID {
			s.rows[i].Envelope = env
			return true, nil
		}
	}
	return false, nil
}

func filledCredentialStore(t *testing.T, count int64) *credentialStore {
	t.Helper()
	key, ref := domain.NewAPIKey("test-key-0123456789")
	if ref != nil {
		t.Fatal(ref)
	}
	store := &credentialStore{}
	for id := int64(1); id <= count; id++ {
		sealed, err := domain.SealToolAccountCredential(reencryptRing(t, "v1", "a1", ""), 9, id, key)
		if err != nil {
			t.Fatal(err)
		}
		store.rows = append(store.rows, domain.StoredToolAccountCredential{AccountID: id, OwnerUserID: 9, Envelope: sealed.Envelope})
	}
	return store
}

func TestReencryptMovesAPIKeysWhateverTheContentTarget(t *testing.T) {
	for _, target := range []domain.ContentReencryptTarget{
		domain.ContentReencryptTargetSecrets, domain.ContentReencryptTargetPlain, domain.ContentReencryptTargetEncrypt,
	} {
		store := filledCredentialStore(t, 5)
		pass := NewReencryptor(directTx{}, nil, newRing(t)).WithCredentialStore(store).WithTarget(target).WithBatchSize(2)
		report, err := pass.Run(context.Background())
		if err != nil || report != (ReencryptReport{Resealed: 5}) {
			t.Fatalf("%s: report = %+v, %v", target, report, err)
		}
		alone := reencryptRing(t, "v2", "b2", "")
		for _, row := range store.rows {
			aad, err := domain.ToolAccountCredentialAAD(row.OwnerUserID, row.AccountID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := domain.OpenSecret(alone, aad, row.Envelope); err != nil {
				t.Fatalf("%s: account %d: %v", target, row.AccountID, err)
			}
		}
	}
}

func TestReencryptInBackgroundMovesAPIKeys(t *testing.T) {
	store := filledCredentialStore(t, 3)
	pass := NewReencryptor(directTx{}, nil, newRing(t)).WithCredentialStore(store)
	for _, want := range []int{3, 0} {
		if changed, err := pass.RunNextBatch(context.Background()); err != nil || changed != want {
			t.Fatalf("changed = %d, %v, want %d", changed, err, want)
		}
	}
	idle := NewReencryptor(directTx{}, nil, newRing(t)).WithCredentialStore(filledCredentialStore(t, 1)).WithKeyState(domain.ContentKeyEphemeral)
	if report, err := idle.Run(context.Background()); err != nil || report != (ReencryptReport{}) {
		t.Fatalf("under a key that dies with the process = %+v, %v", report, err)
	}
}
