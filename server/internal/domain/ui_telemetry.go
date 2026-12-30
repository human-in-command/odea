package domain

type FrontTelemetryKind string

const (
	FrontTelemetryFreezeLongtask       FrontTelemetryKind = "freeze_longtask"
	FrontTelemetryFreezeLoop           FrontTelemetryKind = "freeze_boucle"
	FrontTelemetryLongtask             FrontTelemetryKind = "longtask"
	FrontTelemetryPollDelay            FrontTelemetryKind = "delai_poll"
	FrontTelemetrySlowCall             FrontTelemetryKind = "appel_lent"
	FrontTelemetrySlowRender           FrontTelemetryKind = "rendu_lent"
	FrontTelemetryJSError              FrontTelemetryKind = "js_error"
	FrontTelemetryJSUnhandledRejection FrontTelemetryKind = "js_unhandled_rejection"
	FrontTelemetryNetworkOpen          FrontTelemetryKind = "network_open"
	FrontTelemetryNetworkOpenStalled   FrontTelemetryKind = "network_open_stalled"
	FrontTelemetryWebGLContextLost     FrontTelemetryKind = "webgl_context_lost"
	FrontTelemetryWebGLContextRestored FrontTelemetryKind = "webgl_context_restored"
	FrontTelemetryNetworkRedraw        FrontTelemetryKind = "network_redraw"
)

var validFrontTelemetryKinds = map[FrontTelemetryKind]struct{}{
	FrontTelemetryFreezeLongtask:       {},
	FrontTelemetryFreezeLoop:           {},
	FrontTelemetryLongtask:             {},
	FrontTelemetryPollDelay:            {},
	FrontTelemetrySlowCall:             {},
	FrontTelemetrySlowRender:           {},
	FrontTelemetryJSError:              {},
	FrontTelemetryJSUnhandledRejection: {},
	FrontTelemetryNetworkOpen:          {},
	FrontTelemetryNetworkOpenStalled:   {},
	FrontTelemetryWebGLContextLost:     {},
	FrontTelemetryWebGLContextRestored: {},
	FrontTelemetryNetworkRedraw:        {},
}

func IsValidFrontTelemetryKind(kind string) bool {
	_, ok := validFrontTelemetryKinds[FrontTelemetryKind(kind)]
	return ok
}

func RequiresNetworkOpenStep(kind FrontTelemetryKind) bool {
	return kind == FrontTelemetryNetworkOpen || kind == FrontTelemetryNetworkOpenStalled
}

func RequiresNetworkRedrawStep(kind FrontTelemetryKind) bool {
	return kind == FrontTelemetryNetworkRedraw
}

func ValidateFrontTelemetryEvent(kind, step string) bool {
	if !IsValidFrontTelemetryKind(kind) {
		return false
	}
	if RequiresNetworkOpenStep(FrontTelemetryKind(kind)) {
		return IsValidNetworkOpenStep(step)
	}
	if RequiresNetworkRedrawStep(FrontTelemetryKind(kind)) {
		return IsValidNetworkRedrawStep(step)
	}
	if step != "" && !IsValidNetworkOpenStep(step) {
		return false
	}
	return true
}
