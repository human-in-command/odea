package domain

import (
	"encoding/json"
	"strings"

	"odea/server/internal/domain/eventlegacy"
)

type rawGatewayFields struct {
	Actor       flexActor      `json:"actor"`
	AltBy       string         `json:"par"`
	AltByWho    string         `json:"par_qui"`
	AltDeadline string         `json:"echeance"`
	AltExpireLe string         `json:"expire_le"`
	AltGW       int64          `json:"passerelle"`
	AltIn       string         `json:"dans"`
	AltNever    *bool          `json:"jamais_entre"`
	AltStep     string         `json:"etape"`
	AltWho      string         `json:"qui"`
	By          string         `json:"by"`
	ByWho       string         `json:"by_who"`
	Deadline    string         `json:"deadline"`
	Gateway     flexGatewayRef `json:"gateway"`
	GatewayID   int64          `json:"gateway_id"`
	Guest       string         `json:"guest"`
	History     flexHistory    `json:"historique"`
	In          string         `json:"in"`
	Name        string         `json:"name"`
	NeverJoined *bool          `json:"never_joined"`
	NeverEnt    *bool          `json:"never_entered"`
	Stage       string         `json:"stage"`
	Step        string         `json:"step"`
	Who         string         `json:"who"`
}

func normalizeGatewayStep(raw string, isJoined bool) GatewayStep {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "code":
		return GatewayStepCode
	case "entry", "joined", "entree":
		return GatewayStepEntry
	case "revoked", "revoque":
		return GatewayStepRevoked
	case "extended", "prolonge":
		return GatewayStepExtended
	case "soon", "bientot":
		return GatewayStepSoon
	case "expired", "expiree":
		return GatewayStepExpired
	default:
		if isJoined {
			return GatewayStepEntry
		}
		return ""
	}
}

func decodeGatewayDetail(r rawGatewayFields, content string, isJoined bool) (actor EventActor, guest string, detail *GatewayEventDetail) {
	guest = firstNonEmpty(r.AltWho, r.Who, r.Guest, r.Name)
	actor = resolveActor(r.Actor, r.By, r.AltBy, r.AltByWho, r.ByWho)
	if actor.Kind == "" {
		actor.Kind = EventActorGateway
	}
	if r.Gateway.Detail != nil {
		d := *r.Gateway.Detail
		if d.Step == "" && isJoined {
			d.Step = GatewayStepEntry
		}
		return actor, guest, &d
	}
	step := normalizeGatewayStep(firstNonEmpty(r.AltStep, r.Step, r.Stage), isJoined)
	in := firstNonEmpty(r.AltIn, r.In)
	if step == GatewayStepSoon && in == "" {
		if span, ok := eventlegacy.ParseGatewaySoonSpan(content); ok {
			in = span
		}
	}
	never := r.AltNever
	if never == nil {
		never = r.NeverJoined
	}
	if never == nil {
		never = r.NeverEnt
	}
	gwID := r.AltGW
	if gwID == 0 {
		gwID = r.Gateway.ID
	}
	if gwID == 0 {
		gwID = r.GatewayID
	}
	detail = &GatewayEventDetail{
		Deadline:    firstNonEmpty(r.AltDeadline, r.AltExpireLe, r.Deadline),
		GatewayID:   gwID,
		History:     r.History.Text,
		In:          in,
		NeverJoined: never,
		Step:        step,
	}
	return actor, guest, detail
}

