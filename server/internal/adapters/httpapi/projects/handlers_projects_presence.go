package projects

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *handler) handleWritePresence(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	machine := strings.TrimSpace(r.PathValue("machine"))
	var body struct {
		Path      string `json:"path"`
		Role      string `json:"role"`
		Confirmed bool   `json:"confirmed"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.WritePresence(r.Context(), actor, repoID, machine, body.Path, body.Role, body.Confirmed)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleWriteMeasuredPresence(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	machine := strings.TrimSpace(r.PathValue("machine"))
	var body struct {
		SystemdUnits  []string `json:"systemd_units"`
		Timers        []string `json:"timers"`
		K3sNamespaces []string `json:"k3s_namespaces"`
		Ports         []any    `json:"ports"`
		Domains       []string `json:"domains"`
		Path          string   `json:"path"`
		MeasuredAt    string   `json:"measured_at"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	ports := make([]string, 0, len(body.Ports))
	for i, raw := range body.Ports {
		switch v := raw.(type) {
		case string:
			ports = append(ports, v)
		case float64:
			ports = append(ports, strconv.FormatInt(int64(v), 10))
		default:
			httpx.WriteError(w, r, h.logger, domain.InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("ports[%d] must be a string or integer.", i),
				"Provide port numbers as integers or strings.",
			))
			return
		}
	}
	view, err := h.svc.WriteMeasuredPresence(r.Context(), actor, repoID, machine, projectsapp.MeasuredPresenceInput{
		SystemdUnits:  body.SystemdUnits,
		Timers:        body.Timers,
		K3sNamespaces: body.K3sNamespaces,
		Ports:         ports,
		Domains:       body.Domains,
		Path:          body.Path,
		MeasuredAt:    body.MeasuredAt,
	})
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handlePushDrifts(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var body struct {
		Machine string `json:"machine"`
		Drifts  []struct {
			RepositoryID *int64          `json:"repository_id"`
			CanonicalKey string          `json:"canonical_key"`
			DisplayName  string          `json:"display_name"`
			Path         string          `json:"path"`
			Kind         string          `json:"kind"`
			Subject      string          `json:"subject"`
			Fingerprint  string          `json:"fingerprint"`
			Summary      string          `json:"summary"`
			Details      json.RawMessage `json:"details"`
			DetectedAt   string          `json:"detected_at"`
		} `json:"drifts"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	inputs := make([]domain.DriftInput, 0, len(body.Drifts))
	for _, d := range body.Drifts {
		input := domain.DriftInput{
			RepositoryID: d.RepositoryID,
			CanonicalKey: d.CanonicalKey,
			DisplayName:  d.DisplayName,
			Path:         d.Path,
			Kind:         d.Kind,
			Subject:      d.Subject,
			Fingerprint:  d.Fingerprint,
			Summary:      d.Summary,
			DetectedAt:   d.DetectedAt,
		}
		if len(d.Details) > 0 {
			if err := json.Unmarshal(d.Details, &input.Details); err != nil {
				httpx.WriteError(w, r, h.logger, domain.InvalidInput(
					apiv3.CodeInvalidField,
					"Request body is not valid JSON.",
					"Send a valid JSON object matching the API contract.",
				).WithCause(err))
				return
			}
		}
		inputs = append(inputs, input)
	}
	res, err := h.svc.PushDrifts(r.Context(), actor, projectsapp.PushDriftsInput{
		Machine: body.Machine,
		Drifts:  inputs,
	})
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	items := make([]httpx.PushDriftsItem, 0, len(res.Items))
	for _, it := range res.Items {
		if it.Drift != nil {
			items = append(items, httpx.DriftPushItemJSON{
				DriftJSON:   driftToJSON(*it.Drift),
				DisplayName: it.DisplayName,
				DriftID:     it.Drift.ID,
				Status:      it.Status,
			})
		} else {
			items = append(items, httpx.DriftPushNoDriftJSON{
				Fingerprint: it.Fingerprint,
				Status:      it.Status,
			})
		}
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.PushDriftsPayload{
		Machine:      res.Machine,
		Created:      res.Created,
		Deduplicated: res.Deduplicated,
		Ignored:      res.Ignored,
		Recorded:     res.Created + res.Deduplicated,
		Items:        items,
	})
}

func (h *handler) handleSetMandate(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body struct {
		Scope      string `json:"scope"`
		Exceptions string `json:"exceptions"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.SetMandate(r.Context(), actor, repoID, body.Scope, body.Exceptions)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleRevokeMandate(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.RevokeMandate(r.Context(), actor, repoID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func presenceToJSON(p domain.RepositoryPresence) httpx.PresenceJSON {
	measured := p.Measured
	return httpx.PresenceJSON{
		ID:            p.ID,
		RepositoryID:  p.RepositoryID,
		MachineID:     p.MachineID,
		Machine:       p.MachineName,
		Path:          p.Path,
		Role:          p.Role,
		ArchivedAt:    httpx.NullableTimeStr(p.ArchivedAt),
		UpdatedAt:     p.UpdatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedBy:     p.UpdatedBy,
		Measured:      &measured,
		MachineOnline: p.MachineOnline,
	}
}

func driftToJSON(d domain.RepositoryDrift) httpx.DriftJSON {
	return httpx.DriftJSON{
		ID:           d.ID,
		RepositoryID: d.RepositoryID,
		MachineID:    d.MachineID,
		Machine:      d.MachineName,
		Fingerprint:  d.Fingerprint,
		Kind:         domain.DriftKind(d.Kind),
		Subject:      d.Subject,
		Summary:      d.Summary,
		Details:      httpx.RawJSONOrNull(d.Details),
		DetectedAt:   d.DetectedAt.UTC().Format(time.RFC3339Nano),
		ResolvedAt:   httpx.NullableTimeStr(d.ResolvedAt),
		ResolvedBy:   httpx.NullableStrPtr(d.ResolvedBy),
		Resolution:   httpx.NullableStrPtr(d.Resolution),
	}
}

func mandateToJSON(m domain.RepositoryMandate) httpx.MandateJSON {
	return httpx.MandateJSON{
		ID:         m.ID,
		Scope:      m.Scope,
		Exceptions: m.Exceptions,
		GrantedAt:  m.GrantedAt.UTC().Format(time.RFC3339Nano),
		GrantedBy:  m.GrantedBy,
		RevokedAt:  httpx.NullableTimeStr(m.RevokedAt),
		RevokedBy:  httpx.NullableStrPtr(m.RevokedBy),
		Active:     m.RevokedAt == nil,
	}
}
