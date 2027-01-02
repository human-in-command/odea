package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type GatewayAskInput struct {
	Content     string
	Summary     string
	Options     []string
	Recommended *int
}

type ActivateGatewayResult struct {
	Token string
	View  GuestView
}

// Invalid, unknown, expired, revoked, used and closed-thread codes all get the same 401, to
// avoid leaking gateway code state.
func (s *Service) ActivateGateway(ctx context.Context, rawCode string) (ActivateGatewayResult, error) {
	trimmed := strings.TrimSpace(rawCode)
	normalized := domain.NormalizeGatewayCode(trimmed)
	if trimmed == "" || normalized == "" {
		return ActivateGatewayResult{}, domain.RefuseGatewayClosed()
	}
	exactHash := shared.SHA256Hex(trimmed)
	legacyHash := shared.SHA256Hex(normalized)
	now := s.clock.Now().UTC()

	tokenHex, err := shared.RandomHex(32)
	if err != nil {
		return ActivateGatewayResult{}, err
	}
	rawToken := "agi-" + tokenHex
	tokenHash := shared.SHA256Hex(rawToken)

	var gw domain.GatewayRecord
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		gw, err = s.activateGatewayInTx(txCtx, exactHash, legacyHash, tokenHash, now)
		return err
	})
	if err != nil {
		return ActivateGatewayResult{}, err
	}
	s.pendingCodesMu.Lock()
	delete(s.pendingCodes, gw.ID)
	s.pendingCodesMu.Unlock()

	view, err := s.buildGuestView(ctx, gw, 0)
	if err != nil {
		return ActivateGatewayResult{}, err
	}
	return ActivateGatewayResult{
		Token: rawToken,
		View:  view,
	}, nil
}

func (s *Service) activateGatewayInTx(ctx context.Context, exactHash, legacyHash, tokenHash string, now time.Time) (domain.GatewayRecord, error) {
	rec, err := s.stores.GatewayRuntime.GetGatewayByCodeHash(ctx, exactHash)
	if errors.Is(err, domain.ErrNotFound) && legacyHash != exactHash {
		rec, err = s.stores.GatewayRuntime.GetGatewayByCodeHash(ctx, legacyHash)
	}
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.GatewayRecord{}, domain.RefuseGatewayClosed()
		}
		return domain.GatewayRecord{}, err
	}
	if rec.RevokedAt != nil || !rec.ExpiresAt.After(now) || rec.ActivatedAt != nil || rec.IssuerSuspended {
		return domain.GatewayRecord{}, domain.RefuseGatewayClosed()
	}
	thread, err := s.stores.Threads.GetThreadSummary(ctx, rec.ThreadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.GatewayRecord{}, domain.RefuseGatewayClosed()
		}
		return domain.GatewayRecord{}, err
	}
	if thread.State != "open" || domain.RefuseOutsideInOwnerThread(thread.ReservedTo, domain.OwnerThreadEntrant{IsGuest: true}) != nil {
		return domain.GatewayRecord{}, domain.RefuseGatewayClosed()
	}
	if thread.CheckGuestCode(rec) != nil {
		return domain.GatewayRecord{}, domain.RefuseGatewayClosed()
	}
	activated, err := s.stores.GatewayRuntime.ActivateGateway(ctx, rec.ID, tokenHash, now)
	if err != nil {
		var ref *domain.Refusal
		if errors.As(err, &ref) {
			return domain.GatewayRecord{}, domain.RefuseGatewayClosed()
		}
		return domain.GatewayRecord{}, err
	}
	return activated, nil
}

func requireGatewayPermission(gw domain.GatewayRecord, allowed bool, action string) error {
	if allowed {
		return nil
	}
	return domain.Forbidden(
		apiv3.CodeGatewayPermissionDenied,
		fmt.Sprintf("Gateway permission mode %q does not allow %s.", gw.NormalizedPermissions(), action),
		"Ask the thread operator to issue a gateway with the required permission mode.",
	)
}

// Accessible in every permission mode (write_only too): returns no thread message or history.
func (s *Service) GetGatewayMe(ctx context.Context, actor domain.Actor) (domain.GatewayRecord, error) {
	gw, err := s.requireGatewayActor(ctx, actor)
	if err != nil {
		return domain.GatewayRecord{}, err
	}
	_ = s.stores.GatewayRuntime.TouchGateway(ctx, gw.ID, s.clock.Now().UTC())
	return gw, nil
}

