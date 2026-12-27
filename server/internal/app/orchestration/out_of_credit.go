package orchestration

import (
	"context"
	"errors"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// ReportOutOfCredit handles POST /api/v3/connector/out-of-credit (with optional
// session_id), records an observed 100% quota reading, and evaluates whether
// automatic quota failover is enabled (off by default) and eligible.
func (s *Service) ReportOutOfCredit(ctx context.Context, actor domain.Actor, in OutOfCreditInput) (OutOfCreditResult, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return OutOfCreditResult{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may report out-of-credit events.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	in.Window = domain.ConnectorQuotaWindow(in.Window)
	now := s.clock.Now().UTC()
	rec, err := s.recordOutOfCredit(ctx, actor, in, now, nil)
	if err != nil {
		return OutOfCreditResult{}, s.deferReport(actor, in, now, err)
	}
	// Sent again and recorded: the copy waiting for a retry is done with.
	s.deferred.remove(reportKey(actor, in))

	autoSwitch, err := s.stores.Quotas.GetUserAutoSwitchOnUnavailable(ctx, actor.UserID)
	if err != nil {
		return OutOfCreditResult{}, err
	}

	eligible := s.outOfCreditSessionEligible(ctx, in)

	return OutOfCreditResult{
		Recorded:          true,
		Provider:          rec.provider,
		Scope:             rec.scope,
		Window:            rec.window,
		SessionID:         in.SessionID,
		AutoSwitchEnabled: autoSwitch,
		FailoverEligible:  autoSwitch && eligible,
	}, nil
}

// outOfCreditProvider is the provider the report names, else the one its tool
// draws on; "" when the report names neither.
func (s *Service) outOfCreditProvider(ctx context.Context, actor domain.Actor, in OutOfCreditInput) (string, error) {
	prov := strings.ToLower(strings.TrimSpace(in.Provider))
	if prov != "" || strings.TrimSpace(in.Tool) == "" {
		return prov, nil
	}
	prov = domain.ProviderOfTool(in.Tool)
	// A tool served by another provider's account reports against that
	// account: the machine's installations of the tool say which, when
	// they all draw on the same provider.
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, actor.MachineID)
	if err != nil {
		return "", err
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, actor.UserID)
	if err != nil {
		return "", err
	}
	if p := domain.ToolInstallationsProvider(in.Tool, insts, accounts); p != "" {
		prov = p
	}
	return prov, nil
}

type recordedOutOfCredit struct{ provider, scope, window string }

// reportGuard says, inside the transaction, whether a late report still holds
// on one of the accounts it may concern; shared when there are several.
type reportGuard func(txCtx context.Context, acc domain.ToolAccount, shared bool, scope, window, quota string) (bool, error)

// recordOutOfCredit writes the report received at receivedAt on the account it
// concerns, or on each account it may concern when nothing says which; holds is nil
// when the report has just arrived.
func (s *Service) recordOutOfCredit(ctx context.Context, actor domain.Actor, in OutOfCreditInput, receivedAt time.Time, holds reportGuard) (recordedOutOfCredit, error) {
	var rec recordedOutOfCredit
	prov, err := s.outOfCreditProvider(ctx, actor, in)
	if err != nil {
		return rec, err
	}
	if prov == "" {
		return rec, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Provider or tool is required to report an out-of-credit event.",
			"Provide 'provider' or 'tool' in the request body.",
			apiv3.FieldProblem{Name: "provider", Problem: "required"},
		)
	}
	win := in.Window
	if win == "" {
		win = "5h"
	}
	scope, quota, err := s.resolveOutOfCreditScope(ctx, in, prov)
	if err != nil {
		return rec, err
	}
	rec = recordedOutOfCredit{provider: prov, scope: scope, window: win}
	resetsAt := domain.OutOfCreditResetsAt(in.ResetsAt, receivedAt)
	wall := domain.WallThreshold
	// Only a reset time the tool gave counts as one: the default is Odea's own.
	stated := domain.StatedReset(in.ResetsAt, receivedAt)
	reliability := domain.QuotaReliabilityObserved
	if stated != nil {
		reliability = domain.QuotaReliabilityOfficial
	}
	return rec, s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		concerned, err := s.outOfCreditAccounts(txCtx, actor, prov, in)
		if err != nil {
			return err
		}
		for _, acc := range concerned.accounts {
			if holds != nil {
				if ok, err := holds(txCtx, acc, concerned.shared, rec.scope, rec.window, quota); err != nil {
					return err
				} else if !ok {
					continue
				}
			}
			if err := s.recordRefusalOnAccount(txCtx, actor, acc, concerned.shared, domain.QuotaWindow{
				ToolAccountID: acc.ID,
				Scope:         rec.scope,
				WindowName:    rec.window,
				Utilization:   &wall,
				ResetsAt:      &resetsAt,
				MeasuredAt:    receivedAt,
				Source:        domain.QuotaSourceOutOfCredit,
				Reliability:   reliability,
				Machine:       actor.MachineName,
				Unattributed:  concerned.shared,
			}, quota, in.Detail, stated); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) resolveOutOfCreditScope(ctx context.Context, input OutOfCreditInput, prov string) (scope, quota string, err error) {
	scope = strings.ToLower(strings.TrimSpace(input.Scope))
	if scope != "" || input.SessionID == nil || *input.SessionID <= 0 {
		return scope, domain.QuotaPoolOfScope(prov, scope).QuotaKey, nil
	}
	sess, err := s.sessions.GetSessionByID(ctx, *input.SessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", "", nil
		}
		return "", "", err
	}
	tool := strings.TrimSpace(input.Tool)
	if tool == "" {
		tool = domain.InferSessionTool(sess.Adapter, sess.AgentType)
	}
	return domain.RefusalScopeForModel(tool, sess.Model, prov), domain.KnownQuotaKey(prov, sess.Model), nil
}

func (s *Service) outOfCreditSessionEligible(ctx context.Context, input OutOfCreditInput) bool {
	if input.SessionID == nil || *input.SessionID <= 0 {
		return false
	}
	sess, err := s.sessions.GetSessionByID(ctx, *input.SessionID)
	return err == nil && sess.EndedAt == nil
}
