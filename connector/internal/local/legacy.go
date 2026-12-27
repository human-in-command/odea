package local

// Everything that knows the first version of the local protocol, whose
// envelope, signal names and payloads were French. Two situations mix the two:
//   - a newer binary reaches an older service still running (between the swap
//     of the binary and the restart, or to ask it to stop): the request is
//     translated and sent again, the response is translated back;
//   - an older process still in memory (the updater verifying the restarted
//     service, an idle watch) reaches a newer service.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
)

const legacyVersion = 1

// legacySignals: older name → name now.
var legacySignals = map[string]string{
	"demarrer": contract.SignalStart, "attendre": contract.SignalWait, "arreter": contract.SignalStop,
	"tours_en_vol": contract.SignalTurnsInFlight, "suspendre_livraison": contract.SignalSuspendDelivery,
	"lever_livraison": contract.SignalLiftDelivery, "outils": contract.SignalTools,
	"zcode_depot": contract.SignalZCodeRepository, "gemini_cale": contract.SignalGeminiShim,
}

// legacyMoments: older moment of the gemini shim → now.
var legacyMoments = map[string]string{
	"avant-outil": contract.GeminiBeforeTool, "avant-invocation": contract.GeminiBeforeInvocation, "apres-invocation": contract.GeminiAfterInvocation,
}

// legacyPayload: keys of the signal payloads, older → now.
var legacyPayload = merge(contract.LegacySignalKeys, map[string]string{
	"demande_id": "request_id", "nom_outil": "tool_name", "entree": "input",
	"entree_coupee": "input_truncated", "entree_sha256": "input_sha256", "depuis": "since",
	"expire_le": "expires_on", "indices": "hints", "maj": "update", "raison": "reason", "pour": "for",
})

// legacyResponse: keys of the responses, older → now.
var legacyResponse = map[string]string{
	"sortie": "output", "connecteur": "connector", "signaux": "signals", "tours": "turns",
	"refus": "refusal", "servie": "served", "livraison": "delivery", "detachement": "detachment",
	"outils": "tools", "perimes": "stale", "autorise": "allowed", "raison": "reason", "motif": "reason",
	"sous_agent": "subagent", "entree_sha256": "input_sha256", "etat": "state",
}

// legacyViews: keys inside the views of the tools and of the stale files.
var legacyViews = map[string]string{
	"outil": "tool", "etat": "state", "installe": "installed", "binaire": "binary",
	"binaire_configure": "configured_binary", "lancer": "launch", "terminer": "terminate",
	"oui": "yes", "raison": "reason", "genre": "kind", "chemin": "path", "lignes": "lines",
	"motifs": "reasons", "outils": "tools",
}

// legacyValues: by key (name now), older value → now.
var legacyValues = map[string]map[string]string{
	"decision": {"autoriser": "allow", "refuser": "deny"},
	"state": {"detecte": "detected", "confirme": "confirmed", "exclu": "excluded", "ouverte": "open",
		"autorisee": "allowed", "refusee": "denied", "expiree": "expired", "retiree": "withdrawn",
		"repondue_ailleurs": "answered_elsewhere"},
}

func merge(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range []map[string]string{a, b} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func inverse(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[v] = k
	}
	return out
}

func translatedWord(s string, table map[string]string) string {
	if w, ok := table[s]; ok {
		return w
	}
	return s
}

func translatedJSONString(raw json.RawMessage, table map[string]string) json.RawMessage {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return raw
	}
	b, err := json.Marshal(translatedWord(s, table))
	if err != nil {
		return raw
	}
	return b
}

func translatedJSONList(raw json.RawMessage, table map[string]string) json.RawMessage {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil || list == nil {
		return raw
	}
	out := make([]json.RawMessage, len(list))
	for i, item := range list {
		out[i] = translatedJSONString(item, table)
	}
	b, err := encode(out)
	if err != nil {
		return raw
	}
	return b
}

