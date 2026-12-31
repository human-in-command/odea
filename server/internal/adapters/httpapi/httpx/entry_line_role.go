package httpx

import (
	"strings"

	"odea/server/internal/domain"
)

// The role an entry or departure line reads (#943), resolved when read, never stored: the
// reader who may read the agent sees the role, others the public name.

// systemMaskBuild collects the text masks a system message needs for one reader.
type systemMaskBuild struct {
	viewerUserID int64
	agentsMap    map[int64]AgentIdentityRow
	// speakers are the agents the line names, field by field: an agent is not a
	// session, and one session of an agent can invite another session of the same
	// agent, so the role is resolved per field (#943).
	speakers     []domain.EntryLineSpeaker
	sessMap      map[int64]SessionRuntimeRow
	entryLine    bool
	writtenRoles map[string]string

	masks          []domain.AgentTextMask
	masked         map[int64]struct{}
	matchedHandles map[string]struct{}
	matchedBare    map[string]struct{}
}

// roleOfSession is the role of one session this line names. A line that names no
// session reads no role: less, but never another session's role.
func (b *systemMaskBuild) roleOfSession(sessionID int64) string {
	if sessionID <= 0 {
		return ""
	}
	return strings.TrimSpace(b.sessMap[sessionID].Role)
}

// Explicit agent IDs win, so a homonymous agent the viewer owns stays unmasked; unmatched
// legacy handles mask on any foreign match (safe on ambiguity).
func MasksForSystemMessage(
	m domain.Message,
	extraEventData []byte,
	viewerUserID int64,
	agentsMap map[int64]AgentIdentityRow,
	sessMap map[int64]SessionRuntimeRow,
) []domain.AgentTextMask {
	if viewerUserID <= 0 || len(agentsMap) == 0 {
		return nil
	}
	refs := domain.ExtractSystemEventAgentRefs(m.EventData, m.Content)
	if len(extraEventData) > 0 {
		extra := domain.ExtractSystemEventAgentRefs(extraEventData, "")
		refs.AgentIDs = append(refs.AgentIDs, extra.AgentIDs...)
		refs.Handles = append(refs.Handles, extra.Handles...)
		refs.BareNames = append(refs.BareNames, extra.BareNames...)
	}

	build := systemMaskBuild{
		viewerUserID:   viewerUserID,
		agentsMap:      agentsMap,
		speakers:       lineSpeakers(m.EventData, extraEventData),
		sessMap:        sessMap,
		entryLine:      domain.IsEntryLineEvent(m.Event),
		writtenRoles:   lineWrittenRoles(m.EventData, extraEventData),
		masked:         make(map[int64]struct{}),
		matchedHandles: make(map[string]struct{}),
		matchedBare:    make(map[string]struct{}),
	}
	explicitIDs := explicitAgentIDs(m, refs)
	build.addExplicit(explicitIDs)
	build.addByHandles(refs.Handles)
	build.addByBareNames(refs.BareNames)
	if build.entryLine {
		build.addReadable()
	}
	return build.masks
}

func lineSpeakers(eventData, extraEventData []byte) []domain.EntryLineSpeaker {
	var out []domain.EntryLineSpeaker
	for _, data := range [][]byte{eventData, extraEventData} {
		out = append(out, domain.EntryLineSpeakers(data)...)
	}
	return out
}

// Roles an older server kept are read again, replaced by the role the session has now.
func lineWrittenRoles(eventData, extraEventData []byte) map[string]string {
	var out map[string]string
	for _, data := range [][]byte{eventData, extraEventData} {
		for handle, role := range domain.StoredLineRoles(data) {
			if out == nil {
				out = make(map[string]string, 2)
			}
			out[handle] = role
		}
	}
	return out
}

func explicitAgentIDs(m domain.Message, refs domain.SystemEventAgentRefs) []int64 {
	ids := make([]int64, 0, len(refs.AgentIDs)+1)
	if m.CausedByAgent != nil && *m.CausedByAgent > 0 {
		ids = append(ids, *m.CausedByAgent)
	}
	return append(ids, refs.AgentIDs...)
}

func (b *systemMaskBuild) add(id int64, ident AgentIdentityRow) {
	if _, dup := b.masked[id]; dup {
		return
	}
	if !IsForeignOwner(b.viewerUserID, ident.OwnerUserID) || IsHumanAgentType(ident.AgentType) || IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
		return
	}
	b.masked[id] = struct{}{}
	b.masks = append(b.masks, entryLineMask(ident, false, "", b.writtenRoles))
}

