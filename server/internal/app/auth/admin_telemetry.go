package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

const (
	feedbackMaxTitleRunes      = 200
	feedbackMaxDetailRunes     = 4000
	feedbackMaxCommandRunes    = 120
	feedbackMaxTriageNoteRunes = 1000
	feedbackDefaultListLimit   = 50
	feedbackMaxListLimit       = 200
)

// CreateAgentFeedbackInput holds the caller-supplied fields for submitting a
// new agent_feedback entry.
type CreateAgentFeedbackInput struct {
	OwnerUserID *int64
	SessionID   *int64
	ActorHandle string
	Category    string
	Title       string
	Detail      string
	Command     string
	ThreadID    *int64
}

// UpdateAgentFeedbackInput holds the fields for triaging an existing
// agent_feedback entry.
type UpdateAgentFeedbackInput struct {
	ID         int64
	Status     *string
	TriageNote *string
}

// AdminConsoleOverview holds the aggregated system, user, organization, and
// machine metadata for the platform admin console overview.
type AdminConsoleOverview struct {
	System        authports.AdminConsoleSystemStatsRow
	Encryption    *domain.ContentEncryptionStatus
	Users         []authports.AdminConsoleUserRow
	Organizations []authports.AdminConsoleOrgRow
	Machines      []authports.AdminConsoleMachineRow
}

func isValidFeedbackCategory(cat string) bool {
	switch cat {
	case "bug", "friction", "missing", "ux", "other":
		return true
	default:
		return false
	}
}

func isValidFeedbackStatus(status string) bool {
	switch status {
	case "open", "triaged", "resolved", "wontfix":
		return true
	default:
		return false
	}
}

func invalidField(msg, action string) error {
	return domain.InvalidInput(apiv3.CodeInvalidField, msg, action)
}

// CreateAgentFeedback validates and persists a new agent_feedback entry.
func (s *Service) CreateAgentFeedback(ctx context.Context, in CreateAgentFeedbackInput) (authports.AgentFeedbackRow, error) {
	category := strings.ToLower(strings.TrimSpace(in.Category))
	if !isValidFeedbackCategory(category) {
		return authports.AgentFeedbackRow{}, invalidField("Field 'category' must be one of: bug, friction, missing, ux, other.", "Pass a supported category value.")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return authports.AgentFeedbackRow{}, invalidField("Field 'title' is required and cannot be empty.", "Provide a concise non-empty title.")
	}
	if utf8.RuneCountInString(title) > feedbackMaxTitleRunes {
		return authports.AgentFeedbackRow{}, invalidField(fmt.Sprintf("Field 'title' exceeds the %d-character limit.", feedbackMaxTitleRunes), "Shorten the title and place extra context in 'detail'.")
	}
	detail := strings.TrimSpace(in.Detail)
	if utf8.RuneCountInString(detail) > feedbackMaxDetailRunes {
		return authports.AgentFeedbackRow{}, invalidField(fmt.Sprintf("Field 'detail' exceeds the %d-character limit.", feedbackMaxDetailRunes), "Shorten the detail text and retry.")
	}
	command := strings.TrimSpace(in.Command)
	if utf8.RuneCountInString(command) > feedbackMaxCommandRunes {
		return authports.AgentFeedbackRow{}, invalidField(fmt.Sprintf("Field 'command' exceeds the %d-character limit.", feedbackMaxCommandRunes), "Provide only the short command name or invocation.")
	}
	if in.ThreadID != nil && *in.ThreadID <= 0 {
		return authports.AgentFeedbackRow{}, invalidField("Field 'thread_id' must be a positive integer when provided.", "Pass a valid thread_id or omit the field.")
	}
	return s.stores.Feedback.CreateAgentFeedback(ctx, authports.CreateAgentFeedbackParams{
		OwnerUserID: in.OwnerUserID, SessionID: in.SessionID, ActorHandle: in.ActorHandle,
		Category: category, Title: title, Detail: detail, Command: command, ThreadID: in.ThreadID,
	})
}

