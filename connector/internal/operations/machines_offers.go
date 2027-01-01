// `odea spawn` without --machine: what each machine offers, nothing launched.
package operations

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/shared/apiv3"
)

// launchOffers asks what each machine offers to the launch the arguments
// describe. It exits as a usage error: a script must not take it for a launch.
func (g *Operations) launchOffers(a A, body *launchRequestBody, brief bool) (Output, error) {
	model := ""
	if body.Model != nil {
		model = *body.Model
	}
	tool := body.Tool
	if strings.EqualFold(tool, "auto") {
		tool = ""
	}
	params := make([]Param, 0, 11)
	if !a.Bool("new_thread") && a.Has("thread") {
		params = append(params, Param{"thread_id", a.String("thread")})
	}
	for _, field := range []struct{ key, val string }{
		{"project", body.Repository},
		{"folder", body.Folder},
		{"tool", tool},
		{"model", model},
		{"level", body.Level},
		{"effort", body.Reasoning},
		{"isolation", body.Isolation},
		{"prompt_cache_ttl", body.PromptCacheTTL},
		{"because", body.Because},
	} {
		if field.val != "" {
			params = append(params, Param{field.key, field.val})
		}
	}
	if body.ApprovedBy != 0 {
		params = append(params, Param{"approved_by", strconv.FormatInt(body.ApprovedBy, 10)})
	}
	resp, raw, err := answeredRuntime[apiv3.LaunchOffersResponse](g, "GET", "/api/v3/sessions/spawn/offers"+Q(params...), nil)
	if err != nil {
		// A server without the route answers a 404 that is not an Odea refusal.
		var refusal *api.Refusal
		if errors.As(err, &refusal) && refusal.Code == http.StatusNotFound && refusal.Envelope == nil {
			return Output{}, usage("nothing launched: --machine is missing, and this server does not list what each machine offers",
				"name one with --machine <machine> (the list: odea machines)")
		}
		return Output{}, err
	}
	return Output{Text: offersText(&resp, spawnAgain(a, brief), time.Now()), Raw: raw, Code: grammar.USAGE}, nil
}

func offersText(resp *apiv3.LaunchOffersResponse, command string, now time.Time) string {
	lines := []string{"nothing launched: no --machine given. What each machine offers to this launch:"}
	for _, o := range resp.Offers {
		lines = append(lines, offerLine(o, now))
	}
	if len(resp.Offers) == 0 {
		lines = append(lines, "no machine you can launch on")
	}
	if resp.OwnMachineOnly {
		lines = append(lines, "Your session launches on its own machine only.")
	}
	if len(resp.Offers) > 0 {
		lines = append(lines, "Choose one and run:", "  "+command)
	}
	return attached(lines)
}

func offerLine(o apiv3.LaunchOffer, now time.Time) string {
	verdict := "ready"
	if len(o.Missing) > 0 {
		missing := make([]string, 0, len(o.Missing))
		for _, m := range o.Missing {
			missing = append(missing, missingText(m))
		}
		verdict = "cannot take it: " + strings.Join(missing, "; ")
	}
	tools := strings.Join(o.Tools, ", ")
	if tools == "" {
		tools = "none"
	}
	work := "sessions at work unknown"
	if o.SessionsAtWork != nil {
		work = fmt.Sprintf("%d session(s) at work", *o.SessionsAtWork)
	}
	project := "project " + strings.ReplaceAll(string(o.Project), "_", " ")
	return strings.Join([]string{o.Machine + " — " + verdict, offerLoad(o.Load, now), work, "tools: " + tools, project}, " · ")
}

// offerLoad: processors, their use over the last minutes and free memory. A
// figure that is not known is said unknown, never shown as zero.
func offerLoad(load *apiv3.MachineLoad, now time.Time) string {
	if load == nil {
		return "load unknown"
	}
	if load.State != apiv3.MachineLoadFresh || load.Last == nil {
		at, err := time.Parse(time.RFC3339, load.Minute)
		if err != nil {
			return "load unknown"
		}
		return fmt.Sprintf("load unknown (last measured %d min ago)", int(max(now.Sub(at), 0)/time.Minute))
	}
	last := load.Last
	cpu := "cpu unknown"
	if last.CPUPercent != nil {
		cpu = fmt.Sprintf("cpu %.0f %%", *last.CPUPercent)
		if load.Mean10m != nil && load.Mean10m.CPUPercent != nil {
			cpu += fmt.Sprintf(" (10 min %.0f %%)", *load.Mean10m.CPUPercent)
		}
	}
	count := "processor count unknown"
	if last.CPUCount != nil {
		count = fmt.Sprintf("%d cpus", *last.CPUCount)
	}
	free := "free memory unknown"
	if last.MemoryUsedBytes != nil && last.MemoryTotalBytes != nil {
		free = fmt.Sprintf("%.1f GiB free", float64(*last.MemoryTotalBytes-*last.MemoryUsedBytes)/gibibyte)
	}
	return cpu + " · " + count + " · " + free
}

