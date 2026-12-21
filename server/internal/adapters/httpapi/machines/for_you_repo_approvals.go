package machines

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type refusedRepoKey struct {
	machineID int64
	key       string
}

type refusedRepoRecord struct {
	machineID   int64
	key         string
	path        string
	name        string
	tool        string
	requestedAt time.Time
}

type refusedRepoStore struct {
	mu      sync.RWMutex
	entries map[refusedRepoKey]refusedRepoRecord
}

func newRefusedRepoStore() *refusedRepoStore {
	return &refusedRepoStore{
		entries: make(map[refusedRepoKey]refusedRepoRecord),
	}
}

func (s *refusedRepoStore) record(rec refusedRepoRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := refusedRepoKey{machineID: rec.machineID, key: rec.key}
	if prev, ok := s.entries[k]; ok {
		if rec.path == "" {
			rec.path = prev.path
		}
		if rec.name == "" {
			rec.name = prev.name
		}
		if rec.tool == "" {
			rec.tool = prev.tool
		}
	}
	s.entries[k] = rec
}

func (s *refusedRepoStore) listAll() []machinesapp.PendingRefusedRepo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]machinesapp.PendingRefusedRepo, 0, len(s.entries))
	for _, rec := range s.entries {
		out = append(out, machinesapp.PendingRefusedRepo{
			MachineID:   rec.machineID,
			Key:         rec.key,
			Path:        rec.path,
			Name:        rec.name,
			Tool:        rec.tool,
			RequestedAt: rec.requestedAt,
		})
	}
	return out
}

func (s *refusedRepoStore) remove(machineID int64, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, refusedRepoKey{machineID: machineID, key: key})
}

