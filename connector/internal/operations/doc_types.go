package operations

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// laxString decodes JSON strings and numbers into a string, ignoring null or
// unexpected types so a malformed sibling field never fails a read.
type laxString string

func (l *laxString) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*l = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			*l = laxString(s)
		}
		return nil
	}
	if b[0] == '-' || (b[0] >= '0' && b[0] <= '9') {
		*l = laxString(b)
	}
	return nil
}

func (l laxString) String() string { return string(l) }

// strictInt decodes a strict JSON integer (no floats, booleans, or quoted
// strings) without failing the enclosing struct on null or mismatched types.
type strictInt struct {
	val int64
	ok  bool
}

func (n *strictInt) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		n.val, n.ok = 0, false
		return nil
	}
	if b[0] != '-' && (b[0] < '0' || b[0] > '9') {
		n.val, n.ok = 0, false
		return nil
	}
	raw := string(b)
	if strings.ContainsAny(raw, ".eE") {
		n.val, n.ok = 0, false
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		n.val, n.ok = 0, false
		return nil
	}
	n.val, n.ok = v, true
	return nil
}

func (n strictInt) Int64() (int64, bool) { return n.val, n.ok }

func (n strictInt) Int() (int, bool) {
	if !n.ok {
		return 0, false
	}
	return int(n.val), true
}

func (n strictInt) String() string {
	if !n.ok {
		return ""
	}
	return strconv.FormatInt(n.val, 10)
}

// laxBool decodes a JSON boolean without failing on null or unexpected types.
type laxBool bool

func (b *laxBool) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("true")) {
		*b = true
		return nil
	}
	*b = false
	return nil
}

// presenceBool distinguishes an absent JSON field from a present false/null.
type presenceBool struct {
	set bool
	val bool
}

func (b *presenceBool) UnmarshalJSON(data []byte) error {
	b.set = true
	b.val = bytes.Equal(bytes.TrimSpace(data), []byte("true"))
	return nil
}

// laxSlice decodes a JSON array element-by-element, skipping null or malformed
// entries so one bad sibling never fails the whole list.
type laxSlice[T any] []T

func (s *laxSlice[T]) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '[' {
		*s = nil
		return nil
	}
	var rawItems []json.RawMessage
	if json.Unmarshal(b, &rawItems) != nil {
		*s = nil
		return nil
	}
	out := make([]T, 0, len(rawItems))
	for _, rawItem := range rawItems {
		trimmed := bytes.TrimSpace(rawItem)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			continue
		}
		var item T
		if json.Unmarshal(trimmed, &item) != nil {
			continue
		}
		if opt, ok := any(&item).(interface{ present() bool }); ok && !opt.present() {
			continue
		}
		out = append(out, item)
	}
	*s = out
	return nil
}

func unmarshalObjectOrAbsent[T any](data []byte, dst *T, absent *bool) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '{' {
		*absent = true
		return nil
	}
	if json.Unmarshal(b, dst) != nil {
		*absent = true
		return nil
	}
	return nil
}

type wireWho struct {
	absent      bool
	Handle      laxString `json:"handle"`
	Name        laxString `json:"name"`
	SessionCode laxString `json:"session_code"`
	SessionRole laxString `json:"session_role"`
}

func (w *wireWho) UnmarshalJSON(data []byte) error {
	type rawWireWho wireWho
	return unmarshalObjectOrAbsent(data, (*rawWireWho)(w), &w.absent)
}

func formatWho(w *wireWho) string {
	if w == nil || w.absent {
		return "Odea"
	}
	h := w.Handle.String()
	if h == "" {
		h = w.Name.String()
	}
	if h == "" {
		h = "?"
	}
	if code := w.SessionCode.String(); code != "" {
		h += "#" + code
	}
	if role := w.SessionRole.String(); role != "" {
		return h + " \"" + role + "\""
	}
	return h
}

func hasRawValue(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	return len(b) > 0 && !bytes.Equal(b, []byte("null"))
}

type docChoice struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Resume bool   `json:"resume"`
}

