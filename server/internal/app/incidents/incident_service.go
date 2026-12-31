package incidents

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	incidentports "odea/server/internal/ports/incidents"
)

type Service struct {
	repo    incidentports.IncidentRepository
	clock   ports.Clock
	logger  *slog.Logger
	metrics incidentports.IncidentMetrics
}

func NewService(
	repo incidentports.IncidentRepository,
	clk ports.Clock,
	logger *slog.Logger,
	metrics incidentports.IncidentMetrics,
) *Service {
	if clk == nil {
		clk = ports.RealClock{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		repo:    repo,
		clock:   clk,
		logger:  logger,
		metrics: metrics,
	}
}

// Ingest normalizes and persists a batch of connector incidents, emits structured logs,
// and increments Prometheus counters.
func (s *Service) Ingest(ctx context.Context, actor domain.Actor, inputs []domain.ConnectorIncident) ([]domain.ConnectorIncident, error) {
	if len(inputs) == 0 {
		return []domain.ConnectorIncident{}, nil
	}
	if len(inputs) > domain.MaxIncidentBatchSize {
		inputs = inputs[:domain.MaxIncidentBatchSize]
	}

	now := s.clock.Now().UTC()
	normalized := make([]domain.ConnectorIncident, 0, len(inputs))
	for _, in := range inputs {
		inc := normalizeIncident(actor, in, now)
		if err := s.attachReportedSession(ctx, actor.MachineID, in, &inc); err != nil {
			return nil, err
		}
		normalized = append(normalized, inc)
	}

	saved, err := s.repo.InsertIncidents(ctx, normalized)
	if err != nil {
		return nil, err
	}

	for _, inc := range saved {
		s.emitIncidentTelemetry(inc)
	}
	return saved, nil
}

func (s *Service) attachReportedSession(ctx context.Context, machineID int64, reported domain.ConnectorIncident, inc *domain.ConnectorIncident) error {
	number, reference := reported.SessionClaim()
	var found *domain.IncidentSession
	if machineID > 0 && (number > 0 || reference != "") {
		var err error
		if found, err = s.repo.FindReportedSession(ctx, machineID, number, reference); err != nil {
			return err
		}
	}
	inc.AttachSession(found)
	return nil
}

// RecordOnceForSession records an incident only if no incident of the same kind
// already exists for in.SessionID. It returns (saved, true, nil) when a new
// incident was inserted, or (nil, false, nil) when one already exists.
func (s *Service) RecordOnceForSession(ctx context.Context, actor domain.Actor, in domain.ConnectorIncident) (*domain.ConnectorIncident, bool, error) {
	now := s.clock.Now().UTC()
	inc := normalizeIncident(actor, in, now)
	if inc.SessionID == nil {
		return nil, false, nil
	}

	saved, inserted, err := s.repo.InsertIncidentIfAbsentForSession(ctx, inc)
	if err != nil || !inserted || saved == nil {
		return saved, inserted, err
	}
	s.emitIncidentTelemetry(*saved)
	return saved, true, nil
}

func normalizeIncident(actor domain.Actor, in domain.ConnectorIncident, now time.Time) domain.ConnectorIncident {
	ownerID := in.OwnerUserID
	if ownerID == nil && actor.UserID > 0 {
		uid := actor.UserID
		ownerID = &uid
	}
	kind := domain.NormalizeIncidentKind(string(in.Kind))
	severity := domain.NormalizeIncidentSeverity(in.Severity)
	machine := strings.TrimSpace(in.Machine)
	if machine == "" {
		machine = strings.TrimSpace(actor.MachineName)
	}
	msg := domain.TruncateIncidentMessage(in.Message)
	if msg == "" {
		msg = kind
	}
	occurredAt := in.OccurredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = now
	}
	return domain.ConnectorIncident{
		Kind:        domain.IncidentKind(kind),
		Severity:    severity,
		Machine:     machine,
		OwnerUserID: ownerID,
		Agent:       strings.TrimSpace(in.Agent),
		SessionID:   in.SessionID,
		SessionCode: strings.TrimSpace(in.SessionCode),
		Tool:        strings.TrimSpace(in.Tool),
		Message:     msg,
		Details:     domain.TruncateIncidentDetails(in.Details),
		OccurredAt:  occurredAt,
		CreatedAt:   now,
	}
}

func (s *Service) emitIncidentTelemetry(inc domain.ConnectorIncident) {
	if s.metrics != nil {
		s.metrics.IncConnectorIncident(string(inc.Kind), inc.Severity)
	}
	attrs := []any{
		slog.Int64("incident_id", inc.ID),
		slog.String("kind", string(inc.Kind)),
		slog.String("severity", inc.Severity),
		slog.String("machine", inc.Machine),
		slog.String("agent", inc.Agent),
		slog.String("session_code", inc.SessionCode),
		slog.String("tool", inc.Tool),
		slog.Int("message_length", utf8.RuneCountInString(inc.Message)),
	}
	if inc.Severity == domain.IncidentSeverityError || inc.Severity == domain.IncidentSeverityCritical {
		s.logger.Error("connector incident recorded", attrs...)
	} else {
		s.logger.Warn("connector incident recorded", attrs...)
	}
}

func (s *Service) List(ctx context.Context, actor domain.Actor, filter domain.IncidentFilter) ([]domain.ConnectorIncident, error) {
	if !actor.IsAuthenticated() || actor.UserID <= 0 {
		return []domain.ConnectorIncident{}, nil
	}
	ownerID := actor.UserID
	filter.OwnerUserID = &ownerID
	filter.Limit = domain.NormalizeIncidentLimit(filter.Limit)
	filter.Kind = strings.TrimSpace(filter.Kind)
	filter.Severity = strings.TrimSpace(filter.Severity)
	filter.SessionCode = strings.TrimSpace(filter.SessionCode)
	return s.repo.ListIncidents(ctx, filter)
}
