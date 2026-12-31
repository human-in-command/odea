package runtime

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/ports"
)

func TestNormalizeReconnectKnownFrenchAliases(t *testing.T) {
	cases := map[string]string{
		"rc_1:demande": "rc_1:request",
		"rc_1:lien":    "rc_1:link",
		"rc_1:fait":    "rc_1:done",
		"rc_1:echoue":  "rc_1:failed",
		"rc_1:annule":  "rc_1:cancelled",
		"rc_1:expire":  "rc_1:expired",
		"rc_1:request": "rc_1:request",
		"":             "",
	}
	for in, want := range cases {
		if got := normalizeReconnectKnown(in); got != want {
			t.Errorf("normalizeReconnectKnown(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReconnectCodeEphemeralBacking(t *testing.T) {
	ctx := context.Background()
	shared := &fakeKVEphemeral{}

	// Two Service replicas sharing the same ephemeral store.
	orchA := &Service{ephemeral: shared}
	orchB := &Service{ephemeral: shared}

	orchA.setReconnectCode(ctx, "stream-1", "oauth-secret-123")
	got, ok := orchB.takeReconnectCode(ctx, "stream-1")
	if !ok || got != "oauth-secret-123" {
		t.Fatalf("replica B takeReconnectCode = (%q, %v), want (oauth-secret-123, true)", got, ok)
	}
	// Second take must return empty (one-shot).
	if got2, ok2 := orchA.takeReconnectCode(ctx, "stream-1"); ok2 || got2 != "" {
		t.Fatalf("second takeReconnectCode = (%q, %v), want (\"\", false)", got2, ok2)
	}

	// Clear removes pending code across replicas.
	orchA.setReconnectCode(ctx, "stream-2", "oauth-secret-456")
	orchB.clearReconnectCode(ctx, "stream-2")
	if _, ok := orchA.takeReconnectCode(ctx, "stream-2"); ok {
		t.Fatal("expected stream-2 code to be cleared")
	}

	// Nil ephemeral fallback still works locally.
	orchLocal := &Service{}
	orchLocal.setReconnectCode(ctx, "stream-local", "local-code")
	if got, ok := orchLocal.takeReconnectCode(ctx, "stream-local"); !ok || got != "local-code" {
		t.Fatalf("local fallback takeReconnectCode = (%q, %v), want (local-code, true)", got, ok)
	}
}

type fakeKVEphemeral struct {
	ports.PresenceStore
	ports.KVStore
	kv map[string][]byte
}

func (f *fakeKVEphemeral) SetKV(_ context.Context, key string, value []byte, _ time.Duration) error {
	if f.kv == nil {
		f.kv = make(map[string][]byte)
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	f.kv[key] = cp
	return nil
}

func (f *fakeKVEphemeral) GetKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := f.kv[key]
	return v, ok, nil
}

func (f *fakeKVEphemeral) GetAndDeleteKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := f.kv[key]
	if ok {
		delete(f.kv, key)
	}
	return v, ok, nil
}
