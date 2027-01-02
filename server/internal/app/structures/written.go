package structures

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

type writtenUnread struct{ cause error }

func (unread writtenUnread) Error() string {
	return "written, then not read back: " + unread.cause.Error()
}

func (unread writtenUnread) Unwrap() error { return unread.cause }

func isWritten(err error) bool {
	var unread writtenUnread
	return err == nil || errors.As(err, &unread)
}

func (s *Service) viewWritten(ctx context.Context, editor domain.StructureEditor, written domain.StructureVersion) (StructureView, error) {
	shown, err := s.view(ctx, editor, written.StructureID, written.Number)
	if err == nil {
		return shown, nil
	}
	record := domain.StructureRecord{ID: written.StructureID, OwnerUserID: editor.OwnerUserID, Name: written.Name, Purpose: written.Purpose, LastVersion: written.Number}
	return StructureView{Record: record, Version: written}, writtenUnread{cause: err}
}

func (s *Service) writtenSheet(ctx context.Context, actor domain.Actor, editor domain.StructureEditor, caller domain.StructureCaller, view StructureView, comparedWith int, err error) (domain.StructureSheet, error) {
	if !isWritten(err) {
		return domain.StructureSheet{}, err
	}
	var sheet domain.StructureSheet
	if err == nil {
		sheet, err = s.sheetOf(ctx, actor, editor, caller, view, comparedWith)
	}
	if err != nil {
		sheet = domain.StructureSheet{Record: view.Record, Version: view.Version, Request: view.Request, Unread: err}
	}
	sheet.Installed = view.Installed
	sheet.Fill = view.Fill
	return sheet, nil
}
