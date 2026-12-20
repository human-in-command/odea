package app

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.ThreadActionsRepository = (*stubLivenessRepo)(nil)
	_ ports.ThreadActionsRepository = (*lot1aMsgRepo)(nil)
	_ ports.ThreadActionsRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) GetThreadRenameInfo(context.Context, int64) (ports.ThreadRenameInfo, error) {
	return ports.ThreadRenameInfo{}, nil
}
func (r *stubLivenessRepo) RenameThreadSubject(context.Context, int64, string) error {
	return nil
}
func (r *stubLivenessRepo) InsertThreadParitySystemMessage(context.Context, domain.ThreadSummary, string, string, []byte, time.Time) int64 {
	return 0
}
func (r *stubLivenessRepo) GetThreadAccessInfo(context.Context, int64) (ports.ThreadAccessInfo, error) {
	return ports.ThreadAccessInfo{}, nil
}
func (r *stubLivenessRepo) SetThreadAccessMode(context.Context, int64, string) error {
	return nil
}
func (r *stubLivenessRepo) LoadMessageHideTarget(context.Context, int64, int64) (ports.MessageHideTarget, error) {
	return ports.MessageHideTarget{}, nil
}
func (r *stubLivenessRepo) SetMessageHiddenState(context.Context, int64, int64, *time.Time, *string) error {
	return nil
}

func (r *lot1aMsgRepo) GetThreadRenameInfo(context.Context, int64) (ports.ThreadRenameInfo, error) {
	return ports.ThreadRenameInfo{}, nil
}
func (r *lot1aMsgRepo) RenameThreadSubject(context.Context, int64, string) error {
	return nil
}
func (r *lot1aMsgRepo) InsertThreadParitySystemMessage(context.Context, domain.ThreadSummary, string, string, []byte, time.Time) int64 {
	return 0
}
func (r *lot1aMsgRepo) GetThreadAccessInfo(context.Context, int64) (ports.ThreadAccessInfo, error) {
	return ports.ThreadAccessInfo{}, nil
}
func (r *lot1aMsgRepo) SetThreadAccessMode(context.Context, int64, string) error {
	return nil
}
func (r *lot1aMsgRepo) LoadMessageHideTarget(context.Context, int64, int64) (ports.MessageHideTarget, error) {
	return ports.MessageHideTarget{}, nil
}
func (r *lot1aMsgRepo) SetMessageHiddenState(context.Context, int64, int64, *time.Time, *string) error {
	return nil
}

func (r *entryMandateStubRepo) GetThreadRenameInfo(context.Context, int64) (ports.ThreadRenameInfo, error) {
	return ports.ThreadRenameInfo{}, nil
}
func (r *entryMandateStubRepo) RenameThreadSubject(context.Context, int64, string) error {
	return nil
}
func (r *entryMandateStubRepo) InsertThreadParitySystemMessage(context.Context, domain.ThreadSummary, string, string, []byte, time.Time) int64 {
	return 0
}
func (r *entryMandateStubRepo) GetThreadAccessInfo(context.Context, int64) (ports.ThreadAccessInfo, error) {
	return ports.ThreadAccessInfo{}, nil
}
func (r *entryMandateStubRepo) SetThreadAccessMode(context.Context, int64, string) error {
	return nil
}
func (r *entryMandateStubRepo) LoadMessageHideTarget(context.Context, int64, int64) (ports.MessageHideTarget, error) {
	return ports.MessageHideTarget{}, nil
}
func (r *entryMandateStubRepo) SetMessageHiddenState(context.Context, int64, int64, *time.Time, *string) error {
	return nil
}
