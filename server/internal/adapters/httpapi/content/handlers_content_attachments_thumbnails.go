package content

import (
	"bytes"
	"context"
	"fmt"
	"image"

	"odea/server/internal/adapters/httpapi/httpx"

	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleAttachmentThumbnail(w http.ResponseWriter, r *http.Request) {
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
	maxSide, sizeParam, err := attachmentThumbnailSize(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	att, err := h.getAttachmentMetadataForRequest(r, actor, threadID, attID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if att.ArchivedAt != nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
			http.StatusGone,
			apiv3.CodeAttachmentWithdrawn,
			"Attachment has been erased or archived and its thumbnail is no longer available.",
			"Request a fresh upload if the file is still needed.",
		))
		return
	}
	page, err := attachmentThumbnailPage(r, att.ContentType)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	variantSuffix := sizeParam
	if att.ContentType == "application/pdf" {
		variantSuffix = fmt.Sprintf("%s-p%d", sizeParam, page)
	}
	etag := fmt.Sprintf("%q", att.SHA256+"-"+variantSuffix)
	if att.SHA256 != "" && r.Header.Get("If-None-Match") == etag {
		setAttachmentThumbnailHeaders(w, etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}

	if !attachmentThumbnailSupported(att.ContentType) {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound("thumbnail_unavailable", "Thumbnail is not available for this attachment type.", "Download the attachment directly."))
		return
	}

	thumbVal, err := h.renderAttachmentThumbnail(r.Context(), att, maxSide, page, variantSuffix)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	setAttachmentThumbnailHeaders(w, etag)
	w.Header().Set("Content-Type", thumbVal.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(thumbVal.Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(thumbVal.Data)
}

const thumbCacheControl = "private, no-cache"

func setAttachmentThumbnailHeaders(w http.ResponseWriter, etag string) {
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", thumbCacheControl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
}

// attachmentThumbnailSize reads the `size` query parameter and returns the target
// edge length, alongside the variant name that keys the cache.
func attachmentThumbnailSize(r *http.Request) (maxSide int, sizeParam string, err error) {
	sizeParam = strings.TrimSpace(strings.ToLower(r.URL.Query().Get("size")))
	if sizeParam == "" {
		sizeParam = "m"
	}
	switch sizeParam {
	case "s":
		return 240, sizeParam, nil
	case "m":
		return 480, sizeParam, nil
	case "l":
		return 1200, sizeParam, nil
	default:
		return 0, "", domain.InvalidInput(apiv3.CodeInvalidField, "size must be 's', 'm', or 'l'.", "Use s, m, or l.")
	}
}

func attachmentThumbnailPage(r *http.Request, contentType string) (int, error) {
	rawPage := strings.TrimSpace(r.URL.Query().Get("page"))
	if rawPage == "" {
		return 1, nil
	}
	if contentType != "application/pdf" {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"page: only a PDF attachment has pages.",
			"Omit page for non-PDF attachments.",
			apiv3.FieldProblem{Name: "page", Problem: "not applicable"},
		)
	}
	parsedPage, perr := strconv.Atoi(rawPage)
	if perr != nil || parsedPage < 1 || parsedPage > maxPDFPreviewPages {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("page must be between 1 and %d.", maxPDFPreviewPages),
			"Request a valid page number.",
			apiv3.FieldProblem{Name: "page", Problem: "out of range"},
		)
	}
	return parsedPage, nil
}

func attachmentThumbnailSupported(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf":
		return true
	}
	return strings.HasPrefix(contentType, "video/")
}

