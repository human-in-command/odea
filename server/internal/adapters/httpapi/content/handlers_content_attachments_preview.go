package content

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) handleAttachmentPreview(w http.ResponseWriter, r *http.Request) {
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
	defer func() { _ = rc.Close() }()

	switch {
	case strings.HasPrefix(att.ContentType, "image/"):
		writeAttachmentImagePreview(w, att, rc)
	case att.ContentType == "application/zip":
		writeAttachmentZipPreview(r.Context(), w, att, rc)
	case att.ContentType == "application/pdf":
		writeAttachmentPDFPreview(r.Context(), w, att, rc)
	case strings.HasPrefix(att.ContentType, "video/"):
		if !writeAttachmentVideoPreview(r.Context(), w, att, rc) {
			writeAttachmentUnsupportedPreview(w, att)
		}
	default:
		writeAttachmentUnsupportedPreview(w, att)
	}
}

func writeAttachmentImagePreview(w http.ResponseWriter, att domain.Attachment, rc io.Reader) {
	headerBytes, _ := io.ReadAll(io.LimitReader(rc, 256*1024))
	width, height, animated, format, ok := ProbeImageHeader(att.ContentType, headerBytes)
	if !ok {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewUnavailableKindResponse{
			ID:          att.ID,
			State:       "unavailable",
			Reason:      "decode_failed",
			Kind:        "image",
			ContentType: att.ContentType,
			Size:        att.SizeBytes,
			Name:        att.Name,
		})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, AttachmentPreviewImageResponse{
		ID:    att.ID,
		State: "ready",
		Image: AttachmentPreviewSize{
			Width:    width,
			Height:   height,
			Animated: animated,
		},
		Kind:        "image",
		Format:      format,
		Width:       width,
		Height:      height,
		Animated:    animated,
		ContentType: att.ContentType,
		Size:        att.SizeBytes,
		Name:        att.Name,
	})
}

func writeAttachmentZipPreview(ctx context.Context, w http.ResponseWriter, att domain.Attachment, rc io.Reader) {
	if IsOfficeArchiveName(att.Name) {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewZipResponse{
			ID:    att.ID,
			State: "ready",
			Zip: attachmentPreviewZip{
				Office:    true,
				Entries:   0,
				List:      []attachmentPreviewZipEntry{},
				Truncated: false,
			},
			Kind:        "zip",
			Entries:     []attachmentPreviewZipEntry{},
			Count:       0,
			ContentType: att.ContentType,
			Size:        att.SizeBytes,
			Name:        att.Name,
		})
		return
	}
	if att.SizeBytes > httpx.MaxZipPreviewArchiveBytes {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewRefusalResponse{ID: att.ID, State: "unavailable", Reason: "too_large"})
		return
	}
	release, acqErr := httpx.AcquireMediaDecode(ctx)
	if acqErr != nil {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewRefusalResponse{ID: att.ID, State: "unavailable", Reason: "busy"})
		return
	}
	raw, err := io.ReadAll(io.LimitReader(rc, httpx.MaxZipPreviewArchiveBytes+1))
	release()
	if err != nil {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewRefusalResponse{ID: att.ID, State: "unavailable", Reason: "read_failed"})
		return
	}
	if int64(len(raw)) > httpx.MaxZipPreviewArchiveBytes {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewRefusalResponse{ID: att.ID, State: "unavailable", Reason: "too_large"})
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewRefusalResponse{ID: att.ID, State: "unavailable", Reason: "invalid_zip"})
		return
	}
	if reason := ZipPreviewRefusal(zr.File); reason != "" {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewRefusalResponse{ID: att.ID, State: "unavailable", Reason: reason})
		return
	}
	const maxListed = 200
	entries := make([]attachmentPreviewZipEntry, 0, min(len(zr.File), maxListed))
	for i, f := range zr.File {
		if i >= maxListed {
			break
		}
		isDir := f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/")
		isEncrypted := (f.Flags & 0x1) != 0
		isSuspect := strings.HasPrefix(f.Name, "/") || strings.Contains(f.Name, "..")
		entries = append(entries, attachmentPreviewZipEntry{
			Name:           f.Name,
			Size:           f.UncompressedSize64,
			CompressedSize: f.CompressedSize64,
			IsDir:          isDir,
			Directory:      isDir,
			Encrypted:      isEncrypted,
			SuspectPath:    isSuspect,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, attachmentPreviewZipResponse{
		ID:    att.ID,
		State: "ready",
		Zip: attachmentPreviewZip{
			Entries:   len(zr.File),
			List:      entries,
			Truncated: len(zr.File) > maxListed,
			Office:    false,
		},
		Kind:        "zip",
		Entries:     entries,
		Count:       len(zr.File),
		ContentType: att.ContentType,
		Size:        att.SizeBytes,
		Name:        att.Name,
	})
}

func writeAttachmentPDFPreview(ctx context.Context, w http.ResponseWriter, att domain.Attachment, rc io.Reader) {
	meta := ProbePDFMetadata(ctx, rc)
	if meta.Protected {
		httpx.WriteJSON(w, http.StatusOK, attachmentPreviewUnavailableKindResponse{
			ID:          att.ID,
			State:       "unavailable",
			Reason:      "pdf_protege",
			Kind:        "pdf",
			ContentType: att.ContentType,
			Size:        att.SizeBytes,
			Name:        att.Name,
		})
		return
	}
	var fmtPt *[2]int
	if meta.HasFormat {
		fmtPt = &[2]int{meta.FormatPt[0], meta.FormatPt[1]}
	}
	httpx.WriteJSON(w, http.StatusOK, attachmentPreviewPDFResponse{
		ID:    att.ID,
		State: "ready",
		PDF: AttachmentPreviewPDF{
			Pages:    meta.Pages,
			FormatPt: fmtPt,
		},
		Kind:        "pdf",
		ContentType: att.ContentType,
		Size:        att.SizeBytes,
		Name:        att.Name,
	})
}

// writeAttachmentVideoPreview writes the video preview payload and reports whether
// it could probe the stream; the caller falls back to the unsupported payload.
func writeAttachmentVideoPreview(ctx context.Context, w http.ResponseWriter, att domain.Attachment, rc io.Reader) bool {
	vmeta, ok := ProbeVideoMetadata(ctx, rc)
	if !ok {
		return false
	}
	httpx.WriteJSON(w, http.StatusOK, attachmentPreviewVideoResponse{
		ID:          att.ID,
		State:       "ready",
		Video:       attachmentPreviewVideo(vmeta),
		Kind:        "video",
		ContentType: att.ContentType,
		Size:        att.SizeBytes,
		Name:        att.Name,
	})
	return true
}

func writeAttachmentUnsupportedPreview(w http.ResponseWriter, att domain.Attachment) {
	httpx.WriteJSON(w, http.StatusOK, attachmentPreviewFallbackResponse{
		ID:          att.ID,
		State:       "unavailable",
		Reason:      "unsupported_type",
		ContentType: att.ContentType,
		Size:        att.SizeBytes,
		Name:        att.Name,
	})
}

// ZipPreviewRefusal reports why an archive must not be listed: too many entries
// or a declared uncompressed size beyond the preview ceiling (an archive bomb
// signature). The archive is never extracted; only its directory is read.
func ZipPreviewRefusal(files []*zip.File) string {
	if len(files) > httpx.MaxZipPreviewEntries {
		return "too_many_entries"
	}
	var total uint64
	for _, f := range files {
		if f.UncompressedSize64 > httpx.MaxZipPreviewUncompressed-total {
			return "uncompressed_too_large"
		}
		total += f.UncompressedSize64
	}
	return ""
}
