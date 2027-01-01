package content

import "testing"

func TestHumanSecretTTLRefusalNamesTTLSeconds(t *testing.T) {
	_, _, ref := humanSecretTTL(EntrustSecretInput{TTLSeconds: 1})
	if ref == nil {
		t.Fatal("a one-second human secret TTL must be refused")
	}
	if len(ref.Fields) != 1 || ref.Fields[0].Name != "ttl_seconds" {
		t.Fatalf("the refusal must name ttl_seconds, got %+v", ref.Fields)
	}
}
