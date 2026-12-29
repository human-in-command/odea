package delivery

import (
	"encoding/json"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// NormalizeDeliveryItem converts a typed apiv3.DeliveryItem into Message.
// It returns false when any field needs the tolerant JSON fallback reader.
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
	var req *MessageRequest
	if mo.Request != nil {
		var targets []string
		if len(mo.Request.Targets) > 0 {
			targets = append([]string(nil), mo.Request.Targets...)
		}
		req = &MessageRequest{
			Present: true,
			ForMe:   mo.Request.ForMe,
			Targets: targets,
		}
	}
	var files []MessageFile
	if len(mo.Files) > 0 {
		files = make([]MessageFile, len(mo.Files))
		for i, f := range mo.Files {
			files[i] = MessageFile{
				ID:   strconv.FormatInt(f.ID, 10),
				Name: f.Name,
			}
		}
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
		Files:           files,
		System:          system,
		AuthorType:      authorType,
		ReplyTo:         replyTo,
		ReplyFile:       mo.ReplyToFile,
		AnsweredRequest: answered,
		AnswerProgress:  mo.AnswerProgress,
		CarriesAnswer:   mo.CarriesAnswer != nil && *mo.CarriesAnswer,
	}, true
}

// ErrUnreadable: a mailbox element that cannot be normalized (KeyError,
// TypeError of the Python).
type ErrUnreadable struct{ What string }

func (e *ErrUnreadable) Error() string { return "unreadable element: " + e.What }

func requireField(m map[string]json.RawMessage, k string) (json.RawMessage, error) {
	if m == nil {
		return nil, &ErrUnreadable{"an object is expected"}
	}
	v, ok := m[k]
	if !ok {
		return nil, &ErrUnreadable{k}
	}
	return v, nil
}

func parsePurposeRaw(raw json.RawMessage) *MessagePurpose {
	if !jsonTruthy(raw) {
		return nil
	}
	p, ok := rawObjectMap(raw)
	if !ok {
		return nil
	}
	out := &MessagePurpose{
		Handle:      jsonPyStrOr(p["handle"], ""),
		Name:        jsonPyStrOr(p["name"], ""),
		SessionCode: jsonPyStrOr(p["session_code"], ""),
		SessionName: jsonPyStrOr(p["session_name"], ""),
	}
	if jsonTruthy(p["for_me"]) {
		t := true
		out.ForMe = &t
	} else if b, ok := jsonBoolStrict(p["for_me"]); ok && !b {
		f := false
		out.ForMe = &f
	}
	return out
}

func parseExternalRaw(raw json.RawMessage) *MessageExternal {
	if !jsonTruthy(raw) {
		return nil
	}
	e, ok := rawObjectMap(raw)
	if !ok {
		return nil
	}
	return &MessageExternal{
		Name: jsonPyStrOr(e["name"], "?"),
		Team: jsonPyStrOr(e["team"], ""),
	}
}

func parseRequestRaw(raw json.RawMessage) *MessageRequest {
	if !jsonTruthy(raw) {
		return nil
	}
	r, ok := rawObjectMap(raw)
	if !ok {
		return nil
	}
	req := &MessageRequest{
		Present: true,
		ForMe:   jsonTruthy(r["for_me"]),
	}
	if rawTargets, ok := r["targets"]; ok && !isJSONNullOrEmpty(rawTargets) {
		var list []string
		if json.Unmarshal(rawTargets, &list) == nil && len(list) > 0 {
			req.Targets = list
		}
	}
	if an, ok := rawObjectMap(r["announcement"]); ok {
		teamName := "?"
		if tm, ok := rawObjectMap(an["team"]); ok {
			teamName = jsonPyStrOr(tm["name"], "?")
		}
		req.Announcement = &MessageAnnouncement{
			TeamName: teamName,
			State:    jsonPyStr(an["state"]),
			Line:     jsonPyStrOr(an["line"], "?"),
		}
	}
	return req
}

