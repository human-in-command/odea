package content

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	clearWriteDeadline(w)
	// The path is checked before the upload is read, as the public route always did.
	if _, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id"); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	input, err := extractAttachmentUpload(w, r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.finishUploadAttachment(w, r, input)
}

func (h *Handler) handleUIUploadAttachment(writer http.ResponseWriter, request *http.Request) {
	clearWriteDeadline(writer)
	input, err := extractUIAttachmentUpload(writer, request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.finishUploadAttachment(writer, request, input)
}

func (h *Handler) finishUploadAttachment(writer http.ResponseWriter, request *http.Request, in contentapp.UploadAttachmentInput) {
	defer in.Close()
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	att, err := h.deps.Content.UploadAttachment(request.Context(), actor, threadID, in)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if att.MessageID != nil {
		h.deps.PublishThreadMessageWakeup(request.Context(), threadID, *att.MessageID, domain.MessageKindMessage)
	}
	resp := attachmentUploadResponse{Attachment: AttachmentToJSON(att)}
	if att.MessageID != nil {
		msg := attachmentUploadMessage{ID: *att.MessageID}
		if disp := strings.TrimSpace(request.URL.Query().Get("display")); disp != "" {
			msg.Display = domain.MessageDisplay(disp)
		}
		resp.Message = &msg
	}
	httpx.WriteJSON(writer, http.StatusCreated, resp)
}

func extractAttachmentUpload(w http.ResponseWriter, r *http.Request) (contentapp.UploadAttachmentInput, error) {
	rawCT := r.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(rawCT)
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "multipart/form-data":
		return extractMultipartAttachment(w, r)
	case "application/json":
		return extractJSONAttachment(w, r)
	default:
		return extractRawAttachment(w, r, rawCT), nil
	}
}

func extractUIAttachmentUpload(writer http.ResponseWriter, request *http.Request) (contentapp.UploadAttachmentInput, error) {
	rawCT := request.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(rawCT)
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "multipart/form-data":
		return extractMultipartAttachment(writer, request)
	case "application/json":
		return extractUIJSONAttachment(writer, request)
	default:
		return extractRawAttachment(writer, request, rawCT), nil
	}
}

func extractMultipartAttachment(w http.ResponseWriter, r *http.Request) (contentapp.UploadAttachmentInput, error) {
	r.Body = http.MaxBytesReader(w, r.Body, apiv3.AttachmentMaxBytes+1<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return contentapp.UploadAttachmentInput{}, domain.NewRefusal(
				http.StatusRequestEntityTooLarge,
				apiv3.CodeAttachmentTooLarge,
				fmt.Sprintf("Attachment exceeds the %d MiB size limit.", apiv3.AttachmentMaxBytes>>20),
				"Upload a smaller file.",
			)
		}
		return contentapp.UploadAttachmentInput{}, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid multipart upload.", "Provide a valid multipart/form-data file part.").WithCause(err)
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		// Fall back to first available file part.
		if r.MultipartForm != nil {
			for _, list := range r.MultipartForm.File {
				if len(list) > 0 {
					hdr = list[0]
					file, err = hdr.Open()
					break
				}
			}
		}
	}
	if err != nil || file == nil {
		return contentapp.UploadAttachmentInput{}, domain.InvalidInput(apiv3.CodeEmptyAttachment, "Missing file part in multipart upload.", "Include a 'file' form field.")
	}
	// The part is streamed to the object store (spooled to disk past 32 MiB by
	// the multipart parser), never read whole into memory.
	size := int64(-1)
	if hdr != nil {
		size = hdr.Size
		if domain.HoldsNUL(hdr.Filename) {
			return contentapp.UploadAttachmentInput{}, domain.NULTextRefusal("name")
		}
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" && hdr != nil {
		name = hdr.Filename
	}
	partCT := ""
	if hdr != nil {
		partCT = hdr.Header.Get("Content-Type")
	}
	var formCarrier *bool
	if rawForm := strings.ToLower(strings.TrimSpace(r.FormValue("carrier"))); rawForm != "" {
		switch rawForm {
		case "false", "0", "no":
			v := false
			formCarrier = &v
		case "true", "1", "yes":
			v := true
			formCarrier = &v
		}
	}
	carrier := parseCarrierFlag(r, formCarrier)
	return contentapp.UploadAttachmentInput{
		Name:               name,
		ContentType:        ResolveAttachmentContentType(name, partCT, nil),
		Body:               file,
		Size:               size,
		Release:            func() { _ = file.Close() }, // read-only multipart body
		SkipCarrierMessage: !carrier,
	}, nil
}

func extractUIJSONAttachment(writer http.ResponseWriter, request *http.Request) (contentapp.UploadAttachmentInput, error) {
	var body struct {
		Name        string `json:"name"`
		ContentType string `json:"content_type"`
		DataBase64  string `json:"data_base64"`
		Carrier     *bool  `json:"carrier"`
	}
	if err := httpx.DecodeJSON(writer, request, &body, apiv3.AttachmentMaxBytes+1<<20); err != nil {
		return contentapp.UploadAttachmentInput{}, err
	}
	return finishJSONAttachment(request, body.Name, body.ContentType, body.DataBase64, body.Carrier)
}

