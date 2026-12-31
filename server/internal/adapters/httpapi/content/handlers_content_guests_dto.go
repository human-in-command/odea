package content

import (
	"encoding/json"
	"strings"
	"time"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func sanitizeGuestJSONHandle(authorKind, handle, author string) string {
	switch authorKind {
	case "system", "systeme":
		return ""
	case "human":
		return handle
	case "guest":
		if strings.Contains(handle, "@") || strings.Contains(handle, "#") {
			if author != "" {
				return author
			}
		}
		return handle
	default:
		if idx := strings.IndexByte(handle, '#'); idx >= 0 {
			handle = handle[:idx]
		}
		if idx := strings.IndexByte(handle, '@'); idx >= 0 {
			handle = handle[:idx]
		}
		return strings.TrimSpace(handle)
	}
}

// GuestAccessResponse is the access step carried by a guest message that records
// a gateway event. in and up_to are always null.
type GuestAccessResponse struct {
	By        string          `json:"by"`
	ExpiresOn json.RawMessage `json:"expires_on"` // forwarded from the stored event data
	In        *string         `json:"in"`
	Step      string          `json:"step"`
	UpTo      *string         `json:"up_to"`
}

type guestMessageAttachmentJSON struct {
	ContentType string `json:"content_type"`
	ID          int64  `json:"id"`
	Image       bool   `json:"image"`
	Name        string `json:"name,omitempty"`
}

func guestAttachmentToJSON(id int64, name, storedCT string) guestMessageAttachmentJSON {
	servedCT, _, image := domain.GuestAttachmentPolicy(ResolveAttachmentContentType(name, storedCT, nil))
	return guestMessageAttachmentJSON{ContentType: servedCT, ID: id, Image: image, Name: name}
}

type guestMessageDocumentJSON struct {
	ID    int64  `json:"id,omitempty"`
	Title string `json:"title,omitempty"`
}

// guestMessageResponse is one message of the guest view. attachments lists every file it
// carries, attachment the first; document names the document, answer_to the message replied
// to; each is null or empty when the guest may read none of it. mine is true when this guest
// wrote the message.
type GuestMessageResponse struct {
	Access       *GuestAccessResponse          `json:"access"`
	AnswerTo     *int64                        `json:"answer_to"`
	At           string                        `json:"at"`
	Attachment   *guestMessageAttachmentJSON   `json:"attachment"`
	Attachments  []guestMessageAttachmentJSON  `json:"attachments"`
	Author       string                        `json:"author"`
	AuthorHandle string                        `json:"author_handle"`
	Content      string                        `json:"content"`
	Document     *guestMessageDocumentJSON     `json:"document"`
	Event        domain.GuestThreadEvent       `json:"event,omitempty"`
	ID           int64                         `json:"id"`
	Kind         domain.GuestMessageAuthorKind `json:"kind"`
	Mine         bool                          `json:"mine"`
	Type         domain.MessageKind            `json:"type"`
}

type guestDocumentResponse struct {
	At     string `json:"at"`
	Author string `json:"author"`
	ID     int64  `json:"id"`
	Title  string `json:"title"`
}

// guestViewResponse is the guest view wire shape. Fields follow the sorted JSON
// names, the order the former map encoder used. token and header appear only on
// the activation answer.
type guestViewResponse struct {
	Allowed        []domain.GatewayAllowedAction `json:"allowed"`
	Closed         bool                          `json:"closed"`
	Documents      []guestDocumentResponse       `json:"documents"`
	DocumentsTotal int                           `json:"documents_total"`
	DocumentsCut   bool                          `json:"documents_cut,omitempty"`
	ExpiresOn      string                        `json:"expires_on"`
	Gateway        int64                         `json:"gateway"`
	Header         *string                       `json:"header,omitempty"`
	Help           string                        `json:"help"`
	HistoryScope   domain.GatewayHistoryScope    `json:"history_scope"`
	Last           int64                         `json:"last"`
	Messages       []GuestMessageResponse        `json:"messages"`
	MoreRemaining  bool                          `json:"more_remaining"`
	Name           string                        `json:"name"`
	Older          bool                          `json:"older"`
	Permissions    domain.GatewayPermission      `json:"permissions"`
	Subject        string                        `json:"subject"`
	Thread         int64                         `json:"thread"`
	Token          *string                       `json:"token,omitempty"`
}

func guestViewToJSON(v contentapp.GuestView) guestViewResponse {
	msgs := make([]GuestMessageResponse, 0, len(v.Messages))
	for _, m := range v.Messages {
		authorKind := m.AuthorKind
		if authorKind == "" {
			authorKind = m.Kind
		}
		attachments := make([]guestMessageAttachmentJSON, 0, len(m.Attachments))
		for _, f := range m.Attachments {
			attachments = append(attachments, guestAttachmentToJSON(f.ID, f.Name, f.ContentType))
		}
		var attachment *guestMessageAttachmentJSON
		if len(attachments) > 0 {
			attachment = &attachments[0]
		}
		var document *guestMessageDocumentJSON
		if m.Document != nil {
			document = &guestMessageDocumentJSON{ID: m.Document.ID, Title: m.Document.Title}
		}
		msgs = append(msgs, GuestMessageResponse{
			AnswerTo:     m.ReplyTo,
			Attachment:   attachment,
			Attachments:  attachments,
			Document:     document,
			Mine:         m.Mine,
			Event:        m.Event,
			ID:           m.ID,
			Kind:         domain.GuestMessageAuthorKind(authorKind),
			Type:         domain.MessageKind(m.Kind),
			Author:       m.Author,
			AuthorHandle: sanitizeGuestJSONHandle(authorKind, m.AuthorHandle, m.Author),
			Content:      m.Content,
			At:           m.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	docs := make([]guestDocumentResponse, 0, len(v.Documents))
	for _, d := range v.Documents {
		docs = append(docs, guestDocumentResponse{
			ID:     d.ID,
			Title:  d.Title,
			Author: d.Author.Name,
			At:     d.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	rawAllowed := v.Gateway.AllowedActions()
	allowed := make([]domain.GatewayAllowedAction, len(rawAllowed))
	for i, a := range rawAllowed {
		allowed[i] = domain.GatewayAllowedAction(a)
	}
	return guestViewResponse{
		Gateway:        v.Gateway.ID,
		Thread:         v.Thread.ID,
		Subject:        v.Thread.Subject,
		Name:           v.Gateway.Name,
		Closed:         v.Thread.State != "open",
		ExpiresOn:      v.Gateway.ExpiresAt.UTC().Format(time.RFC3339Nano),
		Permissions:    domain.GatewayPermission(v.Gateway.NormalizedPermissions()),
		Allowed:        allowed,
		HistoryScope:   domain.GatewayHistoryScope(v.Gateway.HistoryScope()),
		Older:          v.Gateway.SinceMessageID != nil,
		Help:           "Guest gateway: this thread only. Use X-Odea-Gateway header.",
		Messages:       msgs,
		Documents:      docs,
		DocumentsTotal: len(docs),
		DocumentsCut:   v.DocumentsCut,
		Last:           v.LastID,
		MoreRemaining:  v.MoreRemaining,
	}
}
