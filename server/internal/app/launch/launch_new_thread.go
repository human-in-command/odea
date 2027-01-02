package launch

import (
	"context"
	"strings"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type launchThreadCreation struct {
	threadID     int64
	subject      string
	attachedDocs []domain.AttachedDocSummary
	docsAttached bool
}

func (s *Service) launchCreateTargetThread(ctx context.Context, actor domain.Actor, in LaunchSessionInput, ownerUserID, initialThreadID int64, level domain.CognitiveLevel) (launchThreadCreation, error) {
	creation := launchThreadCreation{threadID: initialThreadID}
	if initialThreadID == 0 && in.NewThread != nil {
		subject := strings.TrimSpace(in.NewThread.Subject)
		if subject == "" {
			subject = "Session launch"
		}
		creation.subject = subject
		if err := s.observeOpeningLaunch(ctx, actor, in, level); err != nil {
			return launchThreadCreation{}, err
		}
		var err error
		if len(in.NewThread.Participants) > 0 && s.messaging != nil {
			creation.threadID, creation.attachedDocs, err = s.launchCreateThreadWithParticipants(ctx, actor, in, subject)
		} else {
			creation.threadID, creation.attachedDocs, err = s.launchCreateThreadDirect(ctx, actor, in, ownerUserID, subject)
		}
		if err != nil {
			return launchThreadCreation{}, err
		}
		creation.docsAttached = true
	}
	if len(in.DocIDs) > 0 && creation.threadID <= 0 {
		return launchThreadCreation{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Attaching documents on launch requires a target thread or new_thread.",
			"Provide thread_id or new_thread alongside doc_ids.",
			apiv3.FieldProblem{Name: "doc_ids", Problem: "requires a target thread"},
		)
	}
	return creation, nil
}

func (s *Service) launchCreateThreadWithParticipants(ctx context.Context, actor domain.Actor, in LaunchSessionInput, subject string) (int64, []domain.AttachedDocSummary, error) {
	created, err := s.messaging.CreateThread(ctx, actor, messagingapp.CreateThreadInput{
		Subject:      subject,
		Goal:         in.NewThread.Goal,
		Participants: in.NewThread.Participants,
		Access:       in.NewThread.Access,
		TeamID:       in.NewThread.TeamID,
		DocIDs:       in.DocIDs,
		DocReadOnly:  in.DocReadOnly,
	})
	if err != nil {
		return 0, nil, err
	}
	var attachedDocs []domain.AttachedDocSummary
	if len(in.DocIDs) > 0 && s.content != nil {
		decks, dErr := s.content.ListDecks(ctx, actor, created.ID, false, len(in.DocIDs)+20)
		if dErr != nil {
			return 0, nil, dErr
		}
		for _, dk := range decks {
			attachedDocs = append(attachedDocs, domain.AttachedDocSummary{
				ID:         dk.ID,
				Title:      dk.Title,
				AccessMode: domain.DeckAccessMode(domain.EffectiveDeckAccessMode(dk.IsOrigin, dk.AccessMode, dk.OriginHasActiveGateway)),
			})
		}
	}
	return created.ID, attachedDocs, nil
}

func (s *Service) launchCreateThreadDirect(ctx context.Context, actor domain.Actor, in LaunchSessionInput, ownerUserID int64, subject string) (int64, []domain.AttachedDocSummary, error) {
	sub, subRef := domain.ValidateThreadSubject(subject)
	if subRef != nil {
		return 0, nil, subRef
	}
	goal, goalRef := domain.ValidateThreadGoal(in.NewThread.Goal)
	if goalRef != nil {
		return 0, nil, goalRef
	}
	access, accRef := domain.ValidateThreadAccess(in.NewThread.Access)
	if accRef != nil {
		return 0, nil, accRef
	}
	var threadID int64
	var attachedDocs []domain.AttachedDocSummary
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		tid, docs, txErr := s.launchCreateThreadInTx(txCtx, actor, in, ownerUserID, sub, goal, access)
		threadID = tid
		attachedDocs = docs
		return txErr
	})
	if err != nil {
		return 0, nil, err
	}
	return threadID, attachedDocs, nil
}

func (s *Service) launchCreateThreadInTx(txCtx context.Context, actor domain.Actor, in LaunchSessionInput, ownerUserID int64, sub, goal, access string) (int64, []domain.AttachedDocSummary, error) {
	tid, txErr := s.stores.Launches.CreateLaunchThread(txCtx, ownerUserID, actor, sub, goal, access, s.clock.Now().UTC())
	if txErr != nil {
		return 0, nil, txErr
	}
	if err := s.observeGesture(txCtx, domain.AskGesture(domain.StructureGestureOpenThread, tid, actor)); err != nil {
		return 0, nil, err
	}
	docs, txErr := s.attachLaunchDocsInTx(txCtx, actor, in, tid)
	if txErr != nil {
		return 0, nil, txErr
	}
	return tid, docs, nil
}
