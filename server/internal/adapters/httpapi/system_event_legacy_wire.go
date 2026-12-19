package httpapi

import (
	"strings"

	"odea/server/internal/domain"
)

func setLegacyIntOrAlias(d eventData, key, alias string, val int) {
	if _, has := d[key]; has {
		return
	}
	if v, ok := d[alias]; ok && v != nil {
		d[key] = v
		return
	}
	if val > 0 {
		d[key] = val
	}
}

func setLegacyInt64OrAlias(d eventData, key, alias string, val int64) {
	if _, has := d[key]; has {
		return
	}
	if v, ok := d[alias]; ok && v != nil {
		d[key] = v
		return
	}
	if val > 0 {
		d[key] = val
	}
}

func setLegacyInt64(d eventData, key string, val int64) {
	if val == 0 {
		return
	}
	if _, has := d[key]; !has {
		d[key] = val
	}
}

func setLegacyInt(d eventData, key string, val int) {
	if val == 0 {
		return
	}
	if _, has := d[key]; !has {
		d[key] = val
	}
}

func setLegacyBool(d eventData, key string, val bool) {
	if !val {
		return
	}
	if _, has := d[key]; !has {
		d[key] = true
	}
}

func setLegacyStr(d eventData, key, val string) {
	if strings.TrimSpace(val) == "" {
		return
	}
	if cur, ok := d[key].(string); ok && strings.TrimSpace(cur) != "" {
		return
	}
	d[key] = strings.TrimSpace(val)
}

func projectLegacyEventData(d eventData, ev domain.ThreadEvent) {
	switch e := ev.(type) {
	case domain.OpenedEvent:
		projectLegacyOpened(d, e)
	case domain.GoalEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "but", e.Goal)
		setLegacyStr(d, "ancien", e.Previous)
		setLegacyBool(d, "reconfirme", e.Confirmed)
	case domain.ClosedEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "conclusion", e.Conclusion)
		setLegacyStr(d, "createur", e.Creator)
		setLegacyBool(d, "par_createur", e.ByCreator)
		if len(e.Unanswered) > 0 {
			if _, has := d["sans_reponse"]; !has {
				d["sans_reponse"] = e.Unanswered
			}
		}
	case domain.ClosedColdEvent:
		projectLegacyClosedCold(d, e)
	case domain.ClosedNoAgentEvent:
		setLegacyStr(d, "reason", e.Reason)
		if _, has := d["wakeups"]; !has && len(e.Wakeups) > 0 {
			d["wakeups"] = e.Wakeups
		}
	case domain.ReopenedEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "motif", e.Reason)
	case domain.RenamedEvent:
		projectLegacyRenamed(d, e)
	case domain.MandateEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
	case domain.InvitedEvent:
		projectLegacyInvited(d, e)
	case domain.JoinedEvent:
		projectLegacyJoined(d, e)
	case domain.RemovedEvent:
		projectLegacyRemoved(d, e)
	case domain.LeftEvent:
		projectLegacyLeft(d, e)
	default:
		projectLegacySessionAndDoc(d, ev)
	}
}

func projectLegacyOpened(d eventData, e domain.OpenedEvent) {
	setLegacyStr(d, "qui", e.Actor.Name)
	setLegacyBool(d, "lancement", e.Launch)
	setLegacyBool(d, "hors", e.Outside)
	if len(e.With) > 0 {
		if _, has := d["avec"]; !has {
			d["avec"] = e.With
		}
	}
}

func projectLegacyClosedCold(d eventData, e domain.ClosedColdEvent) {
	if _, has := d["jours"]; has {
		return
	}
	if e.DaysText != "" {
		d["jours"] = e.DaysText
	} else if e.HasDays {
		d["jours"] = e.Days
	}
}

func projectLegacyRenamed(d eventData, e domain.RenamedEvent) {
	setLegacyStr(d, "qui", e.Actor.Name)
	if e.Session != "" {
		setLegacyStr(d, "session", e.Session)
		setLegacyStr(d, "role", e.Role)
		return
	}
	setLegacyStr(d, "ancien", e.Old)
	setLegacyStr(d, "nouveau", e.New)
}

