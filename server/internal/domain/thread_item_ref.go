package domain

import "odea/shared/apiv3"

type ThreadItemRef struct {
	ThreadID int64
	Kind     ThreadItemKind
	ID       int64
}

func (ref ThreadItemRef) NotFound() *Refusal {
	switch ref.Kind {
	case ThreadItemFile:
		return NotFound(apiv3.CodeAttachmentMissing, "Attachment not found.", "Verify the attachment ID.")
	case ThreadItemPanel:
		return NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
	case ThreadItemRemark:
		return NotFound(apiv3.CodeNotFound, "Remark not found.", "Verify the remark ID.")
	case ThreadItemProposal:
		return NotFound(apiv3.CodeNotFound, "Proposal not found.", "Verify the proposal ID.")
	case ThreadItemDocument:
		return NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID.")
	default:
		return NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the deck ID.")
	}
}
