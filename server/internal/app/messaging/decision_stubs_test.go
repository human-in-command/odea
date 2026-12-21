package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.DecisionRepository = (*stubLivenessRepo)(nil)
	_ messagingports.DecisionRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) InsertDecisionRecord(context.Context, messagingports.CreateDecisionRecordParams) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetMessageThreadID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetParticipantReadsFrom(context.Context, int64, int64, *int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetThreadMandateSpeakerInfo(context.Context, int64) (messagingports.ThreadMandateSpeakerInfo, error) {
	return messagingports.ThreadMandateSpeakerInfo{}, nil
}
func (r *stubLivenessRepo) ListParticipantsForDecision(context.Context, int64) ([]messagingports.DecisionParticipantRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListOwnerHumanSpeakers(context.Context, int64) ([]messagingports.DecisionHumanSpeaker, error) {
	return nil, nil
}

func (r *entryMandateStubRepo) InsertDecisionRecord(context.Context, messagingports.CreateDecisionRecordParams) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) GetMessageThreadID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) GetParticipantReadsFrom(context.Context, int64, int64, *int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) GetThreadMandateSpeakerInfo(context.Context, int64) (messagingports.ThreadMandateSpeakerInfo, error) {
	return messagingports.ThreadMandateSpeakerInfo{}, nil
}
func (r *entryMandateStubRepo) ListParticipantsForDecision(context.Context, int64) ([]messagingports.DecisionParticipantRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListOwnerHumanSpeakers(context.Context, int64) ([]messagingports.DecisionHumanSpeaker, error) {
	return nil, nil
}
