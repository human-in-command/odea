package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

func AttachmentShareSourceRefusal() *Refusal {
	return NotFound(
		apiv3.CodeAttachmentMissing,
		"Attachment not found.",
		"Verify the source thread and attachment IDs.",
	)
}

func AttachmentShareIDRefusal() *Refusal {
	return InvalidInput(
		apiv3.CodeInvalidField,
		"source_thread_id and attachment_id must be positive integers.",
		"Send the source thread number and the attachment number.",
	)
}

func AttachmentShareSameThreadRefusal() *Refusal {
	return InvalidInput(
		apiv3.CodeFileNotAttachable,
		"The file already belongs to the destination thread.",
		"Choose another destination thread.",
	)
}

func SharedAttachmentText(sourceThreadID int64, att Attachment) string {
	return fmt.Sprintf("Shared from thread #%d: %s (%d B, %s)", sourceThreadID, att.Name, att.SizeBytes, att.ContentType)
}