func projectLegacyGateway(d eventData, actorName, guestName string, gw *domain.GatewayEventDetail) {
	d["par"] = "passerelle"
	setLegacyStr(d, "qui", guestName)
	setLegacyStr(d, "par_qui", actorName)
	if gw == nil {
		return
	}
	setLegacyStr(d, "dans", gw.In)
	setLegacyStr(d, "echeance", gw.Deadline)
	setLegacyStr(d, "historique", gw.History)
	setLegacyInt64(d, "passerelle", gw.GatewayID)
	if _, has := d["jamais_entre"]; !has && gw.NeverJoined != nil {
		d["jamais_entre"] = *gw.NeverJoined
	}
	if cur, _ := d["etape"].(string); strings.TrimSpace(cur) == "" {
		switch gw.Step {
		case domain.GatewayStepCode:
			d["etape"] = "code"
		case domain.GatewayStepEntry:
			d["etape"] = "entree"
		case domain.GatewayStepRevoked:
			d["etape"] = "revoque"
		case domain.GatewayStepExtended:
			d["etape"] = "prolonge"
		case domain.GatewayStepSoon:
			d["etape"] = "bientot"
		case domain.GatewayStepExpired:
			d["etape"] = "expiree"
		}
	}
}

func projectLegacyInvited(d eventData, e domain.InvitedEvent) {
	switch e.Cause {
	case domain.InviteCauseGateway:
		projectLegacyGateway(d, e.Actor.Name, e.Invitee, e.Gateway)
	case domain.InviteCauseCreditExhausted:
		projectLegacyInvitedCredit(d, e.Credit)
	case domain.InviteCauseTurnCutWait:
		if e.Credit != nil {
			setLegacyStr(d, "session", e.Credit.Session)
			setLegacyStr(d, "provider", e.Credit.Provider)
		}
	case domain.InviteCauseZDR:
		d["par"] = domain.ThreadZDREvent
		if e.ZDR != nil {
			setLegacyBool(d, "client", e.ZDR.Client)
			setLegacyStr(d, "label", e.ZDR.Label)
			setLegacyStr(d, "subscription", e.ZDR.Subscription)
			if len(e.ZDR.Sessions) > 0 {
				if _, has := d["sessions"]; !has {
					d["sessions"] = e.ZDR.Sessions
				}
			}
		}
	case domain.InviteCauseWakeFailed:
		projectLegacyInvitedWakeFail(d, e.WakeFail)
	case domain.InviteCauseHandoff:
		projectLegacyInvitedHandoff(d, e.Handoff)
	default:
		setLegacyStr(d, "invite", e.Invitee)
		setLegacyStr(d, "qui", e.Actor.Name)
		if e.Cause == domain.InviteCauseLaunch {
			setLegacyStr(d, "par", "lancement")
		}
		setLegacyStr(d, "reason", e.Reason)
		setLegacyStr(d, "because", e.Because)
		setLegacyStr(d, "provider", e.Provider)
		setLegacyBool(d, "auto", e.Auto)
		if len(e.Refusals) > 0 {
			if _, has := d["refusals"]; !has {
				d["refusals"] = e.Refusals
			}
		}
		switch e.Pending {
		case domain.InvitePendingStatePending:
			setLegacyStr(d, "attente", "posee")
		case domain.InvitePendingStateExpired:
			setLegacyStr(d, "attente", "expiree")
		case domain.InvitePendingStateAccepted:
			setLegacyStr(d, "attente", "acceptee")
		}
	}
}

