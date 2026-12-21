package httpapi

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIQuestionsRepository = (*fakeUIRepo)(nil)
	_ uiports.UIQuestionsRepository = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) GetUIQuestionForAction(context.Context, int64, int64) (uiports.UIQuestionActionRow, error) {
	return uiports.UIQuestionActionRow{}, nil
}
func (f *fakeUIRepo) ResolveHumanRecipientForRequest(context.Context, int64, int64) (int64, string, error) {
	return 0, "", nil
}
func (f *fakeUIRepo) AnswerUIQuestionTx(context.Context, uiports.AnswerUIQuestionTxParams) (int64, bool, error) {
	return 0, false, nil
}
func (f *fakeUIRepo) CloseUIQuestionTx(context.Context, uiports.CloseUIQuestionTxParams) (int64, bool, error) {
	return 0, false, nil
}
func (f *fakeUIRepo) GetUIAnnouncementActionTarget(context.Context, int64) (uiports.UIAnnouncementActionTarget, error) {
	return uiports.UIAnnouncementActionTarget{}, nil
}
func (f *fakeUIRepo) IsUIAnnouncementTeamMember(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) TakeUIAnnouncement(context.Context, int64, int64, time.Time) (int64, bool, error) {
	return 0, false, nil
}
func (f *fakeUIRepo) ReleaseUIAnnouncement(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}

func (s *stubUIRepo) GetUIQuestionForAction(context.Context, int64, int64) (uiports.UIQuestionActionRow, error) {
	return uiports.UIQuestionActionRow{}, nil
}
func (s *stubUIRepo) ResolveHumanRecipientForRequest(context.Context, int64, int64) (int64, string, error) {
	return 0, "", nil
}
func (s *stubUIRepo) AnswerUIQuestionTx(context.Context, uiports.AnswerUIQuestionTxParams) (int64, bool, error) {
	return 0, false, nil
}
func (s *stubUIRepo) CloseUIQuestionTx(context.Context, uiports.CloseUIQuestionTxParams) (int64, bool, error) {
	return 0, false, nil
}
func (s *stubUIRepo) GetUIAnnouncementActionTarget(context.Context, int64) (uiports.UIAnnouncementActionTarget, error) {
	return uiports.UIAnnouncementActionTarget{}, nil
}
func (s *stubUIRepo) IsUIAnnouncementTeamMember(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIRepo) TakeUIAnnouncement(context.Context, int64, int64, time.Time) (int64, bool, error) {
	return 0, false, nil
}
func (s *stubUIRepo) ReleaseUIAnnouncement(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}

func (f *fakeUIRepo) SetQuestionReminderTx(context.Context, uiports.SetQuestionReminderParams) (int64, error) {
	return 0, nil
}

func (s *stubUIRepo) SetQuestionReminderTx(context.Context, uiports.SetQuestionReminderParams) (int64, error) {
	return 0, nil
}
