package connector

import (
	"fmt"

	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

func (c *Connector) sessionSecret(session int64) apiv3.SessionSecret {
	if session <= 0 || c.Secrets == nil {
		return ""
	}
	entry, ok, err := c.Secrets.BySession(session)
	if err != nil {
		c.Journal(fmt.Sprintf("session secrets: read failed (%v)", err))
		return ""
	}
	if !ok || entry.Current.Empty() {
		return ""
	}
	if err := c.Secrets.Touch(session); err != nil {
		c.Journal(fmt.Sprintf("session secrets: touch failed (%v)", err))
	}
	return apiv3.SessionSecret(entry.Current.Reveal())
}

func (c *Connector) SessionProof(tool, key string, session int64) string {
	if c.Secrets == nil {
		return ""
	}
	proof, ok, err := c.Secrets.Proof(tool, key, session)
	if err != nil {
		c.Journal(fmt.Sprintf("session secrets: proof read failed (%v)", err))
		return ""
	}
	if !ok || proof.Empty() {
		return ""
	}
	return proof.Reveal()
}

// SessionProtection implements local.Protection for the local secrets store.
func (c *Connector) SessionProtection(session int64) local.ProtectionState {
	if session <= 0 || c.Secrets == nil {
		return local.ProtectionState{Status: local.ProtectionNone}
	}
	entry, ok, err := c.Secrets.BySession(session)
	if err != nil {
		c.Journal(fmt.Sprintf("session secrets: read failed (%v)", err))
		return local.ProtectionState{Status: local.ProtectionUnreadable}
	}
	if !ok || entry.Current.Empty() {
		return local.ProtectionState{Status: local.ProtectionNone}
	}
	return local.ProtectionState{
		Status: local.ProtectionProtected,
		Proof:  entry.Proof.Reveal(),
	}
}

func (c *Connector) PurgeSessionSecrets() {
	if c.Secrets == nil {
		return
	}
	sessions, err := c.ReadSessions()
	if err != nil {
		return
	}
	open := make(map[int64]bool, len(sessions))
	for _, s := range sessions {
		if s.SessionID > 0 {
			open[s.SessionID] = true
		}
	}
	removed, err := c.Secrets.Purge(func(sid int64) bool { return open[sid] })
	if err != nil {
		c.Journal(fmt.Sprintf("session secrets: purge skipped (%v)", err))
		return
	}
	if removed > 0 {
		c.Journal(fmt.Sprintf("session secrets: purged %d expired entry(ies)", removed))
	}
}
