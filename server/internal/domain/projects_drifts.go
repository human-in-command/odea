package domain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

func normalizeMeasuredList(items []string, field string, lowercase bool) ([]string, *Refusal) {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for i, raw := range items {
		text := strings.TrimSpace(raw)
		if text == "" {
			continue
		}
		if lowercase {
			text = strings.ToLower(text)
		}
		if utf8.RuneCountInString(text) > MeasuredItemMax {
			return nil, InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("%s[%d] exceeds %d characters.", field, i, MeasuredItemMax),
				"Shorten the item and retry.",
				apiv3.FieldProblem{Name: fmt.Sprintf("%s[%d]", field, i), Problem: fmt.Sprintf("at most %d characters", MeasuredItemMax)},
			)
		}
		key := strings.ToLower(text)
		if _, dup := seen[key]; !dup {
			seen[key] = struct{}{}
			out = append(out, text)
		}
	}
	if len(out) > MeasuredItemsMax {
		return nil, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("%s accepts at most %d items.", field, MeasuredItemsMax),
			"Trim the list and retry.",
			apiv3.FieldProblem{Name: field, Problem: fmt.Sprintf("at most %d items", MeasuredItemsMax)},
		)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, nil
}

func NormalizeMeasuredPresence(in MeasuredPresence) (MeasuredPresence, *Refusal) {
	units, err := normalizeMeasuredList(in.SystemdUnits, "systemd_units", false)
	if err != nil {
		return MeasuredPresence{}, err
	}
	timers, err := normalizeMeasuredList(in.Timers, "timers", false)
	if err != nil {
		return MeasuredPresence{}, err
	}
	ns, err := normalizeMeasuredList(in.K3sNamespaces, "k3s_namespaces", false)
	if err != nil {
		return MeasuredPresence{}, err
	}
	ports, err := normalizeMeasuredList(in.Ports, "ports", false)
	if err != nil {
		return MeasuredPresence{}, err
	}
	domains, err := normalizeMeasuredList(in.Domains, "domains", true)
	if err != nil {
		return MeasuredPresence{}, err
	}
	return MeasuredPresence{
		SystemdUnits:  units,
		Timers:        timers,
		K3sNamespaces: ns,
		Ports:         ports,
		Domains:       domains,
	}, nil
}

func NormalizeDriftItem(in DriftInput, defaultDetectedAt time.Time) (RepositoryDrift, *Refusal) {
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if !validDriftKinds[kind] {
		return RepositoryDrift{}, InvalidInput(
			apiv3.CodeInvalidField,
			"Invalid drift kind.",
			"Set kind to systemd_unit, timer, k3s_namespace, port, domain, or other.",
			apiv3.FieldProblem{Name: "kind", Problem: "invalid drift kind"},
		)
	}
	subject := strings.Join(strings.Fields(in.Subject), " ")
	if subject == "" || utf8.RuneCountInString(subject) > DriftSubjectMax {
		return RepositoryDrift{}, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Drift subject must be 1 to %d characters.", DriftSubjectMax),
			"Provide a valid drift subject.",
			apiv3.FieldProblem{Name: "subject", Problem: fmt.Sprintf("1 to %d characters", DriftSubjectMax)},
		)
	}
	fp := strings.Join(strings.Fields(in.Fingerprint), " ")
	if fp == "" {
		fp = kind + ":" + strings.ToLower(subject)
	}
	fp = TruncateRunes(fp, DriftFingerprintMax)
	summary := strings.Join(strings.Fields(in.Summary), " ")
	if summary == "" {
		summary = fmt.Sprintf("%s %s", kind, subject)
	}
	summary = TruncateRunes(summary, DriftSummaryMax)
	detectedAt := defaultDetectedAt.UTC()
	if raw := strings.TrimSpace(in.DetectedAt); raw != "" {
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, raw)
			if err != nil {
				return RepositoryDrift{}, InvalidInput(
					apiv3.CodeInvalidField,
					"detected_at must be a valid RFC3339 timestamp.",
					"Provide a valid ISO-8601 timestamp or omit detected_at.",
					apiv3.FieldProblem{Name: "detected_at", Problem: "invalid timestamp"},
				)
			}
		}
		detectedAt = parsed.UTC()
	}
	details := in.Details
	if details == nil {
		details = map[string]json.RawMessage{}
	}
	return RepositoryDrift{
		Kind:        kind,
		Subject:     subject,
		Fingerprint: fp,
		Summary:     summary,
		Details:     details,
		DetectedAt:  detectedAt,
	}, nil
}

