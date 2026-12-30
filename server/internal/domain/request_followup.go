package domain

import (
	"slices"
	"strings"
	"time"
)

const RequestFollowupRestWindow = 2 * time.Hour

func EvaluateRequestFollowup(followup RequestFollowupCase) RequestFollowupDecision {
	if reason := requestFollowupRequestSkip(followup); reason != "" {
		return requestFollowupNobody(reason)
	}
	if followup.Holder.State == RequestFollowupSessionStateEnded {
		return requestFollowupHandoff(followup)
	}
	if reason := requestFollowupSessionSkip(followup.Holder); reason != "" {
		return requestFollowupNobody(reason)
	}
	reason := requestFollowupHolderReason(followup, followup.Holder)
	if reason == "" {
		return requestFollowupNobody(RequestFollowupReasonRestTooRecent)
	}
	return requestFollowupDue(followup, reason, followup.Holder.Address)
}

func requestFollowupNobody(reason RequestFollowupReason) RequestFollowupDecision {
	return RequestFollowupDecision{Reason: reason}
}

func requestFollowupDue(followup RequestFollowupCase, reason RequestFollowupReason, recipient string) RequestFollowupDecision {
	if strings.TrimSpace(recipient) == "" {
		return requestFollowupNobody(RequestFollowupReasonNoRecipient)
	}
	if slices.Contains(followup.RemindedTo, recipient) {
		return requestFollowupNobody(RequestFollowupReasonAlreadyReminded)
	}
	return RequestFollowupDecision{Reason: reason, Recipient: recipient}
}

func requestFollowupRequestSkip(followup RequestFollowupCase) RequestFollowupReason {
	req := followup.Request
	switch {
	case !req.ThreadOpen:
		return RequestFollowupReasonThreadClosed
	case req.Withdrawn:
		return RequestFollowupReasonWithdrawn
	case req.Replied || req.Status == RequestFollowupStatusDone:
		return RequestFollowupReasonAnswered
	case !followup.ReleasedAt.IsZero() && req.PostedAt.Before(followup.ReleasedAt):
		return RequestFollowupReasonPostedBeforeRelease
	case req.Status != RequestFollowupStatusReceived && req.Status != RequestFollowupStatusInProgress:
		return RequestFollowupReasonNotReceived
	}
	return ""
}

func requestFollowupSessionSkip(session RequestFollowupSession) RequestFollowupReason {
	switch {
	case session.State == RequestFollowupSessionStateWorking:
		return RequestFollowupReasonSessionWorking
	case session.State == RequestFollowupSessionStateAsleep:
		return RequestFollowupReasonSessionAsleep
	case session.HumanCardAnswered:
		return RequestFollowupReasonSessionCardAnswered
	}
	return ""
}

func requestFollowupHolderReason(followup RequestFollowupCase, session RequestFollowupSession) RequestFollowupReason {
	req := followup.Request
	if !req.StatusAt.IsZero() && req.AnnouncedFor > 0 && !followup.Now.Before(req.StatusAt.Add(req.AnnouncedFor)) {
		return RequestFollowupReasonHolderOverdue
	}
	if !session.RestSince.IsZero() && followup.Now.Sub(session.RestSince) >= RequestFollowupRestWindow {
		return RequestFollowupReasonHolderAtRest
	}
	return ""
}

func requestFollowupHandoff(followup RequestFollowupCase) RequestFollowupDecision {
	successor := followup.Successor
	if successor == nil || successor.State == RequestFollowupSessionStateEnded {
		return requestFollowupDue(followup, RequestFollowupReasonRequesterOrphaned, followup.Request.Requester)
	}
	if reason := requestFollowupSessionSkip(*successor); reason != "" {
		return requestFollowupNobody(reason)
	}
	if requestFollowupHolderReason(followup, *successor) == "" {
		return requestFollowupNobody(RequestFollowupReasonRestTooRecent)
	}
	return requestFollowupDue(followup, RequestFollowupReasonSuccessorTakeover, successor.Address)
}
