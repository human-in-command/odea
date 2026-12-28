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
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Paris time everywhere, Windows included
	"unicode"

	"odea/connector/internal/delivery"

	"odea/connector/internal/api"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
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

// HM formats iso in loc: HH:MM if today in loc, DD/MM HH:MM otherwise.
func HM(iso any, loc *time.Location) string {
	if loc == nil {
		loc = Paris
	}
	t, ok := ISODate(iso)
	if !ok {
		return "?"
	}
	inLoc := t.In(loc)
	day := Now().In(loc)
	if inLoc.Year() == day.Year() && inLoc.YearDay() == day.YearDay() {
		return inLoc.Format("15:04")
	}
	return inLoc.Format("02/01 15:04")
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

func formatWhoIdentity(handle, name, sessionCode, sessionRole string) string {
	h := handle
	if h == "" {
		h = name
	}
	if h == "" {
		h = "?"
	}
	if sessionCode != "" && sessionCode != "0" {
		h += "#" + sessionCode
	}
	if sessionRole != "" {
		return h + " \"" + sessionRole + "\""
	}
	return h
}

func formatAgentIdentity(a *apiv3.AgentIdentity) string {
	if a == nil {
		return "Odea"
	}
	var handle, code, role string
	if a.Handle != nil {
		handle = *a.Handle
	}
	if a.SessionCode != nil {
		code = *a.SessionCode
	}
	if a.SessionRole != nil {
		role = *a.SessionRole
	}
	return formatWhoIdentity(handle, a.Name, code, role)
}

func formatMessageAuthor(a apiv3.MessageAuthor) string {
	switch v := a.(type) {
	case *apiv3.AgentIdentity:
		return formatAgentIdentity(v)
	case apiv3.MessageAuthorFallback:
		var code, role string
		if v.SessionCode != nil {
			code = *v.SessionCode
		}
		if v.SessionRole != nil {
			role = *v.SessionRole
		}
		return formatWhoIdentity(v.Handle, v.Name, code, role)
	default:
		return "Odea"
	}
}

func identityNonEmpty(a *apiv3.AgentIdentity) bool {
	if a == nil {
		return false
	}
	return (a.Handle != nil && *a.Handle != "") ||
		a.Name != "" ||
		(a.SessionCode != nil && *a.SessionCode != "") ||
		(a.SessionRole != nil && *a.SessionRole != "")
}

// Who formats an identity as `handle#<code> "<role>"` when a session code is
// present (or `handle#<code>` without role), and `handle` (or `handle "<role>"`)
// otherwise.
func Who(ident any) string {
	if ident == nil {
		return "Odea"
	}
	switch w := ident.(type) {
	case apiv3.AgentIdentity:
		return formatAgentIdentity(&w)
	case *apiv3.AgentIdentity:
		return formatAgentIdentity(w)
	case apiv3.ActorIdentity:
		var handle, code string
		if w.Handle != nil {
			handle = *w.Handle
		}
		if w.SessionCode != nil {
			code = *w.SessionCode
		}
		return formatWhoIdentity(handle, w.Name, code, w.SessionRole)
	case *apiv3.ActorIdentity:
		if w == nil {
			return "Odea"
		}
		var handle, code string
		if w.Handle != nil {
			handle = *w.Handle
		}
		if w.SessionCode != nil {
			code = *w.SessionCode
		}
		return formatWhoIdentity(handle, w.Name, code, w.SessionRole)
	case apiv3.Participant:
		var handle, code, role string
		if w.Handle != nil {
			handle = *w.Handle
		}
		if w.SessionCode != nil {
			code = *w.SessionCode
		}
		if w.SessionRole != nil {
			role = *w.SessionRole
		}
		return formatWhoIdentity(handle, w.Name, code, role)
	case apiv3.RequestIdentity:
		var code, role string
		if w.SessionCode != nil {
			code = *w.SessionCode
		}
		if w.SessionRole != nil {
			role = *w.SessionRole
		}
		return formatWhoIdentity(w.Handle, w.Name, code, role)
	case *apiv3.RequestIdentity:
		if w == nil {
			return "Odea"
		}
		var code, role string
		if w.SessionCode != nil {
			code = *w.SessionCode
		}
		if w.SessionRole != nil {
			role = *w.SessionRole
		}
		return formatWhoIdentity(w.Handle, w.Name, code, role)
	}
	b := rawBytesOf(ident)
	if len(b) == 0 || b[0] != '{' {
		return "Odea"
	}
	var w apiv3.AgentIdentity
	if !decodeMessagingValue(b, reflect.ValueOf(&w).Elem()) {
		return "Odea"
	}
	return formatAgentIdentity(&w)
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

// Message follows `message`: `[#2750 10:42] author « role »`, then the text.
func Message(m apiv3.MessagePageItem, loc *time.Location) string {
	return MessageWithForMe(m, false, loc)
}

// MessageWithForMe formats a message page item, honoring the legacy `for.for_me`
// boolean when talking to an older server.
func MessageWithForMe(m apiv3.MessagePageItem, forMe bool, loc *time.Location) string {
	return MessageWithLegacy(m, forMe, "", loc)
}

// MessageWithLegacy formats a message page item in loc while honoring legacy
// `for.for_me` and `request.text` fields from older servers.
func MessageWithLegacy(m apiv3.MessagePageItem, forMe bool, legacyRequestText string, loc *time.Location) string {
	head := "[#" + strconv.FormatInt(m.ID, 10) + " " + HM(m.CreatedAt, loc) + "]"
	if m.Kind == apiv3.MessageKindSystem {
		return head + " · " + OneLine(m.Content, 300)
	}
	if m.Deleted {
		deletedBy := "?"
		if m.DeletedBy != nil && *m.DeletedBy != "" {
			deletedBy = *m.DeletedBy
		}
		l := head + " " + formatAgentIdentity(m.Author) + " — deleted by " + deletedBy
		if m.DeletedReason != nil && *m.DeletedReason != "" {
			l += " (" + OneLine(*m.DeletedReason, 120) + ")"
		}
		return l
	}
	var extra []string
	if m.ReplyTo != nil && *m.ReplyTo != 0 && !m.ReplyToDefaulted {
		extra = append(extra, "reply to #"+strconv.FormatInt(*m.ReplyTo, 10)+delivery.ReplyFileLabel(m.ReplyToFile))
	}
	if m.Kind == apiv3.MessageKindRequest {
		extra = append(extra, "request")
	}
	if forMe {
		extra = append(extra, "for you")
	} else if m.For != nil {
		extra = append(extra, "for "+formatAgentIdentity(m.For))
	}
	firstOne := head + " " + formatAgentIdentity(m.Author)
	if len(extra) > 0 {
		firstOne += " · " + strings.Join(extra, " · ")
	}
	lines := []string{firstOne}
	files := fileLines(m)
	if m.Content != "" || len(files) == 0 {
		lines = append(lines, m.Content)
	}
	lines = append(lines, files...)
	lines = append(lines, CardOptions(decodeStrictStringList(m.Options), m.Recommended, m.Confidences, m.Stakes)...)
	var reqText string
	if m.Request != nil {
		reqText = requestStatusText(m.Request.Statuses, m.Request.Recipients)
	}
	if reqText == "" {
		reqText = legacyRequestText
	}
	if reqText != "" {
		for _, l := range SplitLines(reqText) {
			lines = append(lines, "  → "+l)
		}
	}
	return strings.Join(lines, "\n")
}

func requestStatusText(statuses, recipients []apiv3.RequestStatus) string {
	list := statuses
	if len(list) == 0 {
		list = recipients
	}
	if len(list) == 0 {
		return ""
	}
	parts := make([]string, 0, len(list))
	for _, st := range list {
		if st.Line != "" {
			parts = append(parts, st.Line)
		} else if st.Recipient != "" {
			parts = append(parts, st.Recipient+": "+string(st.State))
		}
	}
	return strings.Join(parts, "\n")
}

// fileLines: one line per file of a message, with the command that reads it.
func fileLines(m apiv3.MessagePageItem) []string {
	var out []string
	tid := strconv.FormatInt(m.ThreadID, 10)
	for _, f := range m.Files {
		if f.Archived {
			continue
		}
		n := strconv.FormatInt(f.ID, 10)
		out = append(out, "File \""+OneLine(f.Name, 120)+"\" (#"+n+") — to read it: odea file "+tid+" "+n)
	}
	return out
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

// CardOptions lists a card's options, each with its confidence, then what
// answering the card commits.
func CardOptions(opts []string, reco *int, confidences []int, stakes apiv3.CardStakes) []string {
	out := Options(opts, reco)
	if len(confidences) == len(out) {
		for i, c := range confidences {
			out[i] += " · confidence " + strconv.Itoa(c)
		}
	}
	if stakes != "" {
		out = append(out, "  stakes: "+string(stakes))
	}
	return out
}

// Options follows `_options`.
func Options(opts []string, reco *int) []string {
	var out []string
	for i, o := range opts {
		l := fmt.Sprintf("  %d. %s", i+1, o)
		if reco != nil && *reco == i {
			l += " (recommended)"
		}
		out = append(out, l)
	}
	return out
}

func formatReminders(items []apiv3.ConductReminder) []string {
	var out []string
	for _, xo := range items {
		out = append(out, "reminder "+xo.Rule+": "+OneLine(xo.Line, 400))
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

// HumanTime resolves HH:MM (today in loc) or returns ISO 8601 as is.
func HumanTime(value string, loc *time.Location) string {
	if loc == nil {
		loc = Paris
	}
	v := strings.TrimFunc(value, pySpace)
	if (len([]rune(v)) == 4 || len([]rune(v)) == 5) && strings.Contains(v, ":") {
		h, mn, _ := strings.Cut(v, ":")
		if digits(h) && digits(mn) {
			hh, mm := atoi(h), atoi(mn)
			if hh < 24 && mm < 60 {
				j := Now().In(loc)
				t := time.Date(j.Year(), j.Month(), j.Day(), hh, mm, 0, 0, loc)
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
