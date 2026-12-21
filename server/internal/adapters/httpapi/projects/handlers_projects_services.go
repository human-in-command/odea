package projects

import (
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/domain"
)

func (h *handler) handleListServices(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var repoID *int64
	if raw := strings.TrimSpace(r.URL.Query().Get("repository_id")); raw != "" {
		id, err := httpx.ParsePositiveID(raw, "repository_id")
		if err != nil {
			httpx.WriteError(w, r, h.logger, err)
			return
		}
		repoID = &id
	}
	state := r.URL.Query().Get("state")
	list, err := h.svc.ListServices(r.Context(), actor, repoID, state)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	items := make([]httpx.ServiceItemJSON, 0, len(list))
	for _, s := range list {
		items = append(items, serviceToJSON(s))
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ServicesPayload{
		Items: items,
		Count: len(items),
	})
}

func (h *handler) handleCreateService(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var body struct {
		RepositoryID   int64  `json:"repository_id"`
		PublicName     string `json:"public_name"`
		Description    string `json:"description"`
		AudienceKind   string `json:"audience_kind"`
		AudienceTarget string `json:"audience_target"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	svc, err := h.svc.CreateServiceDraft(r.Context(), actor, projectsapp.CreateServiceInput{
		RepositoryID:   body.RepositoryID,
		PublicName:     body.PublicName,
		Description:    body.Description,
		AudienceKind:   body.AudienceKind,
		AudienceTarget: body.AudienceTarget,
	})
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, serviceToJSON(svc))
}

func (h *handler) handlePublishService(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	svcID, err := httpx.ParsePositiveID(r.PathValue("service_id"), "service_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body struct {
		Action         string  `json:"action"`
		AudienceKind   *string `json:"audience_kind"`
		AudienceTarget *string `json:"audience_target"`
		PublicName     *string `json:"public_name"`
		Description    *string `json:"description"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	svc, err := h.svc.PublishService(r.Context(), actor, svcID, projectsapp.PublishServiceInput{
		Action:         body.Action,
		AudienceKind:   body.AudienceKind,
		AudienceTarget: body.AudienceTarget,
		PublicName:     body.PublicName,
		Description:    body.Description,
	})
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, serviceToJSON(svc))
}

func (h *handler) handleListPublishedServicesCollector(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	list, err := h.svc.ListPublishedServicesForCollector(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	items := make([]httpx.ServiceItemJSON, 0, len(list))
	for _, s := range list {
		items = append(items, serviceToJSON(s))
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ServicesPayload{
		Items: items,
		Count: len(items),
	})
}

func (h *handler) handleWriteServiceExposure(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	svcID, err := httpx.ParsePositiveID(r.PathValue("service_id"), "service_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body struct {
		Public       bool     `json:"public"`
		AuthRequired bool     `json:"auth_required"`
		BindScope    string   `json:"bind_scope"`
		Endpoints    []string `json:"endpoints"`
		Notes        string   `json:"notes"`
		MeasuredAt   string   `json:"measured_at"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	svc, err := h.svc.WriteServiceExposure(r.Context(), actor, svcID, projectsapp.ServiceExposureInput{
		Public:       body.Public,
		AuthRequired: body.AuthRequired,
		BindScope:    body.BindScope,
		Endpoints:    body.Endpoints,
		Notes:        body.Notes,
		MeasuredAt:   body.MeasuredAt,
	})
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, serviceToJSON(svc))
}

// -- JSON serializers --------------------------------------------------------

func serviceToJSON(s domain.PublishedService) httpx.ServiceItemJSON {
	if s.External {
		return httpx.ExternalServiceJSON{
			ID:             s.ID,
			PublicName:     s.PublicName,
			Description:    s.Description,
			AudienceKind:   s.AudienceKind,
			AudienceTarget: s.AudienceTarget,
			State:          s.State,
			PublishedAt:    httpx.NullableTimeStr(s.PublishedAt),
			Own:            false,
		}
	}
	return httpx.OwnServiceJSON{
		ID:                    s.ID,
		RepositoryID:          s.RepositoryID,
		RepositoryDisplayName: s.RepositoryDisplayName,
		PublicName:            s.PublicName,
		Description:           s.Description,
		AudienceKind:          s.AudienceKind,
		AudienceTarget:        s.AudienceTarget,
		State:                 s.State,
		Exposure:              s.Exposure,
		ExposureMeasuredAt:    httpx.NullableTimeStr(s.ExposureMeasuredAt),
		ExposureMeasuredBy:    httpx.NullableStrPtr(s.ExposureMeasuredBy),
		ExposureAudit:         s.ExposureAudit,
		CreatedAt:             s.CreatedAt.UTC().Format(time.RFC3339Nano),
		CreatedBy:             s.CreatedBy,
		UpdatedAt:             s.UpdatedAt.UTC().Format(time.RFC3339Nano),
		PublishedAt:           httpx.NullableTimeStr(s.PublishedAt),
		PublishedBy:           httpx.NullableStrPtr(s.PublishedBy),
		WithdrawnAt:           httpx.NullableTimeStr(s.WithdrawnAt),
		WithdrawnBy:           httpx.NullableStrPtr(s.WithdrawnBy),
		Own:                   true,
	}
}
