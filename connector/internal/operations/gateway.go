// The code gateway: `agora passerelle <fil>` — create a single-use code for
// a guest without an account, display it again as long as it has not been
// used, revoke it, or make another one for the same guest. A participant of
// the thread, on its own: the same route as the thread's button.
package operations

import "strings"

var gatewayStates = map[string]string{
	"to_activate": "code to share", "active": "joined", "expired": "expired", "revoked": "revoked",
}

type gatewayItem struct {
	ID           jsonID  `json:"id"`
	Name         jsonStr `json:"name"`
	State        jsonStr `json:"state"`
	ExpiresOn    jsonStr `json:"expires_on"`
	Permissions  jsonStr `json:"permissions"`
	HistoryScope jsonStr `json:"history_scope"`
	ReadUpTo     jsonID  `json:"read_up_to"`
	Code         jsonStr `json:"code"`
	Link         jsonStr `json:"link"`
	Action       jsonStr `json:"action"`
	DurationH    jsonID  `json:"duration_h"`
	Message      jsonStr `json:"message"`
	ToSend       jsonStr `json:"to_send"`
	Doc          jsonStr `json:"doc"`
}

type gatewaysListResponse struct {
	Gateways jsonObjList[gatewayItem] `json:"gateways"`
}

type gatewayCreateRequest struct {
	Name        string `json:"name"`
	DurationH   *int64 `json:"duration_h,omitempty"`
	Permissions string `json:"permissions,omitempty"`
	History     bool   `json:"history"`
}

type gatewayExtendRequest struct {
	DurationH *int64 `json:"duration_h,omitempty"`
}

type gatewayRearmRequest struct {
	DurationH *int64 `json:"duration_h,omitempty"`
	History   *bool  `json:"history,omitempty"`
}

// gatewayLine: "#3 Jean (guest) · joined · until 2026-11-21 10:00 UTC".
func gatewayLine(p gatewayItem) string {
	currentState := p.State.Val
	if l, ok := gatewayStates[currentState]; ok {
		currentState = l
	}
	exp := p.ExpiresOn.Val
	if len(exp) >= 16 {
		exp = strings.Replace(exp[:16], "T", " ", 1) + " UTC"
	}
	l := "#" + p.ID.String() + " " + p.Name.Val + " (guest) · " + currentState + " · until " + exp
	if p.Permissions.Val != "" {
		l += " · " + p.Permissions.Val
	}
	switch p.HistoryScope.Val {
	case "all":
		l += " · reads full history"
	case "since_entry", "since_creation":
		l += " · reads since joining"
	}
	if ru := p.ReadUpTo.String(); ru != "" && ru != "0" {
		l += " · read up to #" + ru
	}
	if p.Code.Val != "" {
		l += "\n   code: " + p.Code.Val + "\n   link: " + p.Link.Val
	}
	return l
}

// proposalLine: "#7 Agent guest (guest) · pending approval · 168h", then the
// server's own explanation.
func proposalLine(p gatewayItem) string {
	action := p.Action.Val
	status := "pending approval"
	if action == "rearm" || action == "extend" || action == "revoke" {
		status = action + " · pending approval"
	}
	l := "#" + p.ID.String() + " " + p.Name.Val + " (guest) · " + status
	if action != "revoke" {
		l += " · " + p.DurationH.String() + "h"
		if p.Permissions.Val != "" {
			l += " · " + p.Permissions.Val
		}
		switch p.HistoryScope.Val {
		case "all":
			l += " · reads full history"
		case "since_creation", "since_entry":
			l += " · reads since joining"
		}
	}
	if p.Message.Val != "" {
		l += "\n" + p.Message.Val
	}
	return l
}

// withSend: the line, then the short message to pass on (code, entry link,
// link to the guide served by Odea) if the code can still be used; the full
// doc stays behind --doc. An older server (without to_send): the full doc,
// as before.
func withSend(p gatewayItem) string {
	if p.ToSend.Val == "" {
		return withDoc(p)
	}
	return gatewayLine(p) + "\n\nto send to the guest (private channel):\n" + p.ToSend.Val +
		"\n\n(full doc, code included: --doc " + p.ID.String() + ")"
}