func marshalChoicesWire(choices []docChoice) string {
	encodeStr := func(v string) string {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		return strings.TrimSuffix(buf.String(), "\n")
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, c := range choices {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(`{"key": `)
		b.WriteString(encodeStr(c.Key))
		b.WriteString(`, "label": `)
		b.WriteString(encodeStr(c.Label))
		b.WriteString(`, "resume": `)
		b.WriteString(strconv.FormatBool(c.Resume))
		b.WriteByte('}')
	}
	b.WriteByte(']')
	return b.String()
}

type docChoiceResp struct {
	Key    laxString `json:"key"`
	Label  laxString `json:"label"`
	Resume laxBool   `json:"resume"`
}

type attachmentInfo struct {
	absent  bool
	ID      strictInt `json:"id"`
	Name    laxString `json:"name"`
	Type    laxString `json:"type"`
	Size    strictInt `json:"size"`
	Deleted laxBool   `json:"deleted"`
}

func (a *attachmentInfo) present() bool { return a != nil && !a.absent }

func (a *attachmentInfo) UnmarshalJSON(data []byte) error {
	type rawAttachmentInfo attachmentInfo
	return unmarshalObjectOrAbsent(data, (*rawAttachmentInfo)(a), &a.absent)
}

type remarkItem struct {
	absent      bool
	ID          strictInt       `json:"id"`
	By          *wireWho        `json:"by"`
	At          laxString       `json:"at"`
	ResolvedAt  json.RawMessage `json:"resolved_at"`
	Anchor      json.RawMessage `json:"anchor"`
	AnchorState laxString       `json:"anchor_state"`
	Body        laxString       `json:"body"`
}

func (r *remarkItem) present() bool { return r != nil && !r.absent }

func (r *remarkItem) UnmarshalJSON(data []byte) error {
	type rawRemarkItem remarkItem
	return unmarshalObjectOrAbsent(data, (*rawRemarkItem)(r), &r.absent)
}

type remarkAnchor struct {
	Quote laxString `json:"quote"`
}

type blockPayload struct {
	absent        bool
	ID            strictInt               `json:"id"`
	DocumentID    strictInt               `json:"document_id"`
	Position      strictInt               `json:"position"`
	Version       strictInt               `json:"version"`
	Type          laxString               `json:"type"`
	Heading       laxString               `json:"heading"`
	Description   laxString               `json:"description"`
	Content       laxString               `json:"content"`
	Caption       laxString               `json:"caption"`
	Status        laxString               `json:"status"`
	Archived      laxBool                 `json:"archived"`
	HeadingOnly   laxBool                 `json:"heading_only"`
	Beside        laxBool                 `json:"beside"`
	Panel         json.RawMessage         `json:"panel"`
	Owner         *wireWho                `json:"owner"`
	ModifiedBy    *wireWho                `json:"modified_by"`
	ModifiedAt    laxString               `json:"modified_at"`
	Attachment    *attachmentInfo         `json:"attachment"`
	Choices       laxSlice[docChoiceResp] `json:"choices"`
	Remarks       laxSlice[remarkItem]    `json:"remarks"`
	OpenProposals laxSlice[strictInt]     `json:"open_proposals"`
	Round         strictInt               `json:"round"`
}

func (b *blockPayload) present() bool { return b != nil && !b.absent }

func (b *blockPayload) UnmarshalJSON(data []byte) error {
	type rawBlockPayload blockPayload
	return unmarshalObjectOrAbsent(data, (*rawBlockPayload)(b), &b.absent)
}

type attachedThreadItem struct {
	ThreadID      strictInt `json:"thread_id"`
	ThreadSubject laxString `json:"thread_subject"`
	AccessMode    laxString `json:"access_mode"`
}

type deckPayload struct {
	ID                  strictInt                    `json:"id"`
	Title               laxString                    `json:"title"`
	State               laxString                    `json:"state"`
	Nature              laxString                    `json:"nature"`
	Round               strictInt                    `json:"round"`
	BlockCount          strictInt                    `json:"block_count"`
	Owner               *wireWho                     `json:"owner"`
	ArchivedAt          laxString                    `json:"archived_at"`
	ArchivedBy          laxString                    `json:"archived_by"`
	PinnedAt            laxString                    `json:"pinned_at"`
	ModifiedAt          laxString                    `json:"modified_at"`
	Display             laxString                    `json:"display"`
	Audience            laxString                    `json:"audience,omitempty"`
	AudienceHuman       laxString                    `json:"audience_human,omitempty"`
	AudienceReason      laxString                    `json:"audience_reason,omitempty"`
	HumanState          json.RawMessage              `json:"human_state,omitempty"`
	IsOrigin            presenceBool                 `json:"is_origin"`
	OriginThreadID      strictInt                    `json:"origin_thread_id"`
	OriginThreadSubject laxString                    `json:"origin_thread_subject"`
	AccessMode          laxString                    `json:"access_mode"`
	EffectiveAccessMode laxString                    `json:"effective_access_mode"`
	AttachedCount       strictInt                    `json:"attached_count"`
	AttachedThreads     laxSlice[attachedThreadItem] `json:"attached_threads"`
	GlobalRemarks       laxSlice[remarkItem]         `json:"global_remarks"`
	Blocks              laxSlice[blockPayload]       `json:"blocks"`
	LegacyDocumentID    strictInt                    `json:"legacy_document_id"`
}

type deckListResp struct {
	Items laxSlice[deckPayload] `json:"items"`
}

type documentItem struct {
	ID             strictInt       `json:"id"`
	Title          laxString       `json:"title"`
	Author         *wireWho        `json:"author"`
	CreatedAt      laxString       `json:"created_at"`
	Version        strictInt       `json:"version"`
	Content        laxString       `json:"content"`
	Display        laxString       `json:"display"`
	ArchivedAt     laxString       `json:"archived_at"`
	PinnedAt       laxString       `json:"pinned_at"`
	Unchanged      laxBool         `json:"unchanged"`
	Audience       laxString       `json:"audience,omitempty"`
	AudienceHuman  laxString       `json:"audience_human,omitempty"`
	AudienceReason laxString       `json:"audience_reason,omitempty"`
	HumanState     json.RawMessage `json:"human_state,omitempty"`
}

type documentListResp struct {
	Items laxSlice[documentItem] `json:"items"`
}

type docAttachResp struct {
	DocumentID          strictInt `json:"document_id"`
	DeckID              strictInt `json:"deck_id"`
	Title               laxString `json:"title"`
	Already             laxBool   `json:"already"`
	OriginThreadID      strictInt `json:"origin_thread_id"`
	AccessMode          laxString `json:"access_mode"`
	EffectiveAccessMode laxString `json:"effective_access_mode"`
}

type docReadyResp struct {
	Round strictInt `json:"round"`
}

type blockRemarkReminder struct {
	absent bool
	Text   laxString `json:"text"`
}

func (r *blockRemarkReminder) present() bool { return r != nil && !r.absent }

func (r *blockRemarkReminder) UnmarshalJSON(data []byte) error {
	type rawBlockRemarkReminder blockRemarkReminder
	return unmarshalObjectOrAbsent(data, (*rawBlockRemarkReminder)(r), &r.absent)
}

type blockRemarkResp struct {
	Remark        *remarkItem          `json:"remark"`
	BlockID       strictInt            `json:"block_id"`
	AnchorResumed laxBool              `json:"anchor_resumed"`
	Woken         laxString            `json:"woken"`
	Reminder      *blockRemarkReminder `json:"reminder"`
	Already       laxBool              `json:"already"`
}

type blockFileLine struct {
	absent  bool
	ID      strictInt `json:"id"`
	Grouped laxBool   `json:"grouped"`
}

func (l *blockFileLine) present() bool { return l != nil && !l.absent }

func (l *blockFileLine) UnmarshalJSON(data []byte) error {
	type rawBlockFileLine blockFileLine
	return unmarshalObjectOrAbsent(data, (*rawBlockFileLine)(l), &l.absent)
}

type blockFileResp struct {
	Round strictInt      `json:"round"`
	Block *blockPayload  `json:"block"`
	Line  *blockFileLine `json:"line"`
}

type blockVersionItem struct {
	Version    strictInt `json:"version"`
	Operation  laxString `json:"operation"`
	By         *wireWho  `json:"by"`
	At         laxString `json:"at"`
	Position   strictInt `json:"position"`
	Archived   laxBool   `json:"archived"`
	Status     laxString `json:"status"`
	Proposal   strictInt `json:"proposal"`
	Content    laxString `json:"content"`
	Attachment strictInt `json:"attachment"`
	PieceID    strictInt `json:"piece_id"`
	Caption    laxString `json:"caption"`
}

type blockVersionsResp struct {
	Block    *blockPayload              `json:"block"`
	Versions laxSlice[blockVersionItem] `json:"versions"`
	Items    laxSlice[blockVersionItem] `json:"items"`
}

type uploadAttachmentResp struct {
	Attachment *attachmentInfo `json:"attachment"`
	ID         strictInt       `json:"id"`
}

type displayResp struct {
	Display laxString `json:"display"`
}

type fileActionResp struct {
	Already laxBool   `json:"already"`
	Name    laxString `json:"name"`
}

type versionRequest struct {
	Version int64 `json:"version"`
}
