// Applying the choices: folder, configuration, hooks, service.
package installation

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/connector/internal/update"
)

func (in *installation) apply(d *Detection, dc Decisions, av *Progress) {
	code := in.applySteps(d, dc, av)
	av.Finish(code)
}

// applySteps: the steps in order; a failed step that the next ones depend on
// ends the application.
func (in *installation) applySteps(d *Detection, dc Decisions, av *Progress) int {
	for _, l := range Summarize(d, dc) {
		av.Report("choice: " + l)
	}
	var fresh bool
	folder := func() (err error) {
		if fresh, err = in.setUpFolder(); err == nil {
			av.Row(in.c.Binary)
		}
		return err
	}
	if !runStep(av, "Folder ~/.odea", folder) {
		return Refusal
	}
	in.cleanUpPreviousInstall(d, dc, av)
	if !in.enrollmentStep(dc, av) {
		return Refusal
	}
	configuration := func() error { return in.configure(dc.Exclusions(d), in.retainedBinaries(d, dc), av) }
	if !runStep(av, "Configuration", configuration) {
		return Refusal
	}
	in.sendChoices(d, dc, av)
	if !in.wireTools(d, dc, av) {
		return Refusal
	}
	in.removeSkill(av)
	in.removeMinimalSkill(av)
	if !runStep(av, "Machine service", func() error { return in.setUpService(av, fresh) }) {
		return Refusal
	}
	in.verify(dc.RetainedTools(d), av)
	in.reportInstructions(dc.RetainedTools(d), func(r string) bool { return retainedRoot(d, dc, r) }, av)
	in.report(av)
	return OK
}

// runStep: one step of the progress, succeeded or failed by what it returns.
func runStep(av *Progress, name string, step func() error) bool {
	av.Start(name)
	if err := step(); err != nil {
		av.Fail(err)
		return false
	}
	av.Succeed()
	return true
}

// cleanUpPreviousInstall: the old installation, only what the user ticked —
// before enrollment (an old token of this name is revoked first).
func (in *installation) cleanUpPreviousInstall(d *Detection, dc Decisions, av *Progress) {
	if !dc.CleanupRequested(d) {
		return
	}
	av.Start("Previous installation")
	for _, l := range CleanLegacyInstall(in.legacy, d.legacy, dc.CheckedLegacy(d)) {
		av.Row(l)
	}
	av.Succeed()
}

// enrollmentStep: a machine already enrolled keeps its token; another one is
// enrolled.
func (in *installation) enrollmentStep(dc Decisions, av *Progress) bool {
	av.Start("Enrollment")
	if in.token == "" {
		return in.enroll(dc.MachineName, av)
	}
	av.Skip("already enrolled: " + in.name)
	if machine.Exists(in.c.ExistingToken()) {
		return true
	}
	if err := WriteToken(in.c.Token, in.token, false); err != nil {
		av.Fail(err)
		return false
	}
	return true
}

// enroll: the token obtained from Odea and written, the name and the
// publication key kept.
func (in *installation) enroll(machineName string, av *Progress) bool {
	tok, name, pubKey, err := in.requestToken(machineName, av)
	if err == nil {
		err = WriteToken(in.c.Token, tok, true)
	}
	if err != nil {
		av.Fail(err)
		return false
	}
	in.token, in.name = ReadToken(in.c.Token), name
	if pubKey != "" {
		in.publicationKey = pubKey
	}
	av.Row(fmt.Sprintf("machine %s enrolled; token in %s (0600), never displayed", name, in.c.Token))
	av.Succeed()
	return true
}

// requestToken: by the installation code when there is one, else by the short
// code confirmed in Odea. Returns the token, the machine name and the
// publication key.
func (in *installation) requestToken(machineName string, av *Progress) (string, string, string, error) {
	if in.o.Code == "" {
		return EnrollShortCode(in.url, machineName, in.account(), av.Row)
	}
	tok, name, pubKey, err := ExchangeCode(in.url, in.o.Code, machineName)
	return tok, name, pubKey, explainCodeRefusal(err, machineName, in.startAgain())
}

