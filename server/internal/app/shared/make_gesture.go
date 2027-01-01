package shared

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"odea/server/internal/domain"
)

type gestureInProgress struct{}

func MakeGesture[Input, Result any](
	ctx context.Context, rule GestureRule, kept domain.KeptGesture, input Input,
	apply func(context.Context, domain.Actor, Input) (Result, error),
) (Result, error) {
	if rule == nil || ctx.Value(gestureInProgress{}) != nil {
		return apply(ctx, kept.Asker, input)
	}
	result, err := apply(context.WithValue(ctx, gestureInProgress{}, true), kept.Asker, input)
	var stopped *domain.StoppedGesture
	if !errors.As(err, &stopped) {
		return result, err
	}
	if kept.Call != "" && stopped.Needed != nil {
		if kept.Input, err = json.Marshal(input); err != nil {
			return result, fmt.Errorf("keep the gesture %s: %w", kept.Call, err)
		}
	}
	return result, rule.StopGesture(ctx, stopped, kept)
}

func RepeatGesture[Input, Result any](
	ctx context.Context, rule GestureRule, kept domain.KeptGesture,
	apply func(context.Context, domain.Actor, Input) (Result, error),
) (Result, error) {
	var input Input
	if err := json.Unmarshal(kept.Input, &input); err != nil {
		var none Result
		return none, fmt.Errorf("read the input of the kept gesture %s: %w", kept.Call, err)
	}
	return MakeGesture(WithAgreedGesture(ctx, kept.AgreementID), rule, domain.KeptGesture{Asker: kept.Asker}, input, apply)
}