type rawInvitedPayload struct {
	rawGatewayFields
	AccountSwitch bool                   `json:"account_switch"`
	ActionID      int64                  `json:"action_id"`
	AltCause      string                 `json:"cause"`
	AltContext    *int                   `json:"contexte"`
	AltCreditWhy  string                 `json:"motif_credit"`
	AltPending    string                 `json:"attente"`
	AltPred       string                 `json:"ancienne"`
	AltReason     string                 `json:"raison"`
	AltResetParis string                 `json:"remise_paris"`
	AltSucc       string                 `json:"releve"`
	AltTargetTool string                 `json:"outil_cible"`
	AltThreshold  *int                   `json:"seuil"`
	AltTrigger    string                 `json:"declencheur"`
	AltUtil       *float64               `json:"utilisation"`
	AltWindow     string                 `json:"fenetre"`
	Arbitration   string                 `json:"arbitrage"`
	AgentID       int64                  `json:"agent_id"`
	Auto          bool                   `json:"auto"`
	Because       string                 `json:"because"`
	ByAgentID     int64                  `json:"by_agent_id"`
	BySessionID   int64                  `json:"by_session_id"`
	Changes       map[string][2]string   `json:"changes"`
	Client        bool                   `json:"client"`
	ClientZDR     bool                   `json:"client_zdr"`
	Context       *int                   `json:"context"`
	Credit        *CreditExhaustedDetail `json:"credit"`
	CreditMoved   *CreditMovedDetail     `json:"credit_moved"`
	Handoff       *HandoffDetail         `json:"handoff"`
	HandoffID     int64                  `json:"handoff_id"`
	Hibernated    bool                   `json:"hibernated"`
	Invite        string                 `json:"invite"`
	Invited       string                 `json:"invited"`
	Invitee       string                 `json:"invitee"`
	Inviter       string                 `json:"inviter"`
	Label         string                 `json:"label"`
	Machine       string                 `json:"machine"`
	Model         flexOptString          `json:"model"`
	ModelAlt      flexOptString          `json:"modele"`
	Paused        bool                   `json:"paused"`
	Pending       string                 `json:"pending"`
	Predecessor   string                 `json:"predecessor"`
	PredSessID    int64                  `json:"predecessor_session_id"`
	Provider      string                 `json:"provider"`
	ProviderLabel string                 `json:"provider_libelle"`
	Reason        string                 `json:"reason"`
	ReasonCode    string                 `json:"reason_code"`
	Reasoning     flexOptString          `json:"reasoning"`
	ReasoningAlt  flexOptString          `json:"raisonnement"`
	Refusals      []ChainRefusal         `json:"refusals"`
	Relay         int                    `json:"relay"`
	RequestedBy   string                 `json:"requested_by"`
	Requester     string                 `json:"requester"`
	ResetCycle    string                 `json:"reset_cycle"`
	ResetsAt      string                 `json:"resets_at"`
	ResetTime     string                 `json:"reset_time"`
	Session       string                 `json:"session"`
	SessionID     int64                  `json:"session_id"`
	Sessions      []string               `json:"sessions"`
	SignIn        bool                   `json:"sign_in"`
	Subscription  string                 `json:"subscription"`
	Successor     string                 `json:"successor"`
	SuccSessID    int64                  `json:"successor_session_id"`
	Suspended     bool                   `json:"suspended"`
	Target        string                 `json:"target"`
	Threshold     *int                   `json:"threshold"`
	Tool          string                 `json:"tool"`
	ToolAlt       string                 `json:"outil"`
	Trigger       string                 `json:"trigger"`
	Utilization   *float64               `json:"utilization"`
	WakeFail      *WakeFailDetail        `json:"wake_fail"`
	Window        string                 `json:"window"`
	ZDR           *ZDRDetail             `json:"zdr"`
}

func parseInvitePending(raw string) InvitePendingState {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pending", "posee":
		return InvitePendingStatePending
	case "expired", "expiree":
		return InvitePendingStateExpired
	case "accepted", "acceptee":
		return InvitePendingStateAccepted
	default:
		return ""
	}
}

func decodeInvitedEvent(raw json.RawMessage, content, causedBy string) (InvitedEvent, error) {
	var r rawInvitedPayload
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return InvitedEvent{}, err
		}
	}
	if r.AltBy == "passerelle" || r.By == "gateway" || r.AltCause == string(InviteCauseGateway) {
		actor, guest, gw := decodeGatewayDetail(r.rawGatewayFields, content, false)
		if guest == "" {
			guest = r.Invitee
		}
		ev := InvitedEvent{Actor: actor, Cause: InviteCauseGateway, Gateway: gw, Invitee: guest}
		return ev, ev.Required()
	}
	if ev, handled := decodeInvitedSpecialCause(r); handled {
		return ev, ev.Required()
	}
	return decodeInvitedStandard(r, content, causedBy)
}