// explainCodeRefusal: the refusals of an installation code that the person can
// act on, in words; any other error as is. Pure.
func explainCodeRefusal(err error, machineName, startAgain string) error {
	if r := (enrollmentRefusal{}); errors.As(err, &r) {
		switch r.ErrorName {
		case "machine_exists":
			return errors.New(NameTaken(machineName))
		case "code_expired":
			return errors.New("the installation code has expired: " + startAgain)
		}
	}
	return err
}

// sendChoices: the choices sent to Odea; a failure does not stop the
// installation.
func (in *installation) sendChoices(d *Detection, dc Decisions, av *Progress) {
	av.Start("Choices sent to Odea")
	body := ChoicesBody(d, dc)
	cl := api.New(in.url, in.token)
	if _, err := cl.Raw("PUT", "/api/v3/connector/choices", body, ""); err != nil {
		av.Fail(fmt.Errorf("PUT /api/v3/connector/choices: %v (choices can still be made in the Machines view)", err))
		return
	}
	av.Row(choicesSummary(body))
	av.Succeed()
}

// choicesSummary: what was sent, in one line. Pure.
func choicesSummary(body map[string]map[string]string) string {
	enabledTools, excludedTools := 0, 0
	for _, st := range body["tools"] {
		if st == "excluded" {
			excludedTools++
		} else {
			enabledTools++
		}
	}
	toolsSummary := fmt.Sprintf("%d tool(s)", enabledTools)
	if excludedTools > 0 {
		toolsSummary = fmt.Sprintf("%d tool(s) enabled (%d excluded)", enabledTools, excludedTools)
	}
	return fmt.Sprintf("%s, %d root(s), %d account(s)", toolsSummary, len(body["roots"]), len(body["tool_accounts"]))
}

// wireTools: the hooks, the cursor-agent permission and the PATH link.
func (in *installation) wireTools(d *Detection, dc Decisions, av *Progress) bool {
	hooks := func() error { return in.installHooks(dc.RetainedTools(d), av) }
	// Shell(odea) in cli-config.json, if cursor-agent is selected.
	// Unreadable or malformed file: we warn and continue.
	permission := func() error {
		line, fatal := permissionFollowUp(in.setCLIPermission(dc.RetainedTools(d)))
		if fatal == nil {
			av.Row(line)
		}
		return fatal
	}
	link := func() error {
		l, err := SetLink(in.o.Computer, in.c.Binary)
		if err == nil {
			av.Row(l)
		}
		return err
	}
	return runStep(av, "Tool hooks", hooks) &&
		runStep(av, "cursor-agent permission", permission) &&
		runStep(av, "PATH link", link)
}

// retainedRoot: is the root ticked?
func retainedRoot(d *Detection, dc Decisions, root string) bool {
	for _, e := range d.Items {
		if e.Kind == KindRoot && e.Key == root {
			return dc.IsChecked(e.ID)
		}
	}
	return false
}

// retainedBinaries: the detected path of the selected tools.
func (in *installation) retainedBinaries(d *Detection, dc Decisions) map[string]string {
	out := map[string]string{}
	for name := range dc.RetainedTools(d) {
		if p := d.binaries[name]; p != "" {
			out[name] = p
		}
	}
	return out
}

// VerificationWait: the time left to the service to read Odea's choices
// before judging its capabilities.
var VerificationWait = 20 * time.Second

// choicesNotYetRead: the service has not applied yet the choices just sent
// back. "à confirmer", or still "exclu" for a selected tool (ticking
// cursor-ide again made the check fail before this application). Another
// reason (binary not found…) is already the judgement, we do not repeat it.
func choicesNotYetRead(lines []string) bool {
	s := strings.Join(lines, "\n")
	return strings.Contains(s, connector.DecisionSentence(connector.ToConfirm)) ||
		strings.Contains(s, connector.DecisionSentence(connector.IsExcluded))
}

