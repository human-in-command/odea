package domain

import (
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestCompareForYouQuestions(t *testing.T) {
	soon := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	later := soon.Add(time.Hour)
	ranks := map[string]ForYouRank{
		"background":    {Urgency: apiv3.QuestionUrgencyBackground},
		"normal":        {Urgency: apiv3.QuestionUrgencyNormal},
		"normal back":   {Urgency: apiv3.QuestionUrgencyNormal, RemindBack: true},
		"blocking":      {Urgency: apiv3.QuestionUrgencyBlocking},
		"blocking back": {Urgency: apiv3.QuestionUrgencyBlocking, RemindBack: true},
		"timed later":   {Urgency: apiv3.QuestionUrgencyNormal, ExpiresAt: &later},
		"timed soon":    {Urgency: apiv3.QuestionUrgencyBlocking, ExpiresAt: &soon},
	}
	names := []string{"background", "normal", "blocking", "timed later", "normal back", "blocking back", "timed soon"}
	slices.SortStableFunc(names, func(left, right string) int {
		return CompareForYouQuestions(ranks[left], ranks[right])
	})
	want := []string{"timed soon", "timed later", "blocking back", "blocking", "normal back", "normal", "background"}
	if !slices.Equal(names, want) {
		t.Fatalf("order = %v, want %v", names, want)
	}
}