func decodeInvitedSpecialCause(r rawInvitedPayload) (InvitedEvent, bool) {
	causeTag := firstNonEmpty(r.AltCause, r.AltBy, r.By)
	switch causeTag {
	case string(InviteCauseTurnCutWait):
		if r.Credit != nil {
			return InvitedEvent{Cause: InviteCauseTurnCutWait, Credit: r.Credit}, true
		}
		return InvitedEvent{Cause: InviteCauseTurnCutWait, Credit: &CreditExhaustedDetail{Provider: r.Provider, Session: r.Session}}, true
	case "credit_exhausted", "credit_epuise":
		if r.Credit != nil {
			return InvitedEvent{Cause: InviteCauseCreditExhausted, Credit: r.Credit}, true
		}
		var util float64
		if r.AltUtil != nil {
			util = *r.AltUtil
		} else if r.Utilization != nil {
			util = *r.Utilization
		}
		return InvitedEvent{
			Cause: InviteCauseCreditExhausted,
			Credit: &CreditExhaustedDetail{
				ClientZDR:     r.ClientZDR,
				Machine:       r.Machine,
				Paused:        r.Paused,
				Provider:      r.Provider,
				ProviderLabel: r.ProviderLabel,
				Reason:        firstNonEmpty(r.Reason, r.AltReason),
				ResetCycle:    r.ResetCycle,
				ResetsAt:      r.ResetsAt,
				ResetTime:     firstNonEmpty(r.ResetTime, r.AltResetParis),
				Session:       r.Session,
				Suspended:     r.Suspended,
				TargetTool:    r.AltTargetTool,
				Utilization:   util,
				Window:        firstNonEmpty(r.AltWindow, r.Window),
			},
		}, true
	case ThreadZDREvent:
		if r.ZDR != nil {
			return InvitedEvent{Cause: InviteCauseZDR, ZDR: r.ZDR}, true
		}
		return InvitedEvent{
			Cause: InviteCauseZDR,
			ZDR: &ZDRDetail{
				Client:       r.Client,
				Label:        r.Label,
				Sessions:     r.Sessions,
				Subscription: r.Subscription,
			},
		}, true
	case "wake_failed":
		if r.WakeFail != nil {
			return InvitedEvent{Cause: InviteCauseWakeFailed, WakeFail: r.WakeFail}, true
		}
		return InvitedEvent{
			Cause: InviteCauseWakeFailed,
			WakeFail: &WakeFailDetail{
				Machine:    r.Machine,
				Reason:     firstNonEmpty(r.Reason, r.AltReason),
				ReasonCode: r.ReasonCode,
				Session:    r.Session,
				SessionID:  r.SessionID,
				SignIn:     r.SignIn,
				Tool:       firstNonEmpty(r.Tool, r.ToolAlt),
			},
		}, true
	case "handoff", "relais":
		if r.Handoff != nil {
			return InvitedEvent{Cause: InviteCauseHandoff, Handoff: r.Handoff}, true
		}
		return InvitedEvent{
			Cause:   InviteCauseHandoff,
			Handoff: buildHandoffDetail(r),
		}, true
	default:
		return InvitedEvent{}, false
	}
}

