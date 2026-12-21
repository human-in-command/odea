package messaging

import (
	"encoding/json"
	"testing"
)

func TestSrvAnyBatch1WireParity(t *testing.T) {
	gotRej, err := json.Marshal(threadJoinRejectedJSON{OK: true, ThreadID: 4, RejectedID: 8, Warned: "bob@m1", Reason: nil})
	if err != nil {
		t.Fatal(err)
	}
	wantRej := `{"ok":true,"thread_id":4,"rejected_id":8,"warned":"bob@m1","reason":null}`
	if string(gotRej) != wantRej {
		t.Fatalf("got %s, want %s", gotRej, wantRej)
	}

}
