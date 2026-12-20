package app

import (
	"context"

	"odea/server/internal/ports"
)

var (
	_ ports.DecisionRepository = (*stubLivenessRepo)(nil)
	_ ports.DecisionRepository = (*lot1aMsgRepo)(nil)
	_ ports.DecisionRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) InsertDecisionRecord(context.Context, ports.CreateDecisionRecordParams) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetMessageThreadID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetParticipantReadsFrom(context.Context, int64, int64, *int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetThreadMandateSpeakerInfo(context.Context, int64) (ports.ThreadMandateSpeakerInfo, error) {
	return ports.ThreadMandateSpeakerInfo{}, nil
}
func (r *stubLivenessRepo) ListParticipantsForDecision(context.Context, int64) ([]ports.DecisionParticipantRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListOwnerHumanSpeakers(context.Context, int64) ([]ports.DecisionHumanSpeaker, error) {
	return nil, nil
}

func (r *lot1aMsgRepo) InsertDecisionRecord(context.Context, ports.CreateDecisionRecordParams) (int64, error) {
	return 0, nil
}
func (r *lot1aMsgRepo) GetMessageThreadID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *lot1aMsgRepo) GetParticipantReadsFrom(context.Context, int64, int64, *int64) (int64, error) {
	return 0, nil
}
func (r *lot1aMsgRepo) GetThreadMandateSpeakerInfo(context.Context, int64) (ports.ThreadMandateSpeakerInfo, error) {
	return ports.ThreadMandateSpeakerInfo{}, nil
}
func (r *lot1aMsgRepo) ListParticipantsForDecision(context.Context, int64) ([]ports.DecisionParticipantRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListOwnerHumanSpeakers(context.Context, int64) ([]ports.DecisionHumanSpeaker, error) {
	return nil, nil
}

func (r *entryMandateStubRepo) InsertDecisionRecord(context.Context, ports.CreateDecisionRecordParams) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) GetMessageThreadID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) GetParticipantReadsFrom(context.Context, int64, int64, *int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) GetThreadMandateSpeakerInfo(context.Context, int64) (ports.ThreadMandateSpeakerInfo, error) {
	return ports.ThreadMandateSpeakerInfo{}, nil
}
func (r *entryMandateStubRepo) ListParticipantsForDecision(context.Context, int64) ([]ports.DecisionParticipantRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListOwnerHumanSpeakers(context.Context, int64) ([]ports.DecisionHumanSpeaker, error) {
	return nil, nil
}
