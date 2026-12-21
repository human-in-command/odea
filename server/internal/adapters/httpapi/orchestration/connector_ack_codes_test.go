package orchestration

import (
	"encoding/json"
	"testing"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestConnectorAckWireBytesFrozen(t *testing.T) {
	t.Run("metrics receipts", func(t *testing.T) {
		acks := []orchestrationapp.ConnectorSessionAck{
			{SessionID: 1, Taken: false, Code: "unknown", Reason: "Session was not found."},
			{SessionID: 2, Taken: false, Code: "foreign_machine", Reason: "Session belongs to another machine."},
			{SessionID: 3, Taken: false, Code: "session_ended", Reason: "Session has already ended."},
		}
		got, err := json.Marshal(apiv3.SessionsMetricsResponse{Sessions: sessionMetricAckEntries(acks)})
		if err != nil {
			t.Fatalf("marshal metrics receipts: %v", err)
		}
		want := `{"sessions":[{"session_id":1,"taken":false,"code":"unknown","reason":"Session was not found."},{"session_id":2,"taken":false,"code":"foreign_machine","reason":"Session belongs to another machine."},{"session_id":3,"taken":false,"code":"session_ended","reason":"Session has already ended."}]}`
		if string(got) != want {
			t.Fatalf("metrics wire mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("activity receipts", func(t *testing.T) {
		acks := []orchestrationapp.ConnectorSessionAck{
			{SessionID: 1, Taken: false, Code: "unknown", Reason: "Session was not found."},
			{SessionID: 2, Taken: false, Code: "foreign_machine", Reason: "Session belongs to another machine."},
			{SessionID: 3, Taken: false, Code: "session_ended", Reason: "Session has already ended."},
		}
		got, err := json.Marshal(apiv3.ConnectorActivityResponse{Sessions: activityAckEntries(acks)})
		if err != nil {
			t.Fatalf("marshal activity receipts: %v", err)
		}
		want := `{"sessions":[{"session_id":1,"taken":false,"code":"unknown","reason":"Session was not found."},{"session_id":2,"taken":false,"code":"foreign_machine","reason":"Session belongs to another machine."},{"session_id":3,"taken":false,"code":"session_ended","reason":"Session has already ended."}]}`
		if string(got) != want {
			t.Fatalf("activity wire mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("delivery acks", func(t *testing.T) {
		entries := make([]apiv3.ConnectorAckEntry, 0, 4)
		for i, c := range []string{"unknown", "session_ended", "invalid_cursor", "future_cursor"} {
			code := domain.DeliveryAckCode(c)
			cause := "cause"
			entries = append(entries, apiv3.ConnectorAckEntry{
				SessionID: int64(i + 1),
				Taken:     false,
				Code:      &code,
				Cause:     &cause,
			})
		}
		got, err := json.Marshal(apiv3.ConnectorAcksResponse{Acks: entries})
		if err != nil {
			t.Fatalf("marshal delivery acks: %v", err)
		}
		want := `{"acks":[{"session_id":1,"taken":false,"code":"unknown","cause":"cause"},{"session_id":2,"taken":false,"code":"session_ended","cause":"cause"},{"session_id":3,"taken":false,"code":"invalid_cursor","cause":"cause"},{"session_id":4,"taken":false,"code":"future_cursor","cause":"cause"}]}`
		if string(got) != want {
			t.Fatalf("delivery acks wire mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("wait rejections", func(t *testing.T) {
		entries := make([]apiv3.ConnectorWaitRejected, 0, 4)
		for i, c := range []string{"unknown", "session_ended", "not_claimed", "invalid_cursor"} {
			entries = append(entries, apiv3.ConnectorWaitRejected{
				SessionID: int64(i + 1),
				Code:      domain.WaitRejectedCode(c),
				Cause:     "cause",
			})
		}
		got, err := json.Marshal(struct {
			Rejected []apiv3.ConnectorWaitRejected `json:"rejected"`
		}{Rejected: entries})
		if err != nil {
			t.Fatalf("marshal wait rejections: %v", err)
		}
		want := `{"rejected":[{"session_id":1,"code":"unknown","cause":"cause"},{"session_id":2,"code":"session_ended","cause":"cause"},{"session_id":3,"code":"not_claimed","cause":"cause"},{"session_id":4,"code":"invalid_cursor","cause":"cause"}]}`
		if string(got) != want {
			t.Fatalf("wait rejections wire mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("installation verify", func(t *testing.T) {
		linked := "alpha"
		merged := "gamma"
		entries := []apiv3.InstallationVerifyResponse{
			{State: domain.EnrollRepoStateLinked, Linked: &linked},
			{State: domain.EnrollRepoStateFree},
			{State: domain.EnrollRepoStateRetired, MergedInto: &merged},
			{State: domain.EnrollRepoStateExists},
		}
		got, err := json.Marshal(entries)
		if err != nil {
			t.Fatalf("marshal installation verify: %v", err)
		}
		want := `[{"state":"linked","linked":"alpha"},{"state":"free"},{"state":"retired","merged_into":"gamma"},{"state":"exists"}]`
		if string(got) != want {
			t.Fatalf("installation verify wire mismatch:\n got: %s\nwant: %s", got, want)
		}
	})
}
