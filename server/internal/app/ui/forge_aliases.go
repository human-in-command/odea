package ui

import (
	"context"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const maxForgeAliasHostLen = 255

// ListUIForgeAliases returns the forge host aliases owned by the signed-in UI operator.
func (s *Service) ListUIForgeAliases(ctx context.Context, actor domain.Actor) ([]domain.ForgeAliasRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.stores.ForgeAliases.ListUIForgeAliases(ctx, userID)
}

// UpsertUIForgeAlias validates and persists a forge host alias for the signed-in UI operator.
func (s *Service) UpsertUIForgeAlias(ctx context.Context, actor domain.Actor, rawAlias, rawCanonical string) (domain.ForgeAliasRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return domain.ForgeAliasRow{}, err
	}
	aliasHost := strings.ToLower(strings.TrimSpace(rawAlias))
	canonHost := strings.ToLower(strings.TrimSpace(rawCanonical))
	if aliasHost == "" || len(aliasHost) > maxForgeAliasHostLen || canonHost == "" || len(canonHost) > maxForgeAliasHostLen {
		return domain.ForgeAliasRow{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Both alias_host and canonical_host are required (1..255 characters).",
			"Provide valid hostnames.",
		)
	}
	createdBy := actor.UserLogin
	if createdBy == "" {
		createdBy = "operator"
	}
	id, createdAt, err := s.stores.ForgeAliases.UpsertUIForgeAlias(ctx, userID, aliasHost, canonHost, createdBy)
	if err != nil {
		return domain.ForgeAliasRow{}, err
	}
	return domain.ForgeAliasRow{
		ID:            id,
		AliasHost:     aliasHost,
		CanonicalHost: canonHost,
		CreatedAt:     createdAt,
		CreatedBy:     createdBy,
	}, nil
}

// DeleteUIForgeAlias removes an operator-owned forge host alias or returns ErrNotFound.
func (s *Service) DeleteUIForgeAlias(ctx context.Context, actor domain.Actor, aliasID int64) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	if aliasID <= 0 {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"alias_id must be a positive integer.",
			"Provide a valid alias_id.",
		)
	}
	deleted, err := s.stores.ForgeAliases.DeleteUIForgeAlias(ctx, aliasID, userID)
	if err != nil {
		return err
	}
	if !deleted {
		return domain.NotFound(apiv3.CodeNotFound, "Forge alias not found.", "Verify the alias ID.")
	}
	return nil
}
