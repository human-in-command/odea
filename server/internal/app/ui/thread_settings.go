package ui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const networkColorPaletteSize = domain.RepoColorPaletteSize

// PinThreadResult describes the state after pinning a thread.
type PinThreadResult struct {
	ThreadID int64
	Pinned   bool
	Already  bool
	Kind     string
	Since    time.Time
}

// SetThreadPinMarkResult describes the state after setting a thread pin mark.
type SetThreadPinMarkResult struct {
	ThreadID int64
	Pinned   bool
	Kind     string
	Note     *string
	Since    time.Time
}

type SetNetworkColorResult struct {
	Repo  string
	Slot  *int
	Color *string
}

func isValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

func normalizePinMarkKind(raw string) (string, error) {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case "", "epingle", "pin":
		return "pin", nil
	case "attente", "waiting":
		return "waiting", nil
	case "fond", "background":
		return "background", nil
	default:
		return "", domain.InvalidInput(apiv3.CodeInvalidField, "Mark kind must be 'pin', 'waiting', or 'background'.", "Provide a valid kind.")
	}
}

func (s *Service) PinThread(ctx context.Context, actor domain.Actor, threadID int64) (PinThreadResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return PinThreadResult{}, err
	}
	now := s.clock.Now().UTC()
	already, err := s.stores.ThreadSettings.PinThread(ctx, userID, threadID, now)
	if err != nil {
		return PinThreadResult{}, err
	}
	return PinThreadResult{ThreadID: threadID, Pinned: true, Already: already, Kind: "pin", Since: now}, nil
}

func (s *Service) SetThreadPinMark(ctx context.Context, actor domain.Actor, threadID int64, rawKind string, rawNote *string) (SetThreadPinMarkResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return SetThreadPinMarkResult{}, err
	}
	kind, err := normalizePinMarkKind(rawKind)
	if err != nil {
		return SetThreadPinMarkResult{}, err
	}
	notePtr, ref := domain.ValidateThreadPinNote(kind, rawNote)
	if ref != nil {
		return SetThreadPinMarkResult{}, ref
	}
	now := s.clock.Now().UTC()
	pinnedAt, err := s.stores.ThreadSettings.SetThreadPinMark(ctx, userID, threadID, kind, notePtr, now)
	if err != nil {
		return SetThreadPinMarkResult{}, err
	}
	return SetThreadPinMarkResult{ThreadID: threadID, Pinned: kind == "pin", Kind: kind, Note: notePtr, Since: pinnedAt.UTC()}, nil
}

func (s *Service) UnpinThread(ctx context.Context, actor domain.Actor, threadID int64) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	return s.stores.ThreadSettings.UnpinThread(ctx, userID, threadID)
}

func validateNetworkColorInput(rawRepo string, slot *int, color *string) (string, *string, error) {
	repo := strings.TrimSpace(rawRepo)
	if repo == "" || utf8.RuneCountInString(repo) > 100 {
		return "", nil, domain.InvalidInput(apiv3.CodeInvalidField, "Repository name must be between 1 and 100 characters.", "Provide a valid repository name.", apiv3.FieldProblem{Name: "repo", Problem: "invalid"})
	}
	if (slot == nil) == (color == nil) {
		return "", nil, domain.InvalidInput(apiv3.CodeInvalidField, "Provide either slot (a palette index) or color (#rrggbb), not both.", "Send exactly one of slot or color.")
	}
	if slot != nil {
		if *slot < 0 || *slot >= networkColorPaletteSize {
			return "", nil, domain.InvalidInput(apiv3.CodeInvalidField, fmt.Sprintf("Slot must be between 0 and %d.", networkColorPaletteSize-1), "Choose a valid palette index.", apiv3.FieldProblem{Name: "slot", Problem: "out_of_range"})
		}
		return repo, nil, nil
	}
	raw := strings.TrimSpace(*color)
	if !isValidHexColor(raw) {
		return "", nil, domain.InvalidInput(apiv3.CodeInvalidField, "Color must match #rrggbb.", "Provide a six-digit hexadecimal color.", apiv3.FieldProblem{Name: "color", Problem: "invalid_format"})
	}
	lower := strings.ToLower(raw)
	return repo, &lower, nil
}

func (s *Service) SetNetworkColor(ctx context.Context, actor domain.Actor, rawRepo string, slot *int, color *string) (SetNetworkColorResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return SetNetworkColorResult{}, err
	}
	repo, normalizedColor, err := validateNetworkColorInput(rawRepo, slot, color)
	if err != nil {
		return SetNetworkColorResult{}, err
	}
	setBy := strings.TrimSpace(actor.UserLogin)
	if setBy == "" {
		setBy = "interface"
	}
	now := s.clock.Now().UTC()
	if slot != nil {
		err = s.stores.RepoColors.SetRepoColorSlot(ctx, userID, repo, *slot, setBy, now)
	} else {
		err = s.stores.RepoColors.SetRepoCustomColor(ctx, userID, repo, *normalizedColor, setBy, now)
	}
	if err != nil {
		return SetNetworkColorResult{}, err
	}
	return SetNetworkColorResult{
		Repo:  repo,
		Slot:  slot,
		Color: normalizedColor,
	}, nil
}

// DismissJoinRequest deletes a visible join request without sending a decline breadcrumb.
func (s *Service) DismissJoinRequest(ctx context.Context, actor domain.Actor, requestID int64) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	deleted, err := s.stores.JoinRequestsWrite.DismissJoinRequest(ctx, requestID, userID)
	if err != nil {
		return err
	}
	if !deleted {
		return domain.NotFound(apiv3.CodeNotFound, "Join request not found.", "Verify request_id.")
	}
	return nil
}