func buildHandoffDetail(r rawInvitedPayload) *HandoffDetail {
	ctxVal := r.AltContext
	if ctxVal == nil {
		ctxVal = r.Context
	}
	threshVal := r.AltThreshold
	if threshVal == nil {
		threshVal = r.Threshold
	}
	model := firstNonEmpty(r.ModelAlt.Val, r.Model.Val)
	reasoning := firstNonEmpty(r.ReasoningAlt.Val, r.Reasoning.Val)
	return &HandoffDetail{
		AccountSwitch:        r.AccountSwitch,
		ActionID:             r.ActionID,
		Arbitration:          r.Arbitration,
		Auto:                 r.Auto,
		Changes:              r.Changes,
		Context:              ctxVal,
		HandoffID:            r.HandoffID,
		Hibernated:           r.Hibernated,
		Model:                model,
		ModelSet:             r.ModelAlt.Set || r.Model.Set,
		Predecessor:          firstNonEmpty(r.AltPred, r.Predecessor),
		PredecessorSessionID: r.PredSessID,
		Reason:               firstNonEmpty(r.Reason, r.AltReason),
		Reasoning:            reasoning,
		ReasoningSet:         r.ReasoningAlt.Set || r.Reasoning.Set,
		Relay:                r.Relay,
		RequestedBy:          r.RequestedBy,
		Requester:            r.Requester,
		Stage:                r.Stage,
		Successor:            firstNonEmpty(r.AltSucc, r.Invited, r.Successor),
		SuccessorSessionID:   r.SuccSessID,
		Threshold:            threshVal,
		Tool:                 firstNonEmpty(r.ToolAlt, r.Tool),
		Trigger:              firstNonEmpty(r.AltTrigger, r.Trigger),
	}
}

func decodeInvitedStandard(r rawInvitedPayload, content, causedBy string) (InvitedEvent, error) {
	cause := InviteCauseRequested
	switch firstNonEmpty(r.AltCause, r.AltBy, r.By) {
	case "launch", "lancement":
		cause = InviteCauseLaunch
	case "credit_moved":
		cause = InviteCauseCreditMoved
	}
	ev := InvitedEvent{
		Actor:       resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who, r.Inviter),
		AgentID:     r.AgentID,
		Auto:        r.Auto,
		Because:     r.Because,
		ByAgentID:   r.ByAgentID,
		BySessionID: r.BySessionID,
		Cause:       cause,
		History:     r.History.Text,
		Invitee:     firstNonEmpty(r.Invitee, r.Invite, r.Invited, r.Target),
		Pending:     parseInvitePending(firstNonEmpty(r.Pending, r.AltPending)),
		Provider:    r.Provider,
		Reason:      firstNonEmpty(r.AltReason, r.Reason),
		Refusals:    r.Refusals,
		SessionID:   r.SessionID,
	}
	if cause == InviteCauseCreditMoved {
		if r.CreditMoved != nil {
			ev.CreditMoved = r.CreditMoved
		} else {
			ev.CreditMoved = &CreditMovedDetail{
				CreditReason: r.AltCreditWhy,
				Model:        firstNonEmpty(r.Model.Val, r.ModelAlt.Val),
				Provider:     r.Provider,
				Session:      r.Session,
				Tool:         firstNonEmpty(r.Tool, r.ToolAlt),
			}
		}
	}
	if ev.Invitee == "" || ev.Actor.Name == "" {
		fillInvitedFromProse(&ev, content)
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func fillInvitedFromProse(ev *InvitedEvent, content string) {
	setPair := func(invitee, inviter string) {
		if ev.Invitee == "" {
			ev.Invitee = eventlegacy.CleanActor(invitee)
		}
		if ev.Actor.Name == "" {
			ev.Actor.Name = eventlegacy.CleanActor(inviter)
		}
	}
	if inv, by, ok := eventlegacy.ParseInvitedExpLine(content); ok {
		setPair(inv, by)
		if ev.Pending == "" {
			ev.Pending = InvitePendingStateExpired
		}
	} else if inv, by, ok := eventlegacy.ParseInvitedAccLine(content); ok {
		setPair(inv, by)
		if ev.Pending == "" {
			ev.Pending = InvitePendingStateAccepted
		}
	} else if inv, by, ok := eventlegacy.ParseInvitedSpawnLine(content); ok {
		setPair(inv, by)
		if ev.Cause == InviteCauseRequested {
			ev.Cause = InviteCauseLaunch
		}
	} else if inv, by, ok := eventlegacy.ParseInvitedByLine(content); ok {
		setPair(inv, by)
	} else if inv, ok := eventlegacy.ParseJoinedLine(content); ok {
		if ev.Invitee == "" {
			ev.Invitee = eventlegacy.CleanActor(inv)
		}
	}
}
