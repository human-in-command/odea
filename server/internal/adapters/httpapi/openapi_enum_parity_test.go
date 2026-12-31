package httpapi

import (
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"

	"odea/server/internal/domain"
	"odea/server/internal/webcontract"
	"odea/shared/apiv3"
)

// openAPIEnumsOf walks a YAML document and collects, for every property named key that
// declares an enum, the set of its string values (a `null` entry is ignored: it only marks
// the property nullable).
func openAPIEnumsOf(node *yaml.Node, key string, out *[]map[string]bool) {
	switch node.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, child := range node.Content {
			openAPIEnumsOf(child, key, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			k, v := node.Content[i], node.Content[i+1]
			if k.Value == key && v.Kind == yaml.MappingNode {
				collectEnum(v, out)
			}
			openAPIEnumsOf(v, key, out)
		}
	}
}

func collectEnum(prop *yaml.Node, out *[]map[string]bool) {
	for j := 0; j+1 < len(prop.Content); j += 2 {
		if prop.Content[j].Value != "enum" || prop.Content[j+1].Kind != yaml.SequenceNode {
			continue
		}
		values := map[string]bool{}
		for _, item := range prop.Content[j+1].Content {
			if item.Tag == "!!str" {
				values[item.Value] = true
			}
		}
		*out = append(*out, values)
	}
}