var missingPhrases = map[apiv3.LaunchMissingReason]string{
	apiv3.LaunchMissingOffline:              "not connected",
	apiv3.LaunchMissingNoAgent:              "no coding tool installed",
	apiv3.LaunchMissingNoAcceptedTool:       "no tool accepted by the owner",
	apiv3.LaunchMissingToolNotOffered:       "the tool asked is not offered",
	apiv3.LaunchMissingModelNotOffered:      "the model asked is not offered",
	apiv3.LaunchMissingProjectAbsent:        "project absent",
	apiv3.LaunchMissingProjectNotApproved:   "project not approved",
	apiv3.LaunchMissingProjectToolsExcluded: "no tool the project's data rules accept",
	apiv3.LaunchMissingIsolationUnsupported: "no worktree isolation for that tool",
	apiv3.LaunchMissingToolConsentRequired:  "a tool waits for the owner's consent",
}

// missingText shows a code this version does not know as it is.
func missingText(m apiv3.LaunchMissing) string {
	if phrase, ok := missingPhrases[m.Code]; ok {
		return phrase
	}
	if m.Why == "" {
		return string(m.Code)
	}
	return string(m.Code) + " (" + m.Why + ")"
}

// spawnAgain is the same command with --machine to fill in. A brief given on
// standard input is not kept: the line says to give it again.
func spawnAgain(a A, brief bool) string {
	parts := []string{"odea spawn"}
	if a.Bool("thread") {
		parts = append(parts, a.String("thread"))
	}
	add := func(flag string, value string) { parts = append(parts, flag, shellWord(value)) }
	if a.Bool("new_thread") {
		add("--new-thread", a.String("new_thread"))
	}
	if a.Bool("goal") {
		add("--goal", a.String("goal"))
	}
	parts = append(parts, "--machine <machine>")
	if a.Bool("repo") {
		add("--project", a.String("repo"))
	}
	if a.Bool("folder") {
		add("--folder", a.String("folder"))
	}
	add("--role", a.String("role"))
	for _, o := range []struct{ name, flag string }{
		{"level", "--level"}, {"tool", "--tool"}, {"effort", "--effort"}, {"isolation", "--isolation"},
		{"cache_ttl", "--cache-ttl"}, {"account", "--account"}, {"because", "--because"}, {"approved_by", "--approved-by"},
	} {
		if a.Bool(o.name) {
			add(o.flag, a.String(o.name))
		}
	}
	// `--model ""` asks for the tool's default: it is kept.
	if a.Has("model") {
		add("--model", a.String("model"))
	}
	for _, o := range []struct{ name, flag string }{
		{"confirm", "--confirm"}, {"confirm_exhausted", "--confirm-exhausted"}, {"confirm_running", "--confirm-running"},
		{"confirm_untested_version", "--confirm-untested-version"},
		{"readonly", "--readonly"},
	} {
		if a.Bool(o.name) {
			parts = append(parts, o.flag)
		}
	}
	if docs, err := parseDocIDList(a.List("doc")); err == nil {
		for _, id := range docs {
			add("--doc", fmt.Sprint(id))
		}
	}
	if a.Bool("output_schema") {
		add("--output-schema", a.String("output_schema"))
	}
	switch {
	case a.Bool("file"):
		add("--file", a.String("file"))
	case brief:
		return strings.Join(parts, " ") + "\n(your brief was not kept: give it again)"
	}
	return strings.Join(parts, " ")
}

// shellWord quotes a value so the line can be copied into a POSIX shell or
// PowerShell. One case is POSIX only: a value holding a single quote together
// with a double quote, a dollar or a backtick, which PowerShell does not escape
// with a backslash.
func shellWord(s string) string {
	safe := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:", r)
	}
	switch {
	case s != "" && strings.IndexFunc(s, func(r rune) bool { return !safe(r) }) < 0:
		return s
	case !strings.Contains(s, "'"):
		return "'" + s + "'"
	}
	return `"` + strings.NewReplacer(`"`, `\"`, "$", `\$`, "`", "\\`").Replace(s) + `"`
}
