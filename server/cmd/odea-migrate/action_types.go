package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
)

// formerActionTypes are the names migration 000087 rewrites. The import applies
// the same rule, since it copies into an already migrated database.
var formerActionTypes = map[string]string{
	"launch":     domain.ActionTypeSessionSpawn,
	"spawn":      domain.ActionTypeSessionSpawn,
	"lancement":  domain.ActionTypeSessionSpawn,
	"terminate":  domain.ActionTypeSessionTerminate,
	"terminer":   domain.ActionTypeSessionTerminate,
	"end":        domain.ActionTypeSessionTerminate,
	"effort":     domain.ActionTypeSessionEffortSet,
	"browse":     domain.ActionTypeHostFSBrowse,
	"compact":    domain.ActionTypeSessionCompact,
	"compacter":  domain.ActionTypeSessionCompact,
	"permission": domain.ActionTypeSessionPermission,
}

// currentActionType returns the full name of an action type and whether the
// stored one was a former name, the "agora/" prefix of 000064 included.
func currentActionType(stored string) (string, bool) {
	if full, ok := formerActionTypes[stored]; ok {
		return full, true
	}
	rest, ok := strings.CutPrefix(stored, "agora/")
	if ok && (strings.HasPrefix(rest, "session.") || strings.HasPrefix(rest, "host.") || strings.HasPrefix(rest, "account.")) {
		return "odea/" + rest, true
	}
	return stored, false
}

// renameFormerActionTypes rewrites a former action type in a converted row of
// these columns. An unfinished action under a former name arrives cancelled:
// renaming it alone would have it executed.
func renameFormerActionTypes(columns []colSpec) func(*migrateCtx, map[string]any, []any) error {
	at := make(map[string]int, len(columns))
	for i, c := range columns {
		at[c.pgName] = i
	}
	return func(_ *migrateCtx, _ map[string]any, row []any) error {
		stored, _ := row[at["type"]].(string)
		full, former := currentActionType(stored)
		if !former {
			return nil
		}
		row[at["type"]] = full
		if state := row[at["state"]]; state != domain.ActionStateRequested && state != domain.ActionStateInProgress {
			return nil
		}
		result, err := cancelledActionResult(row[at["result"]])
		if err != nil {
			return err
		}
		row[at["state"]] = domain.ActionStateCancelled
		row[at["result"]] = result
		row[at["finished_at"]] = time.Now().UTC()
		return nil
	}
}

// cancelledActionResult adds the reason to a stored result; one that is not an
// object is replaced, as the migration does.
func cancelledActionResult(stored any) (string, error) {
	result := map[string]json.RawMessage{}
	if text, ok := stored.(string); ok {
		if err := json.Unmarshal([]byte(text), &result); err != nil || result == nil {
			result = map[string]json.RawMessage{}
		}
	}
	result["reason"] = json.RawMessage(`"former_action_type"`)
	encoded, err := json.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("encode result of cancelled action: %w", err)
	}
	return string(encoded), nil
}
