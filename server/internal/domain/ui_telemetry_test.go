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
	}
	for _, tc := range invalid {
		if ValidateFrontTelemetryEvent(tc.kind, tc.step) {
			t.Errorf("%s: ValidateFrontTelemetryEvent(%q, %q) = true, want false", tc.name, tc.kind, tc.step)
		}
	}
}
