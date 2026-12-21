package httpx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type OptionalNull[T any] = apiv3.OptionalNull[T]

func OptValue[T any](v T) OptionalNull[T] { return apiv3.OptValue(v) }

func OptNull[T any]() OptionalNull[T] { return apiv3.OptNull[T]() }

func OptPtr[T any](p *T) OptionalNull[T] { return apiv3.OptPtr(p) }

// DecodeJSONStringPtr decodes a JSON string into *string, returning nil for
// empty, null, or non-string values.
func DecodeJSONStringPtr(raw json.RawMessage) *string {
	if len(raw) == 0 {
		return nil
	}
	var s *string
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	return s
}

// DecodeStringSlice decodes a JSON array of strings per element, returning a
// non-nil empty slice when raw is empty, null, or invalid.
func DecodeStringSlice(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return []string{}
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		var s string
		if json.Unmarshal(it, &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

// DerefStrPtr is shared by the UI handlers of several files (quotas, pulse,
// machines, content…): it lives here, in one small named file, not in whichever
// handler file happened to be split first.
func DerefStrPtr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// PtrOf returns a pointer to v; it fills the nullable pointer fields of the
// typed UI payloads without a nil-check at each site.
func PtrOf[T any](v T) *T { return &v }

// NullableStrPtr is the typed twin of nullableString: "" becomes a nil *string,
// which encodes to null on a key that is always present.
func NullableStrPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// NullableTimeStr is the typed twin of nullableTime: nil stays nil, otherwise
// the RFC3339Nano text, so dates on the wire keep their exact text form.
// nullableTimeStr is the typed twin of nullableTime: nil stays nil, otherwise
// the RFC3339Nano text, so dates on the wire keep their exact text form.
func NullableTimeStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

// CanonicalRawJSON decodes raw JSON into any and re-encodes it, preserving
// alphabetical map key order, compact whitespace, and float64 formatting;
// invalid, empty, or JSON-null input returns nil so omitempty fields stay
// absent instead of rendering "null".
func CanonicalRawJSON(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return json.RawMessage(b)
}

func ParsePositiveID(raw, field string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Identifier must be a positive integer.",
			"Provide a valid positive integer identifier.",
			apiv3.FieldProblem{Name: field, Problem: "must be a positive integer"},
		)
	}
	return id, nil
}

func IsHTTPSRequest(r *http.Request) bool {
	return r != nil && (r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https"))
}

func SetInterfaceCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	if IsHTTPSRequest(r) {
		http.SetCookie(w, &http.Cookie{
			Name:     "__Host-odea_interface",
			Value:    token,
			Path:     "/",
			Expires:  expires,
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteLaxMode,
		})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "odea_interface",
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func ParsePositiveInt(raw, field string) (int, error) {
	id, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || id <= 0 {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Identifier must be a positive integer.",
			"Provide a valid positive integer identifier.",
			apiv3.FieldProblem{Name: field, Problem: "must be a positive integer"},
		)
	}
	return id, nil
}

func NonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func QueryBool(r *http.Request, key string) bool {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(key)))
	return v == "1" || v == "true" || v == "yes"
}

func QueryInt(r *http.Request, key string, fallback int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

// TimeTextOrNil is the typed twin of formatTimePtr: the RFC 3339 text, or nil.
func TimeTextOrNil(t *time.Time) *string {
	if t == nil {
		return nil
	}
	return PtrOf(t.UTC().Format(time.RFC3339Nano))
}

// TextOrNil is the typed twin of emptyToNil: the text, or nil when it is empty.
func TextOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func OptionalTimeString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	out := t.UTC().Format(time.RFC3339Nano)
	return &out
}

func OptionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// StoredJSON returns a stored JSON value as it goes on the wire, or nil (null)
// when it is empty, null or not valid JSON. The value is decoded and encoded
// again, so object keys come out sorted and compact, as the former decoded-value
// field wrote them; HTML stays unescaped, like WriteJSON.
func StoredJSON(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var decoded any
	if json.Unmarshal(raw, &decoded) != nil || decoded == nil {
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(decoded) != nil {
		return nil
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func RawMessageList(m map[string]json.RawMessage, key string) ([]json.RawMessage, bool) {
	raw, ok := m[key]
	if !ok || string(raw) == "null" {
		return nil, false
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil, false
	}
	return list, true
}

func StringFromRawMap(m map[string]json.RawMessage, keys ...string) string {
	for _, k := range keys {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// RawJSONOrNull marshals a pointer or optional value preserving the
// present-as-null encoding of the previous untyped payloads.
func RawJSONOrNull(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func RawSubMap(m map[string]json.RawMessage, keys ...string) map[string]json.RawMessage {
	for _, k := range keys {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var sub map[string]json.RawMessage
		if json.Unmarshal(raw, &sub) == nil && sub != nil {
			return sub
		}
	}
	return nil
}

// DeckNewsJSON summarizes unread deck changes for the documents inbox.
type DeckNewsJSON struct {
	Added    int `json:"added"`
	Modified int `json:"modified"`
	Remarks  int `json:"remarks"`
	Replies  int `json:"replies"`
}

func ParseOptionalInt(raw, field string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Query parameter %q must be a positive integer.", field),
			fmt.Sprintf("Provide a positive integer for %q.", field),
			apiv3.FieldProblem{Name: field, Problem: "must be a positive integer"},
		)
	}
	return v, nil
}

func ParseOptionalCursor(raw, field string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Cursor %q must be a non-negative integer.", field),
			fmt.Sprintf("Provide a valid cursor returned by a previous page for %q.", field),
			apiv3.FieldProblem{Name: field, Problem: "must be a non-negative integer"},
		)
	}
	return v, nil
}

func Int64Keys(set map[int64]struct{}) []int64 {
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out
}