func (b *systemMaskBuild) addExplicit(explicitIDs []int64) {
	for _, id := range explicitIDs {
		ident, ok := b.agentsMap[id]
		if !ok {
			continue
		}
		if ident.Handle != "" {
			b.matchedHandles[ident.Handle] = struct{}{}
		}
		if ident.Name != "" {
			b.matchedBare[ident.Name] = struct{}{}
		}
		b.add(id, ident)
	}
}

// Skipped when the viewer owns an agent with that exact handle: leaving it unmasked leaks
// nothing and keeps the owner's own history.
func (b *systemMaskBuild) addByHandles(handles []string) {
	for _, h := range handles {
		if _, ok := b.matchedHandles[h]; ok {
			continue
		}
		if b.viewerOwns(func(ident AgentIdentityRow) bool { return ident.Handle == h }) {
			continue
		}
		for id, ident := range b.agentsMap {
			if ident.Handle == h {
				b.add(id, ident)
			}
		}
	}
}

// addByBareNames is the same rule for bare names (e.g. historical withdrawal
// lines): never replace a bare name the viewer already owns with a colleague's
// project.
func (b *systemMaskBuild) addByBareNames(names []string) {
	for _, bn := range names {
		if _, ok := b.matchedBare[bn]; ok {
			continue
		}
		if b.viewerOwns(func(ident AgentIdentityRow) bool { return ident.Name == bn }) {
			continue
		}
		for id, ident := range b.agentsMap {
			if ident.Name == bn {
				b.add(id, ident)
			}
		}
	}
}

// viewerOwns reports whether the reader owns an agent of this scope that matches.
func (b *systemMaskBuild) viewerOwns(match func(AgentIdentityRow) bool) bool {
	for _, ident := range b.agentsMap {
		if ident.OwnerUserID == b.viewerUserID && match(ident) {
			return true
		}
	}
	return false
}

// addReadable names the agents this reader may read: on an entry or departure
// line each reads the role of the session its field speaks of (#943).
func (b *systemMaskBuild) addReadable() {
	byAgent := make(map[int64][]domain.EntryLineSpeaker, len(b.speakers))
	order := make([]int64, 0, len(b.speakers))
	for _, speaker := range b.speakers {
		if _, known := byAgent[speaker.AgentID]; !known {
			order = append(order, speaker.AgentID)
		}
		byAgent[speaker.AgentID] = append(byAgent[speaker.AgentID], speaker)
	}
	for _, agentID := range order {
		if _, masked := b.masked[agentID]; masked {
			continue
		}
		ident, ok := b.agentsMap[agentID]
		if !ok || ident.Handle == "" {
			continue
		}
		b.addReadableSpeakers(ident, byAgent[agentID])
	}
}

func (b *systemMaskBuild) addReadableSpeakers(ident AgentIdentityRow, speakers []domain.EntryLineSpeaker) {
	roles := make([]string, 0, len(speakers))
	same := true
	for _, speaker := range speakers {
		role := b.roleOfSession(speaker.SessionID)
		if role == "" || (len(roles) > 0 && role != roles[0]) {
			same = false
		}
		roles = append(roles, role)
	}
	if len(roles) == len(speakers) && same && roles[0] != "" {
		b.masks = append(b.masks, entryLineMask(ident, true, roles[0], b.writtenRoles))
		return
	}
	for _, speaker := range speakers {
		role := b.roleOfSession(speaker.SessionID)
		if role == "" {
			continue
		}
		mask := entryLineMask(ident, true, role, b.writtenRoles)
		mask.Field = speaker.Field
		b.masks = append(b.masks, mask)
		for _, served := range domain.ServedLineFields(speaker.Field) {
			mask.Field = served
			b.masks = append(b.masks, mask)
		}
	}
}

func entryLineMask(ident AgentIdentityRow, readable bool, role string, writtenRoles map[string]string) domain.AgentTextMask {
	public := ""
	if !readable {
		public = ident.PublicNameForForeign()
	}
	mask := domain.AgentLineMask(ident.Handle, ident.Name, role, public, readable)
	if written := writtenRoles[ident.Handle]; written != "" && written != role {
		mask.WrittenRoles = []string{written}
	}
	return mask
}
