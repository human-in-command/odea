package shared

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

func TraceStoppedGesture(ctx context.Context, rule GestureRule, err error) error {
	var stopped *domain.StoppedGesture
	if rule == nil || !errors.As(err, &stopped) {
		return err
	}
	return rule.StopGesture(ctx, stopped, domain.KeptGesture{})
}