func projectLegacyInvitedCredit(d eventData, c *domain.CreditExhaustedDetail) {
	if cur, _ := d["par"].(string); cur == "" {
		d["par"] = "credit_epuise"
	}
	if c == nil {
		return
	}
	setLegacyStr(d, "session", c.Session)
	setLegacyStr(d, "provider", c.Provider)
	setLegacyStr(d, "provider_libelle", c.ProviderLabel)
	setLegacyStr(d, "fenetre", c.Window)
	setLegacyStr(d, "remise_paris", c.ResetParis)
	setLegacyStr(d, "resets_at", c.ResetsAt)
	setLegacyStr(d, "outil_cible", c.TargetTool)
	setLegacyStr(d, "machine", c.Machine)
	setLegacyStr(d, "reason", c.Reason)
	setLegacyStr(d, "reset_cycle", c.ResetCycle)
	setLegacyBool(d, "client_zdr", c.ClientZDR)
	setLegacyBool(d, "suspended", c.Suspended)
	setLegacyBool(d, "paused", c.Paused)
	if _, has := d["utilisation"]; !has {
		if v, ok := d["utilization"]; ok {
			d["utilisation"] = v
		} else if c.Utilization != 0 {
			d["utilisation"] = c.Utilization
		}
	}
}

func projectLegacyInvitedWakeFail(d eventData, wf *domain.WakeFailDetail) {
	if cur, _ := d["par"].(string); cur == "" {
		d["par"] = "wake_failed"
	}
	if wf == nil {
		return
	}
	setLegacyStr(d, "session", wf.Session)
	setLegacyStr(d, "reason", wf.Reason)
	setLegacyStr(d, "reason_code", wf.ReasonCode)
	setLegacyStr(d, "tool", wf.Tool)
	setLegacyStr(d, "machine", wf.Machine)
	setLegacyBool(d, "sign_in", wf.SignIn)
	setLegacyInt64(d, "session_id", wf.SessionID)
}

func projectLegacyInvitedHandoff(d eventData, h *domain.HandoffDetail) {
	if cur, _ := d["par"].(string); cur == "" {
		d["par"] = "relais"
	}
	if h == nil {
		return
	}
	setLegacyStr(d, "releve", h.Successor)
	setLegacyStr(d, "ancienne", h.Predecessor)
	setLegacyStr(d, "declencheur", h.Trigger)
	setLegacyStr(d, "outil", h.Tool)
	setLegacyStr(d, "stage", h.Stage)
	setLegacyStr(d, "requested_by", h.RequestedBy)
	setLegacyStr(d, "requester", h.Requester)
	setLegacyStr(d, "reason", h.Reason)
	setLegacyStr(d, "arbitrage", h.Arbitration)
	setLegacyBool(d, "hibernated", h.Hibernated)
	setLegacyBool(d, "account_switch", h.AccountSwitch)
	setLegacyBool(d, "auto", h.Auto)
	setLegacyInt64(d, "handoff_id", h.HandoffID)
	setLegacyInt64(d, "action_id", h.ActionID)
	setLegacyInt64(d, "predecessor_session_id", h.PredecessorSessionID)
	setLegacyInt64(d, "successor_session_id", h.SuccessorSessionID)
	if h.Model != "" {
		setLegacyStr(d, "modele", h.Model)
	} else if h.ModelSet {
		if _, has := d["modele"]; !has {
			d["modele"] = ""
		}
	}
	if h.Reasoning != "" {
		setLegacyStr(d, "raisonnement", h.Reasoning)
	} else if h.ReasoningSet {
		if _, has := d["raisonnement"]; !has {
			d["raisonnement"] = ""
		}
	}
	if len(h.Changes) > 0 {
		if _, has := d["changes"]; !has {
			d["changes"] = h.Changes
		}
	}
	if _, has := d["contexte"]; !has {
		if v, ok := d["context"]; ok {
			d["contexte"] = v
		} else if h.Context != nil {
			d["contexte"] = *h.Context
		}
	}
	if _, has := d["seuil"]; !has {
		if v, ok := d["threshold"]; ok {
			d["seuil"] = v
		} else if h.Threshold != nil {
			d["seuil"] = *h.Threshold
		}
	}
}

