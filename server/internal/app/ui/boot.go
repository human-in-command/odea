package ui

import (
	"context"
	"errors"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// HasPasskeyFactors reports whether at least one passkey auth factor is registered.
func (s *Service) HasPasskeyFactors(ctx context.Context) (bool, error) {
	return s.stores.Boot.HasPasskeyFactors(ctx)
}

// GetDisplayPreference returns the effective message display preference for actor.
// When uiScoped is false and actor carries an AgentID, the agent preference is read.
func (s *Service) GetDisplayPreference(ctx context.Context, actor domain.Actor, uiScoped bool) (domain.MessageDisplay, error) {
	if !actor.IsAuthenticated() {
		return "", domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required.",
			"Sign in or provide a valid session token.",
		)
	}
	var (
		raw *string
		err error
	)
	if !uiScoped && actor.AgentID > 0 {
		raw, err = s.stores.Boot.GetAgentDisplay(ctx, actor.AgentID)
	} else if actor.UserID > 0 {
		raw, err = s.stores.Boot.GetUserDisplay(ctx, actor.UserID)
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	val := domain.MessageDisplayInline
	if raw != nil && domain.MessageDisplay(*raw).Valid() {
		val = domain.MessageDisplay(*raw)
	}
	return val, nil
}

// SetDisplayPreference validates and stores the message display preference for actor.
func (s *Service) SetDisplayPreference(ctx context.Context, actor domain.Actor, uiScoped bool, rawDisplay string) (domain.MessageDisplay, error) {
	if uiScoped {
		var err error
		if _, _, err = requireUIActor(actor); err != nil {
			return "", err
		}
	} else if !actor.IsAuthenticated() {
		return "", domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required.",
			"Sign in or provide a valid session token.",
		)
	}
	val := domain.MessageDisplay(strings.TrimSpace(strings.ToLower(rawDisplay)))
	if !val.Valid() {
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Display preference must be 'inline' or 'large'.",
			"Send {\"display\": \"inline\"} or {\"display\": \"large\"}.",
			apiv3.FieldProblem{Name: "display", Problem: "must be 'inline' or 'large'"},
		)
	}
	if !uiScoped && actor.AgentID > 0 {
		if err := s.stores.Boot.SetAgentDisplay(ctx, actor.AgentID, val); err != nil {
			return "", err
		}
	} else if actor.UserID > 0 {
		if err := s.stores.Boot.SetUserDisplay(ctx, actor.UserID, val); err != nil {
			return "", err
		}
	}
	return val, nil
}
