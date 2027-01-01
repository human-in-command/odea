package postgres

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

var (
	replayLaunchKeys   = []string{"level", "rank", "reasoning", "handoff_id"}
	replayEventKeys    = []string{"cause", "session_id", "confirmed"}
	replayDocumentKeys = []string{"action", "deck", "document_id"}
)

func replayKeysSQL(column string, keys []string) string {
	return `(SELECT jsonb_object_agg(kept.key, kept.value)
		FROM jsonb_each(CASE WHEN jsonb_typeof(` + column + `) = 'object' THEN ` + column + ` END) kept
		WHERE kept.key IN ('` + strings.Join(keys, `', '`) + `'))`
}

func readReplayKeys[T any](stored []byte) (read T, err error) {
	if len(stored) == 0 {
		return read, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(stored))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&read); err != nil {
		return read, fmt.Errorf("decode the keys to replay: %w", err)
	}
	return read, nil
}