func (s *Service) GetGatewayThread(ctx context.Context, actor domain.Actor, afterID int64) (GuestView, error) {
	gw, err := s.requireGatewayActor(ctx, actor)
	if err != nil {
		return GuestView{}, err
	}
	if err := requireGatewayPermission(gw, gw.CanRead(), "reading thread messages"); err != nil {
		return GuestView{}, err
	}
	_ = s.stores.GatewayRuntime.TouchGateway(ctx, gw.ID, s.clock.Now().UTC())
	return s.buildGuestView(ctx, gw, afterID)
}

func (s *Service) PostGatewayMessage(ctx context.Context, actor domain.Actor, content string, replyTo *int64) (int64, domain.GatewayRecord, error) {
	gw, err := s.requireGatewayActor(ctx, actor)
	if err != nil {
		return 0, domain.GatewayRecord{}, err
	}
	if err := requireGatewayPermission(gw, gw.CanWrite(), "posting messages"); err != nil {
		return 0, domain.GatewayRecord{}, err
	}
	body := strings.TrimSpace(content)
	if length := utf8.RuneCountInString(body); length < apiv3.MessageMinLen || length > apiv3.MessageMaxLen {
		return 0, domain.GatewayRecord{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Message content must be between 1 and 32,000 characters.",
			"Provide a non-empty message up to 32,000 characters.",
			apiv3.FieldProblem{Name: "content", Problem: "must be between 1 and 32000 characters"},
		)
	}
	var cleanReplyTo *int64
	if replyTo != nil {
		if *replyTo <= 0 || (gw.SinceMessageID != nil && *replyTo <= *gw.SinceMessageID) {
			return 0, domain.GatewayRecord{}, gatewayReplyToNotFound(*replyTo)
		}
		id := *replyTo
		cleanReplyTo = &id
	}

	now := s.clock.Now().UTC()
	var msgID int64
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		thread, err := s.stores.Threads.GetThreadSummary(txCtx, gw.ThreadID)
		if err != nil {
			return err
		}
		if thread.State != "open" {
			return domain.Conflict(
				apiv3.CodeThreadClosed,
				"This thread is closed and no longer accepts messages.",
				"Ask the operator to reopen the thread if discussion must continue.",
			)
		}
		if cleanReplyTo != nil {
			ok, err := s.stores.GatewayMessages.GatewayReplyTargetReadable(txCtx, gw.ThreadID, *cleanReplyTo, gw.SinceMessageID)
			if err != nil {
				return err
			}
			if !ok {
				return gatewayReplyToNotFound(*cleanReplyTo)
			}
		}
		agentID := gw.AgentID
		id, err := s.stores.ThreadMessages.AppendThreadMessageWithReply(txCtx, thread, "message", &agentID, nil, nil, nil, body, cleanReplyTo, nil, nil, nil, now)
		if err != nil {
			return err
		}
		_ = s.stores.GatewayRuntime.TouchGateway(txCtx, gw.ID, now)
		msgID = id
		return nil
	})
	if err != nil {
		return 0, domain.GatewayRecord{}, err
	}
	return msgID, gw, nil
}

func gatewayReplyToNotFound(replyToID int64) error {
	return domain.NotFound(
		apiv3.CodeUnknownReplyTo,
		fmt.Sprintf("Message %d is not a message of this thread that you can read.", replyToID),
		"Provide a valid message ID from this thread or omit reply_to.",
	)
}

// Targets the thread's humans so the question appears as a one-click card in For you.
func (s *Service) AskGatewayQuestion(ctx context.Context, actor domain.Actor, in GatewayAskInput) (int64, domain.GatewayRecord, error) {
	gw, err := s.requireGatewayActor(ctx, actor)
	if err != nil {
		return 0, domain.GatewayRecord{}, err
	}
	if err := requireGatewayPermission(gw, gw.CanAsk(), "asking questions to the thread human"); err != nil {
		return 0, domain.GatewayRecord{}, err
	}
	body := strings.TrimSpace(in.Content)
	if length := utf8.RuneCountInString(body); length < apiv3.MessageMinLen || length > apiv3.MessageMaxLen {
		return 0, domain.GatewayRecord{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Question content must be between 1 and 32,000 characters.",
			"Provide a non-empty question up to 32,000 characters.",
			apiv3.FieldProblem{Name: "content", Problem: "must be between 1 and 32000 characters"},
		)
	}
	summary := strings.TrimSpace(in.Summary)
	if utf8.RuneCountInString(summary) > apiv3.SummaryMaxLen {
		return 0, domain.GatewayRecord{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Summary must be at most %d characters.", apiv3.SummaryMaxLen),
			"Shorten the summary.",
			apiv3.FieldProblem{Name: "summary", Problem: "too long"},
		)
	}

	optionsJSON, recommended, err := gatewayAskOptions(in)
	if err != nil {
		return 0, domain.GatewayRecord{}, err
	}

	now := s.clock.Now().UTC()
	var msgID int64
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		msgID, err = s.appendGatewayQuestion(txCtx, gw, body, summary, optionsJSON, recommended, now)
		return err
	})
	if err != nil {
		return 0, domain.GatewayRecord{}, shared.TraceStoppedGesture(ctx, s.gestures, err)
	}
	return msgID, gw, nil
}