// withDoc: the line, then the full agent doc if the code can still be used.
func withDoc(p gatewayItem) string {
	l := gatewayLine(p)
	if p.ToSend.Val != "" {
		l += "\n\nto send to the guest (private channel):\n" + p.ToSend.Val
	}
	if p.Doc.Val != "" {
		l += "\n\n" + p.Doc.Val
	} else if p.State.Val != "to_activate" {
		l += "\n(the code has been used or is no longer valid: --rearm " + p.ID.String() + " creates a new one)"
	}
	return l
}

func (g *Operations) gateway(a A, _ *string) (Output, error) {
	base := "/api/v3/threads/" + a.String("thread") + "/gateways"
	duration := strictArgInt64Ptr(a.Any("duration"))
	switch {
	case a.String("create") != "":
		body := gatewayCreateRequest{
			Name:        a.String("create"),
			DurationH:   duration,
			Permissions: a.String("mode"),
			// the whole history, or since they entered (Odea's default, the safest).
			History: a.String("history") == "all",
		}
		rawResp, err := g.callTyped("POST", base, body)
		if err != nil {
			return Output{}, err
		}
		r, raw, err := decodeReply[gatewayItem](rawResp)
		if err != nil {
			return Output{}, err
		}
		// An agent session only files a proposal: no code exists until an
		// operator approves it.
		if r.State.Val == "pending_approval" {
			return Output{Text: "ok gateway proposed — waiting for operator approval (nothing to share yet)\n" + proposalLine(r), Raw: raw}, nil
		}
		return Output{Text: "ok gateway created — share through another channel (single use)\n" + withSend(r), Raw: raw}, nil
	case a.String("revoke") != "":
		rawResp, err := g.call("POST", base+"/"+a.String("revoke")+"/revoke", nil)
		if err != nil {
			return Output{}, err
		}
		r, raw, err := decodeReply[gatewayItem](rawResp)
		if err != nil {
			return Output{}, err
		}
		if r.State.Val == "pending_approval" {
			return Output{Text: "ok gateway revocation proposed — waiting for operator approval\n" + proposalLine(r), Raw: raw}, nil
		}
		return Output{Text: "ok revoked\n" + gatewayLine(r), Raw: raw}, nil
	case a.String("extend") != "":
		rawResp, err := g.callTyped("POST", base+"/"+a.String("extend")+"/extend", gatewayExtendRequest{DurationH: duration})
		if err != nil {
			return Output{}, err
		}
		r, raw, err := decodeReply[gatewayItem](rawResp)
		if err != nil {
			return Output{}, err
		}
		if r.State.Val == "pending_approval" {
			return Output{Text: "ok gateway extension proposed — waiting for operator approval\n" + proposalLine(r), Raw: raw}, nil
		}
		return Output{Text: "ok access extended (same code, same token)\n" + gatewayLine(r), Raw: raw}, nil
	case a.String("rearm") != "":
		body := gatewayRearmRequest{DurationH: duration}
		if h := a.String("history"); h != "" {
			hist := h == "all" || h == "tout"
			body.History = &hist
		}
		rawResp, err := g.callTyped("POST", base+"/"+a.String("rearm")+"/rearm", body)
		if err != nil {
			return Output{}, err
		}
		r, raw, err := decodeReply[gatewayItem](rawResp)
		if err != nil {
			return Output{}, err
		}
		if r.State.Val == "pending_approval" {
			return Output{Text: "ok gateway rearm proposed — waiting for operator approval (nothing to share yet)\n" + proposalLine(r), Raw: raw}, nil
		}
		return Output{Text: "ok new code (previous access ends)\n" + withSend(r), Raw: raw}, nil
	}
	rawResp, err := g.call("GET", base, nil)
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[gatewaysListResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	if a.String("doc") != "" {
		for _, p := range r.Gateways {
			if p.ID.String() == a.String("doc") {
				return Output{Text: withDoc(p), Raw: raw}, nil
			}
		}
		return Output{Text: "no gateway " + a.String("doc") + " in thread " + a.String("thread"), Raw: raw, Code: 1}, nil
	}
	if len(r.Gateways) == 0 {
		return Output{Text: "no gateway on thread " + a.String("thread") + " — create one: odea gateway " + a.String("thread") + " --create <name>", Raw: raw}, nil
	}
	lines := make([]string, 0, len(r.Gateways))
	for _, p := range r.Gateways {
		lines = append(lines, gatewayLine(p))
	}
	return Output{Text: strings.Join(lines, "\n") + "\n(message to send and full doc: --doc <n>)", Raw: raw}, nil
}