// verify: can each selected tool spawn and terminate a session, seen from
// the SERVICE (its PATH, its choices)? Yes or no, with the reason and the
// action. As long as the service has not read again the choices just sent
// back, we wait (to be confirmed, or still excluded).
func (in *installation) verify(retained map[string]bool, av *Progress) {
	if len(retained) == 0 {
		return
	}
	av.Start("Verification: spawn and terminate")
	end := time.Now().Add(VerificationWait)
	var ok bool
	var lines []string
	for {
		view, err := toolSignal(in.o.Computer, in.c.Socket)
		if err != nil {
			av.Skip("service does not report its tools (" + err.Error() + "): run odea status later")
			return
		}
		ok, lines = connector.VerifyCapabilities(view, retained)
		if ok || time.Now().After(end) || !choicesNotYetRead(lines) {
			break
		}
		time.Sleep(time.Second)
	}
	for _, l := range lines {
		av.Row(l)
		av.Report("verification: " + l)
	}
	if ok {
		av.Succeed()
		return
	}
	av.Fail(errors.New("an expected capability is missing (above): the machine is installed, but not everything it needs works yet"))
}

type localCommandRequest struct {
	V       int    `json:"v"`
	Command string `json:"command"`
}

type localSignalCommandRequest struct {
	V       int    `json:"v"`
	Command string `json:"command"`
	Signal  any    `json:"signal"`
}

func sendLocalCommand(m contract.Machine, socket, command string, withSignal bool, timeout time.Duration) (*local.Response, error) {
	g, err := grammar.Embedded()
	if err != nil {
		return nil, err
	}
	var req any = localCommandRequest{V: g.Protocol, Command: command}
	if withSignal {
		req = localSignalCommandRequest{V: g.Protocol, Command: command, Signal: nil}
	}
	return local.SendCompat(m, socket, req, local.Limits{MaxReply: g.Limits.MaxReply, Timeout: timeout})
}

// toolSignal: the service's view of the tools (signal `outils`).
func toolSignal(m contract.Machine, socket string) ([]connector.ToolView, error) {
	rep, err := sendLocalCommand(m, socket, connector.ToolSignal, true, 10*time.Second)
	if err != nil {
		return nil, err
	}
	toolsRaw, ok := rep.Field("tools")
	if !ok {
		return nil, fmt.Errorf("connector version does not support the tools signal")
	}
	return connector.ToolsFromResponse(toolsRaw), nil
}

// setUpFolder: ~/.odea (0700) and its subfolders; the binary in place if
// it runs from elsewhere.
func (in *installation) setUpFolder() (bool, error) {
	for _, d := range []string{in.c.Folder, in.c.Bin, in.c.State, in.c.Run, filepath.Dir(in.c.Journal), in.c.Backups} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return false, err
		}
	}
	if err := os.Chmod(in.c.Folder, 0o700); err != nil {
		return false, err
	}
	if err := machine.ProtectDir(in.c.Folder); err != nil { // Windows: user-only ACL
		return false, fmt.Errorf("%s: cannot set user-only ACL (%v)", in.c.Folder, err)
	}
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	target, _ := filepath.EvalSymlinks(in.c.Binary)
	if target == exe {
		return false, nil
	}
	if machine.IsRegularFile(in.c.Binary) {
		if sameContents(exe, in.c.Binary) {
			return false, nil
		}
		if err := update.Release(in.c.Previous); err != nil { // Windows: an old binary still running
			return false, err
		}
		if err := os.Rename(in.c.Binary, in.c.Previous); err != nil {
			return false, err
		}
	}
	if err := machine.Copy(exe, in.c.Binary); err != nil {
		return false, err
	}
	return true, os.Chmod(in.c.Binary, 0o755)
}

