package httpapi

import (
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
)

func (rt *Router) handleListServices(w http.ResponseWriter, r *http.Request) {
	if !rt.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var repoID *int64
	if raw := strings.TrimSpace(r.URL.Query().Get("repository_id")); raw != "" {
		id, err := httpx.ParsePositiveID(raw, "repository_id")
		if err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
		repoID = &id
	}
	state := r.URL.Query().Get("state")
	list, err := rt.deps.Projects.ListServices(r.Context(), actor, repoID, state)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := make([]serviceItemJSON, 0, len(list))
	for _, s := range list {
		items = append(items, serviceToJSON(s))
	}
	httpx.WriteJSON(w, http.StatusOK, servicesPayload{
		Items: items,
		Count: len(items),
	})
}

func (rt *Router) handleCreateService(w http.ResponseWriter, r *http.Request) {
	if !rt.requireProjectsService(w, r) {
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
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	svc, err := rt.deps.Projects.CreateServiceDraft(r.Context(), actor, app.CreateServiceInput{
		RepositoryID:   body.RepositoryID,
		PublicName:     body.PublicName,
		Description:    body.Description,
		AudienceKind:   body.AudienceKind,
		AudienceTarget: body.AudienceTarget,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, serviceToJSON(svc))
}

func (rt *Router) handlePublishService(w http.ResponseWriter, r *http.Request) {
	if !rt.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	svcID, err := httpx.ParsePositiveID(r.PathValue("service_id"), "service_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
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
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	svc, err := rt.deps.Projects.PublishService(r.Context(), actor, svcID, app.PublishServiceInput{
		Action:         body.Action,
		AudienceKind:   body.AudienceKind,
		AudienceTarget: body.AudienceTarget,
		PublicName:     body.PublicName,
		Description:    body.Description,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, serviceToJSON(svc))
}

func (rt *Router) handleListPublishedServicesCollector(w http.ResponseWriter, r *http.Request) {
	if !rt.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	list, err := rt.deps.Projects.ListPublishedServicesForCollector(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := make([]serviceItemJSON, 0, len(list))
	for _, s := range list {
		items = append(items, serviceToJSON(s))
	}
	httpx.WriteJSON(w, http.StatusOK, servicesPayload{
		Items: items,
		Count: len(items),
	})
}

func (rt *Router) handleWriteServiceExposure(w http.ResponseWriter, r *http.Request) {
	if !rt.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	svcID, err := httpx.ParsePositiveID(r.PathValue("service_id"), "service_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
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
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	svc, err := rt.deps.Projects.WriteServiceExposure(r.Context(), actor, svcID, app.ServiceExposureInput{
		Public:       body.Public,
		AuthRequired: body.AuthRequired,
		BindScope:    body.BindScope,
		Endpoints:    body.Endpoints,
		Notes:        body.Notes,
		MeasuredAt:   body.MeasuredAt,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, serviceToJSON(svc))
}

type serviceItemJSON interface {
	isServiceItemJSON()
}

type externalServiceJSON struct {
	ID             int64   `json:"id"`
	PublicName     string  `json:"public_name"`
	Description    string  `json:"description"`
	AudienceKind   string  `json:"audience_kind"`
	AudienceTarget string  `json:"audience_target"`
	State          string  `json:"state"`
	PublishedAt    *string `json:"published_at"`
	Own            bool    `json:"own"`
}

func (externalServiceJSON) isServiceItemJSON() {}

type ownServiceJSON struct {
	ID                    int64                        `json:"id"`
	RepositoryID          int64                        `json:"repository_id"`
	RepositoryDisplayName string                       `json:"repository_display_name"`
	PublicName            string                       `json:"public_name"`
	Description           string                       `json:"description"`
	AudienceKind          string                       `json:"audience_kind"`
	AudienceTarget        string                       `json:"audience_target"`
	State                 string                       `json:"state"`
	Exposure              *domain.ServiceExposure      `json:"exposure"`
	ExposureMeasuredAt    *string                      `json:"exposure_measured_at"`
	ExposureMeasuredBy    *string                      `json:"exposure_measured_by"`
	ExposureAudit         *domain.ServiceExposureAudit `json:"exposure_audit"`
	CreatedAt             string                       `json:"created_at"`
	CreatedBy             string                       `json:"created_by"`
	UpdatedAt             string                       `json:"updated_at"`
	PublishedAt           *string                      `json:"published_at"`
	PublishedBy           *string                      `json:"published_by"`
	WithdrawnAt           *string                      `json:"withdrawn_at"`
	WithdrawnBy           *string                      `json:"withdrawn_by"`
	Own                   bool                         `json:"own"`
}

func (ownServiceJSON) isServiceItemJSON() {}

type servicesPayload struct {
	Items []serviceItemJSON `json:"items"`
	Count int               `json:"count"`
}

// -- JSON serializers --------------------------------------------------------

func serviceToJSON(s domain.PublishedService) serviceItemJSON {
	if s.External {
		return externalServiceJSON{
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
	return ownServiceJSON{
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
