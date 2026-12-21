package content

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"strings"
	"time"

	"odea/server/internal/domain"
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
	return BlockResponse{
		ID:            b.ID,
		DocumentID:    b.DeckID,
		DeckID:        b.DeckID,
		ThreadID:      b.ThreadID,
		Position:      b.Position,
		Round:         b.Round,
		Type:          domain.BlockType(b.Type),
		Content:       b.Content,
		Heading:       sectionTitle,
		Title:         sectionTitle,
		Description:   sectionDesc,
		Attachment:    attachment,
		Caption:       b.Caption,
		Section:       b.SectionID,
		Status:        status,
		Choices:       deckChoicesToJSON(b.Choices),
		HeadingOnly:   domain.HeadingOnly(b),
		Beside:        b.Beside,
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

// blockVersionItem is one version in a block's history. attachment and piece_id
// carry the same attachment id; content, caption, status and proposal are null
// when the version has none.
type blockVersionItem struct {
	Archived   bool                         `json:"archived"`
	At         string                       `json:"at"`
	Attachment *int64                       `json:"attachment"`
	By         httpx.ActorIdentityResponse  `json:"by"`
	Caption    *string                      `json:"caption"`
	Content    *string                      `json:"content"`
	Operation  domain.BlockVersionOperation `json:"operation"`
	PieceID    *int64                       `json:"piece_id"`
	Position   int                          `json:"position"`
	Proposal   *int64                       `json:"proposal"`
	// exception: version status is a deck-authored choice key (open list), stored as written.
	Status  *string `json:"status"`
	Version int     `json:"version"`
}

// blockVersionsResponse is GET .../blocks/{id}/versions, newest first. items and
// versions are the same list, always [] when empty, never null.
type blockVersionsResponse struct {
	Block    BlockResponse      `json:"block"`
	Items    []blockVersionItem `json:"items"`
	Total    int                `json:"total"`
	Versions []blockVersionItem `json:"versions"`
}

// blockCreatedResponse is POST .../decks/{id}/blocks: the new block, with its
// identifiers repeated at the top level.
type blockCreatedResponse struct {
	Block      BlockResponse    `json:"block"`
	DocumentID int64            `json:"document_id"`
	ID         int64            `json:"id"`
	Position   int              `json:"position"`
	Round      int              `json:"round"`
	Type       domain.BlockType `json:"type"`
	Version    int              `json:"version"`
}

// blockChangedResponse is the answer of a change to one block (status): the
// block as it now reads and who was woken, [] when nobody.
type blockChangedResponse struct {
	Block BlockResponse `json:"block"`
	Woken []string      `json:"woken"`
}

// blockCorrectedResponse is a human correction of a block: the accepted
// proposal that records it, the block, and who was woken ([] when nobody).
type blockCorrectedResponse struct {
	Block    BlockResponse          `json:"block"`
	Proposal proposalDetailResponse `json:"proposal"`
	Woken    []string               `json:"woken"`
}
