package postgres

import (
	"encoding/json"
	"testing"
)

// The expected texts are the ones the former free maps encoded to, so the stored JSON keeps its form.
func TestStoredDetailsKeepTheirJSON(t *testing.T) {
	t.Parallel()
	text, number := "a", int64(7)
	for name, c := range map[string]struct {
		value any
		want  string
	}{
		"name":   {nameDetails{Name: "Ops"}, `{"name":"Ops"}`},
		"rename": {renameDetails{After: "b", Before: "a"}, `{"after":"b","before":"a"}`},
		"invitation create": {
			invitationCreateDetails{Email: &text, ExpiresAt: "t", Label: &text, OrganizationID: 7, Role: "member", TeamID: &number},
			`{"email":"a","expires_at":"t","label":"a","organization_id":7,"role":"member","team_id":7}`,
		},
		"invitation create empty": {
			invitationCreateDetails{},
			`{"email":null,"expires_at":"","label":null,"organization_id":0,"role":"","team_id":null}`,
		},
		"organization":       {organizationDetails{OrganizationID: 7}, `{"organization_id":7}`},
		"team":               {teamDetails{Name: "Ops", OrganizationID: 7}, `{"name":"Ops","organization_id":7}`},
		"login":              {loginDetails{Login: "a"}, `{"login":"a"}`},
		"team member remove": {teamMemberRemoveDetails{Login: "a", Threads: []int64{}}, `{"login":"a","organization_id":0,"threads":[]}`},
		"team member remove without list": {
			teamMemberRemoveDetails{Login: "a"}, `{"login":"a","organization_id":0,"threads":null}`,
		},
		"organization member": {
			organizationMemberDetails{Login: "a", Role: "admin", Threads: []int64{7}},
			`{"login":"a","role":"admin","threads":[7]}`,
		},
		"organization role": {
			organizationRoleDetails{Login: "a", PreviousRole: "member", Role: "admin"},
			`{"login":"a","previous_role":"member","role":"admin"}`,
		},
		"user organization":   {userOrganizationDetails{Login: "a", OrganizationID: 7}, `{"login":"a","organization_id":7}`},
		"user create":         {userCreateDetails{Login: "a", Via: "invitation"}, `{"login":"a","organization_id":0,"via":"invitation"}`},
		"invitation accept":   {invitationAcceptDetails{OrganizationID: 7, Role: "member"}, `{"organization_id":7,"role":"member"}`},
		"availability member": {availabilityMemberDetails{AgentID: 7, TeamID: 8}, `{"agent_id":7,"team_id":8}`},
		"availability grant": {
			availabilityGrantDetails{Agent: "a@m", Direction: "out", Team: "Ops"},
			`{"agent":"a@m","direction":"out","expires_at":null,"liaison":"","team":"Ops"}`,
		},
		"availability update": {
			availabilityUpdateDetails{Direction: "out", ExpiresAt: &text},
			`{"direction":"out","expires_at":"a"}`,
		},
		"availability update with liaison": {
			availabilityUpdateDetails{Direction: "out", Liaison: "a"},
			`{"direction":"out","expires_at":null,"liaison":"a"}`,
		},
		"availability expire": {
			availabilityExpireDetails{AgentID: 7, ExpiresAt: "t", TeamID: 8},
			`{"agent_id":7,"expires_at":"t","team_id":8}`,
		},
		"launches elsewhere": {launchesElsewhereDetails{}, `{"launches_elsewhere":false}`},
		"billing override": {
			billingOverrideDetails{DetectedTier: "free", EffectiveTier: "paid", Label: "l", Override: &text, Provider: "p"},
			`{"detected_tier":"free","effective_tier":"paid","label":"l","override":"a","previous":null,"provider":"p"}`,
		},
		"compaction": {
			compactionResult{ContextAfter: 1, ContextBefore: 2, Observed: "metrics"},
			`{"context_after":1,"context_before":2,"observed":"metrics"}`,
		},
		"silent launch": {
			silentLaunchPatch{SilentReported: true, SilentReportedAt: "t"},
			`{"silent_reported":true,"silent_reported_at":"t"}`,
		},
		"name taken": {
			nameTakenDetails{AgentType: "a", Repo: "r", Since: "t"},
			`{"agent_type":"a","repo":"r","since":"t"}`,
		},
	} {
		got, err := json.Marshal(c.value)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s, %v; want %s", name, got, err, c.want)
		}
	}
}

func TestDecodeSpawnContext(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		raw  string
		want spawnContext
	}{
		"original wins": {`{"original_role":" dev ","original_brief":"b","role":"other"}`, spawnContext{role: "dev", brief: "b"}},
		"predecessor":   {`{"handoff_id":12,"role":"dev"}`, spawnContext{handoffID: 12}},
		"first spawn":   {`{"role":"dev","brief":" do it "}`, spawnContext{role: "dev", brief: "do it"}},
		"wrong types":   {`{"handoff_id":"12","role":3,"brief":"b"}`, spawnContext{brief: "b"}},
		"null":          {`null`, spawnContext{}},
	} {
		got, err := decodeSpawnContext([]byte(c.raw))
		if err != nil || got != c.want {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, c.want)
		}
	}
	if _, err := decodeSpawnContext([]byte(`[1]`)); err == nil {
		t.Error("an array must be refused")
	}
}
