package launch

import "testing"

func TestReasonCodeReachesTheActionPayload(t *testing.T) {
	payload, _, err := buildActionResultPayload(ActionResultInput{ReasonCode: "insecure_address"})
	if err != nil || string(payload["reason_code"]) != `"insecure_address"` {
		t.Fatalf("payload = %s, %v", payload["reason_code"], err)
	}
}
