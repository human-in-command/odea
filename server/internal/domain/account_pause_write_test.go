package domain

import (
	"testing"
	"time"
)

func TestSplitAccountPauses(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	pause := AccountBackoff{N: 2, Until: now.Add(time.Hour), Reason: "usage limit", At: now}
	caps := WriteAccountBackoff([]byte(`{"plan":"free"}`), "", &pause)
	caps = WriteAccountBackoff(caps, "gemini", &pause)

	rest, got := SplitAccountPauses(caps)
	if ReadAccountBackoff(rest, "") == nil || ReadAccountBackoff(rest, "gemini") != nil {
		t.Fatalf("only the account pause stays in the document: %s", rest)
	}
	if got.EndTrial || len(got.Quotas) != 1 || got.Quotas[0].Quota != "gemini" {
		t.Fatalf("split = %+v", got)
	}
	if write := got.Quotas[0]; write.EndTrial || write.Backoff == nil || write.Backoff.N != 2 || !write.Backoff.Until.Equal(pause.Until) {
		t.Fatalf("quota pause = %+v", write)
	}
}

func TestSplitAccountPausesEndsATrialOnAnExplicitNullOnly(t *testing.T) {
	rest, got := SplitAccountPauses([]byte(`{"trial":null,"quota_backoffs":{
		"claude":{"trial":{"until":"2026-12-18T10:00:00Z"}},"gemini":{"trial":null}}}`))
	if string(rest) != `{}` {
		t.Fatalf("rest = %s", rest)
	}
	if !got.EndTrial || len(got.Quotas) != 2 || got.Quotas[0].EndTrial || !got.Quotas[1].EndTrial {
		t.Fatalf("split = %+v", got)
	}
	_, kept := SplitAccountPauses([]byte(`{"trial":{"until":"2026-12-18T10:00:00Z"}}`))
	if kept.EndTrial || len(kept.Quotas) != 0 {
		t.Fatalf("a running trial is kept: %+v", kept)
	}
}
