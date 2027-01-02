package messaging

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

func hidesWakeupAgent(viewerUserID, ownerUserID int64, agentType string) bool {
	return httpx.IsForeignOwner(viewerUserID, ownerUserID) && !domain.IsHumanAgentType(agentType) && !domain.IsGuestAgentType(agentType)
}

func (h *Handler) loadThreadWakeups(ctx context.Context, actor domain.Actor, threadID int64, agentsMap map[int64]httpx.AgentIdentityRow) (active, ended []threadWakeupResponse, err error) {
	active = make([]threadWakeupResponse, 0)
	ended = make([]threadWakeupResponse, 0)
	if h.deps.Messaging == nil {
		return active, ended, nil
	}
	rawWakes, err := h.deps.Messaging.ListThreadWakeupsRaw(ctx, threadID)
	if err != nil {
		return active, ended, nil
	}
	hasSeats := false
	for _, rw := range rawWakes {
		if len(rw.TargetSeats) > 0 {
			hasSeats = true
			break
		}
	}
	showSeats := false
	if hasSeats {
		showSeats, err = h.deps.Messaging.IsThreadCrewAudience(ctx, actor, threadID)
		if err != nil {
			return nil, nil, err
		}
	}
	nowWake := h.deps.Clock.Now().UTC()
	var foreignWakeAgentIDs []int64
	for _, rw := range rawWakes {
		if rw.SetByAgentID > 0 && hidesWakeupAgent(actor.UserID, rw.SetByOwnerID, rw.SetByType) {
			if _, ok := agentsMap[rw.SetByAgentID]; !ok {
				foreignWakeAgentIDs = append(foreignWakeAgentIDs, rw.SetByAgentID)
			}
		}
	}
	wakePubNames := h.reads().ResolvePublicAgentNames(ctx, foreignWakeAgentIDs, nil)
	for _, rw := range rawWakes {
		if !showSeats {
			rw.TargetSeats = nil
		}
		w := rawWakeupToJSON(rw, actor.UserID, nowWake, agentsMap, wakePubNames, h.deps.Location)
		if rw.State == "active" {
			active = append(active, w)
		} else {
			ended = append(ended, w)
		}
	}
	return active, ended, nil
}

func rawWakeupToJSON(rw messagingports.RawThreadWakeup, viewerUserID int64, now time.Time, agentsMap map[int64]httpx.AgentIdentityRow, pubNames map[int64]domain.PublicAgentName, loc *time.Location) threadWakeupResponse {
	setBy := domain.AgentHandle(rw.SetByName, rw.SetByMachine, rw.SetByType)
	setBySess := rw.SetBySess
	if hidesWakeupAgent(viewerUserID, rw.SetByOwnerID, rw.SetByType) {
		if ident, ok := agentsMap[rw.SetByAgentID]; ok {
			setBy = ident.PublicNameForForeign()
		} else if pn, ok := pubNames[rw.SetByAgentID]; ok {
			setBy = pn.Name
		} else {
			setBy = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
				OwnerDisplayName: rw.SetByOwnerName,
				AgentType:        rw.SetByType,
			}).Name
		}
		setBySess = ""
	}
	pres := buildWakeupPresentation(now, rw.FirstAt, rw.EndsAt, rw.IntervalSec, rw.Days, rw.NextAt, rw.FinishedAt, loc)
	var lastDeliveredAt *string
	if rw.LastAt != nil && rw.LastDeliveredCount != nil && *rw.LastDeliveredCount > 0 {
		lastDeliveredAt = httpx.PtrOf(rw.LastAt.UTC().Format(time.RFC3339Nano))
	}
	return threadWakeupResponse{
		Body:               rw.Body,
		Cadence:            pres.Cadence,
		Days:               httpx.NullableStrPtr(rw.Days),
		EndLabel:           pres.EndLabel,
		EndReason:          rw.EndReason,
		EndsAt:             formatOptionalWakeupTime(rw.EndsAt),
		FinishedAt:         httpx.NullableTimeStr(rw.FinishedAt),
		FinishedLabel:      pres.FinishedLabel,
		FireCount:          rw.FireCount,
		FirstAtTime:        rw.FirstAt.UTC().Format(time.RFC3339Nano),
		IntervalSeconds:    rw.IntervalSec,
		LastAtTime:         httpx.NullableTimeStr(rw.LastAt),
		LastDeliveredAt:    lastDeliveredAt,
		LastDeliveredCount: rw.LastDeliveredCount,
		MaxFires:           pres.MaxTimes,
		MaxTimes:           pres.MaxTimes,
		NextAt:             httpx.NullableTimeStr(rw.NextAt),
		NextLabel:          pres.NextLabel,
		Number:             rw.Number,
		Seats:              seatStrings(rw.TargetSeats),
		Self:               rw.TargetSelf,
		SetBy:              httpx.NullableStrPtr(setBy),
		SetBySession:       httpx.NullableStrPtr(setBySess),
		SetOn:              rw.SetAt.UTC().Format(time.RFC3339Nano),
		State:              domain.WakeupState(rw.State),
		Paused:             rw.PausedAt != nil,
		PausedAt:           httpx.NullableTimeStr(rw.PausedAt),
		MissedDueAt:        httpx.NullableTimeStr(rw.MissedDueAt),
		ThreadID:           rw.ThreadID,
		Times:              rw.FireCount,
	}
}

func wakeupListNameForViewer(name string, agentID, viewerUserID int64, agentsMap map[int64]httpx.AgentIdentityRow) *string {
	ident, ok := agentsMap[agentID]
	if !ok {
		return nil
	}
	if name != "" && hidesWakeupAgent(viewerUserID, ident.OwnerUserID, ident.AgentType) {
		name = ident.PublicNameForForeign()
	}
	return httpx.NullableStrPtr(name)
}

func wakeupListItem(w domain.Wakeup, viewerUserID int64, now time.Time, agentsMap map[int64]httpx.AgentIdentityRow, loc *time.Location) wakeupJSON {
	item := wakeupToJSON(w, now, loc)
	item.SetBy = wakeupListNameForViewer(w.SetByHandle(), w.SetByAgent, viewerUserID, agentsMap)
	item.WithdrawnBy = wakeupListNameForViewer(w.WithdrawnByHandle(), w.WithdrawnByAgent, viewerUserID, agentsMap)
	return item
}