type EndOfSessionRepoView struct {
	ID             int64
	DisplayName    string
	Status         string
	CurrentVersion int
}

type EndOfSessionInput struct {
	IsLiaison               bool
	MergedOnMain            bool
	AlreadyAsked            bool
	AlreadyUpdatedInSession bool
	Repo                    *EndOfSessionRepoView
	MainBranch              string
	CommandAccess           bool
}

type EndOfSessionDecision struct {
	Ask            bool
	Reason         string
	RepositoryID   int64
	DisplayName    string
	CurrentVersion int
	Question       string
	Describe       string
	Edit           string
	Verify         string
}

func EndOfSessionDecide(in EndOfSessionInput) EndOfSessionDecision {
	switch {
	case in.AlreadyAsked:
		return EndOfSessionDecision{Reason: "already_asked"}
	case in.IsLiaison:
		return EndOfSessionDecision{Reason: "liaison"}
	case !in.MergedOnMain:
		return EndOfSessionDecision{Reason: "not_merged"}
	case in.Repo == nil:
		return EndOfSessionDecision{Reason: "no_repository"}
	}
	status := in.Repo.Status
	if status == "" {
		status = "active"
	}
	if status == "archived" {
		return EndOfSessionDecision{Reason: "archived"}
	}
	if in.AlreadyUpdatedInSession {
		return EndOfSessionDecision{Reason: "already_updated"}
	}
	name := strings.TrimSpace(in.Repo.DisplayName)
	branch := strings.TrimSpace(in.MainBranch)
	if branch == "" {
		branch = "main"
	}
	id := in.Repo.ID
	dec := EndOfSessionDecision{
		Ask:            true,
		RepositoryID:   id,
		DisplayName:    name,
		CurrentVersion: in.Repo.CurrentVersion,
	}
	if in.CommandAccess {
		dec.Describe = fmt.Sprintf(`odea projects describe %s --title "..." --mission "..."`, name)
		dec.Edit = fmt.Sprintf("odea projects edit %s ...", name)
		dec.Verify = fmt.Sprintf("odea projects verify %s", name)
	} else {
		dec.Describe = fmt.Sprintf("PUT /api/v3/projects/%d/sheet", id)
		dec.Edit = dec.Describe
		dec.Verify = fmt.Sprintf("POST /api/v3/projects/%d/verify", id)
	}
	switch {
	case in.Repo.CurrentVersion <= 0 && in.CommandAccess:
		dec.Question = fmt.Sprintf("Work was merged into `%s` in `%s`, which has no directory sheet yet. Describe what this project does with `%s`.", branch, name, dec.Describe)
	case in.Repo.CurrentVersion <= 0:
		dec.Question = fmt.Sprintf("Work was merged into `%s` in `%s`, which has no directory sheet yet. Write its sheet via %s.", branch, name, dec.Describe)
	case in.CommandAccess:
		dec.Question = fmt.Sprintf("Work was merged into `%s` in `%s`. Does your work change what this project does? Update its sheet (`odea projects edit %s ...`), confirm it (`odea projects verify %s`), or continue if nothing changed.", branch, name, name, name)
	default:
		dec.Question = fmt.Sprintf("Work was merged into `%s` in `%s`. Does your work change what this project does? Update %s or confirm with %s.", branch, name, dec.Edit, dec.Verify)
	}
	return dec
}

type RepositoryEndContext struct {
	IsLiaison bool
	Repo      *EndOfSessionRepoView
	Touched   bool
}

var validDriftKinds = map[string]bool{
	"systemd_unit":  true,
	"timer":         true,
	"k3s_namespace": true,
	"port":          true,
	"domain":        true,
	"other":         true,
}