// ListAgentFeedback validates filter/limit parameters and lists feedback rows.
func (s *Service) ListAgentFeedback(ctx context.Context, statusFilter, rawLimit string) ([]authports.AgentFeedbackRow, error) {
	status := strings.ToLower(strings.TrimSpace(statusFilter))
	if status != "" && !isValidFeedbackStatus(status) {
		return nil, invalidField("Query parameter 'status' must be one of: open, triaged, resolved, wontfix.", "Pass a valid status filter or omit it.")
	}
	limit := feedbackDefaultListLimit
	if trimmed := strings.TrimSpace(rawLimit); trimmed != "" {
		parsed, err := strconv.Atoi(trimmed)
		if err != nil || parsed <= 0 {
			return nil, invalidField("Query parameter 'limit' must be a positive integer.", "Pass a limit between 1 and 200.")
		}
		if parsed > feedbackMaxListLimit {
			parsed = feedbackMaxListLimit
		}
		limit = parsed
	}
	return s.stores.Feedback.ListAgentFeedback(ctx, status, limit)
}

// UpdateAgentFeedback validates and applies status/triage_note updates to a
// feedback entry, returning 404 when the entry does not exist.
func (s *Service) UpdateAgentFeedback(ctx context.Context, in UpdateAgentFeedbackInput) (authports.AgentFeedbackRow, error) {
	if in.ID <= 0 {
		return authports.AgentFeedbackRow{}, invalidField("Path parameter 'id' must be a positive integer.", "Pass a valid feedback ID.")
	}
	if in.Status == nil && in.TriageNote == nil {
		return authports.AgentFeedbackRow{}, invalidField("At least one of 'status' or 'triage_note' must be provided.", "Send status and/or triage_note in the JSON body.")
	}
	var nextStatus *string
	if in.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Status))
		if !isValidFeedbackStatus(st) {
			return authports.AgentFeedbackRow{}, invalidField("Field 'status' must be one of: open, triaged, resolved, wontfix.", "Pass a valid status value.")
		}
		nextStatus = &st
	}
	var nextNote *string
	if in.TriageNote != nil {
		note := strings.TrimSpace(*in.TriageNote)
		if utf8.RuneCountInString(note) > feedbackMaxTriageNoteRunes {
			return authports.AgentFeedbackRow{}, invalidField(fmt.Sprintf("Field 'triage_note' exceeds the %d-character limit.", feedbackMaxTriageNoteRunes), "Shorten the triage note and retry.")
		}
		nextNote = &note
	}
	row, err := s.stores.Feedback.UpdateAgentFeedback(ctx, in.ID, nextStatus, nextNote)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return authports.AgentFeedbackRow{}, domain.NotFound(apiv3.CodeNotFound, "Feedback entry not found.", "Verify the feedback ID and retry.")
		}
		return authports.AgentFeedbackRow{}, err
	}
	return row, nil
}

// GetHandoffsTelemetry returns aggregate handoff metrics with graceful
// zero-value defaults on repository failure.
func (s *Service) GetHandoffsTelemetry(ctx context.Context, recentLimit int) authports.AdminHandoffsTelemetryRow {
	empty := authports.AdminHandoffsTelemetryRow{
		Recent: make([]authports.AdminHandoffRecentRow, 0),
	}
	if s.stores.AdminTelemetry == nil {
		return empty
	}
	row, err := s.stores.AdminTelemetry.GetHandoffsTelemetry(ctx, recentLimit)
	if err != nil {
		return empty
	}
	if row.Recent == nil {
		row.Recent = make([]authports.AdminHandoffRecentRow, 0)
	}
	row.AvgCompletionS = domain.Round2(row.AvgCompletionS)
	return row
}

