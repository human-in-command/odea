package machines

import (
	"context"
	"errors"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// ForYouUnapprovedRepoJSON is one unapproved repository card in For You.
type ForYouUnapprovedRepoJSON = httpx.ForYouUnapprovedRepoJSON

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
		DecidedBy:      domain.ActorAuthorLabel(actor),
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
	if h.deps.EventBus != nil {
		ch := httpx.UIUserEventChannel(ownerUserID)
		// The payload holds strings only: it cannot fail to encode.
		ev, _ := ports.NewEvent(domain.LiveRepositoryApprovalRequested{
			Machine:     machineName,
			Key:         key,
			Path:        rawPath,
			Name:        name,
			Tool:        tool,
			RequestedAt: requestedAt.Format(time.RFC3339Nano),
		}, ch, requestedAt)
		_ = h.deps.EventBus.Publish(ctx, ch, ev)
	}
}

// LoadForYouUnapprovedRepositories returns the repositories whose owner was asked
// to approve them, across all non-retired machines owned by ownerUserID. It
// excludes repositories that are confirmed, excluded, under a confirmed
// trusted_root, or in ignored_repositories. An unreadable project index hides
// every repository under a space filter and is named in the returned parts.
func (h *Handler) LoadForYouUnapprovedRepositories(ctx context.Context, ownerUserID int64) ([]ForYouUnapprovedRepoJSON, []apiv3.UnreadPart) {
	out := make([]ForYouUnapprovedRepoJSON, 0)
	if h.deps.Machines == nil || ownerUserID <= 0 {
		return out, nil
	}

	res, err := h.deps.Machines.ListUnapprovedRepositories(ctx, ownerUserID)
	unread := machinesapp.NewUnreadParts(h.deps.Logger)
	if !unread.Read(ctx, apiv3.UnreadPartMachineChoices, err) {
		return out, unread.List()
	}
	if len(res.Candidates) == 0 {
		return out, nil
	}

	projIdx, idxErr := h.deps.LoadProjectIndex(ctx, ownerUserID)
	if !unread.Read(ctx, apiv3.UnreadPartProjectIndex, idxErr) {
		projIdx = nil
	}
	for _, c := range res.Candidates {
		spaceSet := domain.SpaceSet{Keys: []string{}}
		if idxErr != nil {
			spaceSet = domain.SpaceSet{Unreadable: true}
		} else if p, ok := projIdx.Resolve(domain.SessionProjectInput{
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
	return out, unread.List()
}

func unapprovedRepoToJSON(c machinesapp.UnapprovedRepoCandidate, spaceSet domain.SpaceSet) ForYouUnapprovedRepoJSON {
	return ForYouUnapprovedRepoJSON{
		AllSpaces:   spaceSet.AllSpaces,
		Key:         c.Key,
		Machine:     c.Machine,
		MachineID:   c.MachineID,
		Name:        c.Name,
		Path:        c.Path,
		RequestedAt: c.RequestedAt.UTC().Format(time.RFC3339Nano),
		Spaces:      httpx.NonNilStrings(spaceSet.Keys),
		Tools:       httpx.NonNilStrings(c.Tools),
	}
}
