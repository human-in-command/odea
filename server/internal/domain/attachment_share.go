package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

// AttachmentShareSourceRefusal answers every source the author may not forward
// from (unknown, out of scope, archived) alike, so none is revealed.
func AttachmentShareSourceRefusal() *Refusal {
	return NotFound(
		apiv3.CodeAttachmentMissing,
		"Attachment not found.",
		"Verify the source thread and attachment IDs.",
	)
}

// AttachmentShareSameThreadRefusal refuses to share a file into its own thread.
func AttachmentShareSameThreadRefusal() *Refusal {
	return InvalidInput(
		apiv3.CodeFileNotAttachable,
		"The file already belongs to the destination thread.",
		"Choose another destination thread.",
	)
}

// SharedAttachmentText is the message that carries a shared file and says where
// it comes from.
func SharedAttachmentText(sourceThreadID int64, att Attachment) string {
	return fmt.Sprintf("Shared from thread #%d: %s (%d B, %s)", sourceThreadID, att.Name, att.SizeBytes, att.ContentType)
}
