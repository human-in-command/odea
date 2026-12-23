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

// RequestEnrollmentInput holds parameters for POST /api/v3/enroll.
type RequestEnrollmentInput struct {
	Machine     string
	Account     string
	Kind        string
	RequestedIP string
}

// RequestEnrollmentResult is returned to the enrolling machine.
type RequestEnrollmentResult struct {
	Enrollment domain.Enrollment
	DeviceCode string
	ExpiresIn  int
}

// ExchangeTokenResult is returned once an approved enrollment exchanges its device code.
type ExchangeTokenResult struct {
	Token    string
	Machine  string
	Kind     string
	Replaced bool
}

// EnrollmentStores groups the machine and enrollment repositories used by EnrollmentService.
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

// EnrollmentService manages the machine device-flow enrollment lifecycle.
type EnrollmentService struct {
	tx     ports.TxManager
	auth   machinesports.UserLookup
	stores EnrollmentStores
	clock  ports.Clock
}

// NewEnrollmentService wires an EnrollmentService with its required ports.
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

// enrollmentAccount resolves the account an enrollment request targets.
func (s *EnrollmentService) enrollmentAccount(ctx context.Context, account string) (domain.User, error) {
	user, err := s.auth.GetUserByLogin(ctx, account)
	if err == nil {
		return user, nil
	}
	if errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, domain.NotFound(
			apiv3.CodeUnknownAccount,
			fmt.Sprintf("Account %q was not found.", account),
			"Verify the account login and retry.",
		)
	}
	return domain.User{}, fmt.Errorf("lookup enrollment account %q: %w", account, err)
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

// GetEnrollmentByCode fetches an enrollment by its 6-character user code.
func (s *EnrollmentService) GetEnrollmentByCode(ctx context.Context, rawCode string) (domain.Enrollment, error) {
	code := domain.NormalizeUserCode(rawCode)
	if len(code) != 6 {
		return domain.Enrollment{}, domain.InvalidInput(
			apiv3.CodeMalformedCode,
			"Enrollment code must be 6 alphanumeric characters.",
			"Check the enrollment code and retry.",
		)
	}
	enr, err := s.stores.Enrollments.GetEnrollmentByUserCode(ctx, code)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Enrollment{}, domain.NotFound(
				apiv3.CodeUnknownCode,
				"Enrollment code was not found.",
				"Verify the code or start a new enrollment.",
			)
		}
		return domain.Enrollment{}, err
	}
	return enr, nil
}

// DenyEnrollment marks a pending enrollment as rejected by an operator.
func (s *EnrollmentService) DenyEnrollment(ctx context.Context, actor domain.Actor, rawCode, reason string) (domain.Enrollment, error) {
	if !actor.CanAdmin() {
		return domain.Enrollment{}, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Operator privileges are required to deny enrollments.",
			"Authenticate as a platform operator and retry.",
		)
	}
	code := domain.NormalizeUserCode(rawCode)
	now := s.clock.Now().UTC()

	var updated domain.Enrollment
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		enr, err := s.stores.Enrollments.GetEnrollmentByUserCode(txCtx, code)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(
					apiv3.CodeUnknownCode,
					"Enrollment code was not found.",
					"Verify the code and retry.",
				)
			}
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
