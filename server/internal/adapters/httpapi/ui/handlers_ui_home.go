package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	uiapp "odea/server/internal/app/ui"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
)

func (h *Handler) HandleUILogout(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(r.Header.Get("X-Odea-Interface")) != "1" {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeInterfaceHeaderMiss,
			"The X-Odea-Interface: 1 header is required for logout.",
			"Send X-Odea-Interface: 1 when calling POST /api/v3/ui/logout.",
		))
		return
	}
	if h.deps.AuthLogout != nil {
		if val := strings.TrimSpace(httpx.ReadInterfaceCookie(r)); val != "" {
			if err := h.deps.AuthLogout(r.Context(), val); err != nil {
				httpx.WriteError(w, r, h.deps.Logger, err)
				return
			}
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "__Host-odea_interface",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	httpx.WriteJSON(w, http.StatusOK, logoutResponse{Ok: true})
}
func (h *Handler) handleUIMe(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	profile, err := h.deps.UI.GetMe(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	orgs := make([]meOrg, 0, len(profile.Organizations))
	for _, o := range profile.Organizations {
		orgs = append(orgs, meOrg{
			ID:    o.ID,
			Name:  o.Name,
			Role:  o.Role,
			State: domain.OrgAccountState(o.State),
		})
	}
	var primaryOrg *meOrg
	if len(orgs) > 0 {
		primaryOrg = &orgs[0]
	}

	autoThreshold := domain.DefaultAutoSuccessorThreshold
	if profile.AutoSuccessorThreshold != nil && *profile.AutoSuccessorThreshold > 0 {
		autoThreshold = *profile.AutoSuccessorThreshold
	}
	httpx.WriteJSON(w, http.StatusOK, meResponse{
		User: meUser{
			ID:            profile.User.ID,
			Login:         profile.User.Login,
			DisplayName:   profile.User.DisplayName,
			Email:         profile.User.Email,
			PlatformAdmin: profile.User.PlatformAdmin,
			Kind:          profile.User.Kind,
			State:         domain.OrgAccountState(profile.User.State),
			CreatedAt:     profile.User.CreatedAt.UTC().Format(time.RFC3339Nano),
		},
		Organization:  primaryOrg,
		Organizations: orgs,
		PlatformAdmin: profile.User.PlatformAdmin,
		Preferences: mePreferences{
			Display:                       profile.Display,
			AutoSuccessor:                 profile.AutoSuccessor,
			AutoSuccessorThreshold:        autoThreshold,
			AutoSwitchOnUnavailable:       profile.AutoSwitchOnUnavailable,
			WakeupsPaused:                 profile.WakeupsPaused,
			WarmHibernateEnabled:          profile.WarmHibernateEnabled,
			WarmHibernateIdleMinutes:      profile.WarmHibernateIdleMinutes,
			WarmHibernateContextMin:       profile.WarmHibernateContextMin,
			WarmHibernateFallbackRequests: profile.WarmHibernateFallbackRequests,
			WarmHibernateFallbackTokens:   profile.WarmHibernateFallbackTokens,
		},
	})
}

func (h *Handler) handleUIForYou(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/for-you", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		ctx, timer := httpx.NewStageTimer(withRepoColorMemo(reqcache.WithSessionExtras(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context())))))
		r = r.WithContext(ctx)
		contextMode, err := h.reads().ContextModeParam(r)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		timer.Describe("context", contextMode)
		var data uiports.UIForYouData
		if h.deps.HasProjects && actor.UserID > 0 {
			data, err = h.deps.UI.GetForYouWithoutAlerts(r.Context(), actor)
		} else {
			data, err = h.deps.UI.GetForYou(r.Context(), actor)
		}
		timer.Mark("get_for_you")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		payload := h.BuildUIForYouJSON(r.Context(), actor, data)
		timer.Mark("build_json")
		unapprovedRepos := make([]httpx.ForYouUnapprovedRepoJSON, 0)
		unread := uiapp.NewUnreadParts(h.deps.Logger)
		unread.Add(payload.Unread...)
		if h.deps.LoadForYouUnapprovedRepositories != nil {
			repos, reposUnread := h.deps.LoadForYouUnapprovedRepositories(r.Context(), actor.UserID)
			unapprovedRepos = repos
			unread.Add(reposUnread...)
		}
		if h.deps.LoadForYouStructureRequests != nil {
			requests, requestsUnread := h.deps.LoadForYouStructureRequests(r.Context(), actor.UserID)
			payload.StructureRequests = requests
			unread.Add(requestsUnread...)
		}
		payload.Unread = unread.List()
		timer.Mark("unapproved_repos")
		payload.UnapprovedRepositories = unapprovedRepos
		filterForYouByContext(&payload, contextMode)
		payload.Badge = domain.ForYouBadge(forYouBadgeCounts(&payload))
		httpx.WriteJSON(w, http.StatusOK, payload)
		timer.Mark("write_json")
	})
}