func (h *Handler) renderAttachmentThumbnail(ctx context.Context, att domain.Attachment, maxSide, page int, variantSuffix string) (httpx.CachedThumbnail, error) {
	cacheKey := ""
	if att.SHA256 != "" {
		cacheKey = att.SHA256 + ":" + variantSuffix
	}
	return h.deps.ThumbCache.GetOrBuild(cacheKey, func() (httpx.CachedThumbnail, error) {
		render := func(rc io.ReadCloser, maxSide, page int) (httpx.CachedThumbnail, error) {
			switch {
			case att.ContentType == "application/pdf":
				return RenderPDFThumbnail(ctx, rc, maxSide, page)
			case strings.HasPrefix(att.ContentType, "video/"):
				return RenderVideoThumbnail(ctx, rc, maxSide)
			case att.ContentType == "image/webp":
				return renderWebPThumbnail(rc, maxSide)
			}
			return renderStaticImageThumbnail(rc, maxSide)
		}
		return renderThumbnailWithDecodeSlot(ctx, att, maxSide, page, httpx.AcquireMediaDecode, h.deps.Content.OpenAttachmentObject, render)
	})
}

func renderThumbnailWithDecodeSlot(ctx context.Context, att domain.Attachment, maxSide, page int, acquire thumbnailDecodeAcquire, open func(context.Context, domain.Attachment) (io.ReadCloser, error), render func(io.ReadCloser, int, int) (httpx.CachedThumbnail, error)) (httpx.CachedThumbnail, error) {
	release, err := acquire(ctx)
	if err != nil {
		return httpx.CachedThumbnail{}, domain.NewRefusal(
			http.StatusServiceUnavailable,
			"media_busy",
			"Too many media files are being processed right now.",
			"Retry shortly.",
		)
	}
	defer release()

	rc, err := open(ctx, att)
	if err != nil {
		return httpx.CachedThumbnail{}, err
	}
	defer func() { _ = rc.Close() }()

	return render(rc, maxSide, page)
}

type thumbnailDecodeAcquire func(context.Context) (func(), error)

// renderWebPThumbnail decodes WebP through the static decoder when it can, and
// otherwise serves the original bytes when they stay within the thumbnail bounds.
func renderWebPThumbnail(rc io.Reader, maxSide int) (httpx.CachedThumbnail, error) {
	raw, err := io.ReadAll(io.LimitReader(rc, httpx.MaxThumbnailSourceBytes))
	if err != nil {
		return httpx.CachedThumbnail{}, fmt.Errorf("read webp thumbnail: %w", err)
	}
	headerW, headerH, _, headerOK := probeWebPHeader(raw)
	if headerOK && attachmentThumbnailDimensionsExceeded(headerW, headerH) {
		return httpx.CachedThumbnail{}, attachmentImageTooLarge(headerW, headerH)
	}
	cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(raw))
	if cfgErr != nil {
		return webpThumbnailFallback(raw, headerW, headerH, headerOK)
	}
	if attachmentThumbnailDimensionsExceeded(cfg.Width, cfg.Height) {
		return httpx.CachedThumbnail{}, attachmentImageTooLarge(cfg.Width, cfg.Height)
	}
	img, _, decErr := image.Decode(bytes.NewReader(raw))
	if decErr != nil {
		return webpThumbnailFallback(raw, headerW, headerH, headerOK)
	}
	return encodeThumbnailByAlpha(img, maxSide)
}

// webpThumbnailFallback serves a raw WebP only when header dimensions and size
// stay within the thumbnail bounds: animated or extended streams that the static
// decoder rejects never reach the browser oversized.
func webpThumbnailFallback(raw []byte, width, height int, headerOK bool) (httpx.CachedThumbnail, error) {
	if headerOK && !attachmentThumbnailDimensionsExceeded(width, height) && int64(len(raw)) <= httpx.MaxWebPThumbnailBytes {
		return httpx.CachedThumbnail{ContentType: "image/webp", Data: raw}, nil
	}
	if int64(len(raw)) > httpx.MaxWebPThumbnailBytes {
		return httpx.CachedThumbnail{}, domain.NewRefusal(
			http.StatusRequestEntityTooLarge,
			"image_too_large",
			"WebP image is too large for a thumbnail.",
			"Download the attachment directly instead of requesting a thumbnail.",
		)
	}
	return httpx.CachedThumbnail{}, domain.NotFound("thumbnail_unavailable", "Unable to decode WebP image for thumbnail.", "Download the attachment directly.")
}

