package postgres

import (
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestDecodeOverviewLast3TextSkipsContentDecryptWhenSummaryPresent(t *testing.T) {
	t.Parallel()
	ring, err := domain.NewEphemeralSecretKeyRing("v1")
	if err != nil {
		t.Fatalf("secret key ring: %v", err)
	}
	repo := NewUIRepo(nil).WithContentEncryption(domain.ContentEncryptionOn, ring)
	threadID := int64(42)

	sealedSummary, keyID, err := repo.crypto.sealText("messages", "summary", threadID, "Alice approved the plan")
	if err != nil {
		t.Fatalf("seal summary: %v", err)
	}
	sealedContent, _, err := repo.crypto.sealText("messages", "content", threadID, strings.Repeat("a", 200))
	if err != nil {
		t.Fatalf("seal content: %v", err)
	}
	unreadableContent := "corrupted-ciphertext-must-not-be-decrypted"

	summary, excerpt, err := repo.decodeOverviewLast3Text(threadID, keyID, &sealedSummary, unreadableContent)
	if err != nil {
		t.Fatalf("decodeOverviewLast3Text with summary = %v, want nil (content decrypt must be skipped)", err)
	}
	if summary != "Alice approved the plan" || excerpt != "" {
		t.Fatalf("got (summary=%q, excerpt=%q), want summary without excerpt", summary, excerpt)
	}

	if _, _, err := repo.decodeOverviewLast3Text(threadID, keyID, nil, unreadableContent); err == nil {
		t.Fatal("decodeOverviewLast3Text without summary must decrypt content and fail on invalid ciphertext")
	}

	summary, excerpt, err = repo.decodeOverviewLast3Text(threadID, keyID, nil, sealedContent)
	if err != nil {
		t.Fatalf("decodeOverviewLast3Text without summary: %v", err)
	}
	if summary != "" || excerpt != domain.TruncateRunes(strings.Repeat("a", 200), 160) {
		t.Fatalf("got (summary=%q, excerpt=%q)", summary, excerpt)
	}
}
