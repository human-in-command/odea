// The code gateway: `agora passerelle <fil>` — create a single-use code for
// a guest without an account, display it again as long as it has not been
// used, revoke it, or make another one for the same guest. A participant of
// the thread, on its own: the same route as the thread's button.
package operations

import (
	"encoding/json"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

var gatewayStates = map[string]string{
	"to_activate": "code to share", "active": "joined", "expired": "expired", "revoked": "revoked",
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

func isGatewayProposalRaw(raw json.RawMessage) bool {
	return decodeFieldFromRaw[string](raw, "state") == string(apiv3.GatewayProposalWirePending) ||
		decodeFieldFromRaw[string](raw, "action") != ""
}

// gatewayLine: "#3 Jean (guest) · joined · until 2026-11-21 10:00 UTC".
func gatewayLine(p apiv3.GatewayResponse) string {
	currentState := string(p.State)
	if l, ok := gatewayStates[currentState]; ok {
		currentState = l
	}
	exp := p.ExpiresOn
	if len(exp) >= 16 {
		exp = strings.Replace(exp[:16], "T", " ", 1) + " UTC"
	}
	l := "#" + strconv.FormatInt(p.ID, 10) + " " + p.Name + " (guest) · " + currentState + " · until " + exp
	if p.Permissions != "" {
		l += " · " + string(p.Permissions)
	}
	switch p.HistoryScope {
	case apiv3.GatewayHistoryScopeAll:
		l += " · reads full history"
	case "since_entry", apiv3.GatewayHistoryScopeSinceCreation:
		l += " · reads since joining"
	}
	if p.ReadUpTo != nil && *p.ReadUpTo != 0 {
		l += " · read up to #" + strconv.FormatInt(*p.ReadUpTo, 10)
	}
	if code := derefStr(p.Code.Ptr()); code != "" {
		l += "\n   code: " + code + "\n   link: " + derefStr(p.Link.Ptr())
	}
	return l
}

// proposalLine: "#7 Agent guest (guest) · pending approval · 168h", then the
// server's own explanation.
func proposalLine(p apiv3.GatewayProposalResponse) string {
	action := string(p.Action)
	status := "pending approval"
	if action == "rearm" || action == "extend" || action == "revoke" {
		status = action + " · pending approval"
	}
	l := "#" + strconv.FormatInt(p.ID, 10) + " " + p.Name + " (guest) · " + status
	if action != "revoke" {
		l += " · " + strconv.Itoa(p.DurationH) + "h"
		if p.Permissions != "" {
			l += " · " + string(p.Permissions)
		}
		switch p.HistoryScope {
		case apiv3.GatewayHistoryScopeAll:
			l += " · reads full history"
		case apiv3.GatewayHistoryScopeSinceCreation, "since_entry":
			l += " · reads since joining"
		}
	}
	if p.Message != "" {
		l += "\n" + p.Message
	}
	return l
}

// withSend: the line, then the short message to pass on (code, entry link,
// link to the guide served by Odea) if the code can still be used; the full
// doc stays behind --doc. An older server (without to_send): the full doc,
// as before.
func withSend(p apiv3.GatewayResponse) string {
	toSend := derefStr(p.ToSend.Ptr())
	if toSend == "" {
		return withDoc(p)
	}
	return gatewayLine(p) + "\n\nto send to the guest (private channel):\n" + toSend +
		"\n\n(full doc, code included: --doc " + strconv.FormatInt(p.ID, 10) + ")"
}

// withDoc: the line, then the full agent doc if the code can still be used.
func withDoc(p apiv3.GatewayResponse) string {
	l := gatewayLine(p)
	if toSend := derefStr(p.ToSend.Ptr()); toSend != "" {
		l += "\n\nto send to the guest (private channel):\n" + toSend
	}
	if doc := derefStr(p.Doc.Ptr()); doc != "" {
		l += "\n\n" + doc
	} else if p.State != apiv3.GatewayStateToActivate {
		l += "\n(the code has been used or is no longer valid: --rearm " + strconv.FormatInt(p.ID, 10) + " creates a new one)"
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
		raw := rawOrEmpty(rawResp)
		if isGatewayProposalRaw(rawBytesOf(rawResp)) {
			var p apiv3.GatewayProposalResponse
			if err := decodeContentValue(rawBytesOf(rawResp), &p); err != nil {
				return Output{}, err
			}
			return Output{Text: "ok gateway proposed — waiting for operator approval (nothing to share yet)\n" + proposalLine(p), Raw: raw}, nil
		}
		var r apiv3.GatewayResponse
		if err := decodeContentValue(rawBytesOf(rawResp), &r); err != nil {
			return Output{}, err
		}
		return Output{Text: "ok gateway created — share through another channel (single use)\n" + withSend(r), Raw: raw}, nil
	case a.String("revoke") != "":
		rawResp, err := g.call("POST", base+"/"+a.String("revoke")+"/revoke", nil)
		if err != nil {
			return Output{}, err
		}
		raw := rawOrEmpty(rawResp)
		if isGatewayProposalRaw(rawBytesOf(rawResp)) {
			var p apiv3.GatewayProposalResponse
			if err := decodeContentValue(rawBytesOf(rawResp), &p); err != nil {
				return Output{}, err
			}
			return Output{Text: "ok gateway revocation proposed — waiting for operator approval\n" + proposalLine(p), Raw: raw}, nil
		}
		var r apiv3.GatewayResponse
		if err := decodeContentValue(rawBytesOf(rawResp), &r); err != nil {
			return Output{}, err
		}
		return Output{Text: "ok revoked\n" + gatewayLine(r), Raw: raw}, nil
	case a.String("extend") != "":
		rawResp, err := g.callTyped("POST", base+"/"+a.String("extend")+"/extend", gatewayExtendRequest{DurationH: duration})
		if err != nil {
			return Output{}, err
		}
		raw := rawOrEmpty(rawResp)
		if isGatewayProposalRaw(rawBytesOf(rawResp)) {
			var p apiv3.GatewayProposalResponse
			if err := decodeContentValue(rawBytesOf(rawResp), &p); err != nil {
				return Output{}, err
			}
			return Output{Text: "ok gateway extension proposed — waiting for operator approval\n" + proposalLine(p), Raw: raw}, nil
		}
		var r apiv3.GatewayResponse
		if err := decodeContentValue(rawBytesOf(rawResp), &r); err != nil {
			return Output{}, err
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
		raw := rawOrEmpty(rawResp)
		if isGatewayProposalRaw(rawBytesOf(rawResp)) {
			var p apiv3.GatewayProposalResponse
			if err := decodeContentValue(rawBytesOf(rawResp), &p); err != nil {
				return Output{}, err
			}
			return Output{Text: "ok gateway rearm proposed — waiting for operator approval (nothing to share yet)\n" + proposalLine(p), Raw: raw}, nil
		}
		var r apiv3.GatewayResponse
		if err := decodeContentValue(rawBytesOf(rawResp), &r); err != nil {
			return Output{}, err
		}
		return Output{Text: "ok new code (previous access ends)\n" + withSend(r), Raw: raw}, nil
	}
	rawResp, err := g.call("GET", base, nil)
	if err != nil {
		return Output{}, err
	}
	var r apiv3.GatewayListResponse
	if err := decodeContentValue(rawBytesOf(rawResp), &r); err != nil {
		return Output{}, err
	}
	raw := rawOrEmpty(rawResp)
	if a.String("doc") != "" {
		for _, p := range r.Gateways {
			if strconv.FormatInt(p.ID, 10) == a.String("doc") {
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
