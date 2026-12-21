package state

// The files of ~/.odea/ used to be written with French keys. They are now
// written in English; every reader goes through Unmarshal, which still reads
// the former keys (an English key present in the same object wins).

import (
	"bytes"
	"encoding/json"

	"odea/connector/internal/contract"
)

// legacyKeys: former key → key now, across the state files.
var legacyKeys = map[string]string{
	"a_accuser": "to_acknowledge", "abandonnee": "abandoned", "binaire": "binary", "bloque_depuis": "blocked_since",
	"bloque_par": "blocked_by", "cache_ecrit": "cache_write", "cache_lu": "cache_read", "cle": "key",
	"contexte": "context", "contexte_le": "context_at", "debut": "start", "depot": "repository", "detache": "detached",
	"dossier": "folder", "encours": "ongoing", "entree": "input", "erreurs": "errors", "fin_tour": "turn_end",
	"jusque": "until", "lancee_le": "launched_at", "le": "at", "messages_en_vol": "messages_in_flight",
	"mode_vu": "seen_mode", "modele": "model", "modele_pose": "placed_model", "modele_tour": "turn_model",
	"moteur_debut": "engine_start", "moteur_pid": "engine_pid", "motif_abandon": "abandon_reason", "nom": "name",
	"outil": "tool", "premier": "first", "premier_debut": "first_start", "premier_en_vol": "first_in_flight",
	"premier_pid": "first_pid", "raisonnement": "reasoning", "relais_acp": "acp_relay", "session_acp": "acp_session",
	"sortie": "output", "step_avant": "step_before", "step_fin_tour": "turn_end_step", "tenue": "hold",
	"termine": "terminated", "texte": "text", "tour_depuis": "turn_since", "tour_en_vol": "turn_in_flight",
	"tour_persiste": "persisted_turn", "tours": "turns", "unite": "unit", "vue": "view",
}

// userMaps: keys whose value is a map of the user's own names, never renamed.
var userMaps = map[string]bool{"env": true}

// Unmarshal is json.Unmarshal for a state file, former keys included.
func Unmarshal(data []byte, v any) error {
	var raw json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	return json.Unmarshal(current(raw), v)
}

func current(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return raw
	}
	switch trimmed[0] {
	case '[':
		var arr []json.RawMessage
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return raw
		}
		for i := range arr {
			arr[i] = current(arr[i])
		}
		b, err := json.Marshal(arr)
		if err != nil {
			return raw
		}
		return b
	case '{':
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return raw
		}
		out := contract.RenamedRaw(obj, legacyKeys)
		for k, y := range out {
			if !userMaps[k] {
				out[k] = current(y)
			}
		}
		b, err := json.Marshal(out)
		if err != nil {
			return raw
		}
		return b
	}
	return raw
}