// GetArbitrationTelemetry returns arbitration summary metrics with graceful
// zero-value defaults on repository failure.
func (s *Service) GetArbitrationTelemetry(ctx context.Context, recentLimit int) authports.AdminArbitrationTelemetryRow {
	empty := authports.AdminArbitrationTelemetryRow{
		ByKind: make([]authports.AdminArbitrationCountRow, 0),
		ByTool: make([]authports.AdminArbitrationCountRow, 0),
		Recent: make([]authports.AdminArbitrationRecentRow, 0),
	}
	if s.stores.AdminTelemetry == nil {
		return empty
	}
	row, err := s.stores.AdminTelemetry.GetArbitrationTelemetry(ctx, recentLimit)
	if err != nil {
		return empty
	}
	if row.ByKind == nil {
		row.ByKind = make([]authports.AdminArbitrationCountRow, 0)
	}
	if row.ByTool == nil {
		row.ByTool = make([]authports.AdminArbitrationCountRow, 0)
	}
	if row.Recent == nil {
		row.Recent = make([]authports.AdminArbitrationRecentRow, 0)
	}
	return row
}

// GetFeedbackTelemetry returns feedback summary metrics with graceful
// zero-value defaults on repository failure.
func (s *Service) GetFeedbackTelemetry(ctx context.Context, recentLimit int) authports.AdminFeedbackTelemetryRow {
	empty := authports.AdminFeedbackTelemetryRow{
		Recent: make([]authports.AgentFeedbackRow, 0),
	}
	if s.stores.AdminTelemetry == nil {
		return empty
	}
	row, err := s.stores.AdminTelemetry.GetFeedbackTelemetry(ctx, recentLimit)
	if err != nil {
		return empty
	}
	if row.Recent == nil {
		row.Recent = make([]authports.AgentFeedbackRow, 0)
	}
	return row
}

// GetTechnicalDBTelemetry returns database reachability and 24-hour connector
// incident count.
func (s *Service) GetTechnicalDBTelemetry(ctx context.Context) (bool, int64) {
	if s.stores.AdminTelemetry == nil {
		return false, 0
	}
	return s.stores.AdminTelemetry.GetTechnicalDBTelemetry(ctx)
}

// GetAdminConsoleOverview gathers the admin overview, with non-nil empty slices.
func (s *Service) GetAdminConsoleOverview(ctx context.Context, now, pulseCutoff time.Time) (AdminConsoleOverview, error) {
	out := AdminConsoleOverview{
		Users:         make([]authports.AdminConsoleUserRow, 0),
		Organizations: make([]authports.AdminConsoleOrgRow, 0),
		Machines:      make([]authports.AdminConsoleMachineRow, 0),
	}
	if s.stores.Console == nil {
		return out, nil
	}
	out.System = s.stores.Console.GetAdminConsoleSystemStats(ctx, now)
	users, err := s.stores.Console.ListAdminConsoleUsers(ctx)
	if err != nil {
		return AdminConsoleOverview{}, fmt.Errorf("list admin console users: %w", err)
	}
	if users != nil {
		out.Users = users
	}
	orgs, err := s.stores.Console.ListAdminConsoleOrganizations(ctx)
	if err != nil {
		return AdminConsoleOverview{}, fmt.Errorf("list admin console organizations: %w", err)
	}
	if orgs != nil {
		out.Organizations = orgs
	}
	machines, err := s.stores.Console.ListAdminConsoleMachines(ctx, pulseCutoff)
	if err != nil {
		return AdminConsoleOverview{}, fmt.Errorf("list admin console machines: %w", err)
	}
	if machines != nil {
		out.Machines = machines
	}
	if s.encryption.configured {
		counts, err := s.stores.Console.GetContentEncryptionUsage(ctx)
		if err != nil {
			return AdminConsoleOverview{}, fmt.Errorf("get content encryption usage: %w", err)
		}
		status := domain.EvaluateContentEncryptionStatus(
			s.encryption.mode,
			s.encryption.target,
			s.encryption.keyState,
			s.encryption.activeKeyID,
			s.encryption.formerKeyIDs,
			counts,
		)
		out.Encryption = &status
	}
	return out, nil
}
