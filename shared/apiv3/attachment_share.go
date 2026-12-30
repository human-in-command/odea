package apiv3

type AttachmentShareRequest struct {
	_              struct{} `api:"name=AttachmentShareBody"`
	SourceThreadID int64    `json:"source_thread_id" api:"required,min=1.0"`
	AttachmentID   int64    `json:"attachment_id" api:"required,min=1.0"`
}
