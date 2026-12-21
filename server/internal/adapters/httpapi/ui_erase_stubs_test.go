package httpapi

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIEraseRepository = (*fakeUIRepo)(nil)
	_ uiports.UIEraseRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) FindParticipatingHumanForErase(context.Context, int64, int64) (int64, string, error) {
	return 0, "", nil
}

func (s *stubUIRepo) EraseDocumentTx(context.Context, uiports.EraseDocumentParams) (uiports.EraseDocumentResult, error) {
	return uiports.EraseDocumentResult{}, nil
}

func (s *stubUIRepo) LoadAttachmentForErase(context.Context, int64, int64) (uiports.EraseAttachmentRow, error) {
	return uiports.EraseAttachmentRow{}, nil
}

func (s *stubUIRepo) MarkAttachmentErasedTx(context.Context, uiports.MarkAttachmentErasedParams) error {
	return nil
}

func (s *stubUIRepo) EraseMessageTx(context.Context, uiports.EraseMessageParams) (uiports.EraseMessageResult, error) {
	return uiports.EraseMessageResult{}, nil
}
