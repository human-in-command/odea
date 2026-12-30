package domain

import (
	"encoding/json"
	"strconv"
	"strings"

	"odea/server/internal/domain/eventlegacy"
)

func parseDocArchiveAction(raw string) DocumentArchiveAction {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "archive", "archiver":
		return DocumentArchiveActionArchive
	case "restore", "restaurer":
		return DocumentArchiveActionRestore
	default:
		return ""
	}
}

func parseDocPinAction(raw string) DocumentPinAction {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pin", "epingler":
		return DocumentPinActionPin
	case "unpin", "desepingler":
		return DocumentPinActionUnpin
	default:
		return ""
	}
}

func parseBlockStatus(raw string) BlockDecisionStatus {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "kept", "retenu", "retenue":
		return BlockDecisionKept
	case "discarded", "ecarte", "ecartee":
		return BlockDecisionDiscarded
	case "to_redo", "a_refaire":
		return BlockDecisionToRedo
	case "to_review", "a_voir", "a_revoir":
		return BlockDecisionToReview
	default:
		return ""
	}
}

type rawDocumentPayload struct {
	AccessMode          string              `json:"access_mode"`
	Action              DocumentAction      `json:"action"`
	Actor               flexActor           `json:"actor"`
	AltArchive          string              `json:"archive_doc"`
	AltAudience         string              `json:"destinataire"`
	AltBlocks           flexBlocks          `json:"blocs"`
	AltBy               string              `json:"par"`
	AltDeck             bool                `json:"travail"`
	AltDeckID           int64               `json:"travail_id"`
	AltDeleted          bool                `json:"supprime"`
	AltDone             bool                `json:"fini"`
	AltFeedback         bool                `json:"retours"`
	AltFiled            bool                `json:"range"`
	AltFiles            int                 `json:"fichiers"`
	AltLastAt           string              `json:"dernier"`
	AltPin              string              `json:"epingle_doc"`
	AltSummary          string              `json:"resume"`
	AltThreadID         int64               `json:"fil"`
	AltTitle            string              `json:"titre"`
	AltUpdates          int                 `json:"mises_a_jour"`
	AltWho              string              `json:"qui"`
	ArchiveAction       string              `json:"archive_action"`
	Audience            string              `json:"audience"`
	BlockCount          int                 `json:"block_count"`
	Blocks              []int64             `json:"blocks"`
	By                  string              `json:"by"`
	Deck                bool                `json:"deck"`
	DeckID              int64               `json:"deck_id"`
	Deleted             bool                `json:"deleted"`
	Detail              string              `json:"detail"`
	DocumentID          int64               `json:"document_id"`
	DocumentLegacy      int64               `json:"document"`
	Done                bool                `json:"done"`
	EffectiveAccessMode string              `json:"effective_access_mode"`
	Feedback            bool                `json:"feedback"`
	Filed               bool                `json:"filed"`
	Files               int                 `json:"files"`
	LastAt              string              `json:"last_at"`
	Nature              string              `json:"nature"`
	OriginThreadID      int64               `json:"origin_thread_id"`
	PinAction           string              `json:"pin_action"`
	Recipients          []FeedbackRecipient `json:"recipients"`
	Round               int                 `json:"round"`
	Summary             string              `json:"summary"`
	ThreadID            int64               `json:"thread_id"`
	Title               string              `json:"title"`
	Updates             int                 `json:"updates"`
	Version             *int                `json:"version"`
	Who                 string              `json:"who"`
}

func firstNonZeroInt64(a, b int64) int64 {
	if a != 0 {
		return a
	}
	return b
}

func firstNonZeroInt(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}