func parseFilesRaw(raw json.RawMessage) []MessageFile {
	if isJSONNullOrEmpty(raw) {
		return nil
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []MessageFile
	for _, entry := range list {
		f, ok := rawObjectMap(entry)
		if !ok {
			continue
		}
		out = append(out, MessageFile{
			ID:   jsonPyStr(f["id"]),
			Name: jsonPyStr(f["name"]),
		})
	}
	return out
}

func parseReplyFileRaw(raw json.RawMessage) *apiv3.ReplyFile {
	if isJSONNullOrEmpty(raw) {
		return nil
	}
	var f apiv3.ReplyFile
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	return &f
}

// Normalize follows `normaliser`: a mailbox element (Odea's shape) → the
// normalized message.
func Normalize(raw []byte) (Message, error) {
	item, ok := rawObjectMap(raw)
	if !ok {
		return Message{}, &ErrUnreadable{"an object is expected"}
	}
	kind, err := requireField(item, "kind")
	if err != nil {
		return Message{}, err
	}
	cur, err := requireField(item, "cursor")
	if err != nil {
		return Message{}, err
	}
	if k, ok := jsonStringStrict(kind); ok && k == "breadcrumb" {
		return normalizeBreadcrumbRaw(item, cur)
	}
	return normalizeMessageRaw(item, cur)
}

func normalizeBreadcrumbRaw(item map[string]json.RawMessage, cur json.RawMessage) (Message, error) {
	bv, err := requireField(item, "breadcrumb")
	if err != nil {
		return Message{}, err
	}
	b, _ := rawObjectMap(bv)
	thv, err := requireField(b, "thread")
	if err != nil {
		return Message{}, err
	}
	th, _ := rawObjectMap(thv)
	tid, err := requireField(th, "id")
	if err != nil {
		return Message{}, err
	}
	id, err := requireField(b, "id")
	if err != nil {
		return Message{}, err
	}
	line, err := requireField(b, "line")
	if err != nil {
		return Message{}, err
	}
	ak, err := requireField(b, "kind")
	if err != nil {
		return Message{}, err
	}
	var createdAt string
	if rawCreated, hasCreated := b["created_at"]; hasCreated {
		createdAt = jsonPyStr(rawCreated)
	}
	var thread string
	if jsonTruthy(tid) {
		thread = jsonPyStr(tid)
	}
	return Message{
		Kind:           "ariane",
		Cursor:         jsonPyStr(cur),
		ID:             "ariane-" + jsonPyStr(id),
		Thread:         thread,
		Subject:        jsonPyStrOr(th["subject"], ""),
		Author:         senderOfRaw(b["from"]),
		Content:        jsonPyStr(line),
		CreatedAt:      createdAt,
		BreadcrumbKind: strings.ReplaceAll(jsonPyStr(ak), "_", " "),
		External:       parseExternalRaw(b["external"]),
	}, nil
}

func normalizeMessageRaw(item map[string]json.RawMessage, cur json.RawMessage) (Message, error) {
	mv, err := requireField(item, "message")
	if err != nil {
		return Message{}, err
	}
	mo, ok := rawObjectMap(mv)
	if !ok {
		return Message{}, &ErrUnreadable{"message"}
	}
	id, err := requireField(mo, "id")
	if err != nil {
		return Message{}, err
	}
	thv, err := requireField(mo, "thread")
	if err != nil {
		return Message{}, err
	}
	th, _ := rawObjectMap(thv)
	tid, err := requireField(th, "id")
	if err != nil {
		return Message{}, err
	}
	content, err := requireField(mo, "content")
	if err != nil {
		return Message{}, err
	}
	created, err := requireField(mo, "created_at")
	if err != nil {
		return Message{}, err
	}
	author, _ := rawObjectMap(mo["author"])
	var replyTo int64
	if n, ok := jsonInt(mo["reply_to"]); ok && n > 0 {
		replyTo = n
	}
	kindStr, _ := jsonStringStrict(mo["kind"])
	return Message{
		Kind:            "message",
		Cursor:          jsonPyStr(cur),
		ID:              jsonPyStr(id),
		Thread:          jsonPyStr(tid),
		Subject:         jsonPyStrOr(th["subject"], ""),
		Author:          senderOfRaw(mo["author"]),
		Code:            jsonPyStrOr(author["session_code"], ""),
		Role:            jsonPyStrOr(author["session_role"], ""),
		Content:         jsonPyStr(content),
		CreatedAt:       jsonPyStr(created),
		Request:         parseRequestRaw(mo["request"]),
		For:             parsePurposeRaw(mo["for"]),
		External:        parseExternalRaw(mo["external"]),
		Files:           parseFilesRaw(mo["files"]),
		System:          kindStr == "system" || !jsonTruthy(mo["author"]),
		CarriesAnswer:   jsonTruthy(mo["carries_answer"]),
		AuthorType:      jsonPyStrOr(author["agent_type"], ""),
		ReplyTo:         replyTo,
		ReplyFile:       parseReplyFileRaw(mo["reply_to_file"]),
		AnsweredRequest: jsonTruthy(mo["answered_request"]),
		AnswerProgress:  parseAnswerProgressRaw(mo["answer_progress"]),
	}, nil
}

func parseAnswerProgressRaw(raw json.RawMessage) *apiv3.DeliveryAnswerProgress {
	if !jsonTruthy(raw) {
		return nil
	}
	var out apiv3.DeliveryAnswerProgress
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return &out
}

// senderOfRaw: `name@machine`; another owner's agent, which Odea serves
// without a handle, by its name; "Odea" without an author.
func senderOfRaw(raw json.RawMessage) string {
	a, ok := rawObjectMap(raw)
	if !ok {
		return "Odea"
	}
	if jsonTruthy(a["handle"]) {
		return jsonPyStr(a["handle"])
	}
	if jsonTruthy(a["name"]) {
		return jsonPyStr(a["name"])
	}
	return "Odea"
}
