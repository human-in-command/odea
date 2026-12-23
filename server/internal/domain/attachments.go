package domain

import "odea/shared/apiv3"

// AttachmentTooLargeRefusal refuses an upload past the size ceiling.
func AttachmentTooLargeRefusal() *Refusal {
	return NewRefusal(
		413,
		apiv3.CodeAttachmentTooLarge,
		"Attachment exceeds the 100 MiB size limit.",
		"Reduce the file size below 100 MiB and retry.",
	)
}

// AttachmentPayloadRefusal refuses an empty upload, then one declared too large.
// headerBytes is how much of the content could be read.
func AttachmentPayloadRefusal(headerBytes int, declared int64) *Refusal {
	if headerBytes == 0 {
		return InvalidInput(
			apiv3.CodeEmptyAttachment,
			"Attachment body cannot be empty.",
			"Provide non-empty file content.",
		)
	}
	if declared > apiv3.AttachmentMaxBytes {
		return AttachmentTooLargeRefusal()
	}
	return nil
}
