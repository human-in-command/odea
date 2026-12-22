package orchestration

import "log/slog"

// warnRead logs a failed read that only enriches a text: the decision it
// belongs to does not depend on it.
func (s *Service) warnRead(what string, sessionID int64, err error) {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Warn("read failed, carrying on without it",
		slog.String("read", what),
		slog.Int64("session_id", sessionID),
		slog.String("error", err.Error()),
	)
}
