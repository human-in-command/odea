package launch

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type sessionPathCandidate struct {
	id     int64
	handle string
	code   string
	role   string
	byCode bool
	isLive bool
}

func splitSessionPathRef(ref string) (handle, code string) {
	handle, code = "", ref
	if idx := strings.IndexByte(ref, '#'); idx >= 0 {
		handle = strings.TrimSpace(ref[:idx])
		code = strings.TrimSpace(ref[idx+1:])
	}
	return handle, code
}

func ambiguousSessionRoleError(code string, byRole []sessionPathCandidate) error {
	items := make([]string, 0, len(byRole))
	for _, c := range byRole {
		items = append(items, fmt.Sprintf("%s#%s %q", c.handle, c.code, c.role))
	}
	return domain.Conflict(
		apiv3.CodeSessionAmbiguous,
		fmt.Sprintf("Role %q matches %d live sessions.", code, len(byRole)),
		"Address one session with its #<code>: "+strings.Join(items, ", ")+".",
	)
}

func (h *Handler) loadSessionPathCandidates(ctx context.Context, actor domain.Actor, ref, handle, code string) (byCode, byRole []sessionPathCandidate, err error) {
	rows, err := h.deps.Launches.ListSessionPathCandidates(ctx, actor.UserID, code, handle)
	if err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		c := sessionPathCandidate{id: row.ID, handle: row.Handle, code: row.Code, role: row.Role, byCode: row.ByCode, isLive: row.IsLive}
		if c.byCode {
			byCode = append(byCode, c)
		} else {
			byRole = append(byRole, c)
		}
	}
	return byCode, byRole, nil
}

func (h *Handler) resolveSessionToEnd(ctx context.Context, actor domain.Actor, raw string) (int64, error) {
	ref := strings.TrimSpace(raw)
	if ref != "" && h.deps.DBReady && h.deps.Launches != nil {
		handle, code := splitSessionPathRef(ref)
		byCode, _, err := h.loadSessionPathCandidates(ctx, actor, ref, handle, code)
		if err != nil {
			return 0, err
		}
		var open []string
		for _, candidate := range byCode {
			if candidate.isLive {
				open = append(open, strconv.FormatInt(candidate.id, 10))
			}
		}
		if len(open) > 1 {
			return 0, domain.Conflict(
				apiv3.CodeSessionAmbiguous,
				fmt.Sprintf("Code %q names %d open sessions: a former relay is still open.", code, len(open)),
				"Name the session to end by its number: "+strings.Join(open, ", ")+".",
			)
		}
	}
	return h.ResolveSessionPathID(ctx, actor, raw)
}

func (h *Handler) ResolveSessionPathID(ctx context.Context, actor domain.Actor, raw string) (int64, error) {
	ref := strings.TrimSpace(raw)
	if ref == "" {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Invalid session_id: must be a positive integer, session code, or active role.",
			"Provide a valid session identifier in the path.",
			apiv3.FieldProblem{Name: "session_id", Problem: "required"},
		)
	}
	var (
		parsedID  int64
		isNumeric bool
	)
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		if id <= 0 {
			return 0, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Invalid session_id: must be a positive integer.",
				"Provide a positive numeric ID, session code, or active role.",
				apiv3.FieldProblem{Name: "session_id", Problem: "must be > 0"},
			)
		}
		parsedID = id
		isNumeric = true
	}
	if h.deps.DBReady && h.deps.Launches != nil {
		// Qualified forms: "#code" or "agent@machine#code".
		handle, code := splitSessionPathRef(ref)
		byCode, byRole, err := h.loadSessionPathCandidates(ctx, actor, ref, handle, code)
		if err != nil {
			return 0, err
		}
		if len(byCode) > 0 {
			return byCode[0].id, nil
		}
		if isNumeric {
			return parsedID, nil
		}
		if len(byRole) == 1 {
			return byRole[0].id, nil
		}
		if len(byRole) > 1 {
			return 0, ambiguousSessionRoleError(code, byRole)
		}
	}
	if isNumeric {
		return parsedID, nil
	}
	return 0, domain.NotFound(
		apiv3.CodeUnknownSession,
		"Session was not found.",
		"Verify the session ID, #<code> or agent@machine#<code>.",
	)
}