func decodeDocumentEvent(raw json.RawMessage, content, causedBy string) (DocumentEvent, error) {
	var r rawDocumentPayload
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return DocumentEvent{}, err
		}
	}
	ev := buildDocumentEvent(r)
	if ev.Actor.Name == "" || ev.Title == "" {
		fillDocumentFromProse(&ev, eventlegacy.FirstLine(content))
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func buildDocumentEvent(r rawDocumentPayload) DocumentEvent {
	rawArchive := firstNonEmpty(r.AltArchive, r.ArchiveAction)
	rawPin := firstNonEmpty(r.AltPin, r.PinAction)
	ev := DocumentEvent{
		AccessMode:          r.AccessMode,
		Action:              r.Action,
		Actor:               resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		ArchiveAction:       parseDocArchiveAction(rawArchive),
		ArchiveRaw:          rawArchive,
		Audience:            firstNonEmpty(r.AltAudience, r.Audience),
		BlockCount:          r.BlockCount,
		Blocks:              r.Blocks,
		Deck:                r.AltDeck || r.Deck,
		DeckID:              firstNonZeroInt64(r.DeckID, r.AltDeckID),
		Deleted:             r.AltDeleted || r.Deleted,
		Detail:              r.Detail,
		DocumentID:          firstNonZeroInt64(r.DocumentID, r.DocumentLegacy),
		Done:                r.AltDone || r.Done,
		EffectiveAccessMode: r.EffectiveAccessMode,
		Feedback:            r.AltFeedback || r.Feedback,
		Filed:               r.Filed || r.AltFiled,
		Files:               firstNonZeroInt(r.AltFiles, r.Files),
		LastAt:              firstNonEmpty(r.LastAt, r.AltLastAt),
		Nature:              r.Nature,
		OriginThreadID:      r.OriginThreadID,
		PinAction:           parseDocPinAction(rawPin),
		PinRaw:              rawPin,
		Recipients:          r.Recipients,
		Round:               r.Round,
		Summary:             firstNonEmpty(r.AltSummary, r.Summary),
		ThreadID:            firstNonZeroInt64(r.ThreadID, r.AltThreadID),
		Title:               firstNonEmpty(r.AltTitle, r.Title),
		Updates:             firstNonZeroInt(r.Updates, r.AltUpdates),
		Version:             r.Version,
	}
	if r.AltBlocks.Set {
		if r.AltBlocks.IsInt {
			ev.BlockCount = r.AltBlocks.Count
		} else if len(ev.Blocks) == 0 {
			ev.Blocks = r.AltBlocks.IDs
		}
	}
	return ev
}

var documentLineFillers = []func(ev *DocumentEvent, line string) bool{
	fillDocFiles,
	fillDocUpdated,
	fillDocFinished,
	fillDocArchiveAction,
	fillDocFeedback,
	fillDocOpened,
	fillDocDeleted,
}

func fillDocumentFromProse(ev *DocumentEvent, line string) {
	for _, fill := range documentLineFillers {
		if fill(ev, line) {
			return
		}
	}
}

func setDocActorTitle(ev *DocumentEvent, actor, title string) {
	if ev.Actor.Name == "" {
		ev.Actor.Name = eventlegacy.CleanActor(actor)
	}
	if ev.Title == "" {
		ev.Title = eventlegacy.CleanQuoted(title)
	}
}

func fillDocFiles(ev *DocumentEvent, line string) bool {
	actor, n, title, ok := eventlegacy.ParseDocActorFiles(line)
	if !ok {
		return false
	}
	setDocActorTitle(ev, actor, title)
	if ev.Files == 0 {
		if v, err := strconv.Atoi(n); err == nil && v > 0 {
			ev.Files = v
		}
	}
	return true
}

func fillDocUpdated(ev *DocumentEvent, line string) bool {
	actor, title, ver, ok := eventlegacy.ParseDocActorUpdated(line)
	if !ok {
		return false
	}
	setDocActorTitle(ev, actor, title)
	if ev.Version == nil {
		if num, err := strconv.Atoi(ver); err == nil {
			ev.Version = &num
		}
	}
	return true
}

func fillDocFinished(ev *DocumentEvent, line string) bool {
	actor, title, ok := eventlegacy.ParseDocActorTitled(line, "finished with", "a fini avec")
	if !ok {
		return false
	}
	setDocActorTitle(ev, actor, title)
	if ev.ArchiveAction == "" {
		ev.ArchiveAction = DocumentArchiveActionArchive
	}
	ev.Done = true
	return true
}

func fillDocArchiveAction(ev *DocumentEvent, line string) bool {
	actions := []struct {
		en, fr  string
		archive DocumentArchiveAction
		pin     DocumentPinAction
	}{
		{"archived", "a archivé", DocumentArchiveActionArchive, ""},
		{"restored", "a restauré", DocumentArchiveActionRestore, ""},
		{"pinned", "a épinglé", "", DocumentPinActionPin},
		{"unpinned", "a désépinglé", "", DocumentPinActionUnpin},
	}
	for _, a := range actions {
		if actor, title, ok := eventlegacy.ParseDocActorTitled(line, a.en, a.fr); ok {
			setDocActorTitle(ev, actor, title)
			if a.archive != "" && ev.ArchiveAction == "" {
				ev.ArchiveAction = a.archive
			}
			if a.pin != "" && ev.PinAction == "" {
				ev.PinAction = a.pin
			}
			return true
		}
	}
	return false
}

func fillDocFeedback(ev *DocumentEvent, line string) bool {
	actor, title, summary, ok := eventlegacy.ParseDocFeedback(line)
	if !ok {
		return false
	}
	setDocActorTitle(ev, actor, title)
	ev.Feedback = true
	if ev.Summary == "" {
		ev.Summary = summary
	}
	return true
}

func fillDocOpened(ev *DocumentEvent, line string) bool {
	title, actor, _, ok := eventlegacy.ParseDocHeadTitledBy(line,
		[]string{"Deck", "Dossier", "Cahier"}, []string{"opened by", "ouvert par"})
	if !ok {
		return false
	}
	setDocActorTitle(ev, actor, title)
	ev.Deck = true
	return true
}

func fillDocDeleted(ev *DocumentEvent, line string) bool {
	title, actor, verb, ok := eventlegacy.ParseDocHeadTitledBy(line,
		[]string{"Document"},
		[]string{"deleted by", "supprimé par", "deposited by guest", "deposited by", "déposé par"})
	if !ok {
		return false
	}
	setDocActorTitle(ev, actor, title)
	if verb == "deleted by" || verb == "supprimé par" {
		ev.Deleted = true
	}
	return true
}

func decodeBlockStatusEvent(raw json.RawMessage, content, causedBy string) (BlockStatusEvent, error) {
	var r struct {
		Actor          flexActor `json:"actor"`
		AltBlockID     int64     `json:"bloc"`
		AltBy          string    `json:"par"`
		AltExcerpt     string    `json:"extrait"`
		AltLabel       string    `json:"libelle"`
		AltStatus      string    `json:"statut"`
		AltTitle       string    `json:"titre"`
		AltWho         string    `json:"qui"`
		Block          int64     `json:"block"`
		BlockID        int64     `json:"block_id"`
		By             string    `json:"by"`
		DocumentID     int64     `json:"document_id"`
		DocumentLegacy int64     `json:"document"`
		Excerpt        string    `json:"excerpt"`
		Label          string    `json:"label"`
		Status         string    `json:"status"`
		Title          string    `json:"title"`
		Who            string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return BlockStatusEvent{}, err
		}
	}
	blockID := r.AltBlockID
	if blockID == 0 {
		blockID = r.BlockID
	}
	if blockID == 0 {
		blockID = r.Block
	}
	docID := r.DocumentID
	if docID == 0 {
		docID = r.DocumentLegacy
	}
	rawStatus := firstNonEmpty(r.AltStatus, r.Status)
	ev := BlockStatusEvent{
		Actor:      resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		BlockID:    blockID,
		DocumentID: docID,
		Excerpt:    firstNonEmpty(r.AltExcerpt, r.Excerpt),
		Label:      firstNonEmpty(r.AltLabel, r.Label),
		Status:     parseBlockStatus(rawStatus),
		StatusRaw:  rawStatus,
		Title:      firstNonEmpty(r.AltTitle, r.Title),
	}
	if ev.Actor.Name == "" || ev.Excerpt == "" {
		applyBlockStatusProse(&ev, content)
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func applyBlockStatusProse(ev *BlockStatusEvent, content string) {
	actor, excerpt, label, block, title, ok := eventlegacy.ParseBlockStatusLine(content)
	if !ok {
		return
	}
	if ev.Actor.Name == "" {
		ev.Actor.Name = eventlegacy.CleanActor(actor)
	}
	if ev.Excerpt == "" {
		ev.Excerpt = eventlegacy.CleanQuoted(excerpt)
	}
	if ev.Label == "" {
		ev.Label = label
	}
	if ev.BlockID == 0 {
		if n, err := strconv.ParseInt(block, 10, 64); err == nil {
			ev.BlockID = n
		}
	}
	if ev.Title == "" {
		ev.Title = eventlegacy.CleanQuoted(title)
	}
}

func decodeBlockRemarkEvent(raw json.RawMessage, content, causedBy string) (BlockRemarkEvent, error) {
	var r struct {
		Actor          flexActor `json:"actor"`
		AltBlockID     int64     `json:"bloc"`
		AltBy          string    `json:"par"`
		AltExcerpt     string    `json:"extrait"`
		AltTitle       string    `json:"titre"`
		AltWho         string    `json:"qui"`
		Block          int64     `json:"block"`
		BlockID        int64     `json:"block_id"`
		By             string    `json:"by"`
		DocumentID     int64     `json:"document_id"`
		DocumentLegacy int64     `json:"document"`
		Excerpt        string    `json:"excerpt"`
		Title          string    `json:"title"`
		Who            string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return BlockRemarkEvent{}, err
		}
	}
	blockID := r.AltBlockID
	if blockID == 0 {
		blockID = r.BlockID
	}
	if blockID == 0 {
		blockID = r.Block
	}
	docID := r.DocumentID
	if docID == 0 {
		docID = r.DocumentLegacy
	}
	ev := BlockRemarkEvent{
		Actor:      resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		BlockID:    blockID,
		DocumentID: docID,
		Excerpt:    firstNonEmpty(r.AltExcerpt, r.Excerpt),
		Title:      firstNonEmpty(r.AltTitle, r.Title),
	}
	if ev.Actor.Name == "" || ev.Excerpt == "" {
		applyBlockRemarkProse(&ev, content)
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}

func applyBlockRemarkProse(ev *BlockRemarkEvent, content string) {
	actor, excerpt, block, title, ok := eventlegacy.ParseBlockRemarkLine(content)
	if !ok {
		return
	}
	if ev.Actor.Name == "" {
		ev.Actor.Name = eventlegacy.CleanActor(actor)
	}
	if ev.Excerpt == "" {
		ev.Excerpt = eventlegacy.CleanQuoted(excerpt)
	}
	if ev.BlockID == 0 {
		if n, err := strconv.ParseInt(block, 10, 64); err == nil {
			ev.BlockID = n
		}
	}
	if ev.Title == "" {
		ev.Title = eventlegacy.CleanQuoted(title)
	}
}

func decodeDocumentRemarkEvent(raw json.RawMessage, content, causedBy string) (DocumentRemarkEvent, error) {
	var r struct {
		Actor          flexActor `json:"actor"`
		AltBy          string    `json:"par"`
		AltTitle       string    `json:"titre"`
		AltWho         string    `json:"qui"`
		By             string    `json:"by"`
		DocumentID     int64     `json:"document_id"`
		DocumentLegacy int64     `json:"document"`
		Title          string    `json:"title"`
		Who            string    `json:"who"`
	}
	if !isEmptyJSON(raw) {
		if err := json.Unmarshal(raw, &r); err != nil {
			return DocumentRemarkEvent{}, err
		}
	}
	docID := r.DocumentID
	if docID == 0 {
		docID = r.DocumentLegacy
	}
	ev := DocumentRemarkEvent{
		Actor:      resolveActor(r.Actor, r.By, r.AltBy, r.AltWho, r.Who),
		DocumentID: docID,
		Title:      firstNonEmpty(r.AltTitle, r.Title),
	}
	if ev.Actor.Name == "" || ev.Title == "" {
		if actor, title, ok := eventlegacy.ParseDocRemarkLine(content); ok {
			if ev.Actor.Name == "" {
				ev.Actor.Name = eventlegacy.CleanActor(actor)
			}
			if ev.Title == "" {
				ev.Title = eventlegacy.CleanQuoted(title)
			}
		}
	}
	applyCausedBy(&ev.Actor, causedBy)
	return ev, ev.Required()
}
