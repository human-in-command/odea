package content

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type attachmentResponse = apiv3.AttachmentResponse

type attachmentUploadResponse = apiv3.AttachmentUploadResponse

type attachmentUploadMessage = apiv3.AttachmentUploadMessage

type attachmentListResponse = apiv3.AttachmentListResponse

type attachmentTokenResponse struct {
	Token      string `json:"token"`
	ExpiresAt  string `json:"expires_at"`
	ExpiresInS int    `json:"expires_in_s"`
}

// Preview responses are discriminated by state and kind: each variant only
// carries the keys its reader needs, exactly as the former untyped maps did.
type attachmentPreviewImageResponse struct {
	ID          int64                         `json:"id"`
	State       domain.AttachmentPreviewState `json:"state"`
	Image       attachmentPreviewSize         `json:"image"`
	Kind        domain.AttachmentPreviewKind  `json:"kind"`
	Format      string                        `json:"format"`
	Width       int                           `json:"width"`
	Height      int                           `json:"height"`
	Animated    bool                          `json:"animated"`
	ContentType string                        `json:"content_type"`
	Size        int64                         `json:"size"`
	Name        string                        `json:"name"`
}

type attachmentPreviewSize struct {
	Width    int  `json:"width"`
	Height   int  `json:"height"`
	Animated bool `json:"animated"`
}

type attachmentPreviewZipResponse struct {
	ID          int64                         `json:"id"`
	State       domain.AttachmentPreviewState `json:"state"`
	Zip         attachmentPreviewZip          `json:"zip"`
	Kind        domain.AttachmentPreviewKind  `json:"kind"`
	Entries     []attachmentPreviewZipEntry   `json:"entries"`
	Count       int                           `json:"count"`
	ContentType string                        `json:"content_type"`
	Size        int64                         `json:"size"`
	Name        string                        `json:"name"`
}

type attachmentPreviewZip struct {
	Entries   int                         `json:"entries"`
	List      []attachmentPreviewZipEntry `json:"list"`
	Truncated bool                        `json:"truncated"`
	Office    bool                        `json:"office"`
}

type attachmentPreviewZipEntry struct {
	Name           string `json:"name"`
	Size           uint64 `json:"size"`
	CompressedSize uint64 `json:"compressed_size"`
	IsDir          bool   `json:"is_dir"`
	Directory      bool   `json:"directory"`
	Encrypted      bool   `json:"encrypted"`
	SuspectPath    bool   `json:"suspect_path"`
}

type attachmentPreviewPDFResponse struct {
	ID          int64                         `json:"id"`
	State       domain.AttachmentPreviewState `json:"state"`
	PDF         attachmentPreviewPDF          `json:"pdf"`
	Kind        domain.AttachmentPreviewKind  `json:"kind"`
	ContentType string                        `json:"content_type"`
	Size        int64                         `json:"size"`
	Name        string                        `json:"name"`
}

type attachmentPreviewPDF struct {
	Pages    int     `json:"pages"`
	FormatPt *[2]int `json:"format_pt"`
}

type attachmentPreviewVideoResponse struct {
	ID          int64                         `json:"id"`
	State       domain.AttachmentPreviewState `json:"state"`
	Video       attachmentPreviewVideo        `json:"video"`
	Kind        domain.AttachmentPreviewKind  `json:"kind"`
	ContentType string                        `json:"content_type"`
	Size        int64                         `json:"size"`
	Name        string                        `json:"name"`
}

type attachmentPreviewVideo struct {
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	DurationS float64 `json:"duration_s"`
}

// attachmentPreviewUnavailableKindResponse covers a typed payload the server
// refuses to preview (undecodable image, protected PDF).
type attachmentPreviewUnavailableKindResponse struct {
	ID          int64                         `json:"id"`
	State       domain.AttachmentPreviewState `json:"state"`
	Reason      string                        `json:"reason"`
	Kind        domain.AttachmentPreviewKind  `json:"kind"`
	ContentType string                        `json:"content_type"`
	Size        int64                         `json:"size"`
	Name        string                        `json:"name"`
}

// attachmentPreviewFallbackResponse is the last resort for a content type the
// preview endpoint does not handle.
type attachmentPreviewFallbackResponse struct {
	ID          int64                         `json:"id"`
	State       domain.AttachmentPreviewState `json:"state"`
	Reason      string                        `json:"reason"`
	ContentType string                        `json:"content_type"`
	Size        int64                         `json:"size"`
	Name        string                        `json:"name"`
}

// attachmentPreviewRefusalResponse is the short form: nothing but the reason.
type attachmentPreviewRefusalResponse struct {
	ID     int64                         `json:"id"`
	State  domain.AttachmentPreviewState `json:"state"`
	Reason string                        `json:"reason"`
}

func AttachmentToJSON(a domain.Attachment) attachmentResponse {
	ct := ResolveAttachmentContentType(a.Name, a.ContentType, nil)
	return attachmentResponse{
		ID:          a.ID,
		ThreadID:    a.ThreadID,
		MessageID:   a.MessageID,
		Name:        a.Name,
		Type:        ct,
		ContentType: ct,
		Size:        a.SizeBytes,
		SHA256:      a.SHA256,
		Author:      httpx.ActorIdentityToJSON(a.Author),
		CreatedAt:   a.CreatedAt.UTC().Format(time.RFC3339Nano),
		ArchivedAt:  httpx.OptionalTimeString(a.ArchivedAt),
		ArchivedBy:  httpx.OptionalString(a.ArchivedBy),
	}
}
