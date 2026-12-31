package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

type setupAuditDetails struct {
	Login          string `json:"login,omitempty"`
	Name           string `json:"name,omitempty"`
	OrganizationID int64  `json:"organization_id,omitempty"`
}

func (s *Service) ReadAdminJournal(ctx context.Context, actor domain.Actor, filter domain.JournalKind, limit int) ([]domain.JournalEntry, error) {
	owned, err := s.stores.AdminJournal.ListOwnedOrganizationIDs(ctx, actor.UserID)
	if err != nil {
		return nil, fmt.Errorf("list owned organizations: %w", err)
	}
	selection, err := domain.PlanJournalSelection(domain.JournalReader{
		PlatformAdmin:        actor.CanAdmin(),
		OwnedOrganizationIDs: owned,
	}, filter)
	if err != nil {
		return nil, err
	}
	var actions, signIns []domain.JournalEntry
	if len(selection.Actions) > 0 {
		if actions, err = s.stores.AdminJournal.ListJournalActions(ctx, selection, limit); err != nil {
			return nil, fmt.Errorf("list journal actions: %w", err)
		}
	}
	if selection.SignIns {
		if signIns, err = s.stores.AdminJournal.ListJournalSignIns(ctx, limit); err != nil {
			return nil, fmt.Errorf("list journal sign-ins: %w", err)
		}
	}
	return domain.MergeJournal(actions, signIns, limit), nil
}

func (s *Service) recordSetup(ctx context.Context, user domain.User, org domain.Organization, now time.Time) error {
	written := []struct {
		action     domain.AuditAction
		objectType string
		objectID   int64
		details    setupAuditDetails
	}{
		{domain.AuditActionUserCreate, "user", user.ID, setupAuditDetails{Login: user.Login, OrganizationID: org.ID}},
		{domain.AuditActionAdministratorGrant, "user", user.ID, setupAuditDetails{Login: user.Login}},
		{domain.AuditActionOrganizationCreate, "organization", org.ID, setupAuditDetails{Name: org.Name}},
	}
	entries := make([]domain.AuditLogEntry, 0, len(written))
	for _, item := range written {
		details, err := json.Marshal(item.details)
		if err != nil {
			return fmt.Errorf("marshal setup audit details: %w", err)
		}
		entries = append(entries, domain.AuditLogEntry{
			At: now, ActorKind: domain.AuditActorUser, ActorUserID: &user.ID,
			Action: string(item.action), ObjectType: item.objectType, ObjectID: &item.objectID, Details: details,
		})
	}
	return s.stores.Provisioning.RecordAdminEntries(ctx, entries)
}