func forYouBadgeCounts(payload *ForYouPayloadJSON) domain.ForYouBadgeCounts {
	autoDeparting, background := 0, 0
	for _, q := range payload.Questions {
		switch {
		case q.AutoDepartsAt != nil:
			autoDeparting++
		case q.Tier == apiv3.QuestionTierBackground:
			background++
		}
	}
	sessionEnds := 0
	for _, card := range payload.SessionEnds {
		if domain.SessionEndNeedsAttention(card.State) {
			sessionEnds++
		}
	}
	subscriptionRequests := 0
	for _, card := range payload.SubscriptionRequests {
		if card.State == apiv3.CredentialEntrustmentPending {
			subscriptionRequests++
		}
	}
	return domain.ForYouBadgeCounts{
		SessionEnds:            sessionEnds,
		SecretApprovals:        len(payload.SecretApprovals),
		Agreements:             len(payload.Agreements),
		SubscriptionRequests:   subscriptionRequests,
		Questions:              len(payload.Questions),
		AutoDepartingQuestions: autoDeparting,
		BackgroundQuestions:    background,
		Decks:                  len(payload.Decks),
		Compactions:            len(payload.Compactions),
		JoinRequests:           len(payload.JoinRequests),
		AbandonedHandoffs:      len(payload.AbandonedHandoffs),
		Permissions:            len(payload.Permissions),
		Disconnections:         len(payload.Disconnections),
		ProjectAlerts:          len(payload.ProjectAlerts),
		NewLogins:              len(payload.NewLogins),
		Enrollments:            len(payload.Enrollments),
		FactorChanges:          len(payload.FactorChanges),
		PendingAgentInvites:    len(payload.PendingAgentInvites),
		GatewayProposals:       len(payload.GatewayProposals),
		LaunchConsents:         len(payload.LaunchConsents),
		LaunchRefusals:         len(payload.LaunchRefusals),
		UnapprovedRepositories: len(payload.UnapprovedRepositories),
		StructureRequests:      len(payload.StructureRequests),
	}
}

func (h *Handler) handleUIOverview(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/overview", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		ctx, timer := httpx.NewStageTimer(reqcache.WithSessionExtras(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context()))))
		r = r.WithContext(ctx)
		windowH, err := parseOptionalWindowHours(r.URL.Query().Get("window_h"), 3)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		contextMode, err := h.reads().ContextModeParam(r)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		if windowH < 0 || windowH > 720 {
			httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"window_h must be between 0 and 720.",
				"Pass a valid window_h query parameter (e.g. 3, 24, 168, 720, or 0).",
				apiv3.FieldProblem{Name: "window_h", Problem: "must be between 0 and 720"},
			))
			return
		}
		windowHours := windowH
		timer.Describe("window_h", windowHours)
		payload, err := h.buildUIOverviewJSON(r.Context(), actor, windowH)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		unread := uiapp.NewUnreadParts(h.deps.Logger)
		unread.Add(payload.Unread...)
		h.addOverviewCrews(r.Context(), actor, &payload, unread)
		var teamVisible map[int64]bool
		if contextMode != domain.SpaceKeyAll {
			var teamsUnread []apiv3.UnreadPart
			teamVisible, teamsUnread = h.teamsVisibleUnder(r.Context(), actor.UserID, overviewTeamIDs(&payload), contextMode)
			unread.Add(teamsUnread...)
		}
		payload.Unread = unread.List()
		filterOverviewByContext(&payload, contextMode, teamVisible)
		h.addOverviewShades(r.Context(), actor.UserID, &payload)
		timer.Mark("assemble")
		httpx.WriteJSON(w, http.StatusOK, payload)
		timer.Mark("write_json")
	})
}

