package machines

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

const (
	enrollmentTTL      = 10 * time.Minute
	enrollmentInterval = 5
	// UserCodeAlphabet is the unambiguous alphabet used for 6-character enrollment user codes.
	UserCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

type RequestEnrollmentInput struct {
	Machine     string
	Account     string
	Kind        string
	RequestedIP string
}

type RequestEnrollmentResult struct {
	Enrollment domain.Enrollment
	DeviceCode string
	ExpiresIn  int
}

type ExchangeTokenResult struct {
	Token    string
	Machine  string
	Kind     string
	Replaced bool
}

type EnrollmentStores struct {
	Machines           machinesports.Machines
	Tokens             machinesports.Tokens
	Lifecycle          machinesports.Lifecycle
	Enrollments        machinesports.Enrollments
	Decisions          machinesports.EnrollmentDecisions
	Codes              machinesports.InstallationCodes
	NameChecks         machinesports.InstallationNameChecks
	Installed          machinesports.InstallationMachines
	InstallationTokens machinesports.InstallationTokens
}

type EnrollmentService struct {
	tx     ports.TxManager
	auth   machinesports.UserLookup
	stores EnrollmentStores
	clock  ports.Clock
}

func NewEnrollmentService(
	tx ports.TxManager,
	auth machinesports.UserLookup,
	stores EnrollmentStores,
	clk ports.Clock,
) *EnrollmentService {
	return &EnrollmentService{
		tx:     tx,
		auth:   auth,
		stores: stores,
		clock:  clk,
	}
}

// RequestEnrollment creates a new pending enrollment request and returns the
// user code (to approve) and device code (to exchange for a token).
func (s *EnrollmentService) RequestEnrollment(ctx context.Context, in RequestEnrollmentInput) (RequestEnrollmentResult, error) {
	request, refusal := domain.NewEnrollmentRequest(in.Machine, in.Account, in.Kind)
	if refusal != nil {
		return RequestEnrollmentResult{}, refusal
	}
	user, err := s.enrollmentAccount(ctx, request.Account)
	if err != nil {
		return RequestEnrollmentResult{}, err
	}
	deviceCode, err := shared.RandomHex(32)
	if err != nil {
		return RequestEnrollmentResult{}, fmt.Errorf("generate device code: %w", err)
	}
	now := s.clock.Now().UTC()
	ownerID := user.ID
	created, err := s.createEnrollment(ctx, domain.Enrollment{
		OwnerUserID:     &ownerID,
		DeviceCodeHash:  shared.SHA256Hex(deviceCode),
		MachineName:     request.Machine,
		Account:         user.Login,
		Kind:            request.Kind,
		RequestedAt:     now,
		ExpiresAt:       now.Add(enrollmentTTL),
		RequestedIP:     in.RequestedIP,
		IntervalSeconds: enrollmentInterval,
	})
	if err != nil {
		return RequestEnrollmentResult{}, err
	}
	return RequestEnrollmentResult{
		Enrollment: created,
		DeviceCode: deviceCode,
		ExpiresIn:  int(enrollmentTTL.Seconds()),
	}, nil
}

func (s *EnrollmentService) enrollmentAccount(ctx context.Context, account string) (domain.User, error) {
	user, err := s.auth.GetUserByLogin(ctx, account)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, fmt.Errorf("lookup enrollment account %q: %w", account, err)
	}
	if err != nil || !user.Kind.KnownToOthers() {
		return domain.User{}, domain.NotFound(
			apiv3.CodeUnknownAccount,
			fmt.Sprintf("Account %q was not found.", account),
			"Verify the account login and retry.",
		)
	}
	return user, nil
}

// createEnrollment stores the request under a user code no active enrollment holds.
func (s *EnrollmentService) createEnrollment(ctx context.Context, enr domain.Enrollment) (domain.Enrollment, error) {
	var created domain.Enrollment
	for attempt := 0; attempt < 5; attempt++ {
		userCode, err := shared.RandomFromAlphabet(UserCodeAlphabet, 6)
		if err != nil {
			return domain.Enrollment{}, err
		}
		enr.UserCode = userCode
		created, err = s.stores.Enrollments.CreateEnrollment(ctx, enr)
		if err == nil {
			break
		}
		if !errors.Is(err, domain.ErrConflict) {
			return domain.Enrollment{}, err
		}
	}
	if created.ID == 0 {
		return domain.Enrollment{}, fmt.Errorf("allocate unique enrollment user_code: %w", domain.ErrConflict)
	}
	return created, nil
}

func (s *EnrollmentService) GetEnrollmentByCode(ctx context.Context, actor domain.Actor, rawCode string) (domain.Enrollment, error) {
	if refusal := domain.EnrollmentDeciderRefusal(actor); refusal != nil {
		return domain.Enrollment{}, refusal
	}
	code := domain.NormalizeUserCode(rawCode)
	if len(code) != 6 {
		return domain.Enrollment{}, domain.InvalidInput(
			apiv3.CodeMalformedCode,
			"Enrollment code must be 6 alphanumeric characters.",
			"Check the enrollment code and retry.",
		)
	}
	return s.ownEnrollment(ctx, actor, code)
}

func (s *EnrollmentService) ownEnrollment(ctx context.Context, actor domain.Actor, code string) (domain.Enrollment, error) {
	enr, err := s.stores.Enrollments.GetEnrollmentByUserCode(ctx, code)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Enrollment{}, domain.UnknownEnrollmentRefusal()
	}
	if err != nil {
		return domain.Enrollment{}, err
	}
	if refusal := domain.EnrollmentAccessRefusal(enr, actor); refusal != nil {
		return domain.Enrollment{}, refusal
	}
	return enr, nil
}

func (s *EnrollmentService) DenyEnrollment(ctx context.Context, actor domain.Actor, rawCode, reason string) (domain.Enrollment, error) {
	if refusal := domain.EnrollmentDeciderRefusal(actor); refusal != nil {
		return domain.Enrollment{}, refusal
	}
	code := domain.NormalizeUserCode(rawCode)
	now := s.clock.Now().UTC()

	var updated domain.Enrollment
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		enr, err := s.ownEnrollment(txCtx, actor, code)
		if err != nil {
			return err
		}
		if enr.State != "pending" {
			return domain.Conflict(
				apiv3.CodeAlreadyDecided,
				fmt.Sprintf("Enrollment is already in state %q.", enr.State),
				"No further action is needed.",
			)
		}
		decidedBy := actor.UserLogin
		if decidedBy == "" {
			decidedBy = actor.Handle()
		}
		updated, err = s.stores.Decisions.DenyEnrollment(txCtx, enr.ID, decidedBy, strings.TrimSpace(reason), now)
		return err
	})
	if err != nil {
		return domain.Enrollment{}, err
	}
	return updated, nil
}