func renameRawMap(m map[string]json.RawMessage, table map[string]string) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		out[translatedWord(k, table)] = v
	}
	return out
}

func decodeRawObject(raw []byte) (map[string]json.RawMessage, bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

func isJSONNull(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
}

// olderRequestBytes translates a ping or signal JSON request into the words of
// protocol v1. false: an agent's command, which has no translation.
func olderRequestBytes(raw []byte, version int64) ([]byte, bool) {
	req, ok := decodeRawObject(raw)
	if !ok {
		return nil, false
	}
	var name string
	if json.Unmarshal(req["command"], &name) != nil {
		name = ""
	}
	signalRaw, present := req["signal"]
	if name != "ping" && !present {
		return nil, false
	}
	name = translatedWord(name, inverse(legacySignals))
	vRaw, _ := encode(version)
	cmdRaw, _ := encode(name)
	out := map[string]json.RawMessage{"v": vRaw, "commande": cmdRaw}
	if present {
		out["signal"] = translateOlderSignal(signalRaw, name)
	}
	b, err := encode(out)
	return b, err == nil
}

func translateOlderSignal(signalRaw json.RawMessage, legacyCmd string) json.RawMessage {
	if isJSONNull(signalRaw) {
		return signalRaw
	}
	m, ok := decodeRawObject(signalRaw)
	if !ok {
		return signalRaw
	}
	s := renameRawMap(m, inverse(legacyPayload))
	if aRaw, ok := s["acces"]; ok {
		var a string
		if json.Unmarshal(aRaw, &a) == nil {
			if b, err := encode(contract.AccessFromWire(a)); err == nil {
				s["acces"] = b
			}
		}
	}
	if legacyCmd == "gemini_cale" {
		if nRaw, ok := s["nom"]; ok {
			s["nom"] = translatedJSONString(nRaw, inverse(legacyMoments))
		}
	}
	b, err := encode(s)
	if err != nil {
		return signalRaw
	}
	return b
}

// fromOlderResponseBytes translates the JSON response of an older service;
// a response already in the words of now is returned as it is.
func fromOlderResponseBytes(raw []byte) ([]byte, error) {
	r, ok := decodeRawObject(raw)
	if !ok {
		return raw, nil
	}
	if _, ok := r["output"]; ok {
		return raw, nil
	}
	if _, ok := r["sortie"]; !ok {
		return raw, nil
	}
	out := renameRawMap(r, legacyResponse)
	for _, k := range []string{"tools", "stale"} {
		if v, ok := out[k]; ok {
			out[k] = renameViewBytes(v)
		}
	}
	for k, values := range legacyValues {
		if v, ok := out[k]; ok {
			out[k] = translatedJSONString(v, values)
		}
	}
	if v, ok := out["signals"]; ok {
		out["signals"] = translatedJSONList(v, legacySignals)
	}
	return encode(out)
}

func renameViewBytes(raw json.RawMessage) json.RawMessage {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return raw
	}
	switch t[0] {
	case '[':
		var list []json.RawMessage
		if json.Unmarshal(t, &list) != nil {
			return raw
		}
		out := make([]json.RawMessage, len(list))
		for i, y := range list {
			out[i] = renameViewBytes(y)
		}
		b, err := encode(out)
		if err != nil {
			return raw
		}
		return b
	case '{':
		m, ok := decodeRawObject(t)
		if !ok {
			return raw
		}
		out := renameRawMap(m, legacyViews)
		for k, y := range out {
			out[k] = renameViewBytes(y)
		}
		if s, ok := out["state"]; ok {
			out["state"] = translatedJSONString(s, legacyValues["state"])
		}
		b, err := encode(out)
		if err != nil {
			return raw
		}
		return b
	}
	return raw
}

// olderVersion: is the response the version refusal of a service speaking an
// older protocol than `current`, and which one?
func olderVersion(rep *Response, current int64) (int64, bool) {
	v, ok := rep.Int64("v")
	if !ok || rep.Code(0) == 0 || !strings.HasPrefix(rep.Output(), "refus version") {
		return 0, false
	}
	return v, v > 0 && v < current
}

