package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"odea/server/db/migrations"
)

const typedJSONBLookupsMigration = "000117_typed_jsonb_lookups.sql"

type actionResultSessionEnvelope struct {
	SessionID json.RawMessage `json:"session_id"`
}

type handoffCreditSwitchEnvelope struct {
	CreditSwitch json.RawMessage `json:"credit_switch"`
}

// hasKey reports a non-null "session_id" key, even when its value is not a session number.
func parseActionResultSessionID(raw []byte) (id *int64, hasKey bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var env actionResultSessionEnvelope
	if err := json.Unmarshal(raw, &env); err != nil || len(env.SessionID) == 0 {
		return nil, false
	}
	trimmed := strings.TrimSpace(string(env.SessionID))
	if trimmed == "" || trimmed == "null" {
		return nil, false
	}
	var num int64
	if err := json.Unmarshal(env.SessionID, &num); err == nil {
		if num > 0 {
			return &num, true
		}
		return nil, true
	}
	var str string
	if err := json.Unmarshal(env.SessionID, &str); err != nil {
		return nil, true
	}
	str = strings.TrimSpace(str)
	if len(str) == 0 || len(str) > 18 {
		return nil, true
	}
	for i := 0; i < len(str); i++ {
		if str[i] < '0' || str[i] > '9' {
			return nil, true
		}
	}
	parsed, err := strconv.ParseInt(str, 10, 64)
	if err != nil || parsed <= 0 {
		return nil, true
	}
	return &parsed, true
}

func resolveActionResultSessionID(explicit *int64, raw []byte) *int64 {
	if explicit != nil && *explicit > 0 {
		v := *explicit
		return &v
	}
	id, _ := parseActionResultSessionID(raw)
	return id
}

func handoffCreditSwitchValue(explicit bool, params []byte) bool {
	if explicit {
		return true
	}
	if len(params) == 0 {
		return false
	}
	var env handoffCreditSwitchEnvelope
	if err := json.Unmarshal(params, &env); err != nil || len(env.CreditSwitch) == 0 {
		return false
	}
	var flag bool
	if err := json.Unmarshal(env.CreditSwitch, &flag); err == nil {
		return flag
	}
	var text string
	if err := json.Unmarshal(env.CreditSwitch, &text); err == nil {
		return text == "true"
	}
	return false
}

// Legacy SQLite imports only write the JSONB payloads, so the import runs 000117 again.
func BackfillTypedJSONBColumns(ctx context.Context, q execer) error {
	sql, err := fs.ReadFile(migrations.FS, typedJSONBLookupsMigration)
	if err != nil {
		return fmt.Errorf("read %s: %w", typedJSONBLookupsMigration, err)
	}
	if _, err := q.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("backfill typed jsonb columns: %w", err)
	}
	return nil
}
