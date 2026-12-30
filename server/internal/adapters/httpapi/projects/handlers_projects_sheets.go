package projects

import (
	"encoding/json"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type sheetWriteBody struct {
	_                struct{}                `api:"name=SheetWriteIn"`
	BaseVersion      *int                    `json:"base_version" api:"min=0.0"`
	Title            string                  `json:"title" api:"max=160,default="`
	Mission          string                  `json:"mission" api:"max=400,default="`
	Purpose          string                  `json:"purpose" api:"max=8000,default="`
	WhatToAsk        []string                `json:"what_to_ask"`
	Responsibilities string                  `json:"responsibilities" api:"max=8000,default="`
	OutOfScope       []string                `json:"out_of_scope"`
	Status           string                  `json:"status" api:"max=20,default=active"`
	References       []domain.ReferenceEntry `json:"references"`
	ProjectKey       *string                 `json:"project_key" api:"null,max=40"`
	Reason           string                  `json:"reason" api:"max=300,default="`
	// Git remote URL; changes the project's canonical key.
	Remote string `json:"remote"`
	// New name of the project; refused when another project has it.
	DisplayName      string  `json:"display_name" api:"max=200,default="`
	LastingKnowledge *string `json:"lasting_knowledge" api:"null,max=300"`
}

func (b sheetWriteBody) toInput() projectsapp.SheetWriteInput {
	return projectsapp.SheetWriteInput{
		BaseVersion:      b.BaseVersion,
		Title:            b.Title,
		Mission:          b.Mission,
		Purpose:          b.Purpose,
		WhatToAsk:        b.WhatToAsk,
		Responsibilities: b.Responsibilities,
		OutOfScope:       b.OutOfScope,
		Status:           b.Status,
		References:       b.References,
		ProjectKey:       b.ProjectKey,
		Reason:           b.Reason,
		Remote:           b.Remote,
		DisplayName:      b.DisplayName,
		LastingKnowledge: b.LastingKnowledge,
	}
}

// decodeSheetWriteBody reads a sheet write and refuses every field a sheet
// write does not accept, naming all of them and the accepted ones. A known
// field that changes elsewhere is told where. Nothing is persisted before
// this returns, so a refused body writes nothing.
func decodeSheetWriteBody(w http.ResponseWriter, r *http.Request) (sheetWriteBody, error) {
	var raw map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &raw, httpx.DefaultMaxJSONBytes); err != nil {
		return sheetWriteBody{}, err
	}
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	if unknown := apiv3.SheetWriteUnknownFields(keys); len(unknown) > 0 {
		why, whatToDo, fields := apiv3.SheetWriteRefusal(unknown)
		return sheetWriteBody{}, domain.InvalidInput(apiv3.CodeInvalidFields, why, whatToDo, fields...)
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return sheetWriteBody{}, domain.InvalidInput(apiv3.CodeInvalidField,
			"Request body is not valid JSON.",
			"Send a valid JSON object matching the API contract.",
		)
	}
	var body sheetWriteBody
	if err := json.Unmarshal(encoded, &body); err != nil {
		return sheetWriteBody{}, domain.InvalidInput(apiv3.CodeInvalidField,
			"Request body is not valid JSON.",
			"Send a valid JSON object matching the API contract.",
		)
	}
	return body, nil
}

func (h *handler) handleWriteSheet(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	body, err := decodeSheetWriteBody(w, r)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.WriteSheet(r.Context(), actor, repoID, body.toInput())
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleCheckSheet(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	body, err := decodeSheetWriteBody(w, r)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	issues, err := h.svc.CheckSheet(r.Context(), actor, repoID, body.toInput())
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.CheckSheetPayload{
		OK:     len(issues) == 0,
		Issues: issues,
	})
}

