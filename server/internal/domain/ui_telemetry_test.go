package domain

import "testing"

func TestValidateFrontTelemetryEvent(t *testing.T) {
	t.Parallel()

	valid := []struct {
		name string
		kind string
		step string
	}{
		{"js_error", "js_error", ""},
		{"js_unhandled_rejection", "js_unhandled_rejection", ""},
		{"freeze_longtask", "freeze_longtask", ""},
		{"freeze_boucle", "freeze_boucle", ""},
		{"longtask", "longtask", ""},
		{"delai_poll", "delai_poll", ""},
		{"appel_lent", "appel_lent", ""},
		{"rendu_lent", "rendu_lent", ""},
		{"webgl_context_lost", "webgl_context_lost", ""},
		{"webgl_context_restored", "webgl_context_restored", ""},
		{"network_open first_image", "network_open", "first_image"},
		{"network_open first_tracks", "network_open", "first_tracks"},
		{"network_open_stalled opened", "network_open_stalled", "opened"},
		{"network_open_stalled data_received", "network_open_stalled", "data_received"},
		{"network_open_stalled library_ready", "network_open_stalled", "library_ready"},
		{"network_open_stalled scene_created", "network_open_stalled", "scene_created"},
		{"network_redraw graph_rebuild", "network_redraw", "graph_rebuild"},
		{"network_redraw layout_recompute", "network_redraw", "layout_recompute"},
		{"network_redraw tidy_start", "network_redraw", "tidy_start"},
		{"network_redraw tidy_reaim", "network_redraw", "tidy_reaim"},
		{"network_redraw camera_reframe", "network_redraw", "camera_reframe"},
		{"network_redraw scene_reinit", "network_redraw", "scene_reinit"},
	}
	for _, tc := range valid {
		if !ValidateFrontTelemetryEvent(tc.kind, tc.step) {
			t.Errorf("%s: ValidateFrontTelemetryEvent(%q, %q) = false, want true", tc.name, tc.kind, tc.step)
		}
	}

	invalid := []struct {
		name string
		kind string
		step string
	}{
		{"empty kind", "", ""},
		{"unknown kind", "made_up_kind", ""},
		{"network_open missing step", "network_open", ""},
		{"network_open_stalled missing step", "network_open_stalled", ""},
		{"network_open unknown step", "network_open", "bogus_step"},
		{"network_open_stalled unknown step", "network_open_stalled", "bogus_step"},
		{"js_error unknown step", "js_error", "bogus_step"},
		{"network_redraw missing step", "network_redraw", ""},
		{"network_redraw unknown step", "network_redraw", "bogus_step"},
		{"network_redraw with open step", "network_redraw", "opened"},
		{"network_open with redraw step", "network_open", "graph_rebuild"},
		{"network_open_stalled with redraw step", "network_open_stalled", "graph_rebuild"},
		{"js_error with redraw step", "js_error", "graph_rebuild"},
	}
	for _, tc := range invalid {
		if ValidateFrontTelemetryEvent(tc.kind, tc.step) {
			t.Errorf("%s: ValidateFrontTelemetryEvent(%q, %q) = true, want false", tc.name, tc.kind, tc.step)
		}
	}
}
