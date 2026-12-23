package orchestration

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/testgolden"
)

func TestQuotaReadPauseWriteGolden(t *testing.T) {
	t.Parallel()
	docs := []string{``, `{}`, `[1]`, `{"backoff": {"n": 2}, "keep": {"z": 1, "a": 1.50}}`, `{"read_backoff": {"n": 4, "until": "x"}}`}
	states := []*quotaBackoffState{nil, {N: 2, Until: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}}
	var got []json.RawMessage
	for _, doc := range docs {
		for _, st := range states {
			got = append(got, testgolden.Stored(t, writeQuotaBackoff([]byte(doc), st)))
		}
	}
	testgolden.Assert(t, "quota_read_pause_written", got)
}
