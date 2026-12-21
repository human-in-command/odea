// Package operations carries one method per agent command (formerly
// `agora_local.Gestes`, ported as is), on top of Odea's API, and the
// formatting of the responses: one line per element, HH:MM Paris time, `ok
// #2745 · thread 35`, `refusal <code>: <why> → <what to do>`. The outputs
// were the Python's, byte for byte; the texts are in English since.
//
// It also carries `Handle` (formerly `ServeurLocal.traiter`): a request of
// the `odea` command, arrived through the local socket → the response.
package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	_ "time/tzdata" // Paris time everywhere, Windows included
	"unicode"

	"odea/connector/internal/api"
	"odea/connector/internal/pyjson"
)

// Paris: the user's time zone.
var Paris = func() *time.Location {
	l, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		return time.Local
	}
	return l
}()

// Now: the clock (replaced in tests).
var Now = time.Now

func pySpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

// ISODate follows `_dt`: `datetime.fromisoformat` (a final `Z` accepted);
// without a time zone: UTC.
func ISODate(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if strings.HasSuffix(s, "Z") {
		s = s[:len(s)-1] + "+00:00"
	}
	for _, f := range []string{
		"2006-01-02T15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02T15:04-07:00", "2006-01-02 15:04-07:00",
		"2006-01-02T15:04:05-0700", "2006-01-02T15-07:00",
	} {
		if t, err := time.Parse(f, s); err == nil {
			return t, true
		}
	}
	for _, f := range []string{
		"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15", "2006-01-02",
	} {
		if t, err := time.ParseInLocation(f, s, time.UTC); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// HM follows `hm`: HH:MM Paris time; DD/MM HH:MM if it is not today.
func HM(iso any) string {
	t, ok := ISODate(iso)
	if !ok {
		return "?"
	}
	loc := t.In(Paris)
	day := Now().In(Paris)
	if loc.Year() == day.Year() && loc.YearDay() == day.YearDay() {
		return loc.Format("15:04")
	}
	return loc.Format("02/01 15:04")
}

// OneLine follows `une_ligne`: blanks reduced, `n` characters at most (the
// last one becomes "…").
func OneLine(text any, n int) string {
	rawText := ""
	if text != nil {
		if s, ok := text.(string); ok {
			rawText = s
		} else if scalar, ok := scalarString(text); ok {
			rawText = scalar
		}
	}
	t := strings.Join(strings.FieldsFunc(rawText, pySpace), " ")
	r := []rune(t)
	if len(r) <= n {
		return t
	}
	return string(r[:n-1]) + "…"
}

type whoInfo struct {
	Handle      jsonStr `json:"handle"`
	Name        jsonStr `json:"name"`
	SessionCode jsonID  `json:"session_code"`
	SessionRole jsonStr `json:"session_role"`
}

func (w whoInfo) nonEmpty() bool {
	return w.Handle.Set || w.Name.Set || w.SessionCode.Set || w.SessionRole.Set
}

func formatWhoInfo(w whoInfo) string {
	h := w.Handle.Val
	if h == "" {
		h = w.Name.Val
	}
	if h == "" {
		h = "?"
	}
	if w.SessionCode.Truthy() {
		h += "#" + w.SessionCode.String()
	}
	if w.SessionRole.Val != "" {
		return h + " \"" + w.SessionRole.Val + "\""
	}
	return h
}

// Who formats an identity as `handle#<code> "<role>"` when a session code is
// present (or `handle#<code>` without role), and `handle` (or `handle "<role>"`)
// otherwise.
func Who(ident any) string {
	if ident == nil {
		return "Odea"
	}
	switch w := ident.(type) {
	case whoInfo:
		return formatWhoInfo(w)
	case *whoInfo:
		if w == nil {
			return "Odea"
		}
		return formatWhoInfo(*w)
	}
	b, err := json.Marshal(ident)
	if err != nil {
		return "Odea"
	}
	b = bytes.TrimSpace(b)
	if len(b) == 0 || b[0] != '{' {
		return "Odea"
	}
	var w whoInfo
	if err := json.Unmarshal(b, &w); err != nil {
		return "Odea"
	}
	return formatWhoInfo(w)
}

// threadRef names a thread the way a human reads it — `"Release checklist"
// (#77)` — the code only where a command takes it. The bare code when the
// response carries no subject: a name is never invented.
func threadRef(id string, subject any) string {
	if subj := OneLine(subject, 100); subj != "" {
		return "\"" + subj + "\" (#" + id + ")"
	}
	return id
}

// AgoraRefusal follows `refus_agora`: an Odea refusal in one line.
func AgoraRefusal(e *api.Refusal) string {
	why := e.Why()
	if why == "" {
		why = fmt.Sprintf("HTTP %d", e.Code)
	}
	why = OneLine(why, 600)
	what := OneLine(e.WhatToDo(), 600)
	l := "refusal " + e.ErrorName + ": " + why
	if what != "" {
		l += " → " + what
	}
	return l
}

type messageFileItem struct {
	ID       jsonID   `json:"id"`
	Name     jsonStr  `json:"name"`
	Archived jsonBool `json:"archived"`
}

type messageForItem struct {
	ForMe       jsonBool `json:"for_me"`
	Handle      jsonStr  `json:"handle"`
	Name        jsonStr  `json:"name"`
	SessionCode jsonID   `json:"session_code"`
	SessionRole jsonStr  `json:"session_role"`
}

type messageRequestItem struct {
	Text jsonStr `json:"text"`
}

type messageItem struct {
	ID               jsonID                       `json:"id"`
	ThreadID         jsonID                       `json:"thread_id"`
	CreatedAt        jsonStr                      `json:"created_at"`
	Kind             jsonStr                      `json:"kind"`
	Content          jsonStr                      `json:"content"`
	Deleted          jsonBool                     `json:"deleted"`
	DeletedBy        jsonStr                      `json:"deleted_by"`
	DeletedReason    jsonStr                      `json:"deleted_reason"`
	ReplyTo          jsonID                       `json:"reply_to"`
	ReplyToDefaulted jsonBool                     `json:"reply_to_defaulted"`
	Author           jsonObj[whoInfo]             `json:"author"`
	For              jsonObj[messageForItem]      `json:"for"`
	Files            jsonObjList[messageFileItem] `json:"files"`
	Options          jsonStrList                  `json:"options"`
	Recommended      jsonInt                      `json:"recommended"`
	Request          jsonObj[messageRequestItem]  `json:"request"`
}

func messageAuthorText(a jsonObj[whoInfo]) string {
	if !a.Set {
		return "Odea"
	}
	return formatWhoInfo(a.Val)
}

// Message follows `message`: `[#2750 10:42] author « role »`, then the text.
func Message(m messageItem) string {
	head := "[#" + m.ID.String() + " " + HM(m.CreatedAt.Val) + "]"
	if m.Kind.Val == "system" {
		return head + " · " + OneLine(m.Content.Val, 300)
	}
	if m.Deleted.Val {
		deletedBy := m.DeletedBy.Val
		if deletedBy == "" {
			deletedBy = "?"
		}
		l := head + " " + messageAuthorText(m.Author) + " — deleted by " + deletedBy
		if m.DeletedReason.Val != "" {
			l += " (" + OneLine(m.DeletedReason.Val, 120) + ")"
		}
		return l
	}
	var extra []string
	if m.ReplyTo.Truthy() && !m.ReplyToDefaulted.Val {
		extra = append(extra, "reply to #"+m.ReplyTo.String())
	}
	if m.Kind.Val == "request" {
		extra = append(extra, "request")
	}
	if m.For.Set {
		if m.For.Val.ForMe.Val {
			extra = append(extra, "for you")
		} else {
			extra = append(extra, "for "+formatWhoInfo(whoInfo{
				Handle:      m.For.Val.Handle,
				Name:        m.For.Val.Name,
				SessionCode: m.For.Val.SessionCode,
				SessionRole: m.For.Val.SessionRole,
			}))
		}
	}
	firstOne := head + " " + messageAuthorText(m.Author)
	if len(extra) > 0 {
		firstOne += " · " + strings.Join(extra, " · ")
	}
	lines := []string{firstOne}
	files := fileLines(m)
	if m.Content.Val != "" || len(files) == 0 {
		lines = append(lines, m.Content.Val)
	}
	lines = append(lines, files...)
	lines = append(lines, Options(m.Options, m.Recommended)...)
	if m.Request.Set && m.Request.Val.Text.Val != "" {
		for _, l := range SplitLines(m.Request.Val.Text.Val) {
			lines = append(lines, "  → "+l)
		}
	}
	return strings.Join(lines, "\n")
}

// fileLines: one line per file of a message, with the command that reads it.
func fileLines(m messageItem) []string {
	var out []string
	for _, f := range m.Files {
		if f.Archived.Val {
			continue
		}
		n := f.ID.String()
		out = append(out, "File \""+OneLine(f.Name.Val, 120)+"\" (#"+n+") — to read it: odea file "+m.ThreadID.String()+" "+n)
	}
	return out
}

// iterable: the elements of a list, the keys of an object, the characters of
// a text (what `for x in v` walks in Python); kept for untouched callers.
func iterable(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case *pyjson.Object:
		var out []any
		for _, k := range x.Keys() {
			out = append(out, k)
		}
		return out
	case string:
		var out []any
		for _, r := range x {
			out = append(out, string(r))
		}
		return out
	}
	return nil
}

// callTyped encodes a typed request struct into the *pyjson.Object boundary
// expected by v3fake and untouched callers, then invokes g.call.
func (g *Operations) callTyped(method, path string, body any) (any, error) {
	if body == nil {
		return g.call(method, path, nil)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	v, err := pyjson.Load(b)
	if err != nil {
		return nil, err
	}
	return g.call(method, path, v)
}

// SplitLines follows `str.splitlines()`.
func SplitLines(s string) []string {
	var out []string
	r := []rune(s)
	start := 0
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '\n', '\x0b', '\x0c', '\x1c', '\x1d', '\x1e', '\x85', '\u2028', '\u2029':
			out = append(out, string(r[start:i]))
			start = i + 1
		case '\r':
			out = append(out, string(r[start:i]))
			if i+1 < len(r) && r[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(r) {
		out = append(out, string(r[start:]))
	}
	return out
}

// Options follows `_options`.
func Options(opts []string, reco jsonInt) []string {
	var out []string
	for i, o := range opts {
		l := fmt.Sprintf("  %d. %s", i+1, o)
		if reco.Set && reco.Val == int64(i) {
			l += " (recommended)"
		}
		out = append(out, l)
	}
	return out
}

type reminderItem struct {
	Rule jsonStr `json:"rule"`
	Line jsonStr `json:"line"`
}

func formatReminders(items []reminderItem) []string {
	var out []string
	for _, xo := range items {
		out = append(out, "reminder "+xo.Rule.Val+": "+OneLine(xo.Line.Val, 400))
	}
	return out
}

// Output: the text, the raw response (for --json) and the code.
type Output struct {
	Text string
	Raw  any
	Code int
}

// Output follows `Sortie.rendu`.
func (s Output) Output(jsonOut bool) string {
	if jsonOut && s.Raw != nil {
		return encodeJSONIndent(s.Raw)
	}
	return s.Text
}

// Param: a query parameter (in order).
type Param struct {
	Key string
	Val any
}

// Q follows `_q`: the parameters that are neither None nor False, encoded by
// `urlencode` (quote_plus of `str(v)`).
func Q(params ...Param) string {
	var parts []string
	for _, p := range params {
		if p.Val == nil {
			continue
		}
		if b, ok := p.Val.(bool); ok && !b {
			continue
		}
		val, ok := scalarString(p.Val)
		if !ok {
			val = fmt.Sprint(p.Val)
		}
		parts = append(parts, url.QueryEscape(p.Key)+"="+url.QueryEscape(val))
	}
	if len(parts) == 0 {
		return ""
	}
	return "?" + strings.Join(parts, "&")
}

// HumanTime: the time when the human spoke, HH:MM (today, Paris time) or
// ISO 8601 as is.
func HumanTime(value string) string {
	v := strings.TrimFunc(value, pySpace)
	if (len([]rune(v)) == 4 || len([]rune(v)) == 5) && strings.Contains(v, ":") {
		h, mn, _ := strings.Cut(v, ":")
		if digits(h) && digits(mn) {
			hh, mm := atoi(h), atoi(mn)
			if hh < 24 && mm < 60 {
				j := Now().In(Paris)
				t := time.Date(j.Year(), j.Month(), j.Day(), hh, mm, 0, 0, Paris)
				return t.Format("2006-01-02T15:04:05-07:00")
			}
		}
	}
	return v
}

// CompactSize: a number of tokens at a glance — "870", "430 k", "1 M",
// "1.2 M".
func CompactSize(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	if n < 1_000_000 {
		return fmt.Sprintf("%d k", n/1000)
	}
	d := float64(n) / 1_000_000
	if d >= 10 {
		return fmt.Sprintf("%d M", int64(d+0.5))
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", d), ".0") + " M"
}

// HumanDuration: an age in seconds, read at a glance — "12 min", "1 h 05", "2
// h".
func HumanDuration(s int64) string {
	if s < 3600 {
		return fmt.Sprintf("%d min", s/60)
	}
	h, m := s/3600, (s%3600)/60
	if m == 0 {
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %02d", h, m)
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(unicode.ToLower(r)-'0')
		if r < '0' || r > '9' {
			return 99 // non-ASCII digit: out of bounds, returned as is
		}
	}
	return n
}
