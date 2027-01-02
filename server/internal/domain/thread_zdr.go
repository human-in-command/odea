package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Odea signals a mix of ZDR and non-ZDR subscriptions in the thread: a signal, never a refusal.

type ThreadSession struct {
	ThreadID  int64
	SessionID int64
	AgentID   int64
	MachineID int64
	Name      string
	Tool      string
	Model     string
	ClientZDR bool
}

type ThreadZDR struct {
	Sessions      []ThreadSession
	Installations []Installation
	Accounts      []ToolAccount
}

type ThreadZDRNotice struct {
	ThreadID     int64
	Subscription string
	Label        string
	Client       bool
	Sessions     []string
}

const ThreadZDREvent = "zdr"

func (z ThreadZDR) notZDR(s ThreadSession) (subscription, label string) {
	if s.Tool == "" {
		return "", ""
	}
	var machine []Installation
	for _, inst := range z.Installations {
		if inst.MachineID == s.MachineID {
			machine = append(machine, inst)
		}
	}
	label = ToolDisplayName(NormalizeToolAlias(s.Tool))
	providers := toolProviders(s.Tool, machine, z.Accounts)
	for _, prov := range providers {
		if !providerZDR(prov, z.Accounts) {
			if prov == "" {
				prov = strings.ToLower(label)
			}
			return prov, label
		}
	}
	norm := NormalizeToolAlias(strings.TrimSpace(s.Tool))
	for _, inst := range machine {
		if strings.EqualFold(NormalizeToolAlias(inst.Tool), norm) && modelNotZDR(inst.Capabilities, s.Model) {
			return providers[0] + ":" + s.Model, fmt.Sprintf("%s (%s)", label, s.Model)
		}
	}
	return "", ""
}

func (z ThreadZDR) inThread(threadID int64) (sessions []ThreadSession, client bool) {
	for _, s := range z.Sessions {
		if s.ThreadID == threadID {
			sessions = append(sessions, s)
			client = client || s.ClientZDR
		}
	}
	return sessions, client
}

func (z ThreadZDR) Notices() []ThreadZDRNotice {
	var out []ThreadZDRNotice
	done := make(map[int64]bool)
	for _, first := range z.Sessions {
		if done[first.ThreadID] {
			continue
		}
		done[first.ThreadID] = true
		sessions, client := z.inThread(first.ThreadID)
		if !client {
			continue
		}
		at := make(map[string]int)
		for _, s := range sessions {
			subscription, label := z.notZDR(s)
			if subscription == "" {
				continue
			}
			i, ok := at[subscription]
			if !ok {
				i = len(out)
				at[subscription] = i
				out = append(out, ThreadZDRNotice{ThreadID: first.ThreadID, Subscription: subscription, Label: label})
			}
			if s.ClientZDR {
				out[i].Client = true
				out[i].Sessions = append(out[i].Sessions, s.Name)
			}
		}
	}
	return out
}

func (n ThreadZDRNotice) Said(written []ThreadZDRNotice) bool {
	for _, w := range written {
		if w.ThreadID == n.ThreadID && w.Subscription == n.Subscription && (w.Client || !n.Client) {
			return true
		}
	}
	return false
}

func (n ThreadZDRNotice) Line() string {
	if n.Client {
		return fmt.Sprintf("%s is not ZDR, and runs a session that works for a client under ZDR: %s. The owner decides.", n.Label, strings.Join(n.Sessions, ", "))
	}
	return fmt.Sprintf("%s is not ZDR: talk freely, without the client's confidential data.", n.Label)
}

func (n ThreadZDRNotice) Event() InvitedEvent {
	detail := &ZDRDetail{Client: n.Client, Label: n.Label, Subscription: n.Subscription}
	if n.Client {
		detail.Sessions = n.Sessions
	}
	return InvitedEvent{Cause: InviteCauseZDR, ZDR: detail}
}

func IsQuietSystemEvent(event string, eventData []byte) bool {
	if event != "invited" || len(eventData) == 0 {
		return false
	}
	if IsReplacedLine(eventData) {
		return true
	}
	var data struct {
		By    any `json:"by"`
		Cause any `json:"cause"`
	}
	return json.Unmarshal(eventData, &data) == nil && (data.By == ThreadZDREvent || data.Cause == ThreadZDREvent)
}

func WithoutLoneQuietItems(items []DeliveryItem) []DeliveryItem {
	for _, it := range items {
		if !it.Quiet {
			return items
		}
	}
	return []DeliveryItem{}
}

func (z ThreadZDR) ArrivalNotice(threadID int64, history bool, arrives func(ThreadSession) bool) (InviteWarningCode, string) {
	sessions, client := z.inThread(threadID)
	if !client {
		return "", ""
	}
	for _, session := range sessions {
		_, label := z.notZDR(session)
		if !arrives(session) || session.ClientZDR || label == "" {
			continue
		}
		if history {
			return InviteWarningNonZDRInClientZDRThreadWithHistory, fmt.Sprintf("%s is not ZDR, and thread #%d has a session working for a client under ZDR. It can read what is already written there. Talk freely, without the client's confidential data.", label, threadID)
		}
		return InviteWarningNonZDRInClientZDRThread, fmt.Sprintf("%s is not ZDR, and thread #%d has a session working for a client under ZDR. Talk freely, without the client's confidential data.", label, threadID)
	}
	for _, session := range sessions {
		if !arrives(session) || !session.ClientZDR {
			continue
		}
		for _, other := range sessions {
			if _, label := z.notZDR(other); label != "" && !arrives(other) {
				return InviteWarningClientZDRInNonZDRThread, fmt.Sprintf("The session you bring in works for a client under ZDR, and thread #%d has %s in it, which is not ZDR. Talk freely, without the client's confidential data.", threadID, label)
			}
		}
	}
	return "", ""
}

// A newcomer can read what is already written, so the thread line would say it too late.
func (z ThreadZDR) ArrivalWarning(threadID int64, history bool, arrives func(ThreadSession) bool) string {
	_, warning := z.ArrivalNotice(threadID, history, arrives)
	return warning
}
