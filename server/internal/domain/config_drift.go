package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/modellookup"
)

// Ordered longest first so '-xhigh' is matched before '-high'.
var effortSuffixes = []string{"-xhigh", "-medium", "-high", "-low", "-max"}

type LaunchConfigDrift struct {
	Severity        string
	ModelDrift      bool
	EffortDrift     bool
	RequestedModel  string
	AppliedModel    string
	RequestedEffort string
	AppliedEffort   string
	Message         string
}

// Zero false positives: it returns nil when there is no drift or the tool does not report enough to conclude one.
func DetectLaunchConfigDrift(tool, reqModel, reqEffort, appModel, appEffort string) *LaunchConfigDrift {
	reqRawModel := strings.TrimSpace(reqModel)
	appRawModel := strings.TrimSpace(appModel)

	reqBase, reqSuffixEffort := splitDriftModelAndEffort(reqRawModel)
	appBase, appSuffixEffort := splitDriftModelAndEffort(appRawModel)

	modelDrift := false
	if isConcreteDriftModel(reqBase) && appBase != "" && reqBase != appBase {
		modelDrift = true
	}

	effReq := normalizeDriftEffort(reqEffort)
	if effReq == "" {
		effReq = reqSuffixEffort
	}
	effApp := normalizeDriftEffort(appEffort)
	if effApp == "" {
		effApp = appSuffixEffort
	}

	effortDrift := false
	severity := IncidentSeverityWarning
	switch {
	case effApp == "":
	case effReq != "":
		if effReq != effApp {
			effortDrift = true
			if effApp == "max" {
				severity = IncidentSeverityCritical
			}
		}
	case effApp == "max":
		if !isMaxTierDriftModel(tool, reqRawModel, appRawModel) {
			effortDrift = true
		}
	}

	if !modelDrift && !effortDrift {
		return nil
	}

	return &LaunchConfigDrift{
		Severity:        severity,
		ModelDrift:      modelDrift,
		EffortDrift:     effortDrift,
		RequestedModel:  reqRawModel,
		AppliedModel:    appRawModel,
		RequestedEffort: effReq,
		AppliedEffort:   effApp,
		Message:         formatLaunchConfigDriftMessage(modelDrift, effortDrift, reqRawModel, appRawModel, effReq, effApp),
	}
}

func splitDriftModelAndEffort(rawModel string) (base string, effort string) {
	if rawModel == "" {
		return "", ""
	}
	canon := CanonicalModelID(rawModel)
	if canon == "" {
		return "", ""
	}
	if strings.HasSuffix(canon, "]") {
		if idx := strings.LastIndexByte(canon, '['); idx > 0 {
			canon = strings.TrimSpace(canon[:idx])
		}
	}
	canon = modellookup.StripDateSuffix(canon)
	for _, suf := range effortSuffixes {
		if trimmed, ok := strings.CutSuffix(canon, suf); ok && trimmed != "" {
			canon = trimmed
			effort = strings.TrimPrefix(suf, "-")
			break
		}
	}
	canon = strings.ReplaceAll(canon, ".", "-")
	return canon, effort
}

func isConcreteDriftModel(canonicalBase string) bool {
	switch canonicalBase {
	case "", "default", "auto", "free":
		return false
	default:
		return true
	}
}

func normalizeDriftEffort(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func isMaxTierDriftModel(tool, reqModel, appModel string) bool {
	if reqModel != "" {
		return GuardModelRank(tool, reqModel, "", MaxRank, nil, nil) >= MaxRank
	}
	if appModel != "" {
		return GuardModelRank(tool, appModel, "", MaxRank, nil, nil) >= MaxRank
	}
	return false
}

func formatLaunchConfigDriftMessage(modelDrift, effortDrift bool, reqModel, appModel, reqEffort, appEffort string) string {
	var parts []string
	if modelDrift {
		parts = append(parts, fmt.Sprintf("model requested %q, applied %q", reqModel, appModel))
	}
	if effortDrift {
		if reqEffort != "" {
			parts = append(parts, fmt.Sprintf("effort requested %q, applied %q", reqEffort, appEffort))
		} else {
			parts = append(parts, fmt.Sprintf("effort unspecified, applied %q", appEffort))
		}
	}
	return "launch config drift: " + strings.Join(parts, "; ")
}

// A launch drift is looked for only when the report brings the session's first model or first reasoning effort.
func AppliedLaunchSettings(prevModel, prevReasoning, model, reasoning string) (appliedModel, appliedReasoning string, ok bool) {
	appliedModel, appliedReasoning = strings.TrimSpace(model), strings.TrimSpace(reasoning)
	ok = (prevModel == "" && appliedModel != "") || (prevReasoning == "" && appliedReasoning != "")
	if appliedModel == "" {
		appliedModel = prevModel
	}
	if appliedReasoning == "" {
		appliedReasoning = prevReasoning
	}
	return appliedModel, appliedReasoning, ok && (appliedModel != "" || appliedReasoning != "")
}

// The one drift that is none: an explicit max-tier launch with no requested effort is expected to run at max effort.
// This holds also when an owner override placed the model at max.
func (d LaunchConfigDrift) ExpectedAtMax(level string, rank int) bool {
	return d.EffortDrift && !d.ModelDrift && d.RequestedEffort == "" && d.AppliedEffort == "max" &&
		(strings.EqualFold(strings.TrimSpace(level), "max") || rank >= MaxRank)
}

func BuildConfigDriftIncident(sess SessionDetail, drift LaunchConfigDrift, tool string, details []byte, now time.Time) ConnectorIncident {
	sessionCode := strings.TrimSpace(sess.Code)
	if sessionCode == "" {
		sessionCode = fmt.Sprintf("%d", sess.ID)
	}
	var ownerID *int64
	if sess.OwnerUserID > 0 {
		uid := sess.OwnerUserID
		ownerID = &uid
	}
	return ConnectorIncident{
		Kind:        IncidentKindConfigDrift,
		Severity:    drift.Severity,
		Machine:     strings.TrimSpace(sess.MachineName),
		OwnerUserID: ownerID,
		Agent:       strings.TrimSpace(sess.AgentName),
		SessionID:   &sess.ID,
		SessionCode: sessionCode,
		Tool:        tool,
		Message:     drift.Message,
		Details:     details,
		OccurredAt:  now,
	}
}