func valuesOf[T ~string](all []T) map[string]bool {
	out := make(map[string]bool, len(all))
	for _, v := range all {
		out[string(v)] = true
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sharedCount(a, b map[string]bool) int {
	n := 0
	for v := range a {
		if b[v] {
			n++
		}
	}
	return n
}

func fitsAny(got map[string]bool, lists []map[string]bool) bool {
	for _, l := range lists {
		if isSubset(got, l) {
			return true
		}
	}
	return false
}

func isSubset(sub, of map[string]bool) bool {
	for v := range sub {
		if !of[v] {
			return false
		}
	}
	return true
}

// Every state list in OpenAPI now has a named type in domain.

// enumParity binds one OpenAPI property name to the closed lists that may fill it.
// exact: every enum of the property carries exactly one of the lists. Otherwise the
// property name is shared by several lists (`state`), and each enum must fit inside
// at least one of them.
type enumParity struct {
	property string
	exact    bool
	lists    []map[string]bool
	minEnums int
	// closedUniverse: every enum of the property must fit inside one of the lists.
	closedUniverse bool
}

// TestOpenAPIEnumParity locks the OpenAPI contract to the closed lists of
// internal/domain: no enum of a named property carries a value outside the lists,
// and an exact property carries all of them. A gap between the code and the YAML
// is reported by this test, not fixed by it.
func TestOpenAPIEnumParity(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatalf("read openapi.v3.yaml: %v", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse openapi.v3.yaml: %v", err)
	}
	// The screens' counters can also say they could not be read.
	screenMeasures := valuesOf([]domain.UIMeasureState{domain.UIMeasureMeasured, domain.UIMeasureNotReported, domain.UIMeasureUnreadable})
	cases := []enumParity{
		{property: "billing_tier", exact: true, minEnums: 3, lists: []map[string]bool{valuesOf(domain.AllBillingTiers())}},
		{property: "closed_reason", exact: true, minEnums: 3, lists: []map[string]bool{valuesOf(domain.AllThreadClosedReasons())}},
		{property: "wake_mode", exact: true, minEnums: 3, lists: []map[string]bool{valuesOf(apiv3.AllWakeModes())}},
		{property: "requester_kind", exact: true, minEnums: 3, lists: []map[string]bool{valuesOf(apiv3.AllRequesterKinds())}},
		{property: "thread_state", exact: true, minEnums: 1, lists: []map[string]bool{valuesOf(domain.AllThreadStates())}},
		{property: "trigger", minEnums: 1, lists: []map[string]bool{valuesOf(domain.AllHandoffTriggers())}},
		{property: "access", minEnums: 1, lists: []map[string]bool{
			valuesOf(domain.AllThreadAccesses()),
			valuesOf(apiv3.AllWelcomeAccesses()),
		}},
		{property: "anchor_state", exact: true, minEnums: 2, lists: []map[string]bool{valuesOf(domain.AllRemarkAnchorStates())}},
		// `operation` also names the card operations of a message; only the block
		// lists (versions, and the edit/archive subset of proposals) are bound here.
		{property: "operation", minEnums: 2, lists: []map[string]bool{valuesOf(domain.AllBlockVersionOperations())}},
		{property: "access_mode", exact: true, minEnums: 2, lists: []map[string]bool{
			valuesOf(apiv3.AllDeckAccessModes()), valuesOf(domain.AllAccessModes()),
		}},
		{property: "credential_custody", exact: true, minEnums: 1, lists: []map[string]bool{valuesOf(domain.AllCredentialCustodies())}},
		{property: "credential_state", exact: true, minEnums: 1, lists: []map[string]bool{valuesOf(domain.AllCredentialStates())}},
		{property: "effective_access_mode", exact: true, minEnums: 1, lists: []map[string]bool{valuesOf(apiv3.AllDeckAccessModes())}},
		{property: "failure", exact: true, minEnums: 1, lists: []map[string]bool{valuesOf(apiv3.AllCredentialEntrustmentFailures())}},
		{property: "event", exact: true, minEnums: 3, lists: []map[string]bool{
			valuesOf(domain.AllMessageEvents()),
			valuesOf(domain.AllGuestThreadEvents()),
		}},
		{property: "kind", minEnums: 2, lists: []map[string]bool{
			valuesOf(domain.AllAccountKinds()),
			valuesOf(domain.AllAuthFactorKinds()),
			valuesOf(domain.AllRepositoryAlertKinds()),
			valuesOf(apiv3.AllEnrollmentKinds()),
			valuesOf(domain.AllMachineKinds()),
			valuesOf(domain.AllChoiceKinds()),
			valuesOf(apiv3.AllScopeKinds()),
			valuesOf(apiv3.AllLaunchConsentKinds()),
		}},
		{property: "level", minEnums: 6, closedUniverse: true, lists: []map[string]bool{
			valuesOf(apiv3.AllQuotaLevels()),
			valuesOf(domain.AllCapabilityLevels()),
			valuesOf(domain.AllCognitiveLevels()),
			valuesOf(append(domain.AllCognitiveLevels(), "")),
			valuesOf(domain.AllEffortLevels()),
		}},
		{property: "window", exact: true, minEnums: 1, lists: []map[string]bool{valuesOf(domain.AllUsageWindowNames())}},
		{property: "cache_write_measure", exact: true, minEnums: 5, lists: []map[string]bool{valuesOf(apiv3.AllMeasureStates()), screenMeasures}},
		{property: "requests_measure", exact: true, minEnums: 6, lists: []map[string]bool{valuesOf(apiv3.AllMeasureStates()), screenMeasures}},
		{property: "source", minEnums: 3, closedUniverse: true, lists: []map[string]bool{
			valuesOf(apiv3.AllCapabilitiesSources()), valuesOf(apiv3.AllWakeupSources()),
			valuesOf(domain.AllLevelSlotSources()),
		}},
		{property: "reliability", exact: true, minEnums: 3, lists: []map[string]bool{valuesOf(apiv3.AllQuotaReliabilities())}},
		{property: "mode", minEnums: 1, lists: []map[string]bool{
			valuesOf(domain.AllSessionEndModes()),
			valuesOf(domain.AllTerminateModes()),
			{"odea_only": true, "launch": true, "none": true, "outside_launch": true, "process": true},
		}},
		{property: "code", minEnums: 4, lists: []map[string]bool{
			valuesOf(apiv3.AllConnectorAckCodes()),
			valuesOf(apiv3.AllDeliveryAckCodes()),
			valuesOf(apiv3.AllWaitRejectedCodes()),
			valuesOf(apiv3.AllDeckWarningCodes()),
		}},
		{property: "turn", exact: true, minEnums: 1, lists: []map[string]bool{valuesOf(apiv3.AllDeckTurns())}},
		{property: "state", minEnums: 10, closedUniverse: true, lists: []map[string]bool{
			valuesOf(domain.AllThreadStates()), valuesOf(apiv3.AllActionStates()),
			valuesOf(apiv3.AllSessionTerminationRequestStates()),
			valuesOf(domain.AllHandoffStates()), valuesOf(domain.AllSessionStates()),
			valuesOf(apiv3.AllPermissionRequestStates()), valuesOf(apiv3.AllEnrollRepoStates()),
			valuesOf(domain.AllForYouItemStates()), valuesOf(domain.AllToolAccountStates()),
			valuesOf(domain.AllCapabilityAnswerStates()), valuesOf(domain.AllConnectorHealthStates()),
			valuesOf(domain.AllEnrollmentStates()), valuesOf(domain.AllGatewayStates()),
			valuesOf(domain.AllHandoffReturnStates()), valuesOf(domain.AllStarterStates()),
			valuesOf(domain.AllTeamRequestStates()), valuesOf(domain.AllAnnouncementStates()),
			valuesOf(domain.AllToolAccountModes()), valuesOf(domain.AllPulseStates()),
			valuesOf(apiv3.AllWelcomeRequestStates()),
			valuesOf(apiv3.AllScopesStates()),
			valuesOf(domain.AllHumanReadStates()),
			valuesOf(domain.AllAvailabilityActivityStates()),
			valuesOf(domain.AllOrgAccountStates()),
			valuesOf(domain.AllAccessLinkStates()),
			valuesOf(domain.AllActivityStates()),
			valuesOf(domain.AllAccountCreditStates()),
			valuesOf(domain.AllUpdateCheckStates()),
			valuesOf(domain.AllAllowanceStates()),
			valuesOf(domain.AllDeckStates()),
			valuesOf(apiv3.AllDeckReaderStates()),
			valuesOf(domain.AllGatewayPresenceStates()),
			valuesOf(domain.AllGatewayProposalWireStates()),
			valuesOf(domain.AllGuideAgentStates()),
			valuesOf(domain.AllGuideStepStates()),
			valuesOf(domain.AllHumanPresenceStates()),
			valuesOf(domain.AllInvitePendingStates()),
			valuesOf(domain.AllLaunchFailureStates()),
			valuesOf(domain.AllMessageSecretStates()),
			valuesOf(domain.AllPendingInviteStates()),
			valuesOf(apiv3.AllPresenceStates()),
			valuesOf(domain.AllThreadSheetStates()),
			valuesOf(domain.AllMachineLoadStates()),
			valuesOf(apiv3.AllLaunchConsentStates()),
			valuesOf(apiv3.AllLaunchConsentRequestStates()),
			valuesOf(domain.AllContentEncryptionProgressStates()),
			valuesOf(apiv3.AllAccessStates()),
			valuesOf(domain.AllSessionEndCardStates()),
			valuesOf(apiv3.AllProjectCommandStates()),
			valuesOf(apiv3.AllCredentialEntrustmentStates()),
			valuesOf(domain.AllKeyConsumptionStates()),
		}},
	}
	for _, c := range cases {
		var enums []map[string]bool
		openAPIEnumsOf(&doc, c.property, &enums)
		if len(enums) < c.minEnums {
			t.Fatalf("%s: expected at least %d enums in openapi.v3.yaml, got %d", c.property, c.minEnums, len(enums))
		}
		for i, got := range enums {
			if c.exact {
				if !slices.ContainsFunc(c.lists, func(want map[string]bool) bool { return isSubset(got, want) && isSubset(want, got) }) {
					t.Errorf("%s enum #%d = %v, want exactly one of %v", c.property, i, sortedKeys(got), c.lists)
				}
				continue
			}
			// A shared property name (`state`) also carries lists owned by other
			// objects: an enum belongs to the list holding most of its values, and
			// must then fit entirely inside it.
			best, bestShared := c.lists[0], -1
			for _, list := range c.lists {
				if n := sharedCount(got, list); n > bestShared {
					best, bestShared = list, n
				}
			}
			if c.closedUniverse && !fitsAny(got, c.lists) {
				t.Errorf("%s enum #%d = %v fits none of the known lists: type it in domain or list it as untyped", c.property, i, sortedKeys(got))
				continue
			}
			if bestShared >= 2 && bestShared*2 > len(got) && !isSubset(got, best) {
				t.Errorf("%s enum #%d = %v mostly matches %v but carries values outside it", c.property, i, sortedKeys(got), sortedKeys(best))
			}
		}
	}
}

// TestOpenAPIResponseEnumFields walks every single-type JSON response struct in
// httpapi and fails when a field whose OpenAPI schema declares a string enum is
// still typed as plain string. Batch 1 files have ceiling 0; batch 2 files have
// a descending ceiling that reaches 0 once batch 2 lands.
func TestOpenAPIResponseEnumFields(t *testing.T) {
	t.Parallel()
	pkg, err := webcontract.Load(".")
	if err != nil {
		t.Fatalf("load httpapi: %v", err)
	}
	raw, err := os.ReadFile("../../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatalf("read openapi.v3.yaml: %v", err)
	}
	spec, err := webcontract.ReadSpec(raw)
	if err != nil {
		t.Fatalf("parse openapi.v3.yaml: %v", err)
	}
	fields, err := webcontract.PlainEnumFields(pkg, "/api/v3", spec)
	if err != nil {
		t.Fatalf("walk plain enum fields: %v", err)
	}
	// Batch 2 descending ceilings (0 for every file not listed here).
	ceiling := map[string]int{
		"for_you_threads.go":                      0,
		"handlers_content_gateways_dto.go":        0,
		"handlers_content_guests_dto.go":          0,
		"handlers_content_proposals_dto.go":       0,
		"handlers_health_dto.go":                  0,
		"handlers_installation_enrollment.go":     0,
		"handlers_machines_dto.go":                0,
		"handlers_messaging_dto.go":               0,
		"handlers_messaging_reactions_wakeups.go": 0,
		"handlers_orchestration_dto.go":           0,
		"handlers_orchestration_launch.go":        0,
		"handlers_orchestration_permissions.go":   0,
		"handlers_orchestration_quotas.go":        0,
		"handlers_orchestration_runtime.go":       0,
		"handlers_pulse_dto.go":                   0,
		"handlers_sessions.go":                    0,
		"handlers_ui_actions_types.go":            0,
		"handlers_ui_availabilities_read.go":      0,
		"handlers_ui_boot.go":                     0,
		"handlers_ui_documents_dto.go":            0,
		"handlers_ui_erase.go":                    0,
		"handlers_ui_launch.go":                   0,
		"handlers_ui_presets_types.go":            0,
		"handlers_ui_questions.go":                0,
		"handlers_ui_quotas_types.go":             0,
		"handlers_ui_sessions_list_types.go":      0,
		"handlers_ui_thread_settings.go":          0,
		"levels_panel.go":                         0,
		"thread_detail_dto.go":                    0,
		"thread_messages_dto.go":                  0,
		"welcome_sheet_data.go":                   0,
	}
	byFile := map[string][]webcontract.PlainEnumField{}
	for _, f := range fields {
		byFile[f.File] = append(byFile[f.File], f)
	}
	for file, list := range byFile {
		max := ceiling[file]
		if len(list) > max {
			t.Errorf("%s: %d plain string field(s) with an OpenAPI enum (ceiling %d): %v", file, len(list), max, list)
		}
	}
	for file, max := range ceiling {
		if got := len(byFile[file]); got < max {
			t.Errorf("%s: plain string enum count dropped to %d (ceiling %d); lower the ceiling", file, got, max)
		}
	}
}

// TestResponseClosedListFields walks the response structs of ALL routes under
// /api/v3 (including routes with several response types) and fails on any
// closed-list field name (`state`, `kind`, `status`, `level`, `access_mode`,
// `billing_tier`, ...) still typed as plain string without a written
// `// exception: <reason>` comment.
func TestResponseClosedListFields(t *testing.T) {
	t.Parallel()
	pkg, err := webcontract.Load(".")
	if err != nil {
		t.Fatalf("load httpapi: %v", err)
	}
	fields, err := webcontract.ClosedListStringFields(pkg, "/api/v3")
	if err != nil {
		t.Fatalf("walk closed-list string fields: %v", err)
	}
	for _, f := range fields {
		t.Errorf("unexplained plain string closed-list field: %s", f)
	}
}

func TestNamedEnumsPresentInOpenAPI(t *testing.T) {
	t.Parallel()
	pkg, err := webcontract.Load(".")
	if err != nil {
		t.Fatalf("load httpapi: %v", err)
	}
	raw, err := os.ReadFile("../../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatalf("read openapi.v3.yaml: %v", err)
	}
	spec, err := webcontract.ReadSpec(raw)
	if err != nil {
		t.Fatalf("parse openapi.v3.yaml: %v", err)
	}
	missing, err := webcontract.NamedEnumFieldsMissingSpec(pkg, "/api/v3", spec)
	if err != nil {
		t.Fatalf("walk named enum fields: %v", err)
	}
	for _, m := range missing {
		t.Errorf("missing enum in openapi.v3.yaml: %s", m)
	}
}

func TestOpenAPIWakeupBodyMaxLength(t *testing.T) {
	raw, err := os.ReadFile("../../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatalf("read openapi.v3.yaml: %v", err)
	}
	re := regexp.MustCompile(`(?m)^\s{4}SetBody:\n[\s\S]*?^\s{8}body:\n\s{10}type: string\n\s{10}maxLength: (\d+)`)
	m := re.FindSubmatch(raw)
	if m == nil {
		t.Fatal("SetBody.body.maxLength not found in openapi.v3.yaml")
	}
	got, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatalf("parse SetBody.body.maxLength: %v", err)
	}
	if got != apiv3.WakeupBodyMaxLen {
		t.Fatalf("SetBody.body.maxLength = %d, want %d (apiv3.WakeupBodyMaxLen)", got, apiv3.WakeupBodyMaxLen)
	}
}

// MeasureState is a closed list of the public contract (ADR 0002): only the
// screens' routes may serve the state they add to it.
func TestPublicRoutesKeepTheClosedMeasureStates(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatalf("read openapi.v3.yaml: %v", err)
	}
	var doc struct {
		Paths      map[string]yaml.Node `yaml:"paths"`
		Components struct {
			Schemas map[string]yaml.Node `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse openapi.v3.yaml: %v", err)
	}
	var queue []yaml.Node
	for path, node := range doc.Paths {
		if !strings.Contains(path, "/ui/") && !strings.Contains(path, "/connector/") {
			queue = append(queue, node)
		}
	}
	ref := regexp.MustCompile(`#/components/schemas/([A-Za-z0-9_.]+)`)
	seen := map[string]bool{}
	checked := 0
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		for _, property := range []string{"cache_write_measure", "requests_measure", "calls_measure", "calls_measure_24h", "calls_measure_7d"} {
			var enums []map[string]bool
			openAPIEnumsOf(&node, property, &enums)
			for _, got := range enums {
				checked++
				if !isSubset(got, valuesOf(apiv3.AllMeasureStates())) {
					t.Errorf("a public route carries %s = %v", property, sortedKeys(got))
				}
			}
		}
		text, err := yaml.Marshal(&node)
		if err != nil {
			t.Fatalf("marshal schema: %v", err)
		}
		for _, m := range ref.FindAllStringSubmatch(string(text), -1) {
			if next, ok := doc.Components.Schemas[m[1]]; ok && !seen[m[1]] {
				seen[m[1]] = true
				queue = append(queue, next)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no measure found on the public routes: the walk is broken")
	}
}
