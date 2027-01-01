package domain

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func checkTextLimitFields(t *testing.T, ref *Refusal, extra int, fields ...string) {
	t.Helper()
	if extra == 0 {
		if ref != nil {
			t.Errorf("at the character limits: %v", ref)
		}
		return
	}
	if ref == nil {
		t.Errorf("expected refusal for %v above their limits", fields)
		return
	}
	refused := make(map[string]bool)
	for _, problem := range ref.Fields {
		refused[problem.Name] = true
	}
	for _, field := range fields {
		if !refused[field] {
			t.Errorf("missing refusal for %s in %v", field, ref.Fields)
		}
	}
}

func TestSheetCharacterLimits(t *testing.T) {
	t.Parallel()
	for _, extra := range []int{0, 1} {
		text := func(limit int) string { return strings.Repeat("é", limit+extra) }
		sheet := ShowableSheet{
			Title:            text(ProjectTitleMax),
			Mission:          text(ProjectMissionMax),
			Purpose:          text(ProjectTextMax),
			Responsibilities: text(ProjectTextMax),
			WhatToAsk:        []string{text(ProjectItemMax)},
			OutOfScope:       []string{text(ProjectItemMax)},
		}
		key := text(ProjectKeyMax)
		ref := ValidateSheetFields(sheet, nil, &key, text(ProjectReasonMax), false)
		checkTextLimitFields(t, ref, extra, "title", "mission", "purpose", "responsibilities",
			"what_to_ask[0]", "out_of_scope[0]", "project_key", "reason")
	}
}

func TestServiceCharacterLimits(t *testing.T) {
	t.Parallel()
	for _, extra := range []int{0, 1} {
		text := func(limit int) string { return strings.Repeat("é", limit+extra) }
		_, _, _, _, ref := ValidateServiceFields(text(ServiceNameMax), text(ServiceDescMax), "team", text(ServiceTargetMax))
		checkTextLimitFields(t, ref, extra, "public_name", "description", "audience_target")
		_, _, ref = ValidateMandateFields(text(MandateScopeMax), text(MandateExceptionsMax))
		checkTextLimitFields(t, ref, extra, "scope", "exceptions")
	}
	endpoint, notes := strings.Repeat("é", ExposureEndpointMax), strings.Repeat("é", ExposureNotesMax)
	got, ref := NormalizeExposurePayload(ServiceExposure{Endpoints: []string{endpoint + "x"}, Notes: notes + "x"})
	if ref != nil || len(got.Endpoints) != 1 {
		t.Fatalf("normalize exposure: %v, endpoints=%d", ref, len(got.Endpoints))
	}
	if !utf8.ValidString(got.Endpoints[0]) || got.Endpoints[0] != endpoint || !utf8.ValidString(got.Notes) || got.Notes != notes {
		t.Error("exposure must keep the exact character prefixes")
	}
}

func TestDriftCharacterLimits(t *testing.T) {
	t.Parallel()
	for _, extra := range []int{0, 1} {
		item := strings.Repeat("é", MeasuredItemMax+extra)
		_, ref := NormalizeMeasuredPresence(MeasuredPresence{SystemdUnits: []string{item}})
		checkTextLimitFields(t, ref, extra, "systemd_units[0]")
		_, ref = NormalizeDriftItem(DriftInput{Kind: "other", Subject: strings.Repeat("é", DriftSubjectMax+extra)}, time.Time{})
		checkTextLimitFields(t, ref, extra, "subject")
	}
	fingerprint, summary := strings.Repeat("é", DriftFingerprintMax), strings.Repeat("é", DriftSummaryMax)
	got, ref := NormalizeDriftItem(DriftInput{
		Kind: "other", Subject: "test", Fingerprint: fingerprint + "x", Summary: summary + "x",
	}, time.Time{})
	if ref != nil || !utf8.ValidString(got.Fingerprint) || got.Fingerprint != fingerprint || !utf8.ValidString(got.Summary) || got.Summary != summary {
		t.Errorf("drift must keep the exact character prefixes: %v", ref)
	}
}
