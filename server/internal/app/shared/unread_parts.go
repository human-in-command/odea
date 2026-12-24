package shared

import (
	"context"
	"log/slog"
	"slices"

	"odea/shared/apiv3"
)

// UnreadParts records the secondary reads of one answer that failed, so the
// answer names them instead of passing an empty part off as an absence.
type UnreadParts struct {
	logger *slog.Logger
	parts  []apiv3.UnreadPart
}

// NewUnreadParts builds an empty record; a nil logger means slog.Default().
func NewUnreadParts(logger *slog.Logger) *UnreadParts {
	if logger == nil {
		logger = slog.Default()
	}
	return &UnreadParts{logger: logger}
}

// Read reports whether the read of part succeeded. A failure is recorded and
// written to the log once, here: the caller keeps the rest of its answer.
func (u *UnreadParts) Read(ctx context.Context, part apiv3.UnreadPart, err error, attrs ...slog.Attr) bool {
	if err == nil {
		return true
	}
	if !slices.Contains(u.parts, part) {
		u.parts = append(u.parts, part)
	}
	attrs = append(attrs, slog.String("part", string(part)), slog.String("error", err.Error()))
	u.logger.LogAttrs(ctx, slog.LevelWarn, "part of an answer could not be read", attrs...)
	return false
}

// Add merges parts read elsewhere into this record, once each.
func (u *UnreadParts) Add(parts ...apiv3.UnreadPart) {
	for _, part := range parts {
		if !slices.Contains(u.parts, part) {
			u.parts = append(u.parts, part)
		}
	}
}

// List returns the parts that could not be read, nil when all were.
func (u *UnreadParts) List() []apiv3.UnreadPart {
	return u.parts
}
