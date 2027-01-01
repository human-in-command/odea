package cursor

// Cursor waits for the postToolUse hook's answer before the tool's result reaches the model: the messages waiting for the conversation enter the turn there (`additional_context`). Without this hook they wait for the end of the turn.
// Only a turn the connector started speaks to it (turnKeyVar): a cursor-agent started inside that turn inherits the variable and takes nothing. Always exit code 0.

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/shim"
	"odea/connector/internal/tools/turnspine"
)

type agentHookOutput struct {
	AdditionalContext string `json:"additional_context,omitempty"`
}

const turnKeyVar = "ODEA_CURSOR_TURN"

const agentShimTimeout = 3 * time.Second

// confirmWait: beyond it, a batch the hook did not confirm goes back to the
// queue. Longer than the hook's two calls: rather a message twice than lost.
var confirmWait = 3 * agentShimTimeout

func (*Agent) Events() []string { return []string{"start", "after-tool"} }

func (a *Agent) Run(evt string, stdin []byte, environ []string, svc contract.ShimService, output, errs io.Writer) (code int) {
	said := false
	say := func(o agentHookOutput) error {
		said = true
		b, _ := json.Marshal(o)
		_, err := fmt.Fprintln(output, string(b))
		return err
	}
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintf(errs, "odea shim %s %s : %T : %v\n", AgentTool, evt, r, r)
			code = 0
		}
		if !said {
			_ = say(agentHookOutput{})
		}
	}()
	env := shim.EnvMap(environ)
	in, _ := parseHookInput(stdin)
	conv := conversationOf(in)
	if conv == "" || env["ODEA_OFF"] == "1" {
		return 0
	}
	if evt == "start" {
		// The turn's own sessionStart comes before any of its tools: noted first,
		// it wins over a cursor-agent the turn starts later (attachment.go).
		if job := strings.TrimSpace(env["ODEA_CURSOR_JOB"]); jobRe.MatchString(job) {
			if _, err := noteAttachment(a.attachments, job, conv); err != nil {
				svc.Log("cursor-agent: spawn " + job + ": conversation not recorded (" + err.Error() + ")")
			}
		}
		return 0
	}
	key := strings.TrimSpace(env[turnKeyVar])
	if evt != "after-tool" || !ConversationRe.MatchString(key) {
		return 0
	}
	sig := contract.Signal{Tool: AgentTool, Key: key, Source: conv}
	resp := svc.Send(contract.SignalCursorShim, sig, agentShimTimeout, false)
	if resp == nil {
		return 0
	}
	var reply struct {
		Messages string `json:"messages"`
		Hand     string `json:"hand"`
	}
	_ = resp.Decode(&reply)
	t := strings.TrimSpace(reply.Messages)
	if t == "" {
		return 0
	}
	// Read only once Cursor was given them: said here, then confirmed. Without
	// this confirmation the connector delivers them again.
	if say(agentHookOutput{AdditionalContext: wrapPostToolUseContext(t)}) == nil {
		sig.Name = reply.Hand
		svc.Send(contract.SignalCursorShim, sig, agentShimTimeout, false)
	}
	return 0
}

func (a *Agent) Signals(contract.RepositoryChecker, []contract.Tool) map[string]contract.SignalFunc {
	return map[string]contract.SignalFunc{contract.SignalCursorShim: a.shimSignal}
}

func (a *Agent) shimSignal(req contract.SignalRequest) (contract.SignalReply, error) {
	key := req.Signal.Key
	conv := req.Signal.Source
	if hand := req.Signal.Name; hand != "" {
		if h, ok := a.Queues.ByKey(key).(turnspine.InTurnHandoff); ok {
			h.ConfirmInTurn(hand)
		}
		return contract.SignalReply{Code: grammar.OK}, nil
	}
	text, hand := a.betweenTools(key, conv)
	return contract.SignalReply{Code: grammar.OK, Messages: text, WithMessages: true, Hand: hand, WithHand: true}, nil
}

// Once a tool has finished, the messages that started the turn have been read: acknowledged now.
func (a *Agent) betweenTools(key, conv string) (text, hand string) {
	if !ConversationRe.MatchString(conv) {
		return "", ""
	}
	a.Mu.Lock()
	c := a.Convs[key]
	if c == nil || c.Terminated {
		a.Mu.Unlock()
		return "", ""
	}
	a.Mu.Unlock()
	// Not known yet: nothing is attached here, a cursor-agent started by the turn
	// may call first.
	if conv != a.conversationOf(c) {
		return "", ""
	}
	a.Mu.Lock()
	// turnBusy: a hook later than its turn must take nothing, nobody would read it.
	if !a.turnBusy(c) {
		a.Mu.Unlock()
		return "", ""
	}
	var carried []string
	if ev := c.SpinePersisted(); ev != nil {
		carried, ev.Messages = ev.Messages, nil
	}
	a.Mu.Unlock()
	turnspine.Acknowledge(&a.Core, key, carried)
	if q, ok := a.Queues.ByKey(key).(*turnspine.Queue[*conversation]); ok {
		q.ResumeAcks()
	}
	return a.takeInTurn(key, c)
}

func (a *Agent) takeInTurn(key string, c *conversation) (text, hand string) {
	h, ok := a.Queues.ByKey(key).(turnspine.InTurnHandoff)
	if !ok {
		return "", ""
	}
	batch, hand := h.TakeInTurn(confirmWait)
	if len(batch) == 0 {
		return "", ""
	}
	a.Mu.Lock()
	name := c.SpineCode()
	if name == "" {
		name = fmt.Sprint(c.SpineSID())
	}
	a.Mu.Unlock()
	parts := []string{batchHeader(name)}
	for _, e := range batch {
		parts = append(parts, e.Text)
	}
	return strings.Join(parts, "\n\n"), hand
}

var (
	_ contract.Shim         = (*Agent)(nil)
	_ contract.ExtraSignals = (*Agent)(nil)
)
