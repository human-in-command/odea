package gemini

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

// -- persisted state ---------------------------------------------------------------------

const endedConversationRetention = 7 * 24 * time.Hour

func parseConversationTime(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}
	}
	return t
}

func newestTime(times ...time.Time) time.Time {
	var latest time.Time
	for _, t := range times {
		if t.After(latest) {
			latest = t
		}
	}
	return latest
}

func conversationEndedAt(c *conversation) time.Time {
	if t := parseConversationTime(c.TerminatedAt); !t.IsZero() {
		return t
	}
	var ctxAt time.Time
	if c.Tokens != nil {
		ctxAt = parseConversationTime(c.Tokens.ContextAt)
	}
	if t := newestTime(
		parseConversationTime(c.TurnEnd),
		parseConversationTime(c.TurnSince),
		parseConversationTime(c.BlockedSince),
		ctxAt,
	); !t.IsZero() {
		return t
	}
	for _, id := range []string{c.Job, c.Key} {
		if rest, ok := strings.CutPrefix(id, "gemini-"); ok {
			if secStr, _, ok := strings.Cut(rest, "-"); ok {
				if sec, err := strconv.ParseInt(secStr, 10, 64); err == nil && sec > 0 {
					return time.Unix(sec, 0).UTC()
				}
			}
		}
	}
	return time.Time{}
}

func (a *Agent) pruneEndedLocked(now time.Time) (purgedConvs []string, changed bool) {
	cutoff := now.Add(-endedConversationRetention)
	for key, c := range a.convs {
		if c == nil {
			delete(a.convs, key)
			changed = true
			continue
		}
		if !c.Terminated || c.acp != nil || c.ACPRelay != nil {
			continue
		}
		endedAt := conversationEndedAt(c)
		if endedAt.IsZero() {
			c.TerminatedAt = now.UTC().Format(time.RFC3339Nano)
			changed = true
			continue
		}
		if endedAt.Before(cutoff) {
			delete(a.convs, key)
			if c.Job != "" && a.byJob[c.Job] == c {
				delete(a.byJob, c.Job)
			}
			delete(a.acpLocks, key)
			if c.Conversation != "" {
				purgedConvs = append(purgedConvs, c.Conversation)
			}
			changed = true
		}
	}
	return purgedConvs, changed
}

func (a *Agent) filterReferencedConvsLocked(convs []string) []string {
	if len(convs) == 0 {
		return nil
	}
	active := map[string]bool{}
	for _, c := range a.convs {
		if c != nil && c.Conversation != "" {
			active[c.Conversation] = true
		}
	}
	var drop []string
	for _, conv := range convs {
		if !active[conv] {
			drop = append(drop, conv)
		}
	}
	return drop
}

func (a *Agent) dropTranscriptCursors(convs []string) {
	if len(convs) == 0 {
		return
	}
	a.tmu.Lock()
	for _, conv := range convs {
		if p := a.transcriptPath(conv); p != "" {
			delete(a.transcripts, p)
		}
	}
	a.tmu.Unlock()
}

func (a *Agent) load() {
	b, err := os.ReadFile(a.fileState)
	if err != nil {
		return
	}
	var l []*conversation
	if state.Unmarshal(b, &l) != nil {
		return
	}
	a.mu.Lock()
	for _, c := range l {
		if c != nil && ConversationRe.MatchString(c.Key) {
			a.convs[c.Key] = c
			if c.Job != "" {
				a.byJob[c.Job] = c
			}
		}
	}
	purgedConvs, changed := a.pruneEndedLocked(a.now())
	drop := a.filterReferencedConvsLocked(purgedConvs)
	a.mu.Unlock()
	a.dropTranscriptCursors(drop)
	if changed {
		a.persist()
	}
}

// persist: the known conversations (directory, repository, role, Odea number
// and code: nothing secret), for a restart of the connector.
func (a *Agent) persist() {
	a.mu.Lock()
	purgedConvs, _ := a.pruneEndedLocked(a.now())
	drop := a.filterReferencedConvsLocked(purgedConvs)
	l := make([]*conversation, 0, len(a.convs))
	for _, c := range a.convs {
		l = append(l, c)
	}
	b, err := json.Marshal(l)
	a.mu.Unlock()
	a.dropTranscriptCursors(drop)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(a.fileState), 0o700); err == nil {
		if err := machine.WriteAtomic(a.fileState, b, 0o600); err != nil {
			a.journal("state not written (%v)", err)
		}
	}
}

// retain: a conversation with a known key, kept and persisted.
func (a *Agent) retain(c *conversation) {
	a.mu.Lock()
	a.convs[c.Key] = c
	if c.Job != "" {
		a.byJob[c.Job] = c
	}
	a.mu.Unlock()
	a.persist()
}