func (h *Handler) handleUINetwork(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/network", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		windowH, err := parseOptionalWindowHours(r.URL.Query().Get("window_h"), 24)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		res, err := h.deps.UI.GetNetwork(r.Context(), actor, windowH)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}

		machines := make([]NetworkMachine, 0, len(res.Graph.Machines))
		for _, m := range res.Graph.Machines {
			machines = append(machines, NetworkMachine{
				ID:             m.ID,
				Name:           m.Name,
				Kind:           domain.MachineKind(m.Kind),
				Online:         m.Online,
				ActiveSessions: m.ActiveSessions,
			})
		}
		sessions := make([]networkSession, 0, len(res.Graph.Sessions))
		for _, s := range res.Graph.Sessions {
			sessions = append(sessions, networkSession{
				ID:          s.ID,
				Code:        s.Code,
				Handle:      s.Handle,
				AgentName:   s.AgentName,
				AgentType:   s.AgentType,
				MachineID:   s.MachineID,
				MachineName: s.MachineName,
				Repo:        s.Repo,
				Role:        s.Role,
				LastSeenAt:  s.LastSeenAt.UTC().Format(time.RFC3339Nano),
			})
		}
		threads := make([]networkThread, 0, len(res.Graph.Threads))
		for _, th := range res.Graph.Threads {
			threads = append(threads, networkThread{
				ID:             th.ID,
				Subject:        th.Subject,
				State:          domain.ThreadState(th.State),
				MessageCount:   th.MessageCount,
				LastActivityAt: th.LastActivityAt.UTC().Format(time.RFC3339Nano),
			})
		}
		links := make([]networkLink, 0, len(res.Graph.Links))
		for _, l := range res.Graph.Links {
			links = append(links, networkLink{
				SourceType: l.SourceType,
				SourceID:   l.SourceID,
				TargetType: l.TargetType,
				TargetID:   l.TargetID,
				Kind:       domain.NetworkLinkKind(l.Kind),
				Weight:     l.Weight,
			})
		}

		httpx.WriteJSON(w, http.StatusOK, networkResponse{
			Machines:   machines,
			Sessions:   sessions,
			Threads:    threads,
			Links:      links,
			WindowH:    res.WindowHours,
			ServerTime: res.ServerTime.UTC().Format(time.RFC3339Nano),
		})
	})
}

func (h *Handler) handleUIActivity(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/activity", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		q := r.URL.Query()

		filter := uiports.UIActivityFilter{
			Action:     strings.TrimSpace(q.Get("action")),
			ObjectType: strings.TrimSpace(q.Get("object_type")),
		}
		if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
			n, err := strconv.Atoi(rawLimit)
			if err != nil || n <= 0 {
				httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
					apiv3.CodeInvalidField,
					"limit must be a positive integer.",
					"Pass a positive integer limit between 1 and 200.",
					apiv3.FieldProblem{Name: "limit", Problem: "must be a positive integer"},
				))
				return
			}
			filter.Limit = n
		}
		if rawSince := strings.TrimSpace(q.Get("since")); rawSince != "" {
			ts, err := time.Parse(time.RFC3339, rawSince)
			if err != nil {
				httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
					apiv3.CodeInvalidField,
					fmt.Sprintf("since %q is not a valid RFC3339 timestamp.", rawSince),
					"Pass an ISO-8601 / RFC3339 timestamp such as 2026-12-01T12:00:00Z.",
					apiv3.FieldProblem{Name: "since", Problem: "must be a valid RFC3339 timestamp"},
				))
				return
			}
			filter.Since = &ts
		}

		entries, err := h.deps.UI.ListActivity(r.Context(), actor, filter)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}

		items := make([]activityEntry, 0, len(entries))
		for _, e := range entries {
			var details any
			if len(e.Details) > 0 {
				_ = json.Unmarshal(e.Details, &details)
			}
			items = append(items, activityEntry{
				ID:             e.ID,
				At:             e.At.UTC().Format(time.RFC3339Nano),
				ActorKind:      domain.AuditActorKind(e.ActorKind),
				ActorUserID:    e.ActorUserID,
				ActorAgentID:   e.ActorAgentID,
				ActorSessionID: e.ActorSessionID,
				Action:         e.Action,
				ObjectType:     e.ObjectType,
				ObjectID:       e.ObjectID,
				Details:        details,
			})
		}

		httpx.WriteJSON(w, http.StatusOK, activityListResponse{
			Entries:    items,
			Items:      items,
			Count:      len(items),
			ServerTime: h.deps.Clock.Now().UTC().Format(time.RFC3339Nano),
		})
	})
}

func parseOptionalWindowHours(raw string, def int) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, nil
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"window_h must be an integer.",
			"Pass an integer number of hours (0 for all time, up to 720).",
			apiv3.FieldProblem{Name: "window_h", Problem: "must be an integer"},
		)
	}
	return v, nil
}
