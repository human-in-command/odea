// The served welcome is measured against the tool's cap (contract.WelcomeCap): beyond it, the short welcome sheet, then a line.
// What is served is pushed to Odea (PUT /api/v3/connector/sessions/{id}/welcome) to be read back byte for byte.
package delivery

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const (
	// Bounds the push of the served welcome; the hook shim never waits for it.
	servedPushTimeout = 10 * time.Second
	maxServedText     = 64000
)

func (a *Welcome) send(method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error) {
	if a.Call == nil {
		return nil, nil
	}
	return a.Call(method, path, body, timeout, session)
}

func decodeSessionWelcomeText(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var resp apiv3.SessionWelcomeResponse
	if json.Unmarshal(raw, &resp) == nil {
		return strings.TrimRight(resp.Text, "\n")
	}
	var probe struct {
		Text json.RawMessage `json:"text"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return ""
	}
	return strings.TrimRight(jsonPyStrOr(probe.Text, ""), "\n")
}

func (a *Welcome) readSheet(sid int64, short bool) (string, error) {
	raw, err := a.send("GET", welcomeSheetPath(sid, short), nil, 10*time.Second, sid)
	if err != nil {
		return "", err
	}
	return decodeSessionWelcomeText(raw), nil
}

func (a *Welcome) ReadWelcomeSheet(sid int64, short bool) (string, error) {
	return a.readSheet(sid, short)
}

func sheetText(sid int64, text string, err error) string {
	var rf *api.Refusal
	switch {
	case err == nil:
		return text
	case errors.As(err, &rf):
		return fmt.Sprintf("Odea — session %d declared, but welcome sheet refused (%s).", sid, RefusalText(rf))
	}
	return fmt.Sprintf("Odea — session %d declared, but welcome sheet unreachable (%s).", sid, err)
}

func (a *Welcome) ceiling(tool string) (int, int) {
	if p, ok := a.tool(tool).(contract.WelcomeCap); ok {
		return p.WelcomeCap()
	}
	return 0, 0
}

func (a *Welcome) label(tool string) string {
	if o := a.tool(tool); o != nil {
		return o.Label()
	}
	return tool
}

func excess(car, oct, pc, po int) string {
	switch {
	case pc > 0 && car > pc:
		return fmt.Sprintf("%d chars > cap %d", car, pc)
	case po > 0 && oct > po:
		return fmt.Sprintf("%d bytes > cap %d bytes", oct, po)
	}
	return ""
}

func joinWelcome(before []string, sheet string, after []string) string {
	var l []string
	for _, x := range append(append(append([]string{}, before...), sheet), after...) {
		if x != "" {
			l = append(l, x)
		}
	}
	return strings.Join(l, "\n")
}

func (a *Welcome) BoundWelcome(tool, source string, sid int64, identity string, before []string, sheet string, after []string) (string, bool) {
	text := joinWelcome(before, sheet, after)
	pc, po := a.ceiling(tool)
	car, oct := contract.MeasureWelcome(text)
	e := excess(car, oct, pc, po)
	if e == "" {
		return text, false
	}
	name, what := a.label(tool), "welcome"
	if source == "startup" {
		what = "full sheet"
		if short, err := a.readSheet(sid, true); err == nil && short != "" {
			a.journal(fmt.Sprintf("full sheet %s from %s: short sheet served (session %d)", e, name, sid))
			text = joinWelcome(before, short, after)
			car, oct = contract.MeasureWelcome(text)
			if e = excess(car, oct, pc, po); e == "" {
				return text, true
			}
			what = "short sheet"
		} else if err != nil {
			a.journal(fmt.Sprintf("session %d: short sheet unreachable (%v)", sid, err))
		}
	}
	a.journal(fmt.Sprintf("%s %s from %s: one-line fallback served (session %d)", what, e, name, sid))
	// the server's identity line leaves with the welcome sheet; the
	// connector's replaces it.
	if identity != "" && (len(before) == 0 || before[0] != identity) {
		before = append([]string{identity}, before...)
	}
	line := fmt.Sprintf("Odea — welcome sheet too long for %s (%d chars): run `odea welcome` to read it", name, car)
	return joinWelcome(before, line, after), true
}

// pushServed: the served welcome goes to Odea in a goroutine bounded to
// servedPushTimeout — the hook shim does not wait for it. A failure is
// written to the log, never in the session. Nothing without PushServed
// (trials) or session.
func (a *Welcome) pushServed(tool, source string, sid int64, text string, short bool) {
	if !a.PushServed || sid <= 0 {
		return
	}
	car, oct := contract.MeasureWelcome(text)
	pc, po := a.ceiling(tool)
	if utf8.RuneCountInString(text) > maxServedText {
		text = string([]rune(text)[:maxServedText])
	}
	if source == "" {
		source = "startup"
	}
	body := apiv3.ServedWelcomeRequest{
		Tool:          tool,
		Source:        source,
		Body:          text,
		Characters:    car,
		Bytes:         oct,
		MaxCharacters: pc,
		MaxBytes:      po,
		Short:         short,
	}
	go func() {
		if _, err := a.Call("PUT", fmt.Sprintf("/api/v3/connector/sessions/%d/welcome", sid), body, servedPushTimeout, 0); err != nil {
			a.journal(fmt.Sprintf("session %d: served welcome not pushed to Odea (%v)", sid, err))
		}
	}()
}