func refusalDetailString(ref *domain.Refusal, key string) string {
	if ref == nil || ref.Details == nil {
		return ""
	}
	v, ok := ref.Details[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

// repoApprovalRequestedEvent is published on repository.approval_requested when
// a launch refusal records an unapproved repository. All fields are always
// present.
type repoApprovalRequestedEvent struct {
	Key         string `json:"key"`
	Machine     string `json:"machine"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	RequestedAt string `json:"requested_at"`
	Tool        string `json:"tool"`
}

// ForYouUnapprovedRepoJSON is one unapproved repository card in For You.
// requested_at is null when no spawn refusal has been recorded; tools and
// spaces are always [], never null.
type ForYouUnapprovedRepoJSON struct {
	AllSpaces   bool     `json:"all_spaces"`
	Key         string   `json:"key"`
	Machine     string   `json:"machine"`
	MachineID   int64    `json:"machine_id"`
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	RequestedAt *string  `json:"requested_at"`
	Spaces      []string `json:"spaces"`
	Tools       []string `json:"tools"`
}

// SpaceSet returns the project space membership of this unapproved repository card.
func (r ForYouUnapprovedRepoJSON) SpaceSet() domain.SpaceSet {
	return domain.SpaceSet{Keys: r.Spaces, AllSpaces: r.AllSpaces}
}

func extractRepoRefusalInput(
	actor domain.Actor,
	reqMachine, reqTool, reqRepo, reqCWD string,
	ref *domain.Refusal,
	now time.Time,
) machinesapp.RepoApprovalRefusalInput {
	machineName := strings.TrimSpace(reqMachine)
	tool := strings.TrimSpace(reqTool)
	rawPath := strings.TrimSpace(reqCWD)
	repoName := strings.TrimSpace(reqRepo)

	if ref.Details != nil {
		if v := refusalDetailString(ref, "machine"); v != "" {
			machineName = v
		}
		if v := refusalDetailString(ref, "tool"); v != "" {
			tool = v
		}
		if v := refusalDetailString(ref, "path"); v != "" {
			rawPath = v
		} else if v := refusalDetailString(ref, "key"); v != "" {
			rawPath = v
		}
		if v := refusalDetailString(ref, "repository"); v != "" {
			repoName = v
		}
	}
	return machinesapp.RepoApprovalRefusalInput{
		ActorUserID:    actor.UserID,
		ActorMachineID: actor.MachineID,
		MachineName:    machineName,
		Tool:           tool,
		RepoName:       repoName,
		RawPath:        rawPath,
		Now:            now,
	}
}

// RecordRepositoryApprovalRefusal surfaces a repository_not_approved refusal
// immediately in "For You" without waiting for the next periodic connector scan
// and without overwriting any existing confirmed or excluded inventory choice.
func (h *Handler) RecordRepositoryApprovalRefusal(
	ctx context.Context,
	actor domain.Actor,
	reqMachine, reqTool, reqRepo, reqCWD string,
	err error,
) {
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeRepositoryNotApproved {
		return
	}
	if h.deps.Machines == nil {
		return
	}

	in := extractRepoRefusalInput(actor, reqMachine, reqTool, reqRepo, reqCWD, ref, h.deps.Clock.Now().UTC())
	res, recErr := h.deps.Machines.RecordRepositoryApprovalRefusal(ctx, in)
	if recErr != nil || !res.Recorded {
		return
	}

	h.recordAndPublishRepoApprovalRequested(ctx, res.OwnerUserID, res.MachineID, res.MachineName, res.Key, res.Path, res.Name, res.Tool, res.RequestedAt)
}

func (h *Handler) recordAndPublishRepoApprovalRequested(
	ctx context.Context,
	ownerUserID, machineID int64,
	machineName, key, rawPath, name, tool string,
	requestedAt time.Time,
) {
	// Record in-memory so GET /api/v3/ui/for-you sees the request immediately
	// even if no installation row exists yet for the tool.
	h.refusedRepos.record(refusedRepoRecord{
		machineID:   machineID,
		key:         key,
		path:        rawPath,
		name:        name,
		tool:        tool,
		requestedAt: requestedAt,
	})

	// Wake the owner's UI SSE stream so the approval card appears immediately.
	if h.deps.EventBus != nil {
		payload, _ := json.Marshal(repoApprovalRequestedEvent{
			Machine:     machineName,
			Key:         key,
			Path:        rawPath,
			Name:        name,
			Tool:        tool,
			RequestedAt: requestedAt.Format(time.RFC3339Nano),
		})
		ch := httpx.UIUserEventChannel(ownerUserID)
		_ = h.deps.EventBus.Publish(ctx, ch, ports.Event{
			Type:       "repository.approval_requested",
			Channel:    ch,
			Payload:    payload,
			OccurredAt: requestedAt,
		})
	}
}

// LoadForYouUnapprovedRepositories returns unapproved repositories across all
// non-retired machines owned by ownerUserID, excluding repositories that are
// confirmed, excluded, under a confirmed trusted_root, or in ignored_repositories.
func (h *Handler) LoadForYouUnapprovedRepositories(ctx context.Context, ownerUserID int64) []ForYouUnapprovedRepoJSON {
	out := make([]ForYouUnapprovedRepoJSON, 0)
	if h.deps.Machines == nil || ownerUserID <= 0 {
		return out
	}

	res := h.deps.Machines.ListUnapprovedRepositories(ctx, ownerUserID, h.refusedRepos.listAll())
	for _, k := range res.StaleRefusedKeys {
		h.refusedRepos.remove(k.MachineID, k.Key)
	}
	if len(res.Candidates) == 0 {
		return out
	}

	projIdx := h.deps.LoadProjectIndex(ctx, ownerUserID)
	for _, c := range res.Candidates {
		spaceSet := domain.SpaceSet{Keys: []string{}}
		if p, ok := projIdx.Resolve(domain.SessionProjectInput{
			CWD:       c.Path,
			AgentRepo: c.Name,
			MachineID: c.MachineID,
		}); ok {
			spaceSet = domain.SpaceSet{
				Keys:      domain.UnionSpaceKeys([][]string{p.Spaces}),
				AllSpaces: p.AllSpaces,
			}
		}
		out = append(out, unapprovedRepoToJSON(c, spaceSet))
	}
	return out
}

func unapprovedRepoToJSON(c machinesapp.UnapprovedRepoCandidate, spaceSet domain.SpaceSet) ForYouUnapprovedRepoJSON {
	var reqAt *string
	if c.RequestedAt != nil && !c.RequestedAt.IsZero() {
		reqAt = httpx.NullableTimeStr(c.RequestedAt)
	}
	return ForYouUnapprovedRepoJSON{
		AllSpaces:   spaceSet.AllSpaces,
		Key:         c.Key,
		Machine:     c.Machine,
		MachineID:   c.MachineID,
		Name:        c.Name,
		Path:        c.Path,
		RequestedAt: reqAt,
		Spaces:      httpx.NonNilStrings(spaceSet.Keys),
		Tools:       httpx.NonNilStrings(c.Tools),
	}
}