func extractJSONAttachment(w http.ResponseWriter, r *http.Request) (contentapp.UploadAttachmentInput, error) {
	var body struct {
		Name          string `json:"name"`
		ContentType   string `json:"content_type"`
		DataBase64    string `json:"data_base64"`
		ContentBase64 string `json:"content_base64"`
		Data          string `json:"data"`
		Carrier       *bool  `json:"carrier"`
	}
	if err := httpx.DecodeJSON(w, r, &body, apiv3.AttachmentMaxBytes+1<<20); err != nil {
		return contentapp.UploadAttachmentInput{}, err
	}
	encoded := body.DataBase64
	if encoded == "" {
		encoded = body.ContentBase64
	}
	if encoded == "" {
		encoded = body.Data
	}
	return finishJSONAttachment(r, body.Name, body.ContentType, encoded, body.Carrier)
}

func finishJSONAttachment(request *http.Request, name, contentType, encoded string, carrierFlag *bool) (contentapp.UploadAttachmentInput, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return contentapp.UploadAttachmentInput{}, domain.InvalidInput(apiv3.CodeInvalidField, "Attachment data is not valid base64.", "Encode binary content with standard base64.")
	}
	if name == "" {
		name = request.URL.Query().Get("name")
	}
	carrier := parseCarrierFlag(request, carrierFlag)
	return contentapp.UploadAttachmentInput{
		Name:               name,
		ContentType:        ResolveAttachmentContentType(name, contentType, raw),
		Data:               raw,
		SkipCarrierMessage: !carrier,
	}, nil
}

// extractRawAttachment streams a raw body upload, used by the contract suite: the
// body stays bounded by the size ceiling, and an oversized upload surfaces as a 413
// from the reader.
//
//webcontract:raw-body
func extractRawAttachment(w http.ResponseWriter, r *http.Request, rawCT string) contentapp.UploadAttachmentInput {
	limited := &maxBytesUploadReader{r: http.MaxBytesReader(w, r.Body, apiv3.AttachmentMaxBytes+1)}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		name = strings.TrimSpace(r.Header.Get("X-Filename"))
	}
	carrier := parseCarrierFlag(r, nil)
	return contentapp.UploadAttachmentInput{
		Name:               name,
		ContentType:        ResolveAttachmentContentType(name, rawCT, nil),
		Body:               limited,
		Size:               r.ContentLength,
		SkipCarrierMessage: !carrier,
	}
}

// maxBytesUploadReader converts the http.MaxBytesError of a streamed body into the
// attachment-too-large refusal.
type maxBytesUploadReader struct{ r io.Reader }

func (m *maxBytesUploadReader) Read(p []byte) (int, error) {
	n, err := m.r.Read(p)
	var maxErr *http.MaxBytesError
	if err != nil && errors.As(err, &maxErr) {
		return n, domain.NewRefusal(
			http.StatusRequestEntityTooLarge,
			apiv3.CodeAttachmentTooLarge,
			fmt.Sprintf("Attachment exceeds the %d MiB size limit.", apiv3.AttachmentMaxBytes>>20),
			"Upload a smaller file.",
		)
	}
	return n, err
}

func parseCarrierFlag(r *http.Request, formOrBody *bool) bool {
	if formOrBody != nil {
		return *formOrBody
	}
	raw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("carrier")))
	switch raw {
	case "false", "0", "no":
		return false
	case "true", "1", "yes":
		return true
	}
	return true
}

func ResolveAttachmentContentType(name, rawCT string, data []byte) string {
	if len(data) > 0 {
		return domain.DetectAttachmentContentType(data)
	}
	mt, _, err := mime.ParseMediaType(rawCT)
	if err == nil {
		mt = strings.ToLower(strings.TrimSpace(mt))
	} else {
		mt = strings.ToLower(strings.TrimSpace(rawCT))
	}
	if mt != "" && mt != "application/octet-stream" {
		if _, ok := domain.AllowedAttachmentContentTypes[mt]; ok {
			return mt
		}
		if mt == "image/svg+xml" || mt == "text/html" || mt == "application/xhtml+xml" ||
			mt == "text/xml" || mt == "application/xml" ||
			mt == "text/javascript" || mt == "application/javascript" ||
			strings.HasPrefix(mt, "text/") ||
			strings.Contains(mt, "svg") || strings.Contains(mt, "html") || strings.Contains(mt, "script") {
			return "text/plain"
		}
		return "application/octet-stream"
	}
	if ext := strings.ToLower(path.Ext(strings.TrimSpace(name))); ext != "" {
		switch ext {
		case ".webp":
			return "image/webp"
		case ".png":
			return "image/png"
		case ".jpg", ".jpeg":
			return "image/jpeg"
		case ".gif":
			return "image/gif"
		case ".pdf":
			return "application/pdf"
		case ".zip":
			return "application/zip"
		}
	}
	return "application/octet-stream"
}

func (h *Handler) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	includeArchived := httpx.QueryBool(r, "archived")
	limit := httpx.QueryInt(r, "limit", apiv3.PageLimitDefault)
	list, err := h.deps.Content.ListAttachments(r.Context(), actor, threadID, includeArchived, limit)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("order")), "recent") {
		for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
			list[i], list[j] = list[j], list[i]
		}
	}
	attIDs := make([]int64, 0, len(list))
	for _, att := range list {
		attIDs = append(attIDs, att.ID)
	}
	decksByAtt, err := LoadAttachmentDecksBulk(r.Context(), h.deps.Content, attIDs)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.maskAttachmentsForViewer(r.Context(), actor.UserID, list)
	items := make([]attachmentResponse, 0, len(list))
	for _, att := range list {
		item := AttachmentToJSON(att)
		if info, ok := decksByAtt[att.ID]; ok {
			item.DeckID = info.DeckID
			item.DocumentTitle = info.DocumentTitle
		}
		items = append(items, item)
	}
	httpx.WriteJSON(w, http.StatusOK, attachmentListResponse{
		Items:      items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
}

func clearWriteDeadline(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return
	}
}
