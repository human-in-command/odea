package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.ThreadActionsRepository = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadActionsRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) GetThreadRenameInfo(context.Context, int64) (messagingports.ThreadRenameInfo, error) {
	return messagingports.ThreadRenameInfo{}, nil
}
func (r *stubLivenessRepo) RenameThreadSubject(context.Context, int64, string) error {
	return nil
}
func (r *stubLivenessRepo) InsertThreadParitySystemMessage(context.Context, domain.ThreadSummary, string, string, []byte, time.Time) int64 {
	return 0
}
func (r *stubLivenessRepo) GetThreadAccessInfo(context.Context, int64) (messagingports.ThreadAccessInfo, error) {
	return messagingports.ThreadAccessInfo{}, nil
}
func (r *stubLivenessRepo) SetThreadAccessMode(context.Context, int64, string) error {
	return nil
}
func (r *stubLivenessRepo) LoadMessageHideTarget(context.Context, int64, int64) (messagingports.MessageHideTarget, error) {
	return messagingports.MessageHideTarget{}, nil
}
func (r *stubLivenessRepo) SetMessageHiddenState(context.Context, int64, int64, *time.Time, *string) error {
	return nil
}

func (r *entryMandateStubRepo) GetThreadRenameInfo(context.Context, int64) (messagingports.ThreadRenameInfo, error) {
	return messagingports.ThreadRenameInfo{}, nil
}
func (r *entryMandateStubRepo) RenameThreadSubject(context.Context, int64, string) error {
	return nil
}
func (r *entryMandateStubRepo) InsertThreadParitySystemMessage(context.Context, domain.ThreadSummary, string, string, []byte, time.Time) int64 {
	return 0
}
func (r *entryMandateStubRepo) GetThreadAccessInfo(context.Context, int64) (messagingports.ThreadAccessInfo, error) {
	return messagingports.ThreadAccessInfo{}, nil
}
func (r *entryMandateStubRepo) SetThreadAccessMode(context.Context, int64, string) error {
	return nil
}
func (r *entryMandateStubRepo) LoadMessageHideTarget(context.Context, int64, int64) (messagingports.MessageHideTarget, error) {
	return messagingports.MessageHideTarget{}, nil
}
func (r *entryMandateStubRepo) SetMessageHiddenState(context.Context, int64, int64, *time.Time, *string) error {
	return nil
}
