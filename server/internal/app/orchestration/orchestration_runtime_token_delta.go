package orchestration

import "odea/server/internal/domain"

// computeCounterDelta computes the non-negative delta for an optional counter.
// A nil curr stays nil (unreported); a nil prev starts from 0; a decreasing counter returns ok=false.
func computeCounterDelta[T ~int | ~int64](prev, curr *T) (*T, bool) {
	if curr == nil {
		return nil, true
	}
	if prev != nil {
		if *curr < *prev {
			return nil, false
		}
		d := *curr - *prev
		return &d, true
	}
	d := *curr
	return &d, true
}

func addNullableCounter[T ~int | ~int64](dst **T, delta *T) {
	if delta == nil {
		return
	}
	if *dst == nil {
		v := *delta
		*dst = &v
		return
	}
	**dst += *delta
}

func computePromptPerCallDelta(prev, curr domain.SessionTokenBaseline, promptDelta *int64, reqDelta *int, hasTokenMove bool) *int64 {
	if promptDelta != nil && reqDelta != nil && *reqDelta > 0 {
		v := *promptDelta / int64(*reqDelta)
		return &v
	}
	if curr.PromptTokensPerCall == nil {
		return nil
	}
	if curr.Requests != nil {
		if reqDelta == nil || *reqDelta <= 0 {
			return nil
		}
		if prev.PromptTokensPerCall != nil && prev.Requests != nil && *prev.Requests > 0 {
			diff := *curr.PromptTokensPerCall*int64(*curr.Requests) - *prev.PromptTokensPerCall*int64(*prev.Requests)
			if diff < 0 {
				diff = 0
			}
			v := diff / int64(*reqDelta)
			return &v
		}
		v := *curr.PromptTokensPerCall
		return &v
	}
	if !hasTokenMove {
		return nil
	}
	v := *curr.PromptTokensPerCall
	return &v
}

// computeTokenDelta computes the non-negative delta between two cumulative token snapshots.
// When prev is nil (first send of a fresh conversation), baseline is zero and the full
// snapshot is credited. When any counter goes backwards (rewritten transcript or reset),
// it returns nil so the baseline is reset without crediting anything.
func computeTokenDelta(prev *domain.SessionTokenBaseline, curr domain.SessionTokenBaseline) *domain.SessionTokenBaseline {
	if prev == nil {
		prev = &domain.SessionTokenBaseline{}
	}
	if curr.Input < prev.Input ||
		curr.Output < prev.Output ||
		curr.CacheRead < prev.CacheRead {
		return nil
	}
	cwDelta, ok := computeCounterDelta(prev.CacheWrite, curr.CacheWrite)
	if !ok {
		return nil
	}
	cw5mDelta, ok := computeCounterDelta(prev.CacheWrite5m, curr.CacheWrite5m)
	if !ok {
		return nil
	}
	cw1hDelta, ok := computeCounterDelta(prev.CacheWrite1h, curr.CacheWrite1h)
	if !ok {
		return nil
	}
	reqDelta, ok := computeCounterDelta(prev.Requests, curr.Requests)
	if !ok {
		return nil
	}
	var promptDelta *int64
	if curr.PromptTokens != nil {
		if prev.PromptTokens != nil {
			if *curr.PromptTokens < *prev.PromptTokens {
				return nil
			}
			d := *curr.PromptTokens - *prev.PromptTokens
			promptDelta = &d
		} else if prev.Requests == nil || *prev.Requests == 0 {
			d := *curr.PromptTokens
			promptDelta = &d
		}
		// Mid-session upgrade from an older connector with Requests > 0 and no
		// previous TokensPrompt: skip promptDelta for this transition minute
		// while persisting TokensPrompt as the baseline for subsequent minutes.
	}
	dIn := curr.Input - prev.Input
	dOut := curr.Output - prev.Output
	dCR := curr.CacheRead - prev.CacheRead
	hasTokenMove := dIn > 0 || dOut > 0 || dCR > 0 ||
		(cwDelta != nil && *cwDelta > 0) ||
		(cw5mDelta != nil && *cw5mDelta > 0) ||
		(cw1hDelta != nil && *cw1hDelta > 0) ||
		(promptDelta != nil && *promptDelta > 0)
	return &domain.SessionTokenBaseline{
		Input:               dIn,
		Output:              dOut,
		CacheRead:           dCR,
		CacheWrite:          cwDelta,
		CacheWrite5m:        cw5mDelta,
		CacheWrite1h:        cw1hDelta,
		PromptTokens:        promptDelta,
		PromptTokensPerCall: computePromptPerCallDelta(*prev, curr, promptDelta, reqDelta, hasTokenMove),
		Requests:            reqDelta,
	}
}