func sameContents(a, b string) bool {
	x, err1 := os.ReadFile(a)
	y, err2 := os.ReadFile(b)
	return err1 == nil && err2 == nil && string(x) == string(y)
}

// configure: config.json with the address and the exclusions (created if
// missing; a backup if it changes).
func (in *installation) configure(exclusions []string, binaries map[string]string, av *Progress) error {
	conf, err := readConf(in.c.Config)
	if err != nil {
		return fmt.Errorf("%s : %w", in.c.Config, err)
	}
	before, err := config.EncodeConfig(conf)
	if err != nil {
		return fmt.Errorf("%s : %w", in.c.Config, err)
	}
	if conf.URL != in.url {
		conf.URL = in.url
	}
	if in.publicationKey != "" && strings.TrimSpace(conf.PublicationKey) == "" {
		if _, err := update.ParsePublicKey(in.publicationKey); err == nil {
			conf.PublicationKey = strings.TrimSpace(in.publicationKey)
		}
	}
	AddExclusions(conf, exclusions)
	// The path of each selected tool, which the service's reduced PATH would
	// not necessarily find (nvm…).
	connector.SetBinaries(conf, binaries)
	after, err := config.EncodeConfig(conf)
	if err != nil {
		return fmt.Errorf("%s : %w", in.c.Config, err)
	}
	if bytes.Equal(after, before) && machine.IsRegularFile(in.c.Config) {
		av.Row("config.json: already up to date")
		return nil
	}
	if machine.IsRegularFile(in.c.Config) {
		if _, err := machine.Backup(in.c.Config, in.c.Backups); err != nil {
			return err
		}
	}
	if err := writeConf(in.c.Config, conf); err != nil {
		return err
	}
	av.Row("config.json : " + in.c.Config)
	for _, e := range exclusions {
		av.Row("excluded from discovery: " + e)
	}
	var names []string
	for o := range binaries {
		names = append(names, o)
	}
	sort.Strings(names)
	for _, o := range names {
		if b := connector.ConfiguredBinary(conf, o); b != "" {
			av.Row(fmt.Sprintf("tools.%s.binary : %s", o, b))
		}
	}
	return nil
}

// installHooks: the hooks of the selected tools (contrat.Hooks); those of the
// others removed. A tool without this capability simply has nothing to set.
func (in *installation) installHooks(retained map[string]bool, av *Progress) error {
	for _, o := range theTools(in.o.Computer) {
		h, ok := o.(contract.Hooks)
		if !ok {
			continue
		}
		var l string
		var err error
		if retained[o.Name()] {
			l, err = h.Install(in.c.Binary)
		} else {
			l, err = h.Remove()
		}
		if err != nil {
			return err
		}
		av.Row(l)
	}
	return nil
}

// setUpService: the unit (launchd, task), enabled, then the socket awaited.
func (in *installation) setUpService(av *Progress, restart bool) error {
	if err := update.ClearTrial(in.c.Update); err != nil {
		return err
	}
	l, err := LocalService(in.o.Computer).Install(in.c.Binary, in.c.Backups, restart)
	if err != nil {
		return err
	}
	av.Row(l)
	if WithoutActivation() {
		if Ping(in.o.Computer, in.c.Socket, time.Second) {
			av.Row("service is responding on " + in.c.Socket)
		}
		return nil
	}
	if !Ping(in.o.Computer, in.c.Socket, ServiceWait) {
		return fmt.Errorf("service did not respond on %s after %s (%s)", in.c.Socket, ServiceWait, in.o.Computer.LogHint())
	}
	av.Row("service is responding on " + in.c.Socket)
	return nil
}

// Ping: does the service answer "ping" on its socket, within the delay?
func Ping(m contract.Machine, socket string, timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for {
		rep, err := sendLocalCommand(m, socket, "ping", false, 2*time.Second)
		if err == nil && rep.Output() == "pong" {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(300 * time.Millisecond)
	}
}