// SendCompat is Send for a ping or a signal: a service speaking an older
// protocol is asked again in its own words.
func SendCompat(m contract.Machine, address string, req any, lim Limits) (*Response, error) {
	raw, err := encode(req)
	if err != nil {
		return nil, &Unreachable{"exchange interrupted (TypeError)"}
	}
	return askAgainBytes(raw, func(query []byte) (*Response, error) {
		return Send(m, address, json.RawMessage(query), lim)
	})
}

func jsonInt64Value(raw json.RawMessage) (int64, bool) {
	var n json.Number
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&n) != nil {
		return 0, false
	}
	s := n.String()
	if strings.ContainsAny(s, ".eE") {
		return 0, false
	}
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err == nil
}

// askAgainBytes: SendCompat over any byte-level exchange.
func askAgainBytes(raw []byte, exchange func([]byte) (*Response, error)) (*Response, error) {
	rep, err := exchange(raw)
	if err != nil {
		return rep, err
	}
	var current int64
	if reqObj, ok := decodeRawObject(raw); ok {
		current, _ = jsonInt64Value(reqObj["v"])
	}
	if v, ok := olderVersion(rep, current); ok {
		if older, ok := olderRequestBytes(raw, v); ok {
			return exchange(older)
		}
	}
	return rep, nil
}

// newerRequestBytes translates a request of an older caller into current
// protocol words. Only ping and idle watch are upgraded to `current`.
func newerRequestBytes(raw []byte, current int) ([]byte, bool) {
	req, ok := decodeRawObject(raw)
	if !ok {
		return raw, false
	}
	if _, hasCmd := req["command"]; hasCmd {
		return raw, false
	}
	var name string
	if json.Unmarshal(req["commande"], &name) != nil {
		return raw, false
	}
	name = translatedWord(name, legacySignals)
	cmdRaw, _ := encode(name)
	out := map[string]json.RawMessage{"v": req["v"], "command": cmdRaw}
	if sRaw, ok := req["signal"]; ok && !isJSONNull(sRaw) {
		if s, ok := decodeRawObject(sRaw); ok {
			if b, err := encode(renameRawMap(s, legacyPayload)); err == nil {
				out["signal"] = b
			}
		}
	}
	if v, ok := jsonInt64Value(req["v"]); ok && v == int64(legacyVersion) && (name == "ping" || name == contract.SignalWait) {
		if vRaw, err := encode(current); err == nil {
			out["v"] = vRaw
		}
	}
	b, err := encode(out)
	if err != nil {
		return raw, false
	}
	return b, true
}

type jsonField struct {
	Key string
	Val json.RawMessage
}

func decodeOrderedObject(raw []byte) ([]jsonField, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("expected object")
	}
	var fields []jsonField
	for dec.More() {
		ktok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, ok := ktok.(string)
		if !ok {
			return nil, fmt.Errorf("expected key")
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil && err != io.EOF {
			return nil, err
		}
		fields = append(fields, jsonField{Key: k, Val: val})
	}
	_, _ = dec.Token()
	return fields, nil
}

func encodeOrderedObject(fields []jsonField) ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, err := encode(f.Key)
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(bytes.TrimSpace(f.Val))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// toOlderResponseBytes translates a JSON object response to an older caller's
// French keys, preserving key order.
func toOlderResponseBytes(raw []byte) []byte {
	fields, err := decodeOrderedObject(raw)
	if err != nil {
		return raw
	}
	back := map[string]string{"output": "sortie", "connector": "connecteur", "signals": "signaux"}
	invSig := inverse(legacySignals)
	for i := range fields {
		if fields[i].Key == "signals" {
			fields[i].Val = translatedJSONList(fields[i].Val, invSig)
		}
		fields[i].Key = translatedWord(fields[i].Key, back)
	}
	out, err := encodeOrderedObject(fields)
	if err != nil {
		return raw
	}
	return out
}
