package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

func AttachmentTooLargeRefusal() *Refusal {
	return NewRefusal(
		413,
		apiv3.CodeAttachmentTooLarge,
		fmt.Sprintf("Attachment exceeds the %d MiB size limit.", apiv3.AttachmentMaxBytes>>20),
		fmt.Sprintf("Reduce the file size below %d MiB and retry.", apiv3.AttachmentMaxBytes>>20),
	)
}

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
