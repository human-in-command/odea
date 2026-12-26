package turnspine

// Acknowledge: persist entered message IDs so a restarted connector never
// drops or re-delivers them.
func Acknowledge[C Conv](h AckHooks[C], key string, ids []string) {
	clean := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return
	}
	h.SpineLock()
	c := h.ConvFor(key)
	c.SetSpineAcks(append(c.SpineAcks(), clean...))
	h.SpineUnlock()
	h.SpinePersist()
	if q, ok := h.Deliveries().ByKey(key).(*Queue[C]); ok {
		q.ResumeAcks()
	}
}

// AlreadyAcked: the message id is in the conversation's persisted
// acknowledgements.
func AlreadyAcked[C Conv](h AckHooks[C], key, id string) bool {
	if id == "" {
		return false
	}
	h.SpineLock()
	defer h.SpineUnlock()
	c := h.ConvFor(key)
	for _, x := range c.SpineAcks() {
		if x == id {
			return true
		}
	}
	return false
}

// RemoveAck: drop one persisted acknowledgement.
func RemoveAck[C Conv](h AckHooks[C], key, id string) {
	h.SpineLock()
	c := h.ConvFor(key)
	rest := c.SpineAcks()[:0]
	for _, x := range c.SpineAcks() {
		if x != id {
			rest = append(rest, x)
		}
	}
	c.SetSpineAcks(append([]string(nil), rest...))
	h.SpineUnlock()
	h.SpinePersist()
}
