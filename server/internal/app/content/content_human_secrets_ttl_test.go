package content

import (
	"strings"
	"testing"
)

func TestHumanSecretTTLRefusalNamesTTLSeconds(t *testing.T) {
	_, _, ref := humanSecretTTL(EntrustSecretInput{TTLSeconds: 1})
	if ref == nil {
		t.Fatal("a one-second human secret TTL must be refused")
	}
	if len(ref.Fields) != 1 || ref.Fields[0].Name != "ttl_seconds" {
		t.Fatalf("the refusal must name ttl_seconds, got %+v", ref.Fields)
	}
}

func TestHumanSecretLabelLimitCountsCharacters(t *testing.T) {
	if _, ref := humanSecretLabel(EntrustSecretInput{Label: strings.Repeat("é", 61)}); ref != nil {
		t.Fatalf("61 two-byte characters are within the limit: %+v", ref)
	}
	if _, ref := humanSecretLabel(EntrustSecretInput{Label: strings.Repeat("é", 121)}); ref == nil {
		t.Fatal("121 characters must be refused")
	}
}
