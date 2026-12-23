package content

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type directTx struct{ ports.TxManager }

func (directTx) WithinTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

// envelopeStore keeps the payloads in memory, in id order.
type envelopeStore struct {
	rows      []domain.StoredSecretEnvelope
	failAfter int // fails the lock once this many batches were served; 0 never
	batches   int
	erased    int64 // erased between the lock and the write
}

func (s *envelopeStore) LockSecretEnvelopes(_ context.Context, after int64, limit int) ([]domain.StoredSecretEnvelope, error) {
	if s.failAfter > 0 && s.batches >= s.failAfter {
		return nil, errors.New("connection lost")
	}
	s.batches++
	var out []domain.StoredSecretEnvelope
	for _, row := range s.rows {
		if row.SecretID > after && len(out) < limit {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *envelopeStore) ReplaceSecretEnvelope(_ context.Context, id int64, oldKeyID string, env domain.SecretEnvelope) (bool, error) {
	if id == s.erased {
		s.rows = slices.DeleteFunc(s.rows, func(r domain.StoredSecretEnvelope) bool { return r.SecretID == id })
	}
	for i := range s.rows {
		if s.rows[i].SecretID == id && s.rows[i].Envelope.KeyID == oldKeyID {
			s.rows[i].Envelope = env
			return true, nil
		}
	}
	return false, nil
}

func reencryptRing(t *testing.T, keyID, key, former string) domain.SecretKeyRing {
	t.Helper()
	ring, err := domain.NewSecretKeyRingFromHex(keyID, strings.Repeat(key, 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := ring.AddFormerKeys(former); err != nil {
		t.Fatal(err)
	}
	return ring
}

func filledStore(t *testing.T, n int) *envelopeStore {
	t.Helper()
	old := reencryptRing(t, "v1", "a1", "")
	store := &envelopeStore{}
	for id := int64(1); id <= int64(n); id++ {
		env, err := domain.SealSecret(old, domain.SecretAAD(id), []byte("payload"))
		if err != nil {
			t.Fatal(err)
		}
		store.rows = append(store.rows, domain.StoredSecretEnvelope{SecretID: id, ThreadID: id, Envelope: env})
	}
	return store
}

func newRing(t *testing.T) domain.SecretKeyRing {
	return reencryptRing(t, "v2", "b2", "v1:"+strings.Repeat("a1", 32))
}

func assertReadableWithNewKeyAlone(t *testing.T, store *envelopeStore) {
	t.Helper()
	alone := reencryptRing(t, "v2", "b2", "")
	for _, row := range store.rows {
		if _, err := domain.OpenSecret(alone, domain.SecretAAD(row.ThreadID), row.Envelope); err != nil {
			t.Fatalf("secret %d: %v", row.SecretID, err)
		}
	}
}

func TestReencryptResumesAfterAnInterruption(t *testing.T) {
	const n = 2*reencryptBatchSize + 1
	store := filledStore(t, n)
	store.failAfter = 1
	pass := NewReencryptor(directTx{}, store, newRing(t))

	report, err := pass.Run(context.Background())
	if err == nil || report.Resealed != reencryptBatchSize {
		t.Fatalf("interrupted run: %+v, %v", report, err)
	}

	store.failAfter = 0
	report, err = pass.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := ReencryptReport{Resealed: n - reencryptBatchSize, Current: reencryptBatchSize}
	if report != want {
		t.Fatalf("second run = %+v, want %+v", report, want)
	}
	assertReadableWithNewKeyAlone(t, store)
}

func TestReencryptLeavesUnreadableRows(t *testing.T) {
	store := filledStore(t, 3)
	store.rows[1].Envelope.KeyID = "lost"
	before := store.rows[1]

	report, err := NewReencryptor(directTx{}, store, newRing(t)).Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (ReencryptReport{Resealed: 2, Unreadable: 1}); report != want {
		t.Fatalf("report = %+v, want %+v", report, want)
	}
	if got := store.rows[1].Envelope; got.KeyID != "lost" || !slices.Equal(got.Ciphertext, before.Envelope.Ciphertext) {
		t.Error("unreadable row was rewritten")
	}
}

func TestReencryptNeverRestoresAnErasedSecret(t *testing.T) {
	store := filledStore(t, 3)
	store.erased = 2

	report, err := NewReencryptor(directTx{}, store, newRing(t)).Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (ReencryptReport{Resealed: 2, Gone: 1}); report != want {
		t.Fatalf("report = %+v, want %+v", report, want)
	}
	if len(store.rows) != 2 {
		t.Fatalf("rows = %d, the erased one came back", len(store.rows))
	}
}
