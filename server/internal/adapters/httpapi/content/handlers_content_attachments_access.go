package content

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

var (
	attachmentTokenSecretOnce sync.Once
	attachmentTokenSecret     []byte
)

func getAttachmentTokenSecret() []byte {
	attachmentTokenSecretOnce.Do(func() {
		attachmentTokenSecret = make([]byte, 32)
		_, _ = rand.Read(attachmentTokenSecret)
	})
	return attachmentTokenSecret
}

func (h *Handler) attachmentTokenSecret() []byte {
	if h.deps.Content != nil {
		if derived := h.deps.Content.AttachmentTokenSecret(); len(derived) > 0 {
			return derived
		}
	}
	return getAttachmentTokenSecret()
}

func (h *Handler) signAttachmentToken(threadID, attID int64, expiresAt time.Time) string {
	payload := fmt.Sprintf("%d:%d:%d", threadID, attID, expiresAt.Unix())
	mac := hmac.New(sha256.New, h.attachmentTokenSecret())
	_, _ = mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return base64.RawURLEncoding.EncodeToString([]byte(payload + ":" + sig))
}

func (h *Handler) verifyAttachmentToken(rawTok string, threadID, attID int64) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(rawTok))
	if err != nil {
		return false
	}
	parts := strings.Split(string(decoded), ":")
	if len(parts) != 4 {
		return false
	}
	gotTID, err1 := strconv.ParseInt(parts[0], 10, 64)
	gotAID, err2 := strconv.ParseInt(parts[1], 10, 64)
	expUnix, err3 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	if gotTID != threadID || gotAID != attID {
		return false
	}
	if h.deps.Clock.Now().UTC().Unix() > expUnix {
		return false
	}
	payload := fmt.Sprintf("%d:%d:%d", gotTID, gotAID, expUnix)
	mac := hmac.New(sha256.New, h.attachmentTokenSecret())
	_, _ = mac.Write([]byte(payload))
	expectedSig := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(parts[3]), []byte(expectedSig))
}

func (h *Handler) getAttachmentMetadataForRequest(r *http.Request, actor domain.Actor, threadID, attID int64) (domain.Attachment, error) {
	var (
		att domain.Attachment
		err error
	)
	if actor.IsAuthenticated() {
		att, err = h.deps.Content.GetAttachmentMetadata(r.Context(), actor, threadID, attID)
	} else {
		tok := strings.TrimSpace(r.URL.Query().Get("token"))
		if tok == "" || !h.verifyAttachmentToken(tok, threadID, attID) {
			return domain.Attachment{}, domain.Unauthorized(
				apiv3.CodeUnknownToken,
				"Attachment download token is missing, invalid, or expired.",
				"Request a fresh download token via /attachments/{id}/token.",
			)
		}
		att, err = h.deps.Content.GetAttachmentMetadataByToken(r.Context(), threadID, attID)
	}
	if err == nil {
		att.ContentType = ResolveAttachmentContentType(att.Name, att.ContentType, nil)
	}
	return att, err
}

func (h *Handler) DownloadAttachmentForRequest(r *http.Request, actor domain.Actor, threadID, attID int64) (domain.Attachment, io.ReadCloser, error) {
	var (
		att domain.Attachment
		rc  io.ReadCloser
		err error
	)
	if actor.IsAuthenticated() {
		att, rc, err = h.deps.Content.DownloadAttachment(r.Context(), actor, threadID, attID)
	} else {
		tok := strings.TrimSpace(r.URL.Query().Get("token"))
		if tok == "" || !h.verifyAttachmentToken(tok, threadID, attID) {
			return domain.Attachment{}, nil, domain.Unauthorized(
				apiv3.CodeUnknownToken,
				"Attachment download token is missing, invalid, or expired.",
				"Request a fresh download token via /attachments/{id}/token.",
			)
		}
		att, rc, err = h.deps.Content.DownloadAttachmentByToken(r.Context(), threadID, attID)
	}
	if err == nil {
		att.ContentType = ResolveAttachmentContentType(att.Name, att.ContentType, nil)
	}
	return att, rc, err
}

func sanitizeDispositionFilename(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if r >= 32 && r < 127 && r != '"' && r != '\\' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "attachment"
	}
	return b.String()
}

func (h *Handler) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	clearWriteDeadline(w)
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	attID, err := httpx.ParsePositiveID(r.PathValue("attachment_id"), "attachment_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	att, rc, err := h.DownloadAttachmentForRequest(r, actor, threadID, attID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	defer func() { _ = rc.Close() }() // read-only object stream

	servedCT, mode := domain.AttachmentDownloadPolicy(att.ContentType)
	writeAttachment(w, r, att, rc, servedCT, mode)
}

func writeAttachment(writer http.ResponseWriter, request *http.Request, att domain.Attachment, reader io.Reader, servedCT, mode string) {
	writer.Header().Set("Content-Type", servedCT)
	writer.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", mode, sanitizeDispositionFilename(att.Name)))
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("Referrer-Policy", "no-referrer")
	writer.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if att.SHA256 != "" {
		writer.Header().Set("ETag", fmt.Sprintf("%q", att.SHA256))
	}
	if rs, ok := reader.(io.ReadSeeker); ok {
		http.ServeContent(writer, request, att.Name, att.CreatedAt, rs)
		return
	}
	writer.Header().Set("Content-Length", strconv.FormatInt(att.SizeBytes, 10))
	writer.WriteHeader(http.StatusOK)
	// Best-effort streaming copy after headers are committed.
	_, _ = io.Copy(writer, reader)
}

func (h *Handler) handleAttachmentToken(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	attID, err := httpx.ParsePositiveID(r.PathValue("attachment_id"), "attachment_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.deps.Content.GetAttachmentMetadata(r.Context(), actor, threadID, attID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	expiresAt := h.deps.Clock.Now().UTC().Add(2 * time.Hour)
	tok := h.signAttachmentToken(threadID, attID, expiresAt)
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, attachmentTokenResponse{
		Token:      tok,
		ExpiresAt:  expiresAt.Format(time.RFC3339Nano),
		ExpiresInS: 7200,
	})
}