func renderStaticImageThumbnail(rc io.Reader, maxSide int) (httpx.CachedThumbnail, error) {
	src := io.LimitReader(rc, httpx.MaxThumbnailSourceBytes)
	var hdrBuf bytes.Buffer
	cfg, _, err := image.DecodeConfig(io.TeeReader(src, &hdrBuf))
	if err != nil {
		return httpx.CachedThumbnail{}, domain.NotFound("thumbnail_unavailable", "Unable to decode image for thumbnail.", "Download the attachment directly.")
	}
	if attachmentThumbnailDimensionsExceeded(cfg.Width, cfg.Height) {
		return httpx.CachedThumbnail{}, attachmentImageTooLarge(cfg.Width, cfg.Height)
	}
	img, format, err := image.Decode(io.MultiReader(&hdrBuf, src))
	if err != nil {
		return httpx.CachedThumbnail{}, domain.NotFound("thumbnail_unavailable", "Unable to decode image for thumbnail.", "Download the attachment directly.")
	}
	return encodeThumbnailByFormat(img, format, maxSide)
}

// attachmentThumbnailDimensionsExceeded rejects empty and oversized sources before
// any decode allocates pixels (the decode ceiling is 16,384 px per side and 24 Mpx).
func attachmentThumbnailDimensionsExceeded(width, height int) bool {
	return width <= 0 || height <= 0 ||
		width > maxThumbnailDimension || height > maxThumbnailDimension ||
		int64(width)*int64(height) > MaxThumbnailPixels
}

func attachmentImageTooLarge(width, height int) error {
	return domain.NewRefusal(
		http.StatusRequestEntityTooLarge,
		"image_too_large",
		fmt.Sprintf("Image dimensions (%dx%d) exceed thumbnail decoding limits.", width, height),
		"Download the attachment directly instead of requesting a thumbnail.",
	)
}

// encodeThumbnailByAlpha keeps transparency by encoding to PNG.
func encodeThumbnailByAlpha(img image.Image, maxSide int) (httpx.CachedThumbnail, error) {
	thumb := httpx.ResizeImageMaxSide(img, maxSide)
	var buf bytes.Buffer
	if imageHasAlpha(thumb) {
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&buf, thumb); err != nil {
			return httpx.CachedThumbnail{}, fmt.Errorf("encode png thumbnail: %w", err)
		}
		return httpx.CachedThumbnail{ContentType: "image/png", Data: buf.Bytes()}, nil
	}
	if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 82}); err != nil {
		return httpx.CachedThumbnail{}, fmt.Errorf("encode jpeg thumbnail: %w", err)
	}
	return httpx.CachedThumbnail{ContentType: "image/jpeg", Data: buf.Bytes()}, nil
}

// encodeThumbnailByFormat keeps PNG and GIF sources lossless and encodes the rest
// to JPEG.
func encodeThumbnailByFormat(img image.Image, format string, maxSide int) (httpx.CachedThumbnail, error) {
	thumb := httpx.ResizeImageMaxSide(img, maxSide)
	var buf bytes.Buffer
	outCT := "image/jpeg"
	if format == "png" || format == "gif" {
		outCT = "image/png"
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&buf, thumb); err != nil {
			return httpx.CachedThumbnail{}, fmt.Errorf("encode png thumbnail: %w", err)
		}
		return httpx.CachedThumbnail{ContentType: outCT, Data: buf.Bytes()}, nil
	}
	if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 82}); err != nil {
		return httpx.CachedThumbnail{}, fmt.Errorf("encode jpeg thumbnail: %w", err)
	}
	return httpx.CachedThumbnail{ContentType: outCT, Data: buf.Bytes()}, nil
}

const (
	maxThumbnailDimension = 16384
	MaxThumbnailPixels    = 24_000_000
)
