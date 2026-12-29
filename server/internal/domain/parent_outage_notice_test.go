package domain

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDecideParentOutageNotice_TriggersAndDeduplicates(t *testing.T) {
	episode := "exhausted:2026-12-29T18:00:00Z"

	for _, cause := range []UnavailableCause{
		UnavailableCauseExhausted,
		UnavailableCauseSuspended,
		UnavailableCauseLaunchFailures,
		UnavailableCauseTurnCut,
	} {
		got := DecideParentOutageNotice(ParentOutageNoticeInput{
			HasParentSession:    true,
			Cause:               cause,
			BlockingOpenRequest: true,
			EpisodeKey:          episode,
		})
		if !got.Notify || got.EpisodeKey != episode {
			t.Fatalf("cause=%s: got %+v, want Notify=true EpisodeKey=%q", cause, got, episode)
		}
	}

	dup := DecideParentOutageNotice(ParentOutageNoticeInput{
		HasParentSession:    true,
		Cause:               UnavailableCauseExhausted,
		BlockingOpenRequest: true,
		EpisodeKey:          episode,
		NotifiedEpisodeKey:  episode,
	})
	if dup.Notify {
		t.Fatalf("duplicate episode: got %+v, want Notify=false", dup)
	}
}

func TestDecideParentOutageNotice_GuardsAndRecoveryReset(t *testing.T) {
	episode := "suspended:2026-12-29T10:00:00Z"

	if got := DecideParentOutageNotice(ParentOutageNoticeInput{
		HasParentSession:    false,
		Cause:               UnavailableCauseSuspended,
		BlockingOpenRequest: true,
		EpisodeKey:          episode,
	}); got != (ParentOutageNoticeDecision{}) {
		t.Fatalf("no parent: got %+v, want zero", got)
	}

	if got := DecideParentOutageNotice(ParentOutageNoticeInput{
		HasParentSession:    true,
		ChildEnded:          true,
		Cause:               UnavailableCauseSuspended,
		BlockingOpenRequest: true,
		EpisodeKey:          episode,
	}); got != (ParentOutageNoticeDecision{}) {
		t.Fatalf("ended child: got %+v, want zero", got)
	}

	for _, cause := range []UnavailableCause{
		UnavailableCauseExhausted,
		UnavailableCauseLaunchFailures,
		UnavailableCauseTurnCut,
	} {
		if got := DecideParentOutageNotice(ParentOutageNoticeInput{
			HasParentSession:    true,
			Cause:               cause,
			BlockingOpenRequest: false,
			EpisodeKey:          episode,
		}); got != (ParentOutageNoticeDecision{}) {
			t.Fatalf("cause=%s without open request: got %+v, want zero", cause, got)
		}
	}

	if got := DecideParentOutageNotice(ParentOutageNoticeInput{
		HasParentSession:    true,
		Cause:               UnavailableCauseSuspended,
		BlockingOpenRequest: false,
		EpisodeKey:          episode,
	}); !got.Notify {
		t.Fatalf("suspended without open request: got %+v, want Notify=true", got)
	}

	afterRec := DecideParentOutageNotice(ParentOutageNoticeInput{
		HasParentSession:    true,
		Cause:               UnavailableCauseSuspended,
		BlockingOpenRequest: true,
		EpisodeKey:          episode,
		NotifiedEpisodeKey:  "",
	})
	if !afterRec.Notify {
		t.Fatalf("new outage after recovery: got %+v, want Notify=true", afterRec)
	}
}

func TestParentOutageEpisodeKeyAndLineBounds(t *testing.T) {
	now := time.Date(2026, 12, 29, 16, 20, 0, 0, time.UTC)
	laterDay := now.Add(24 * time.Hour)
	reset1 := time.Date(2026, 12, 29, 18, 1, 0, 0, time.UTC)
	reset2 := time.Date(2026, 12, 29, 18, 4, 0, 0, time.UTC)
	if key1, key2 := ParentOutageEpisodeKey(UnavailableCauseExhausted, &reset1, nil, nil, now),
		ParentOutageEpisodeKey(UnavailableCauseExhausted, &reset2, nil, nil, now); key1 != key2 || key1 == "" {
		t.Fatalf("jittered reset keys = (%q, %q), want equal non-empty", key1, key2)
	}

	if key1, key2 := ParentOutageEpisodeKey(UnavailableCauseLaunchFailures, nil, nil, nil, now),
		ParentOutageEpisodeKey(UnavailableCauseLaunchFailures, nil, nil, nil, laterDay); key1 != "launch_failures" || key1 != key2 {
		t.Fatalf("launch failure keys across dates = (%q, %q), want fixed %q", key1, key2, "launch_failures")
	}

	line := BuildParentOutageNoticeLine(ParentOutageNoticeLineInput{
		ChildLabel: "odea-gemini@nomade#62dj5",
		Cause:      UnavailableCauseExhausted,
		ResetsAt:   &reset1,
		ThreadIDs:  []int64{7376, 7376, 7377},
	})
	if utf8.RuneCountInString(line) > BreadcrumbLineMax {
		t.Fatalf("line too long (%d): %q", utf8.RuneCountInString(line), line)
	}
	for _, want := range []string{"odea-gemini@nomade#62dj5", "credit exhausted", "18:01 UTC", "#7376,#7377", "odea pulse"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line %q missing %q", line, want)
		}
	}

	longLine := BuildParentOutageNoticeLine(ParentOutageNoticeLineInput{
		ChildLabel: strings.Repeat("very-long-agent-name-", 12) + "@host#abcde",
		Cause:      UnavailableCauseLaunchFailures,
		ThreadIDs:  []int64{101, 102, 103, 104},
	})
	if runeCount := utf8.RuneCountInString(longLine); runeCount > BreadcrumbLineMax {
		t.Fatalf("long line exceeded BreadcrumbLineMax (%d > %d): %q", runeCount, BreadcrumbLineMax, longLine)
	}
}