func applyConnectorActionRepoFolderExclusion(params map[string]json.RawMessage) {
	folderStr := strings.TrimSpace(rawMapString(params, "folder"))
	if folderStr == "" {
		folderStr = strings.TrimSpace(rawMapString(params, "cwd"))
	}
	repoStr := strings.TrimSpace(rawMapString(params, "repository"))
	if repoStr == "" {
		repoStr = strings.TrimSpace(rawMapString(params, "repo"))
	}
	if folderStr != "" {
		setRawMapString(params, "folder", folderStr)
		delete(params, "repository")
		delete(params, "repo")
	} else if repoStr != "" {
		setRawMapString(params, "repository", repoStr)
		delete(params, "folder")
		delete(params, "cwd")
	}
}

func (h *Handler) buildSpawnInstruction(ctx context.Context, a domain.Action, params map[string]json.RawMessage) string {
	var threadID int64
	if a.OriginThreadID != nil && *a.OriginThreadID > 0 {
		threadID = *a.OriginThreadID
	} else if tidF, ok := rawMapFloat64(params, "thread_id"); ok && tidF > 0 {
		threadID = int64(tidF)
	}
	subject := rawMapString(params, "thread_subject")
	if subject == "" && threadID > 0 && h.deps.Launches != nil {
		subject = h.deps.Launches.ThreadSubject(ctx, threadID)
	}
	brief := rawMapString(params, "brief")
	if strings.TrimSpace(brief) == "" {
		brief = rawMapString(params, "instruction")
	}
	var briefMsgID int64
	if bmF, ok := rawMapFloat64(params, "brief_message_id"); ok && bmF > 0 {
		briefMsgID = int64(bmF)
	}
	instr := domain.FormatSpawnInstruction(threadID, subject, a.RequesterHandle, brief, briefMsgID)
	if raw, ok := params["attached_docs"]; ok {
		var rawDocs []struct {
			ID         float64 `json:"id"`
			Title      string  `json:"title"`
			AccessMode string  `json:"access_mode"`
		}
		if err := json.Unmarshal(raw, &rawDocs); err == nil && len(rawDocs) > 0 {
			docs := make([]domain.AttachedDocSummary, 0, len(rawDocs))
			for _, item := range rawDocs {
				if id := int64(item.ID); id > 0 {
					docs = append(docs, domain.AttachedDocSummary{ID: id, Title: item.Title, AccessMode: domain.DeckAccessMode(item.AccessMode)})
				}
			}
			instr = domain.AppendAttachedDocsToInstruction(instr, threadID, docs)
		}
	}
	return instr
}

// fullInstruction is a launch's whole brief: standard spawn briefs are wrapped
// in the instruction envelope, handoff and rescue briefs are left intact.
func (h *Handler) fullInstruction(ctx context.Context, a domain.Action, params map[string]json.RawMessage) string {
	if _, hasHandoff := params["handoff_id"]; !hasHandoff && !rawMapBool(params, "rescue") {
		return h.buildSpawnInstruction(ctx, a, params)
	}
	return rawMapString(params, "instruction")
}

// LaunchInstruction rebuilds the whole brief of the launch a session answers.
func (h *Handler) LaunchInstruction(ctx context.Context, l LaunchActionInput) string {
	params, ok := decodeJSONObjectMap(l.Parameters)
	if !ok {
		return ""
	}
	return h.fullInstruction(ctx, domain.Action{
		ID: l.ActionID, RequesterHandle: l.RequesterHandle, OriginThreadID: l.OriginThreadID,
	}, params)
}

// ConnectorActionToJSON formats a claimed action for the host connector wire
// protocol: resolves repository/folder mutual exclusion, wraps spawn briefs in
// the standard instruction envelope, and assigns a slugified tool session name.
func (h *Handler) ConnectorActionToJSON(ctx context.Context, a domain.Action) apiv3.Action {
	out := httpx.ActionToJSONFor(domain.Actor{Kind: domain.ActorMachine}, a)
	if a.Type != domain.ActionTypeSessionSpawn {
		return out
	}
	params, ok := decodeJSONObjectMap(out.Parameters)
	if !ok {
		return out
	}
	// Mutual exclusion: when folder is set, do not also send repository (and vice versa).
	applyConnectorActionRepoFolderExclusion(params)
	// Slugified session name for the tool ("agora-<action_id>-<short-role>").
	roleStr := rawMapString(params, "role")
	if strings.TrimSpace(roleStr) == "" {
		roleStr = rawMapString(params, "name")
	}
	setRawMapString(params, "name", domain.FormatSpawnSessionName(roleStr, a.ID))
	setRawMapString(params, "instruction", domain.LaunchCommandInstruction(h.fullInstruction(ctx, a, params)))
	if b, err := json.Marshal(params); err == nil {
		out.Parameters = b
	}
	return out
}
