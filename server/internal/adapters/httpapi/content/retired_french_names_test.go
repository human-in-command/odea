package content

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGatewayMessageReplyToDocumentedName(t *testing.T) {
	var documented messageIn
	if err := json.Unmarshal([]byte(`{"content":"hi","reply_to":7}`), &documented); err != nil {
		t.Fatal(err)
	}
	if documented.ReplyTo == nil || *documented.ReplyTo != 7 {
		t.Fatalf("reply_to: got %v, want 7", documented.ReplyTo)
	}

	var retired messageIn
	if err := json.Unmarshal([]byte(`{"content":"hi","reponse_a":7}`), &retired); err != nil {
		t.Fatal(err)
	}
	if retired.ReplyTo != nil {
		t.Fatalf("reponse_a must not name a reply, got %d", *retired.ReplyTo)
	}
}

func TestDeckDoneDocumentedName(t *testing.T) {
	var documented doneBody
	if err := json.Unmarshal([]byte(`{"done":true}`), &documented); err != nil {
		t.Fatal(err)
	}
	if !documented.Done {
		t.Fatal("done: want true")
	}

	var retired doneBody
	if err := json.Unmarshal([]byte(`{"fini":true}`), &retired); err != nil {
		t.Fatal(err)
	}
	if retired.Done {
		t.Fatal("fini must not archive the deck")
	}
}

func TestDeckFeedbackActionDocumentedNames(t *testing.T) {
	for _, action := range []string{"send", "validate"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/", strings.NewReader(`{"action":"`+action+`"}`))
		got, _, err := decodeDeckFeedbackRequest(rec, req)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", action, err)
		}
		if got != "send" {
			t.Fatalf("%s: action = %q, want send", action, got)
		}
	}
	for _, action := range []string{"envoyer", "valider"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/", strings.NewReader(`{"action":"`+action+`"}`))
		if _, _, err := decodeDeckFeedbackRequest(rec, req); err == nil {
			t.Fatalf("%s must be refused", action)
		}
	}
}
