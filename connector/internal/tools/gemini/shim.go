package gemini

// `odea cale gemini <event>`: the hook shim of agy to the connector. `apres-invocation` (`PostInvocation`) injects the queued
// messages with `force_continue`; a subagent never consumes the parent's queue. `avant-outil` (`PreToolUse`, `run_command`) refuses an
// `odea` write from a subagent. Always a valid JSON object on stdout, exit code 0.

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/shim"
)

const ShimSignal = contract.SignalGeminiShim

const shimTimeout = 3 * time.Second

func (*Agent) Events() []string {
	return []string{"pre-tool", "before-invocation", "after-invocation", "avant-outil", "avant-invocation", "apres-invocation"}
}

type geminiShimInput struct {
	ConversationID string `json:"conversationId"`
	InvocationNum  int    `json:"invocationNum"`
	ToolCall       *struct {
		Name string `json:"name"`
		Args struct {
			CommandLine string `json:"CommandLine"`
			Command     string `json:"command"`
		} `json:"args"`
	} `json:"toolCall"`
}

type geminiBeforeToolResponse struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

type geminiInjectStep struct {
	UserMessage string `json:"userMessage"`
}

type geminiAfterInvocationResponse struct {
	InjectSteps         []geminiInjectStep `json:"injectSteps"`
	TerminationBehavior string             `json:"terminationBehavior,omitempty"`
}

func (a *Agent) Run(evt string, stdin []byte, environ []string, svc contract.ShimService, output, errs io.Writer) (code int) {
	env := shim.EnvMap(environ)
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintf(errs, "odea shim gemini %s : %T : %v\n", evt, r, r)
			if evt == "pre-tool" || evt == contract.GeminiBeforeTool {
				shim.Say(output, defaultDecisionBeforeTool(env))
			} else {
				shim.Say(output, "{}")
			}
			code = 0
		}
	}()
	var input geminiShimInput
	_ = json.Unmarshal(stdin, &input)
	switch evt {
	case "pre-tool", "avant-outil":
		return shimBeforeTool(input, env, svc, output)
	case "before-invocation", "avant-invocation":
		return shimBeforeInvocation(input, env, svc, output)
	case "after-invocation", "apres-invocation":
		return shimAfterInvocation(input, env, svc, output)
	}
	shim.Say(output, "{}")
	return 0
}

func geminiToolCommand(input geminiShimInput) string {
	if input.ToolCall == nil {
		return ""
	}
	if name := strings.TrimSpace(input.ToolCall.Name); name != "" && name != "run_command" {
		return ""
	}
	if input.ToolCall.Args.CommandLine != "" {
		return input.ToolCall.Args.CommandLine
	}
	return input.ToolCall.Args.Command
}

// Fails open (no refusal) if the grammar is unreadable.
func firstAgoraWrite(cmd string) string {
	if cmd == "" || !strings.Contains(cmd, "odea") {
		return ""
	}
	g, _ := grammar.Embedded()
	if g == nil {
		return ""
	}
	for _, argv := range shim.AgoraInvocations(cmd, 0) {
		if name := shim.AgoraSubcommand(argv); name != "" && g.Writing(name, argv) {
			return name
		}
	}
	return ""
}

// agy 1.5+ requires a non-empty `decision` on `PreToolUse` (`{}` is a refusal). Odea turns run with
// `--dangerously-skip-permissions` and answer `allow`; outside Odea, `ask` keeps the permission request and its "Always Allow" cache.
func defaultDecisionBeforeTool(env map[string]string) string {
	if strings.TrimSpace(env["ODEA_GEMINI_JOB"]) != "" && env["ODEA_OFF"] != "1" {
		return `{"decision":"allow"}`
	}
	return `{"decision":"ask"}`
}

func shimBeforeTool(input geminiShimInput, env map[string]string, svc contract.ShimService, output io.Writer) int {
	fallback := defaultDecisionBeforeTool(env)
	job := strings.TrimSpace(env["ODEA_GEMINI_JOB"])
	if job == "" || env["ODEA_OFF"] == "1" {
		shim.Say(output, fallback)
		return 0
	}
	name := firstAgoraWrite(geminiToolCommand(input))
	if name == "" {
		shim.Say(output, fallback)
		return 0
	}
	conv := strings.TrimSpace(input.ConversationID)
	if !ConversationRe.MatchString(conv) {
		shim.Say(output, fallback)
		return 0
	}
	resp := svc.Send(ShimSignal, contract.Signal{Tool: Tool, Key: job, Name: contract.GeminiBeforeTool, Source: conv}, shimTimeout, false)
	var beforeReply struct {
		Subagent bool `json:"subagent"`
	}
	if resp != nil && resp.Decode(&beforeReply) == nil && beforeReply.Subagent {
		reason := strings.Replace(shim.SubagentReason, "%s", name, 1)
		b, _ := json.Marshal(geminiBeforeToolResponse{Decision: "deny", Reason: reason})
		shim.Say(output, string(b))
		return 0
	}
	shim.Say(output, fallback)
	return 0
}

