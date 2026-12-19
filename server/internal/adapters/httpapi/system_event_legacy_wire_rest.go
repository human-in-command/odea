package httpapi

import "odea/server/internal/domain"

func projectLegacySessionAndDoc(d eventData, ev domain.ThreadEvent) {
	switch e := ev.(type) {
	case domain.InvitePendingEvent:
		projectLegacyInvitePending(d, e)
	case domain.InviteApprovedEvent:
		projectLegacyInviteApproved(d, e)
	case domain.InviteRefusedEvent:
		projectLegacyInviteRefused(d, e)
	case domain.GatewayProposalEvent:
		projectLegacyGatewayProposal(d, e)
	case domain.GatewayProposalDecidedEvent:
		projectLegacyGatewayProposalDecided(d, e)
	case domain.LaunchEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "role", e.Role)
		setLegacyStr(d, "machine", e.Machine)
		setLegacyStr(d, "mode", e.Mode)
		setLegacyStr(d, "model", e.Model)
		setLegacyStr(d, "model_source", e.ModelSource)
		setLegacyStr(d, "reasoning", e.Reasoning)
		setLegacyStr(d, "tool", e.Tool)
		setLegacyStr(d, "where", e.Where)
		setLegacyStr(d, "isolation", e.Isolation)
		setLegacyInt64(d, "action", e.Action)
	case domain.LaunchDoneEvent:
		setLegacyStr(d, "machine", e.Machine)
		setLegacyStr(d, "tool", e.Tool)
		setLegacyStr(d, "where", e.Where)
		setLegacyInt64(d, "action", e.Action)
		if e.SilentSeconds != nil {
			if _, has := d["silent_seconds"]; !has {
				d["silent_seconds"] = *e.SilentSeconds
			}
		}
	case domain.LaunchFailedEvent:
		projectLegacyLaunchFailed(d, e)
	case domain.EndRequestedEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "session", e.Session)
		setLegacyStr(d, "reason", e.Reason)
		setLegacyStr(d, "comment", e.Comment)
		setLegacyInt64(d, "action", e.Action)
	case domain.EndDoneEvent:
		setLegacyStr(d, "session", e.Session)
		setLegacyInt64(d, "action", e.Action)
	case domain.EndFailedEvent:
		setLegacyStr(d, "session", e.Session)
		setLegacyStr(d, "raison", e.Reason)
		setLegacyInt64(d, "action", e.Action)
	case domain.EndWarnedEvent:
		setLegacyStr(d, "session", e.Session)
		if e.Minutes != 0 {
			if _, has := d["minutes"]; !has {
				d["minutes"] = e.Minutes
			}
		}
	default:
		projectLegacyNoticeAndDoc(d, ev)
	}
}

func projectLegacyNoticeAndDoc(d eventData, ev domain.ThreadEvent) {
	switch e := ev.(type) {
	case domain.RequestWithdrawnEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "raison", e.Reason)
		setLegacyInt64OrAlias(d, "demande", "request_id", e.RequestID)
	case domain.QuestionClosedEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyInt64OrAlias(d, "demande", "request_id", e.RequestID)
	case domain.QuestionReminderEvent:
		setLegacyStr(d, "remind_at", e.RemindAt)
		setLegacyInt64OrAlias(d, "demande", "request_id", e.RequestID)
	case domain.WakeEvent:
		projectLegacyWake(d, e)
	case domain.WaitingTurnEvent:
		setLegacyStr(d, "session", e.Session)
		setLegacyStr(d, "since", e.Since)
		setLegacyInt64(d, "session_id", e.SessionID)
		if len(e.MessageIDs) > 0 {
			if _, has := d["message_ids"]; !has {
				d["message_ids"] = e.MessageIDs
			}
		}
	case domain.SecretForHumanEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "label", e.Label)
		setLegacyStr(d, "expires_at", e.ExpiresAt)
		setLegacyInt64(d, "secret_id", e.SecretID)
		setLegacyInt(d, "ttl_minutes", e.TTLMinutes)
	case domain.DocumentEvent:
		projectLegacyDocument(d, e)
	case domain.BlockStatusEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "extrait", e.Excerpt)
		setLegacyStr(d, "libelle", e.Label)
		setLegacyStr(d, "statut", e.StatusRaw)
		setLegacyStr(d, "titre", e.Title)
		setLegacyIntOrAlias(d, "bloc", "block", int(e.BlockID))
		setLegacyInt64(d, "document", e.DocumentID)
	case domain.BlockRemarkEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "extrait", e.Excerpt)
		setLegacyStr(d, "titre", e.Title)
		setLegacyIntOrAlias(d, "bloc", "block", int(e.BlockID))
		setLegacyInt64(d, "document", e.DocumentID)
	case domain.DocumentRemarkEvent:
		setLegacyStr(d, "qui", e.Actor.Name)
		setLegacyStr(d, "titre", e.Title)
		setLegacyInt64(d, "document", e.DocumentID)
	}
}

func projectLegacyInvitePending(d eventData, e domain.InvitePendingEvent) {
	setLegacyInt64(d, "invite_id", e.InviteID)
	setLegacyInt64(d, "agent_id", e.AgentID)
	setLegacyInt64(d, "owner_user_id", e.OwnerUserID)
	setLegacyStr(d, "agent_name", e.AgentName)
	setLegacyStr(d, "owner_name", e.OwnerName)
	setLegacyStr(d, "requester_handle", e.RequesterHandle)
	setLegacyStr(d, "team_name", e.TeamName)
}

