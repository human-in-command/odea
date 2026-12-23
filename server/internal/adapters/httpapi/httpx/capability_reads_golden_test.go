package httpx

import (
	"testing"

	"odea/server/internal/testgolden"
)

// What the session views read of stored capability documents, well formed or not.
func TestSessionCapabilityReadsGolden(t *testing.T) {
	t.Parallel()
	docs := map[string]string{
		"root_and_host": `{"tool": "codex", "version": "1", "declared_at": "2026-12-20T11:00:00Z", "contract": {"v": 1},
		  "present": {"odea/session.context.read": {"via": " t ", "reliability": "observe", "precision": "p", "modes": ["a"]}, "odea/session.activity.read": {"reliability": " observed "}},
		  "missing": {"odea/session.wake.push": null, "odea/session.compact.trigger": 7, "odea/session.wake.pull": "later"},
		  "missing_kinds": {"odea/session.wake.pull": "unsupported"},
		  "host": {"tool": "claude-code", "declared_at": "", "present": {"odea/session.context.read": {"via": "host"}, "odea/session.effort.set": 3}, "missing": {"odea/session.terminate": "no"}}}`,
		"flat": `{"declared_at": "", "present": {"odea/session.activity.read": "bare"}, "missing": {"odea/session.wake.push": "IDE_TURN"}}`,
		"odd":  `{"present": [1], "missing": "x", "tool": 4}`,
		"text": `"x"`,
		"none": ``,
	}
	type view struct {
		Present      any
		Missing      any
		Summary      SessionCapabilitiesSummaryJSON
		Effective    map[string]CapabilityEntryJSON
		Declaration  *CapabilityDeclarationJSON
		Source       *string
		Reliability  *string
		MissingPush  string
		DeclPresent  any
		DeclMissing  any
		ModelWindows []DeclaredModelWindow
	}
	got := map[string]view{}
	for name, doc := range docs {
		raw := []byte(doc)
		var v view
		v.Present, v.Missing = ParseSessionCapabilitiesRaw(raw)
		v.Summary = ParseSessionCapabilitiesSummary(raw, false)
		v.Effective, v.Declaration, v.Source = BuildSessionEffectiveCapabilitiesFull(EffectiveCapabilitiesInput{SessionCaps: raw})
		v.Reliability = extractCapabilityReliability(raw, "odea/session.activity.read")
		v.MissingPush = ExtractCapabilityMissingReason(raw, "odea/session.wake.push")
		v.DeclPresent, v.DeclMissing = ExtractDeclarationMaps(raw)
		v.ModelWindows = ParseInstallationModelsFromCaps(raw)
		got[name] = v
	}
	testgolden.Assert(t, "session_capability_reads", got)
}
