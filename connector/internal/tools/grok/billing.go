package grok

// The plan period of the signed-in account, asked to `grok agent stdio` with
// the `_x.ai/billing` extension: no session, no turn, no usage. The process
// lives only for the two requests and is killed with its tree.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

// billingTimeout bounds the exchange once the process is started.
const billingTimeout = 30 * time.Second

const (
	rpcAuthRequired   = -32000 // Agent Client Protocol: authentication required
	rpcMethodNotFound = -32601
)

const (
	billingInitialize = `{"protocolVersion":1,"clientCapabilities":{"fs":{"readTextFile":false,` +
		`"writeTextFile":false},"terminal":false}}`
	billingNoTool = "grok not found on this machine"
)

// periodWindows: the quota window each period type of the answer stands for.
var periodWindows = map[string]string{
	"USAGE_PERIOD_TYPE_DAILY":   "day",
	"USAGE_PERIOD_TYPE_WEEKLY":  "week",
	"USAGE_PERIOD_TYPE_MONTHLY": "month",
}

// agentProcess is a running `grok agent stdio`; stop kills its tree.
type agentProcess struct {
	in   io.Writer
	out  io.Reader
	stop func()
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("JSON-RPC %d: %s", e.Code, e.Message) }

// rpcCall sends one request and returns the answer of the same id, skipping
// the notifications the agent sends on its own.
func rpcCall(out *bufio.Reader, in io.Writer, id int, method, params string) (json.RawMessage, error) {
	if _, err := fmt.Fprintf(in, `{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`+"\n",
		id, method, params); err != nil {
		return nil, err
	}
	for {
		line, err := out.ReadBytes('\n')
		var msg struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  *rpcError       `json:"error"`
		}
		if json.Unmarshal(line, &msg) == nil && msg.Method == "" && msg.ID != nil && *msg.ID == id {
			if msg.Error != nil {
				return nil, msg.Error
			}
			return msg.Result, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// exchange runs the two requests over the agent's streams.
func exchange(out io.Reader, in io.Writer) (json.RawMessage, error) {
	r := bufio.NewReader(out)
	if _, err := rpcCall(r, in, 1, "initialize", billingInitialize); err != nil {
		return nil, err
	}
	return rpcCall(r, in, 2, "_x.ai/billing", "{}")
}

// parseBilling (pure): the current period and the plan name of an answer.
// The answer of a free account carries no share used, so the share is unknown.
func parseBilling(result json.RawMessage) (*contract.Quotas, error) {
	var doc struct {
		Config struct {
			CurrentPeriod struct {
				Type  string `json:"type"`
				Start string `json:"start"`
				End   string `json:"end"`
			} `json:"currentPeriod"`
		} `json:"config"`
		Tier string `json:"subscription_tier"`
	}
	if err := json.Unmarshal(result, &doc); err != nil {
		return nil, readFailure("grok sent an unreadable plan answer")
	}
	p := doc.Config.CurrentPeriod
	window := periodWindows[p.Type]
	start, startErr := time.Parse(time.RFC3339, p.Start)
	end, endErr := time.Parse(time.RFC3339, p.End)
	if window == "" || startErr != nil || endErr != nil || !end.After(start) {
		return nil, readFailure("grok reported no current plan period")
	}
	return &contract.Quotas{
		Plan:        contract.Truncate(strings.TrimSpace(doc.Tier), 40),
		Reliability: contract.Observed,
		Windows: []contract.Window{{
			Window:       window,
			ShareUnknown: true,
			StartsAt:     start.UTC().Format(time.RFC3339),
			ResetAt:      end.UTC().Format(time.RFC3339),
		}},
	}, nil
}

func readFailure(reason string) *contract.Failure {
	return &contract.Failure{Reason: reason, Code: apiv3.QuotaReadReadFailed}
}

// billingFailure (pure): the reason of an exchange that gave no answer.
func billingFailure(err error) *contract.Failure {
	var e *rpcError
	switch {
	case !errors.As(err, &e):
		return readFailure("grok agent closed without answering")
	case e.Code == rpcAuthRequired:
		return &contract.Failure{Reason: "grok is signed out", Code: apiv3.QuotaReadAuthFailed}
	case e.Code == rpcMethodNotFound:
		return readFailure("this grok version does not report the plan period (too old)")
	}
	return readFailure(fmt.Sprintf("grok refused the plan request (code %d)", e.Code))
}

// askBilling runs the exchange against a started agent, never longer than
// timeout, and stops the agent on every exit.
func askBilling(p agentProcess, timeout time.Duration) (*contract.Quotas, error) {
	type answer struct {
		result json.RawMessage
		err    error
	}
	got := make(chan answer, 1)
	go func() {
		result, err := exchange(p.out, p.in)
		got <- answer{result, err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case a := <-got:
		p.stop()
		if a.err != nil {
			return nil, billingFailure(a.err)
		}
		return parseBilling(a.result)
	case <-timer.C:
		// Stopping the agent closes its streams, which ends the goroutine.
		p.stop()
		return nil, readFailure("grok did not answer the plan request in time")
	}
}

// PlanQuotasCondition: contract.PlanQuotas — why the plan cannot be asked now.
func (a *Agent) PlanQuotasCondition() string {
	if a.binary("") == "" {
		return billingNoTool
	}
	if err := a.CheckPrivacyConfig(); err != nil {
		return err.Error()
	}
	return ""
}

// PlanQuotasEnv: contract.PlanQuotas — the environment `grok` is asked in.
func (a *Agent) PlanQuotasEnv() []string { return a.turnEnv(a.confEnv(), "") }

// ReadPlanQuotas: contract.PlanQuotas — the current period of the plan.
func (a *Agent) ReadPlanQuotas() (*contract.Quotas, error) {
	if reason := a.PlanQuotasCondition(); reason != "" {
		return nil, readFailure(reason)
	}
	// An empty folder of its own: the agent must not see a project.
	folder, err := os.MkdirTemp("", "odea-grok-billing-")
	if err != nil {
		return nil, readFailure("no scratch folder for grok")
	}
	defer func() { _ = os.RemoveAll(folder) }()
	start := a.startAgent
	if start == nil {
		start = startAgent
	}
	p, err := start([]string{a.binary(""), "agent", "stdio"}, folder, a.PlanQuotasEnv())
	if err != nil {
		return nil, readFailure("grok agent did not start")
	}
	return askBilling(p, billingTimeout)
}

// startAgent starts the agent in its own process group.
func startAgent(argv []string, folder string, env []string) (agentProcess, error) {
	c := exec.Command(argv[0], argv[1:]...)
	c.Dir, c.Env = folder, env
	c.WaitDelay = turnspine.OutputsWait
	turnspine.Prepare(c)
	in, err := c.StdinPipe()
	if err != nil {
		return agentProcess{}, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return agentProcess{}, err
	}
	if err := c.Start(); err != nil {
		return agentProcess{}, err
	}
	return agentProcess{in: in, out: out, stop: func() {
		_ = in.Close()
		done := make(chan struct{})
		go func() {
			_ = c.Wait()
			close(done)
		}()
		_ = turnspine.StopTree(c, done)
		<-done
	}}, nil
}
