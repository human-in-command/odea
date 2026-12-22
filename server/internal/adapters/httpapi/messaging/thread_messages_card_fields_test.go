package messaging

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

// A message without card fields serves no key for them, so no response changes
// before a later lot fills the fields.
func TestMessageItemResponseCardFieldsOmittedWhenEmpty(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(messageItemResponse{})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"confidences", "project", "stakes"} {
		if _, ok := got[key]; ok {
			t.Errorf("empty message serves %q, want it absent", key)
		}
	}

	project := int64(4)
	raw, err = json.Marshal(messageItemResponse{Confidences: []int{90, 10}, Project: &project, Stakes: apiv3.CardStakesNone})
	if err != nil {
		t.Fatalf("marshal filled: %v", err)
	}
	got = nil
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal filled: %v", err)
	}
	for _, key := range []string{"confidences", "project", "stakes"} {
		if _, ok := got[key]; !ok {
			t.Errorf("filled message omits %q", key)
		}
	}
}
