package delivery

import (
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// NormalizeDeliveryItem converts a typed apiv3.DeliveryItem into Message.
// It returns false when any field needs the tolerant pyjson fallback reader.
func NormalizeDeliveryItem(it apiv3.DeliveryItem) (Message, bool) {
	if it.Cursor == "" {
		return Message{}, false
	}
	switch it.Kind {
	case apiv3.DeliveryItemKindBreadcrumb:
		return normalizeDeliveryBreadcrumb(it.Cursor, it.Breadcrumb)
	case apiv3.DeliveryItemKindMessage:
		return normalizeDeliveryMessage(it.Cursor, it.Message)
	default:
		return Message{}, false
	}
}

func normalizeDeliveryBreadcrumb(cursor string, b *apiv3.DeliveryBreadcrumb) (Message, bool) {
	if b == nil || b.ID <= 0 || b.Kind == "" || b.Line == "" || b.CreatedAt == "" || b.Thread.ID <= 0 {
		return Message{}, false
	}
	author := "Odea"
	if h := b.From.Handle.Ptr(); h != nil && *h != "" {
		author = *h
	} else if b.From.Name != nil && *b.From.Name != "" {
		author = *b.From.Name
	}
	var ext any
	if b.External != nil {
		ext = *b.External
	}
	return Message{
		Kind:           "ariane",
		Cursor:         cursor,
		ID:             "ariane-" + strconv.FormatInt(b.ID, 10),
		Thread:         strconv.FormatInt(b.Thread.ID, 10),
		Subject:        b.Thread.Subject,
		Author:         author,
		Content:        b.Line,
		CreatedAt:      b.CreatedAt,
		BreadcrumbKind: strings.ReplaceAll(string(b.Kind), "_", " "),
		External:       ext,
	}, true
}

func isZeroDeliveryAuthor(a *apiv3.DeliveryAuthor) bool {
	return a.Name == "" && a.AgentType == "" && a.Handle == nil && a.DisplayName == nil &&
		a.External == nil && a.PublicNameSource == nil && a.OwnerDisplayName == nil &&
		a.Ref == nil && a.Repo == nil && a.SessionCode == nil && a.SessionRole == nil
}

func normalizeDeliveryMessage(cursor string, mo *apiv3.DeliveryMessage) (Message, bool) {
	if mo == nil || mo.ID <= 0 || mo.Thread.ID <= 0 || mo.Content == "" || mo.CreatedAt == "" {
		return Message{}, false
	}
	author, code, role, authorType := "Odea", "", "", ""
	system := mo.Kind == apiv3.MessageKindSystem
	if mo.Author == nil {
		system = true
	} else {
		if isZeroDeliveryAuthor(mo.Author) {
			return Message{}, false
		}
		if mo.Author.Handle != nil && *mo.Author.Handle != "" {
			author = *mo.Author.Handle
		} else if mo.Author.Name != "" {
			author = mo.Author.Name
		}
		if mo.Author.SessionCode != nil {
			code = *mo.Author.SessionCode
		}
		if mo.Author.SessionRole != nil {
			role = *mo.Author.SessionRole
		}
		authorType = mo.Author.AgentType
	}
	var replyTo int64
	if mo.ReplyTo != nil && *mo.ReplyTo > 0 {
		replyTo = *mo.ReplyTo
	}
	var req, ext, files any
	if mo.Request != nil {
		req = mo.Request
	}
	if mo.External != nil {
		ext = *mo.External
	}
	if len(mo.Files) > 0 {
		files = mo.Files
	}
	answered := mo.AnsweredRequest != nil && *mo.AnsweredRequest
	return Message{
		Kind:            "message",
		Cursor:          cursor,
		ID:              strconv.FormatInt(mo.ID, 10),
		Thread:          strconv.FormatInt(mo.Thread.ID, 10),
		Subject:         mo.Thread.Subject,
		Author:          author,
		Code:            code,
		Role:            role,
		Content:         mo.Content,
		CreatedAt:       mo.CreatedAt,
		Request:         req,
		External:        ext,
		Files:           files,
		System:          system,
		AuthorType:      authorType,
		ReplyTo:         replyTo,
		AnsweredRequest: answered,
	}, true
}