func shimBeforeInvocation(input geminiShimInput, env map[string]string, svc contract.ShimService, output io.Writer) int {
	if input.InvocationNum <= 0 {
		shim.Say(output, "{}")
		return 0
	}
	return shimInjectMessages(input, env, svc, contract.GeminiBeforeInvocation, output, false)
}

func shimAfterInvocation(input geminiShimInput, env map[string]string, svc contract.ShimService, output io.Writer) int {
	return shimInjectMessages(input, env, svc, contract.GeminiAfterInvocation, output, true)
}

func shimInjectMessages(input geminiShimInput, env map[string]string, svc contract.ShimService, signalName string, output io.Writer, forceContinue bool) int {
	job := strings.TrimSpace(env["ODEA_GEMINI_JOB"])
	if job == "" || env["ODEA_OFF"] == "1" {
		shim.Say(output, "{}")
		return 0
	}
	conv := strings.TrimSpace(input.ConversationID)
	if !ConversationRe.MatchString(conv) {
		shim.Say(output, "{}")
		return 0
	}
	resp := svc.Send(ShimSignal, contract.Signal{Tool: Tool, Key: job, Name: signalName, Source: conv}, shimTimeout, false)
	if resp == nil {
		shim.Say(output, "{}")
		return 0
	}
	var afterReply struct {
		Messages string `json:"messages"`
	}
	_ = resp.Decode(&afterReply)
	msg := strings.TrimSpace(afterReply.Messages)
	if msg == "" {
		shim.Say(output, "{}")
		return 0
	}
	out := geminiAfterInvocationResponse{
		InjectSteps: []geminiInjectStep{{UserMessage: msg}},
	}
	if forceContinue {
		out.TerminationBehavior = "force_continue"
	}
	b, _ := json.Marshal(out)
	shim.Say(output, string(b))
	return 0
}

func (a *Agent) Signals(_ contract.RepositoryChecker, _ []contract.Tool) map[string]contract.SignalFunc {
	return map[string]contract.SignalFunc{
		ShimSignal: a.shimSignal,
	}
}

func (a *Agent) beginPostInvocation(c *conversation) {
	if c == nil {
		return
	}
	a.mu.Lock()
	c.postInvocation++
	a.mu.Unlock()
}

func (a *Agent) endPostInvocation(c *conversation) {
	if c == nil {
		return
	}
	a.mu.Lock()
	if c.postInvocation > 0 {
		c.postInvocation--
	}
	a.mu.Unlock()
}

func (a *Agent) shimSignal(req contract.SignalRequest) (contract.SignalReply, error) {
	key := strings.TrimSpace(req.Signal.Key)
	evt := strings.TrimSpace(req.Signal.Name)
	conv := strings.TrimSpace(req.Signal.Source)
	if key == "" || !ConversationRe.MatchString(conv) {
		return contract.SignalReply{Code: grammar.OK}, nil
	}
	a.mu.Lock()
	c := a.byJob[key]
	if c == nil {
		c = a.convs[key]
	}
	if c == nil || c.Terminated {
		a.mu.Unlock()
		return contract.SignalReply{Code: grammar.OK}, nil
	}
	currentOne := c.Conversation
	a.mu.Unlock()

	if currentOne == "" {
		a.attach(c, conv, "first turn hook")
		currentOne = conv
	}

	subagent := currentOne != "" && conv != currentOne
	if evt == contract.GeminiBeforeTool {
		return contract.SignalReply{Code: grammar.OK, Subagent: &subagent}, nil
	}
	if (evt != contract.GeminiAfterInvocation && evt != contract.GeminiBeforeInvocation) || subagent {
		return contract.SignalReply{Code: grammar.OK, Subagent: &subagent}, nil
	}

	a.beginPostInvocation(c)
	defer a.endPostInvocation(c)

	a.mu.Lock()
	hasACP := c.acp != nil
	turnStepBefore := c.turnStepBefore
	var turnIDs []string
	if len(c.acpMessages) > 0 {
		turnIDs = append([]string(nil), c.acpMessages...)
	}
	a.mu.Unlock()

	// #2549: if steering replaced the prompt before its first step reached
	// transcript.jsonl, do not ack the new prompt's messages or inject mid-turn.
	if hasACP && currentOne != "" && turnStepBefore >= 0 {
		ts := a.readTranscriptState(a.transcriptPath(currentOne))
		if ts.known && ts.lastStep <= turnStepBefore {
			return contract.SignalReply{Code: grammar.OK, Messages: "", WithMessages: true}, nil
		}
	}

	la, _ := a.deliveries.ByKey(c.Key).(*agentDelivery)
	if la == nil {
		return contract.SignalReply{Code: grammar.OK}, nil
	}
	// From the first PostInvocation of a resume turn, the initial prompt of the turn
	// has already entered and been processed by the model: it is acknowledged without
	// waiting for the end of the turn.
	if len(turnIDs) > 0 {
		la.markEntered(turnIDs)
	}
	msg := la.takeInTurn(c)
	return contract.SignalReply{Code: grammar.OK, Messages: msg, WithMessages: true}, nil
}

var (
	_ contract.Shim         = (*Agent)(nil)
	_ contract.ExtraSignals = (*Agent)(nil)
)
