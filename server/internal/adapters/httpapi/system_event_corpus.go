package httpapi

// NormalizeSystemEventForCorpus exposes the legacy normaliser to the
// events corpus measurement command (cmd/odea-events-normalize). The
// corpus comparison renders every corpus row through the exact path the
// messages endpoint uses, before and after a change; production request
// handling keeps calling normalizeSystemEvent directly.
func NormalizeSystemEventForCorpus(event string, raw any, content string, causedBy string) (string, eventData) {
	return normalizeSystemEvent(event, raw, content, causedBy)
}