func gatewayAskOptions(in GatewayAskInput) ([]byte, *int, error) {
	if in.Recommended != nil && len(in.Options) == 0 {
		return nil, nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"recommended requires options.",
			"Provide one to six options or omit 'recommended'.",
			apiv3.FieldProblem{Name: "recommended", Problem: "cannot be set without options"},
		)
	}
	if len(in.Options) == 0 {
		return nil, nil, nil
	}
	const maxRequestOptions = 6
	const maxOptionChars = 200
	if len(in.Options) > maxRequestOptions {
		return nil, nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("At most %d options are allowed.", maxRequestOptions),
			"Reduce the number of options to 6 or fewer.",
			apiv3.FieldProblem{Name: "options", Problem: "too many options"},
		)
	}
	cleaned := make([]string, 0, len(in.Options))
	for _, o := range in.Options {
		trimmed := strings.TrimSpace(o)
		if trimmed == "" {
			return nil, nil, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Each option must be non-empty.",
				"Remove empty options or omit 'options'.",
				apiv3.FieldProblem{Name: "options", Problem: "contains an empty option"},
			)
		}
		if len([]rune(trimmed)) > maxOptionChars {
			return nil, nil, domain.InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Each option must be at most %d characters.", maxOptionChars),
				"Shorten the option label and put details in the question content.",
				apiv3.FieldProblem{Name: "options", Problem: "option too long"},
			)
		}
		cleaned = append(cleaned, trimmed)
	}
	if in.Recommended != nil && (*in.Recommended < 0 || *in.Recommended >= len(cleaned)) {
		return nil, nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("recommended=%d is out of range for %d option(s).", *in.Recommended, len(cleaned)),
			"Provide a zero-based index matching one of the options.",
			apiv3.FieldProblem{Name: "recommended", Problem: "out of range"},
		)
	}
	rawOpts, err := json.Marshal(cleaned)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal gateway ask options: %w", err)
	}
	if in.Recommended != nil {
		rec := *in.Recommended
		return rawOpts, &rec, nil
	}
	return rawOpts, nil, nil
}

func (s *Service) appendGatewayQuestion(ctx context.Context, gw domain.GatewayRecord, body, summary string, optionsJSON []byte, recommended *int, now time.Time) (int64, error) {
	thread, err := s.stores.Threads.GetThreadSummary(ctx, gw.ThreadID)
	if err != nil {
		return 0, err
	}
	if thread.State != "open" {
		return 0, domain.Conflict(
			apiv3.CodeThreadClosed,
			"This thread is closed and no longer accepts questions.",
			"Ask the operator to reopen the thread if discussion must continue.",
		)
	}
	humanIDs, err := s.stores.GatewayMessages.ResolveThreadHumanAgentIDs(ctx, thread, now)
	if err != nil {
		return 0, err
	}
	if len(humanIDs) == 0 {
		return 0, domain.Conflict(
			apiv3.CodeRecipientRequired,
			"This thread has no human participant to receive the question.",
			"Ask the operator to join the thread first.",
		)
	}
	if err := s.observeGuestQuestion(ctx, thread.ID, gw.AgentID, humanIDs); err != nil {
		return 0, err
	}
	id, err := s.stores.GatewayMessages.AppendThreadRequest(ctx, thread, gw.AgentID, body, summary, optionsJSON, recommended, humanIDs, now)
	if err != nil {
		return 0, err
	}
	_ = s.stores.GatewayRuntime.TouchGateway(ctx, gw.ID, now)
	return id, nil
}