func projectLegacyInviteApproved(d eventData, e domain.InviteApprovedEvent) {
	setLegacyInt64(d, "invite_id", e.InviteID)
	setLegacyInt64(d, "agent_id", e.AgentID)
	setLegacyInt64(d, "owner_user_id", e.OwnerUserID)
	if e.Action != "" {
		setLegacyStr(d, "action", string(e.Action))
	} else {
		setLegacyStr(d, "action", e.ActionRaw)
	}
	setLegacyStr(d, "agent_name", e.AgentName)
	setLegacyStr(d, "direction", e.Direction)
	setLegacyStr(d, "owner_name", e.OwnerName)
	setLegacyStr(d, "reason", e.Reason)
	setLegacyStr(d, "team_name", e.TeamName)
}

func projectLegacyInviteRefused(d eventData, e domain.InviteRefusedEvent) {
	setLegacyInt64(d, "invite_id", e.InviteID)
	setLegacyInt64(d, "agent_id", e.AgentID)
	setLegacyInt64(d, "owner_user_id", e.OwnerUserID)
	setLegacyStr(d, "action", e.Action)
	setLegacyStr(d, "agent_name", e.AgentName)
	setLegacyStr(d, "owner_name", e.OwnerName)
	setLegacyStr(d, "requester_handle", e.RequesterHandle)
}

func projectLegacyGatewayProposal(d eventData, e domain.GatewayProposalEvent) {
	setLegacyInt64(d, "proposal_id", e.ProposalID)
	setLegacyInt64(d, "target_gateway_id", e.TargetGatewayID)
	setLegacyInt(d, "duration_h", e.DurationHours)
	setLegacyStr(d, "action", string(e.Action))
	setLegacyStr(d, "name", e.Name)
	setLegacyStr(d, "permissions", string(e.Permissions))
	setLegacyStr(d, "requester", e.Requester)
}

func projectLegacyGatewayProposalDecided(d eventData, e domain.GatewayProposalDecidedEvent) {
	setLegacyInt64(d, "proposal_id", e.ProposalID)
	setLegacyInt64(d, "gateway_id", e.GatewayID)
	setLegacyStr(d, "action", string(e.Action))
	setLegacyStr(d, "state", string(e.State))
	setLegacyStr(d, "name", e.Name)
	setLegacyStr(d, "decided_by", e.DecidedBy)
	setLegacyStr(d, "reason", e.Reason)
	setLegacyStr(d, "requester", e.Requester)
}

func projectLegacyLaunchFailed(d eventData, e domain.LaunchFailedEvent) {
	setLegacyStr(d, "machine", e.Machine)
	setLegacyStr(d, "raison", e.Reason)
	setLegacyStr(d, "reason", e.Reason)
	setLegacyStr(d, "role", e.Role)
	setLegacyStr(d, "tool", e.Tool)
	setLegacyStr(d, "model", e.Model)
	setLegacyStr(d, "state", string(e.State))
	setLegacyStr(d, "kind", e.RefusalKind)
	setLegacyStr(d, "reason_code", e.ReasonCode)
	setLegacyStr(d, "label", e.Label)
	setLegacyStr(d, "provider", e.Provider)
	setLegacyStr(d, "repository", e.Repository)
	setLegacyStr(d, "path", e.Path)
	setLegacyStr(d, "resets_at", e.ResetsAt)
	setLegacyBool(d, "sign_in", e.SignIn)
	setLegacyInt64(d, "action", e.Action)
	setLegacyInt64(d, "session_id", e.SessionID)
	setLegacyInt64(d, "origin_thread_id", e.OriginThreadID)
	setLegacyInt64(d, "target_thread_id", e.TargetThreadID)
	setLegacyInt(d, "abandoned_auto", e.AbandonedAuto)
	if len(e.Refusals) > 0 {
		if _, has := d["refusals"]; !has {
			d["refusals"] = e.Refusals
		}
	}
}

func projectLegacyWake(d eventData, e domain.WakeEvent) {
	setLegacyStr(d, "qui", e.Actor.Name)
	setLegacyStr(d, "texte", e.Text)
	setLegacyStr(d, "raison", e.Reason)
	setLegacyStr(d, "cadence", e.Cadence)
	setLegacyStr(d, "cause", e.Cause)
	setLegacyStr(d, "prochain", e.NextFireAt)
	if e.DeliveredTo != nil {
		if _, has := d["livre_a"]; !has {
			d["livre_a"] = *e.DeliveredTo
		}
	}
	if _, has := d["n"]; !has && e.HasNumber {
		d["n"] = e.Number
	}
	if cur, _ := d["quoi"].(string); cur == "" {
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
	setLegacyStr(d, "action", string(e.Action))
	setLegacyStr(d, "access_mode", e.AccessMode)
	setLegacyStr(d, "effective_access_mode", e.EffectiveAccessMode)
	setLegacyStr(d, "nature", e.Nature)
	setLegacyStr(d, "detail", e.Detail)
	setLegacyStr(d, "dernier", e.LastAt)
	setLegacyStr(d, "resume", e.Summary)
	setLegacyStr(d, "destinataire", e.Audience)
	setLegacyIntOrAlias(d, "fichiers", "files", e.Files)
	setLegacyInt(d, "round", e.Round)
	setLegacyInt(d, "mises_a_jour", e.Updates)
	setLegacyInt64(d, "document", e.DocumentID)
	setLegacyInt64(d, "travail_id", e.DeckID)
	setLegacyInt64(d, "origin_thread_id", e.OriginThreadID)
	setLegacyInt64(d, "fil", e.ThreadID)
	if _, has := d["version"]; !has && e.Version != nil {
		d["version"] = *e.Version
	}
	setLegacyBool(d, "travail", e.Deck)
	setLegacyBool(d, "retours", e.Feedback)
	setLegacyBool(d, "fini", e.Done)
	setLegacyBool(d, "supprime", e.Deleted)
	setLegacyBool(d, "range", e.Filed)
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
