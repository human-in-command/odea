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
	case domain.ClosedEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "conclusion", e.Conclusion)
	case domain.ClosedColdEvent:
		projectLegacyClosedCold(d, e)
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
	if e.Launch {
		d["lancement"] = true
	}
	if e.Outside {
		d["hors"] = true
	}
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
		if cur, _ := d["par"].(string); cur == "" {
			d["par"] = "credit_epuise"
		}
		if e.Credit != nil {
			setLegacyStr(d, "fenetre", e.Credit.Window)
			if _, has := d["utilisation"]; !has {
				if v, ok := d["utilization"]; ok {
					d["utilisation"] = v
				} else if e.Credit.Utilization != 0 {
					d["utilisation"] = e.Credit.Utilization
				}
			}
		}
	case domain.InviteCauseZDR:
		d["par"] = domain.ThreadZDREvent
	case domain.InviteCauseWakeFailed:
		// Wake-failed alerts already carry their English payload keys.
	case domain.InviteCauseHandoff:
		if cur, _ := d["par"].(string); cur == "" {
			d["par"] = "relais"
		}
		if h := e.Handoff; h != nil {
			setLegacyStr(d, "releve", h.Successor)
			setLegacyStr(d, "ancienne", h.Predecessor)
			setLegacyStr(d, "declencheur", h.Trigger)
			setLegacyStr(d, "outil", h.Tool)
			setLegacyStr(d, "modele", h.Model)
			setLegacyStr(d, "raisonnement", h.Reasoning)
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
	default:
		setLegacyStr(d, "invite", e.Invitee)
		setLegacyStr(d, "qui", e.Actor.Name)
		if e.Cause == domain.InviteCauseLaunch {
			setLegacyStr(d, "par", "lancement")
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

func projectLegacyJoined(d eventData, e domain.JoinedEvent) {
	if e.Cause == domain.JoinCauseGateway {
		projectLegacyGateway(d, e.Actor.Name, e.Participant, e.Gateway)
		return
	}
	setLegacyStr(d, "qui", e.Participant)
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
	case domain.RemoveCauseSystem:
		setLegacyStr(d, "par", "systeme")
	}
	setLegacyStr(d, "retire", e.Removed)
	setLegacyStr(d, "qui", e.Actor.Name)
	setLegacyStr(d, "equipe", e.Team)
	setLegacyStr(d, "proprietaire", e.Owner)
}

func projectLegacyLeft(d eventData, e domain.LeftEvent) {
	if e.Auto {
		return
	}
	setLegacyStr(d, "raison", e.Reason)
	if e.Who != "" {
		d["qui"] = map[string]any{"nom": e.Who}
	}
}

func projectLegacySessionAndDoc(d eventData, ev domain.ThreadEvent) {
	switch e := ev.(type) {
	case domain.LaunchEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "role", e.Role)
	case domain.LaunchDoneEvent:
		setLegacyStr(d, "machine", e.Machine)
	case domain.LaunchFailedEvent:
		setLegacyStr(d, "machine", e.Machine)
		setLegacyStr(d, "raison", e.Reason)
	case domain.EndRequestedEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "session", e.Session)
	case domain.EndDoneEvent:
		setLegacyStr(d, "session", e.Session)
	case domain.EndFailedEvent:
		setLegacyStr(d, "session", e.Session)
		setLegacyStr(d, "raison", e.Reason)
	case domain.RequestWithdrawnEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "raison", e.Reason)
		setLegacyInt64OrAlias(d, "demande", "request_id", e.RequestID)
	case domain.QuestionClosedEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyInt64OrAlias(d, "demande", "request_id", e.RequestID)
	case domain.WakeEvent:
		projectLegacyWake(d, e)
	case domain.SecretForHumanEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
	case domain.DocumentEvent:
		projectLegacyDocument(d, e)
	case domain.BlockStatusEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "extrait", e.Excerpt)
		setLegacyStr(d, "libelle", e.Label)
		setLegacyStr(d, "statut", e.StatusRaw)
		setLegacyStr(d, "titre", e.Title)
		setLegacyIntOrAlias(d, "bloc", "block", int(e.BlockID))
	case domain.BlockRemarkEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "extrait", e.Excerpt)
		setLegacyStr(d, "titre", e.Title)
		setLegacyIntOrAlias(d, "bloc", "block", int(e.BlockID))
	case domain.DocumentRemarkEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "titre", e.Title)
	}
}

func projectLegacyWake(d eventData, e domain.WakeEvent) {
	setLegacyStr(d, "qui", e.Actor.Name)
	setLegacyStr(d, "texte", e.Text)
	setLegacyStr(d, "raison", e.Reason)
	setLegacyStr(d, "cadence", e.Cadence)
	if _, has := d["n"]; !has && e.HasNumber {
		d["n"] = e.Number
	}
	if cur, _ := d["quoi"].(string); strings.TrimSpace(cur) == "" {
		switch e.What {
		case domain.WakeWhatSet:
			d["quoi"] = "pose"
		case domain.WakeWhatStop:
			d["quoi"] = "arret"
		case domain.WakeWhatOccurrence:
			d["quoi"] = "occurrence"
		}
	}
}

func projectLegacyDocument(d eventData, e domain.DocumentEvent) {
	setLegacyStr(d, "qui", e.Actor.Name)
	setLegacyStr(d, "titre", e.Title)
	setLegacyIntOrAlias(d, "fichiers", "files", e.Files)
	if _, has := d["version"]; !has && e.Version != nil {
		d["version"] = *e.Version
	}
	if e.Deck {
		d["travail"] = true
	}
	if e.Feedback {
		d["retours"] = true
	}
	setLegacyStr(d, "resume", e.Summary)
	if e.Done {
		d["fini"] = true
	}
	if e.Deleted {
		d["supprime"] = true
	}
	setLegacyStr(d, "destinataire", e.Audience)
	if e.ArchiveAction == domain.DocumentArchiveActionArchive {
		setLegacyStr(d, "archive_doc", "archiver")
	} else if e.ArchiveAction == domain.DocumentArchiveActionRestore {
		setLegacyStr(d, "archive_doc", "restaurer")
	}
	if e.PinAction == domain.DocumentPinActionPin {
		setLegacyStr(d, "epingle_doc", "epingler")
	} else if e.PinAction == domain.DocumentPinActionUnpin {
		setLegacyStr(d, "epingle_doc", "desepingler")
	}
}
