package content

import (
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// BlockResponse is the block wire shape, shared by the deck, the block
// handlers and the UI. Fields are declared in the order of their JSON names,
// which is the order encoding/json gave the former map (keys sorted).
// previous_content and previous_verdict are set afterwards by
// EnrichBlocksWithPreviousVerdicts, and only when a superseded version exists.
// secret_like is always empty: blocks are not scanned for secrets.
type BlockResponse = httpx.BlockResponse
type blockAttachmentResponse = httpx.BlockAttachmentResponse
type blockPreviousVerdictResponse = httpx.BlockPreviousVerdictResponse

func BlockToJSON(b domain.Block) BlockResponse {
	blockText := ""
	if b.Type == "file" {
		if b.Caption != nil {
			blockText = *b.Caption
		}
	} else if b.Content != nil {
		blockText = *b.Content
	}
	remarks := make([]remarkResponse, 0, len(b.Remarks))
	for _, rm := range b.Remarks {
		remarks = append(remarks, remarkToJSONWithBlockContext(rm, b.Version, blockText))
	}
	openProposalIDs := make([]int64, 0, len(b.OpenProposals))
	for _, p := range b.OpenProposals {
		openProposalIDs = append(openProposalIDs, p.ID)
	}
	var attachment *blockAttachmentResponse
	if b.Attachment != nil {
		attachment = &blockAttachmentResponse{
			ID:      b.Attachment.ID,
			Name:    b.Attachment.Name,
			Type:    ResolveAttachmentContentType(b.Attachment.Name, b.Attachment.ContentType, nil),
			Size:    b.Attachment.SizeBytes,
			Deleted: b.Attachment.Deleted,
		}
	} else if b.AttachmentID != nil {
		attachment = &blockAttachmentResponse{
			ID:      *b.AttachmentID,
			Name:    "",
			Type:    "application/octet-stream",
			Size:    0,
			Deleted: true,
		}
	}
	var sectionTitle, sectionDesc *string
	if b.Type == "section" && b.Content != nil {
		t, d := domain.SplitSectionContent(*b.Content)
		if clean := strings.TrimSpace(strings.TrimLeft(t, "#")); clean != "" {
			t = clean
		}
		sectionTitle = &t
		sectionDesc = d
	}
	owner := b.Owner
	if owner.Name == "" {
		owner = b.Author
	}
	updatedBy := b.UpdatedByActor
	if updatedBy.Name == "" {
		updatedBy = b.Author
	}
	status := b.Status
	if !domain.IsBlockDecided(status) {
		status = domain.UndecidedBlockStatus(b.Choices)
	}
	var archivedAt *string
	if b.ArchivedAt != nil {
		s := b.ArchivedAt.UTC().Format(time.RFC3339Nano)
		archivedAt = &s
	}
	var (
		progress     *domain.PanelProgress
		writer       *apiv3.ActorIdentity
		writingSince *string
		announcedAt  *string
	)
	if b.Progress != "" {
		progress = &b.Progress
	}
	if b.Progress == apiv3.PanelWriting {
		w := httpx.ActorIdentityToJSON(b.Claim.Writer)
		since := b.Claim.Since.UTC().Format(time.RFC3339Nano)
		writer, writingSince = &w, &since
	}
	if b.Claim.AnnouncedAt != nil {
		at := b.Claim.AnnouncedAt.UTC().Format(time.RFC3339Nano)
		announcedAt = &at
	}
	return BlockResponse{
		Progress:      progress,
		Writer:        writer,
		WritingSince:  writingSince,
		AnnouncedAt:   announcedAt,
		ID:            b.ID,
		DocumentID:    b.DeckID,
		DeckID:        b.DeckID,
		ThreadID:      b.ThreadID,
		Favorite:      b.Favorite,
		Position:      b.Position,
		Round:         b.Round,
		Type:          domain.BlockType(b.Type),
		Content:       b.Content,
		Heading:       sectionTitle,
		Title:         sectionTitle,
		Description:   sectionDesc,
		Attachment:    attachment,
		Caption:       b.Caption,
		Correction:    correctionToJSON(b.Correction),
		Section:       b.SectionID,
		Status:        status,
		Choices:       deckChoicesToJSON(b.Choices),
		HeadingOnly:   domain.HeadingOnly(b),
		Beside:        b.Beside,
		Recommended:   b.Recommended,
		Panel:         b.PanelID,
		Version:       b.Version,
		Author:        httpx.ActorIdentityToJSON(b.Author),
		Owner:         httpx.ActorIdentityToJSON(owner),
		ModifiedBy:    httpx.ActorIdentityToJSON(updatedBy),
		CreatedAt:     b.CreatedAt.UTC().Format(time.RFC3339Nano),
		ModifiedAt:    b.UpdatedAt.UTC().Format(time.RFC3339Nano),
		Archived:      b.ArchivedAt != nil,
		ArchivedAt:    archivedAt,
		Remarks:       remarks,
		OpenProposals: openProposalIDs,
		SecretLike:    []string{},
	}
}

func correctionToJSON(c *domain.Correction) *apiv3.BlockCorrection {
	if c == nil {
		return nil
	}
	return &apiv3.BlockCorrection{Caption: c.Caption, Content: c.Content, FromVersion: c.FromVersion, Rewritten: c.Rewritten}
}

type blockVersionItem = apiv3.BlockVersionItem

type blockVersionsResponse = apiv3.BlockVersionsResponse

type blockCreatedResponse = apiv3.BlockCreatedResponse

type blockChangedResponse = apiv3.BlockChangedResponse

// blockCorrectedResponse is a human correction of a block: the accepted
// proposal that records it, the block, and who was woken ([] when nobody).
type blockCorrectedResponse struct {
	Block    BlockResponse          `json:"block"`
	Proposal proposalDetailResponse `json:"proposal"`
	Woken    []string               `json:"woken"`
}