func projectLegacyJoined(d eventData, e domain.JoinedEvent) {
	if e.Cause == domain.JoinCauseGateway {
		projectLegacyGateway(d, e.Actor.Name, e.Participant, e.Gateway)
		return
	}
	setLegacyStr(d, "qui", e.Participant)
	setLegacyStr(d, "reason", e.Reason)
	setLegacyStr(d, "because", e.Because)
	setLegacyStr(d, "provider", e.Provider)
	setLegacyInt64(d, "action", e.Action)
	setLegacyInt64(d, "approved_by", e.ApprovedBy)
	if len(e.Refusals) > 0 {
		if _, has := d["refusals"]; !has {
			d["refusals"] = e.Refusals
		}
	}
	if e.Cause == domain.JoinCauseLaunch {
		setLegacyStr(d, "by", "launch")
		setLegacyStr(d, "who", e.Actor.Name)
	}
}

func projectLegacyRemoved(d eventData, e domain.RemovedEvent) {
	if e.Cause == domain.RemoveCauseGateway {
		projectLegacyGateway(d, e.Actor.Name, e.Removed, e.Gateway)
		return
	}
	switch e.Cause {
	case domain.RemoveCauseAvailability:
		setLegacyStr(d, "par", "disposition")
	case domain.RemoveCauseTeam:
		setLegacyStr(d, "par", "equipe")
	case domain.RemoveCauseDeparture:
		setLegacyStr(d, "par", "depart")
	case domain.RemoveCauseSystem, domain.RemoveCauseSessionEnded, domain.RemoveCauseMuted:
		setLegacyStr(d, "par", "systeme")
	}
	if e.Actor.Kind == domain.EventActorSystem {
		setLegacyStr(d, "par", "systeme")
	}
	setLegacyBool(d, "quitte", e.LeftSelf)
	setLegacyBool(d, "sortie", e.Exited)
	setLegacyBool(d, "auto", e.Auto)
	setLegacyBool(d, "mandat_leve", e.MandateLifted)
	setLegacyBool(d, "tiers", e.ThirdParty)
	setLegacyStr(d, "retire", e.Removed)
	setLegacyStr(d, "qui", e.Actor.Name)
	setLegacyStr(d, "equipe", e.Team)
	setLegacyStr(d, "proprietaire", e.Owner)
	setLegacyStr(d, "createur", e.Creator)
	setLegacyStr(d, "raison", e.Reason)
	if e.EndReason != "" {
		setLegacyStr(d, "end_reason", string(e.EndReason))
	}
}

func projectLegacyLeft(d eventData, e domain.LeftEvent) {
	if e.Auto {
		d["auto"] = true
		return
	}
	setLegacyStr(d, "raison", e.Reason)
	setLegacyStr(d, "createur", e.Creator)
	setLegacyBool(d, "mandat_leve", e.MandateLifted)
	if _, has := d["qui"]; has {
		return
	}
	if e.Who == "" && e.WhoDetail == nil {
		return
	}
	q := map[string]any{}
	if e.WhoDetail != nil {
		if e.WhoDetail.Name != "" {
			q["nom"] = e.WhoDetail.Name
		} else if e.Who != "" {
			q["nom"] = e.Who
		}
		if e.WhoDetail.Handle != "" {
			q["handle"] = e.WhoDetail.Handle
		}
		if e.WhoDetail.Role != "" {
			q["role"] = e.WhoDetail.Role
		}
		if e.WhoDetail.Code != "" {
			q["code"] = e.WhoDetail.Code
		}
		if e.WhoDetail.Repo != "" {
			q["repo"] = e.WhoDetail.Repo
		}
		if e.WhoDetail.ColorSlot != nil {
			q["color_slot"] = *e.WhoDetail.ColorSlot
		}
		if e.WhoDetail.ColorHex != "" {
			q["color_hex"] = e.WhoDetail.ColorHex
		}
	} else if e.Who != "" {
		q["nom"] = e.Who
	}
	if len(q) > 0 {
		d["qui"] = q
	}
}
