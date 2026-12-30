package turnspine

// The turn lifecycle and delivery of the shared base (base.go), running on
// the adapter's embedded Core; the tool's hooks are read from its fields.

import (
	"errors"
	"fmt"
	"os"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// DeclareLaunch: retains a fresh conversation for the spawn job, declares it
// to Odea, and records the session id / code on it.
func DeclareLaunch[C BaseConv](c *Core[C], job, root string, l contract.Launch, model, thinking string) (C, contract.Declared, error) {
	cv := c.NewConv(job, root, l, model, thinking)
	Retain(c, cv)
	d, err := c.Declare(contract.Signal{
		Tool: c.Tool, Key: job, Cwd: root, Repository: cv.SpineRepository(), Role: cv.SpineRole(),
		Source: "startup", Action: l.Action,
	})
	if err != nil {
		c.Mu.Lock()
		delete(c.Convs, job)
		delete(c.ByJob, job)
		c.Mu.Unlock()
		c.SpinePersist()
		var zero C
		return zero, d, err
	}
	c.Mu.Lock()
	cv.SetSpineSID(d.SessionID)
	cv.SetSpineCode(d.Code)
	c.Mu.Unlock()
	c.SpinePersist()
	c.SpineJournal("spawn %s declared (session %d); %s", job, d.SessionID, d.Wakeup)
	return cv, d, nil
}

// Identity: the Odea session identity a turn's process carries.
func Identity[C BaseConv](c *Core[C], cv C) [][2]string {
	sid := cv.SpineSID()
	out := [][2]string{{"ODEA_SESSION_ID", fmt.Sprint(sid)}}
	if code := cv.SpineCode(); code != "" {
		out = append(out, [2]string{"ODEA_SESSION_CODE", code})
	}
	if c != nil {
		c.Mu.Lock()
		readProof := c.SessionProof
		tool := c.Tool
		c.Mu.Unlock()
		if readProof != nil {
			if proof := readProof(tool, cv.SpineKey(), sid); proof != "" {
				out = append(out, [2]string{"ODEA_SESSION_PROOF", proof})
			}
		}
	}
	return out
}

// LaunchTurn: starts the first turn of a spawn; on start failure the
// conversation is ended, else the turn is memorized and followed in background.
func LaunchTurn[C BaseConv](c *Core[C], cv C, argv []string, folder string, env []string, promptFile string) (Turn, error) {
	startedAt := time.Now()
	t, scope, err := LaunchProcess(c, argv, folder, env, TurnUnitName(c.Tool, cv.SpineName()))
	if err != nil {
		if promptFile != "" {
			_ = os.Remove(promptFile)
		}
		c.Mu.Lock()
		cv.SetSpineTerminated(true)
		cv.SetSpineAwaitsFirst(false)
		c.Mu.Unlock()
		c.SpinePersist()
		return nil, contract.NewFailure("%s failed to start: %v", c.Tool, err)
	}
	Memorize(c, cv, t, scope, true, nil, "", promptFile, startedAt)
	c.SpineInBackground(func() { FollowFirstTurn(c, cv, t, argv, folder, env, promptFile, startedAt) })
	return t, nil
}

// FollowFirstTurn: follows the first turn to its end, then folds it in. When
// the adapter wired FirstRetry, a transient failure of the first turn (a cold
// endpoint warming up) is retried with the same command, within the delay the
// hook returns, before the failure is folded in.
func FollowFirstTurn[C BaseConv](c *Core[C], cv C, t Turn, argv []string, folder string, env []string, promptFile string, startedAt time.Time) {
	attempt := 0
	for {
		output, errTurn := t.Result()
		errs := t.Errors()
		c.Mu.Lock()
		if cv.SpineTurn() == t {
			cv.SetSpineTurn(nil)
		}
		finished := cv.SpineTerminated()
		c.Mu.Unlock()
		if finished {
			c.credentials.forget(cv.SpineKey())
			EraseTurn(c, cv, t)
			c.SpineJournal("spawn %s: ended during its first turn (%s)", cv.SpineName(), ExitCode(errTurn))
			break
		}
		if c.FirstRetry != nil {
			if d := c.FirstRetry(cv, output, errs, attempt, startedAt); d > 0 {
				EraseTurn(c, cv, t)
				attempt++
				c.SpineJournal("spawn %s: first turn failed transiently, retrying in %s (attempt %d)",
					cv.SpineName(), d, attempt)
				c.Sleep(d)
				c.Mu.Lock()
				terminated := cv.SpineTerminated()
				c.Mu.Unlock()
				if terminated {
					break
				}
				nt, scope, err := LaunchProcess(c, argv, folder, env, TurnUnitName(c.Tool, cv.SpineName()))
				if err != nil {
					c.SpineJournal("spawn %s: first-turn retry failed to start: %v", cv.SpineName(), err)
					c.TurnGaveUp(cv.SpineKey(), true, fmt.Sprintf("%s failed to restart: %v", c.Tool, err))
					break
				}
				Memorize(c, cv, nt, scope, true, nil, "", promptFile, startedAt)
				t = nt
				continue
			}
		}
		RenderFirstTurn(c, cv, output, errTurn, errs, startedAt)
		EraseTurn(c, cv, t) // after the fold: the persisted state carries what the fold read
		break
	}
	c.Mu.Lock()
	cv.SetSpineAwaitsFirst(false)
	cv.SignalFirstDone() // bookkeeping: under the lock
	c.Mu.Unlock()
	c.SpineAfterFirst(cv) // the hook alone, no lock held: it may touch files
	c.SpineRestartDelivery(cv.SpineKey())
	c.SpineAfterTurn(cv)
}

// foldFacts: reads the turn's facts (the tool's CollectFacts hook) and records
// the activity detail (last tool) on the conversation.
func foldFacts[C BaseConv](c *Core[C], cv C, output, errs string) (Facts, string) {
	output, errs, masked := maskTurn(c, cv, output, errs)
	f := c.CollectFacts(cv, output, errs)
	c.credentials.forget(cv.SpineKey())
	if !masked {
		f = withoutTurnText(f)
	}
	c.Mu.Lock()
	if f.LastTool != "" {
		cv.SetSpineLastTool(f.LastTool)
	}
	c.Mu.Unlock()
	return f, errs
}

// RenderFirstTurn: folds the first turn in (live or readopted). A failed
// first turn is resumable (TurnFailed) exactly when the tool's durable session
// exists (the Resumable hook), else given up.
func RenderFirstTurn[C BaseConv](c *Core[C], cv C, output string, errTurn error, errs string, startedAt time.Time) {
	code := ExitCode(errTurn)
	if errors.Is(errTurn, ErrProcessExited) {
		code = "readopted"
	}
	f, errs := foldFacts(c, cv, output, errs)
	done, cause := Classify(f, errTurn)
	if !done {
		ReportQuota(c, cv, f)
		err := causeError(cause, code, errs, f)
		if contract.ClassifyFailure(cause) == apiv3.TurnFailureModelGone {
			// the provider withdrew the model: no retry, the state on the
			// session says to relaunch with another model
			c.SpineJournal("spawn %s: first turn failed, model gone: %v",
				cv.SpineName(), contract.JournalCause(err.Error()))
			c.TurnGaveUp(cv.SpineKey(), true, err.Error())
		} else if verdict, fingerprint := judgeCredential(c, cv, f, cause); verdict.Refused {
			c.SpineJournal("spawn %s: first turn failed, API key refused: %v",
				cv.SpineName(), contract.JournalCause(err.Error()))
			c.ReportFailure(contract.TurnResult{
				Key: cv.SpineKey(), First: true, GaveUp: true, Cause: err.Error(),
				CredentialRefused: true, CredentialFingerprint: fingerprint,
			})
		} else if c.Resumable(cv) {
			c.SpineJournal("spawn %s: first turn failed, session resumable: %v",
				cv.SpineName(), contract.JournalCause(err.Error()))
			c.ReportFailure(contract.TurnResult{
				Key: cv.SpineKey(), First: true, Cause: err.Error(),
				PlanExhausted:         f.PlanExhausted,
				CredentialFingerprint: fingerprint,
			})
		} else {
			c.SpineJournal("spawn %s: first turn failed, no session to resume: %v",
				cv.SpineName(), contract.JournalCause(err.Error()))
			c.ReportFailure(contract.TurnResult{
				Key: cv.SpineKey(), First: true, GaveUp: true,
				Cause: err.Error(), PlanExhausted: f.PlanExhausted,
				CredentialFingerprint: fingerprint,
			})
		}
		return
	}
	c.SpineJournal("launch %s: first turn completed (%s, session %s, %s)",
		cv.SpineName(), code, f.Session, Reply(c, cv, f))
	reportSuccess(c, cv)
}

// RenderReadopted: folds a later turn readopted from disk in.
func RenderReadopted[C BaseConv](c *Core[C], cv C, ev *Persisted, output, errs string, startedAt time.Time) {
	defer c.SpineAfterTurn(cv) // every turn's end, also when the session was terminated during it
	f, errs := foldFacts(c, cv, output, errs)
	c.SpinePersist()
	done, cause := Classify(f, ErrProcessExited)
	if !done {
		ReportQuota(c, cv, f)
		err := causeError(cause, "readopted", errs, f)
		c.SpineJournal("conversation %s: readopted turn failed, %d message(s) to retry: %v",
			cv.SpineName(), len(ev.Messages), contract.JournalCause(err.Error()))
		if contract.ClassifyFailure(cause) == apiv3.TurnFailureModelGone {
			c.TurnGaveUp(cv.SpineKey(), false, err.Error())
		} else if verdict, fingerprint := judgeCredential(c, cv, f, cause); verdict.Refused || ReportsFailure(f) {
			c.ReportFailure(contract.TurnResult{
				Key: cv.SpineKey(), Cause: err.Error(), PlanExhausted: f.PlanExhausted,
				GaveUp: verdict.Refused, CredentialRefused: verdict.Refused, CredentialFingerprint: fingerprint,
			})
		}
		return
	}
	c.SpineJournal("conversation %s: readopted turn completed (%s)", cv.SpineName(), Reply(c, cv, f))
	reportSuccess(c, cv)
	Acknowledge(c, cv.SpineKey(), ev.Messages)
}

// Done: the turn process has finished.

// Done: whether a turn has finished.
func Done(t Turn) bool {
	select {
	case <-t.Finished():
		return true
	default:
		return false
	}
}

// Terminate: contract.Terminates — the shared body.
func Terminate[C BaseConv](c *Core[C], target contract.TerminateTarget) (string, error) {
	job := target.Job
	key := target.SessionKey
	c.Mu.Lock()
	cv, ok := c.ByJob[job]
	if !ok && key != "" {
		cv, ok = c.Convs[key]
	}
	if !ok {
		c.Mu.Unlock()
		if c.KeyRe.MatchString(key) {
			ended := c.NewConv(key, "", contract.Launch{}, "", "")
			ended.SetSpineTerminated(true)
			Retain(c, ended)
			return "conversation " + key + ": no turn in progress, will not resume", nil
		}
		return "", contract.NewRefusal("spawn %s unknown to this connector", job)
	}
	name := cv.SpineKey()
	if cv.SpineTerminated() {
		c.Mu.Unlock()
		return "conversation " + name + ": already ended, nothing to stop", nil
	}
	cv.SetSpineTerminated(true)
	t := cv.SpineTurn()
	ev := cv.SpinePersisted()
	c.Mu.Unlock()
	c.SpinePersist()
	done, err := endTurn(c, cv, t, ev)
	if err != nil {
		return "", contract.NewFailure("cannot stop turn for %s: %v", name, err)
	}
	return "conversation " + name + ": " + done + "; will not resume" + EndScopes(c, cv, target.StopLeftovers), nil
}

// endTurn: stops the turn of a conversation just ended, if it still runs, and
// says what was done.
func endTurn[C BaseConv](c *Core[C], cv C, t Turn, ev *Persisted) (string, error) {
	const stopped = "running turn stopped (process tree)"
	if t != nil && !Done(t) && t.Active() {
		if err := t.Stop(); err != nil {
			return "", err
		}
		EraseTurn(c, cv, t)
		return stopped, nil
	}
	if ev != nil && Alive(c.Machine, ev.PID, ev.Start) {
		if err := StopPid(ev.PID); err != nil {
			return "", err
		}
		ConcludeTurn(c, cv)
		return stopped, nil
	}
	ConcludeTurn(c, cv)
	return "turn already finished, no process to stop", nil
}

// OpenDelivery: contract.Delivers — opens the shared queue of a conversation.
func OpenDelivery[C BaseConv](c *Core[C], h QueueHooks[C], s *contract.LocalSession, sig contract.Signal) (contract.Delivery, error) {
	c.Mu.Lock()
	cv, ok := c.Convs[s.Key]
	c.Mu.Unlock()
	if !ok || cv.SpineTerminated() {
		return nil, contract.NewRefusal("%s conversation unknown or ended", c.Tool)
	}
	q := NewQueue[C](h, s.Key)
	if sig.WithSessionID {
		q.SetSID(sig.SessionID)
	} else if s.WithSessionID {
		q.SetSID(s.SessionID)
	}
	g := c.Queues.Keep(s.Key, q)
	if qq, ok := g.(*Queue[C]); ok {
		qq.ResumeAcks()
	}
	return g, nil
}

// PreTurn: the shared pre-flight of a batch turn — the conversation exists,
// is not terminated, has no turn in flight. ok=false: outcome is the answer.
func PreTurn[C BaseConv](c *Core[C], key string) (C, bool, int) {
	c.Mu.Lock()
	cv, ok := c.Convs[key]
	if !ok || cv.SpineTerminated() {
		c.Mu.Unlock()
		return cv, false, TurnAbandon
	}
	if TurnBusy(c, cv) {
		c.Mu.Unlock()
		return cv, false, TurnWaiting
	}
	c.Mu.Unlock()
	return cv, true, 0
}

// TurnRefused: journals and reports a pre-flight refusal. The batch stays queued
// with the backoff and the session keeps waiting.
func TurnRefused[C BaseConv](c *Core[C], key string, err error) int {
	c.SpineJournal("conversation %s : %v", key, err)
	c.TurnFailed(key, false, err.Error())
	return TurnFailed
}

// RunBatch: one batch as one turn — pre-flight, launch, busy re-check,
// memorized turn, fold. Returns the queue outcome plus the retry facts the
// turn itself read — they travel with the result, no memory is kept between
// conversations.
func RunBatch[C BaseConv](c *Core[C], key string, batch []Entry) BatchResult {
	prep, outcome, ok := c.PrepareTurn(key, batch)
	if !ok {
		return BatchResult{Outcome: outcome}
	}
	startedAt := time.Now()
	t, scope, err := LaunchProcess(c, prep.Argv, prep.Folder, prep.Env,
		TurnUnitName(c.Tool, prep.Conv.SpineName()))
	if err != nil {
		if prep.PromptFile != "" {
			_ = os.Remove(prep.PromptFile)
		}
		c.SpineJournal("conversation %s: turn failed to start (%v)", key, err)
		c.TurnFailed(key, false, err.Error())
		return BatchResult{Outcome: TurnFailed}
	}
	c.Mu.Lock()
	cv := prep.Conv
	if cv.SpineTurn() != nil || cv.SpineTerminated() {
		c.Mu.Unlock()
		_ = t.Stop()
		AbandonFiles(t, "")
		if prep.PromptFile != "" {
			_ = os.Remove(prep.PromptFile)
		}
		return BatchResult{Outcome: TurnWaiting}
	}
	c.Mu.Unlock()
	var ids []string
	for _, e := range batch {
		if e.ID != "" {
			ids = append(ids, e.ID)
		}
	}
	Memorize(c, cv, t, scope, false, ids, "", prep.PromptFile, startedAt)
	defer EraseTurn(c, cv, t)
	c.SpineJournal("conversation %s: turn started (session %s)", key, cv.SpineName())
	return ReportTurn(c, prep, t, batch, startedAt)
}

// ReportTurn: folds a finished batch turn in and reports the queue outcome
// with the retry facts the turn's output carried.
func ReportTurn[C BaseConv](c *Core[C], prep TurnPrep[C], t Turn, batch []Entry, startedAt time.Time) BatchResult {
	cv := prep.Conv
	defer c.SpineAfterTurn(cv) // every turn's end, also when the session was terminated during it
	var ids []string
	for _, e := range batch {
		if e.ID != "" {
			ids = append(ids, e.ID)
		}
	}
	stopWatch := StartEntryWatch(c, cv, t, cv.SpineKey(), ids)
	defer stopWatch()
	output, errTurn := t.Result()
	stopWatch()
	code := ExitCode(errTurn)
	c.Mu.Lock()
	if cv.SpineTurn() == t {
		cv.SetSpineTurn(nil)
	}
	finished := cv.SpineTerminated()
	c.Mu.Unlock()
	if finished {
		c.credentials.forget(cv.SpineKey())
		c.SpineJournal("conversation %s: turn finished (%s)", cv.SpineName(), code)
		return BatchResult{Outcome: TurnAbandon}
	}
	errs := t.Errors()
	f, errs := foldFacts(c, cv, output, errs)
	c.SpinePersist()
	done, cause := Classify(f, errTurn)
	if !done {
		ReportQuota(c, cv, f)
		err := causeError(cause, code, errs, f)
		c.SpineJournal("conversation %s: turn failed (%s), %d message(s) requeued: %v",
			cv.SpineName(), code, len(batch), contract.JournalCause(err.Error()))
		if contract.ClassifyFailure(cause) == apiv3.TurnFailureModelGone {
			// no retry: the batch is dropped by the queue (TurnGaveUp), the
			// failure is on the session state with what to do
			c.TurnGaveUp(cv.SpineKey(), false, err.Error())
			return BatchResult{Outcome: TurnGaveUp}
		}
		verdict, fingerprint := judgeCredential(c, cv, f, cause)
		if verdict.Refused || ReportsFailure(f) {
			c.ReportFailure(contract.TurnResult{
				Key: cv.SpineKey(), Cause: err.Error(), PlanExhausted: f.PlanExhausted,
				GaveUp: verdict.Refused, CredentialRefused: verdict.Refused, CredentialFingerprint: fingerprint,
			})
		}
		if verdict.Refused {
			return BatchResult{Outcome: TurnGaveUp}
		}
		return BatchResult{Outcome: TurnFailed, RetryAfter: f.RetryAfter, Transient: f.Transient}
	}
	c.SpineJournal("conversation %s: turn completed (%s, %s)", cv.SpineName(), code, Reply(c, cv, f))
	c.TurnSucceededWithCredential(cv.SpineKey(), usedFingerprint(c, cv))
	return BatchResult{Outcome: TurnEntered}
}

// DeliveriesSID: the session number the open queue holds for this key.
func DeliveriesSID[C BaseConv](c *Core[C], key string) int64 {
	if q, ok := c.Queues.ByKey(key).(*Queue[C]); ok {
		return q.SessionID()
	}
	return 0
}

// Pulse: the queue's liveness, the shared wording.
func Pulse[C BaseConv](c *Core[C], key string) (bool, string, bool) {
	c.Mu.Lock()
	cv, ok := c.Convs[key]
	finished := !ok || cv.SpineTerminated()
	inTurn := !finished && TurnBusy(c, cv)
	c.Mu.Unlock()
	if finished {
		return false, "conversation " + key + " ended by Odea", true
	}
	if inTurn {
		return true, "turn in progress", false
	}
	return true, "conversation resumed by connector on each message", false
}

// ReportQuota: reports a rate-limited turn to Odea at once. The adapter may
// declare its own window (QuotaReport); otherwise the shared one applies,
// with the provider of the model's facts, fallback the wired account.
func ReportQuota[C BaseConv](c *Core[C], cv C, f Facts) {
	var provider, window string
	var resumed time.Time
	var detail string
	var ok bool
	if c.QuotaReport != nil {
		provider, window, resumed, detail, ok = c.QuotaReport(cv, f)
	} else {
		window, resumed, ok = QuotaWindow(f.RateLimited, f.ErrMessage, time.Now())
		if !ok {
			return
		}
		provider = f.Provider
		if provider == "" {
			c.Mu.Lock()
			provider = c.AccountProvider
			c.Mu.Unlock()
		}
	}
	if !ok || provider == "" {
		return
	}
	c.Mu.Lock()
	cb := c.OnPlan
	scopedCb := c.OnScopedPlan
	c.Mu.Unlock()
	if cb == nil && scopedCb == nil {
		return
	}
	if detail == "" {
		detail = Summary(f.ErrMessage, "429")
		if len(detail) > 120 {
			detail = detail[:120]
		}
	}
	if scopedCb != nil {
		scopedCb(contract.OutOfCreditEvent{
			Provider:      provider,
			ToolAccountID: cv.SpineToolAccountID(),
			Tool:          c.Tool,
			Window:        window,
			SessionID:     cv.SpineSID(),
			ResumesAt:     resumed,
			Detail:        detail,
		})
		return
	}
	cb(provider, window, resumed, detail)
}