func (h *handler) handleVerifySheet(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.VerifySheet(r.Context(), actor, repoID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleDisputeSheet(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body disputeSheetBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.DisputeSheet(r.Context(), actor, repoID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleDeclareSame(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var body declareSameBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	if body.FirstRepositoryID <= 0 || body.SecondRepositoryID <= 0 {
		httpx.WriteError(w, r, h.logger, domain.InvalidInput(apiv3.CodeInvalidField, "first_repository_id and second_repository_id must be positive integers.", "Provide two valid repository IDs."))
		return
	}
	res, err := h.svc.DeclareSame(r.Context(), actor, body.FirstRepositoryID, body.SecondRepositoryID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	targetJSON := h.projectViewJSON(r.Context(), res.Target)
	sourceJSON := h.projectViewJSON(r.Context(), res.Source)
	httpx.WriteJSON(w, http.StatusOK, httpx.DeclareSamePayload{
		MergeID:             res.Merge.ID,
		TargetRepository:    targetJSON,
		SourceRepository:    sourceJSON,
		Kept:                targetJSON,
		AbsorbedID:          res.Source.Repository.ID,
		AbsorbedDisplayName: res.Source.Repository.DisplayName,
		TransferredAliases:  httpx.NonNilStrings(res.Merge.TransferredAliases),
	})
}

func (h *handler) handleUnmergeProject(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	res, err := h.svc.UnmergeProject(r.Context(), actor, repoID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	targetJSON := h.projectViewJSON(r.Context(), res.Target)
	sourceJSON := h.projectViewJSON(r.Context(), res.Source)
	httpx.WriteJSON(w, http.StatusOK, httpx.UnmergePayload{
		MergeID:          res.Merge.ID,
		Reverted:         true,
		TargetRepository: targetJSON,
		SourceRepository: sourceJSON,
		Restored:         sourceJSON,
	})
}

func (h *handler) handleListVersions(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	versions, err := h.svc.ListVersions(r.Context(), actor, repoID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	items := make([]httpx.SheetVersionJSON, 0, len(versions))
	for _, v := range versions {
		items = append(items, SheetVersionToJSON(v))
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListVersionsPayload{
		RepositoryID: repoID,
		Versions:     items,
		Items:        items,
		Count:        len(items),
	})
}

func (h *handler) handleGetVersion(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	verID, err := httpx.ParsePositiveInt(r.PathValue("version"), "version")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	v, err := h.svc.GetVersion(r.Context(), actor, repoID, verID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, SheetVersionToJSON(v))
}

func (h *handler) handleRestoreVersion(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	verID, err := httpx.ParsePositiveInt(r.PathValue("version"), "version")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body restoreVersionBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.RestoreVersion(r.Context(), actor, repoID, verID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleResolveAlert(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	alertID, err := httpx.ParsePositiveID(r.PathValue("alert_id"), "alert_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body resolveAlertBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	alert, err := h.svc.ResolveAlert(r.Context(), actor, alertID, body.Action, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, alertToJSON(alert))
}

// -- Thread sheet handlers ---------------------------------------------------

func (h *handler) handleListThreadSheets(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	res, err := h.svc.ListThreadSheets(r.Context(), actor, threadID, false)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	items := make([]domain.ShowableSheet, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, it.Sheet)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ThreadSheetsPayload{
		ThreadID: res.ThreadID,
		Items:    items,
		Sheets:   items,
		Count:    len(items),
		Unread:   res.Unread,
	})
}

func (h *handler) handleUIListThreadSheets(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	if ref := domain.CheckHumanOperatorOnly(actor, apiv3.CodeNotOperator, "Operator authentication is required.", "Sign in via the web interface."); ref != nil {
		httpx.WriteError(w, r, h.logger, ref)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	res, err := h.svc.ListThreadSheets(r.Context(), actor, threadID, true)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	items := make([]httpx.ThreadSheetItemJSON, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, httpx.ThreadSheetItemJSON{
			RepositoryID:       it.RepositoryID,
			DisplayName:        it.DisplayName,
			State:              domain.ThreadSheetState(it.State),
			CanManage:          it.CanManage,
			ShowableOutside:    it.ShowableOutside,
			NeedsHumanApproval: it.NeedsHumanApproval,
			DecidedAt:          httpx.NullableTimeStr(it.DecidedAt),
			DecidedBy:          httpx.NullableStrPtr(it.DecidedBy),
			Sheet:              it.Sheet,
			Unread:             it.Unread,
		})
	}
	payload := httpx.UiThreadSheetsPayload{
		ThreadID: res.ThreadID,
		Items:    items,
		Sheets:   items,
		Count:    len(items),
		Unread:   res.Unread,
	}
	if res.SharedWithThirdParty != nil {
		payload.SharedWithThirdParty = res.SharedWithThirdParty
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func (h *handler) handleUISetThreadSheetVisibility(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body threadSheetVisibilityBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	vis, err := h.svc.SetThreadSheetVisibility(r.Context(), actor, threadID, repoID, body.Action)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ThreadSheetVisibilityPayload{
		ThreadID:     vis.ThreadID,
		RepositoryID: vis.RepositoryID,
		State:        domain.ThreadSheetState(vis.State),
		DecidedAt:    vis.DecidedAt.UTC().Format(time.RFC3339Nano),
		DecidedBy:    vis.DecidedBy,
	})
}

// SheetVersionToJSON converts a domain.RepositorySheetVersion to its wire DTO.
func SheetVersionToJSON(v domain.RepositorySheetVersion) httpx.SheetVersionJSON {
	return httpx.SheetVersionJSON{
		ID:               v.ID,
		RepositoryID:     v.RepositoryID,
		Version:          v.Version,
		Title:            v.Title,
		Mission:          v.Mission,
		Purpose:          v.Purpose,
		WhatToAsk:        httpx.NonNilStrings(v.WhatToAsk),
		Responsibilities: v.Responsibilities,
		OutOfScope:       httpx.NonNilStrings(v.OutOfScope),
		Status:           domain.ProjectStatus(v.Status),
		References:       v.References,
		ProjectKey:       v.ProjectKey,
		LastingKnowledge: v.LastingKnowledge,
		AuthorKind:       domain.SheetAuthorKind(v.AuthorKind),
		AuthorLabel:      v.AuthorLabel,
		Reason:           v.Reason,
		PreflightOK:      v.PreflightOK,
		PreflightIssues:  v.PreflightIssues,
		RestoredFrom:     v.RestoredFrom,
		CreatedAt:        v.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func alertToJSON(a domain.RepositoryAlert) httpx.AlertJSON {
	return httpx.AlertJSON{
		ID:           a.ID,
		RepositoryID: a.RepositoryID,
		Kind:         domain.RepositoryAlertKind(a.Kind),
		BaseVersion:  a.BaseVersion,
		NewVersion:   a.NewVersion,
		ActorLabel:   a.ActorLabel,
		Reason:       a.Reason,
		Diff:         httpx.SheetDiffEntriesJSON(a.Diff),
		CreatedAt:    a.CreatedAt.UTC().Format(time.RFC3339Nano),
		ResolvedAt:   httpx.NullableTimeStr(a.ResolvedAt),
		ResolvedBy:   httpx.NullableStrPtr(a.ResolvedBy),
		Resolution:   httpx.NullableStrPtr(a.Resolution),
	}
}
