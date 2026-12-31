package launch

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type RepositoryEndCheckInput struct {
	MergedOnMain  bool
	MainBranch    string
	CommitsCount  int
	CommandAccess bool
}

type RepositoryEndCheckResult struct {
	Ask            bool
	Reason         string
	Question       string
	RepositoryID   int64
	DisplayName    string
	CurrentVersion int
	Describe       string
	Edit           string
	Verify         string
}

// RepositoryEndCheck performs the at-most-once end-of-session repository sheet check.
// The question is only asked for a non-liaison session that merged work onto the main
// branch of an active, tracked repository whose sheet the session has not already touched.
func (s *Service) RepositoryEndCheck(
	ctx context.Context,
	actor domain.Actor,
	sessionID int64,
	in RepositoryEndCheckInput,
) (RepositoryEndCheckResult, error) {
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		return RepositoryEndCheckResult{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Authentication is required for repository end checks.",
			"Authenticate with a machine or session credential.",
		)
	}
	info, err := s.stores.ConnectorConfig.GetSessionRepositoryInfo(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return RepositoryEndCheckResult{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier.",
			)
		}
		return RepositoryEndCheckResult{}, err
	}
	if info.MachineID != actor.MachineID && !domain.CanPerformSessionAction(domain.SessionActionChangeRuntimeSettings, domain.SessionActionRelation{
		Owner: info.OwnerUserID == actor.UserID,
	}) {
		return RepositoryEndCheckResult{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"You cannot check a session belonging to another machine.",
			"Target a session owned by your machine.",
		)
	}
	if info.EndPromptAt != nil {
		return RepositoryEndCheckResult{Reason: "already_asked"}, nil
	}
	end, err := s.stores.ConnectorConfig.GetRepositoryEndContext(ctx, sessionID, endCheckAuthorLabel(actor))
	if err != nil {
		return RepositoryEndCheckResult{}, err
	}
	dec := domain.EndOfSessionDecide(domain.EndOfSessionInput{
		IsLiaison:               end.IsLiaison,
		MergedOnMain:            in.MergedOnMain,
		AlreadyAsked:            false,
		AlreadyUpdatedInSession: end.Touched,
		Repo:                    end.Repo,
		MainBranch:              in.MainBranch,
		CommandAccess:           in.CommandAccess,
	})
	if !dec.Ask {
		return RepositoryEndCheckResult{Reason: dec.Reason}, nil
	}
	marked, err := s.stores.ConnectorConfig.MarkSessionEndPrompted(ctx, sessionID, s.clock.Now().UTC())
	if err != nil {
		return RepositoryEndCheckResult{}, err
	}
	if !marked {
		return RepositoryEndCheckResult{Reason: "already_asked"}, nil
	}
	return RepositoryEndCheckResult{
		Ask:            true,
		Question:       dec.Question,
		RepositoryID:   dec.RepositoryID,
		DisplayName:    dec.DisplayName,
		CurrentVersion: dec.CurrentVersion,
		Describe:       dec.Describe,
		Edit:           dec.Edit,
		Verify:         dec.Verify,
	}, nil
}

func endCheckAuthorLabel(actor domain.Actor) string {
	return domain.ActorAuthorLabel(actor)
}
