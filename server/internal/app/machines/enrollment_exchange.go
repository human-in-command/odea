package machines

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// ExchangeToken exchanges an approved device_code for a freshly minted machine token.
func (s *EnrollmentService) ExchangeToken(ctx context.Context, deviceCode string) (ExchangeTokenResult, error) {
	deviceCode = strings.TrimSpace(deviceCode)
	if deviceCode == "" {
		return ExchangeTokenResult{}, domain.InvalidInput(
			apiv3.CodeInvalidGrant,
			"A device_code is required to exchange an enrollment token.",
			"Provide the device_code returned by POST /api/v3/enroll.",
		)
	}

	now := s.clock.Now().UTC()
	enr, err := s.exchangeableEnrollment(ctx, deviceCode, now)
	if err != nil {
		return ExchangeTokenResult{}, err
	}
	secretPart, err := shared.RandomHex(32)
	if err != nil {
		return ExchangeTokenResult{}, fmt.Errorf("generate machine token: %w", err)
	}
	rawToken := "agora2-" + secretPart

	var res ExchangeTokenResult
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		machine, replaced, err := s.enrolledMachine(txCtx, enr, now)
		if err != nil {
			return err
		}
		if err := s.storeEnrollmentToken(txCtx, enr.ID, machine.ID, shared.SHA256Hex(rawToken), now); err != nil {
			return err
		}
		res = ExchangeTokenResult{
			Token:    rawToken,
			Machine:  machine.Name,
			Kind:     machine.Kind,
			Replaced: replaced,
		}
		return nil
	})
	if err != nil {
		return ExchangeTokenResult{}, err
	}
	return res, nil
}

// exchangeableEnrollment finds the enrollment of a device code, records the poll
// and refuses it unless a token may be delivered.
func (s *EnrollmentService) exchangeableEnrollment(ctx context.Context, deviceCode string, now time.Time) (domain.Enrollment, error) {
	enr, err := s.stores.Enrollments.GetEnrollmentByDeviceCodeHash(ctx, shared.SHA256Hex(deviceCode))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return enr, domain.NotFound(
				apiv3.CodeInvalidGrant,
				"The provided device_code is unknown.",
				"Start a new enrollment via POST /api/v3/enroll.",
			)
		}
		return enr, err
	}

	_ = s.stores.Enrollments.TouchEnrollmentPoll(ctx, enr.ID, now)

	if refusal := domain.EnrollmentExchangeRefusal(enr, now); refusal != nil {
		return enr, refusal
	}
	if enr.OwnerUserID == nil || *enr.OwnerUserID <= 0 {
		return enr, fmt.Errorf("approved enrollment %d missing owner_user_id", enr.ID)
	}
	return enr, nil
}

// enrolledMachine returns the machine the token is for, creating it when unknown.
// replaced reports that an active token was revoked to make room.
func (s *EnrollmentService) enrolledMachine(ctx context.Context, enr domain.Enrollment, now time.Time) (machine domain.Machine, replaced bool, err error) {
	ownerID := *enr.OwnerUserID
	machine, err = s.stores.Machines.GetMachineByOwnerAndName(ctx, ownerID, enr.MachineName)
	if errors.Is(err, domain.ErrNotFound) {
		machine, err = s.stores.Machines.CreateMachine(ctx, domain.Machine{
			OwnerUserID: ownerID,
			Name:        enr.MachineName,
			Kind:        enr.Kind,
		})
		if err != nil {
			return machine, false, err
		}
		return machine, false, s.claimDelivery(ctx, enr.ID, now)
	}
	if err != nil {
		return machine, false, err
	}
	replaced, err = s.reuseMachine(ctx, machine, enr, now)
	return machine, replaced, err
}

// reuseMachine prepares an already known machine for its new token.
func (s *EnrollmentService) reuseMachine(ctx context.Context, machine domain.Machine, enr domain.Enrollment, now time.Time) (bool, error) {
	if refusal := domain.EnrollmentExchangeMachineRefusal(machine, enr.Kind); refusal != nil {
		return false, refusal
	}
	if err := s.bringEnrolledMachineBack(ctx, machine.ID, enr, now); err != nil {
		return false, err
	}
	hasActive, err := s.stores.Tokens.HasActiveMachineToken(ctx, machine.ID)
	if err != nil || !hasActive {
		return false, err
	}
	if !enr.ReplaceActive {
		return false, domain.Conflict(
			apiv3.CodeMachineActive,
			fmt.Sprintf("Machine %q already has an active token and replacement was not approved.", machine.Name),
			"Start a new enrollment and approve it with replace=true.",
		)
	}
	if err := s.stores.Tokens.RevokeActiveMachineTokens(ctx, machine.ID, enr.DecidedBy, "replaced", now); err != nil {
		return false, err
	}
	if _, err := s.stores.Lifecycle.EndMachineSessions(ctx, machine.ID, apiv3.SessionEndTokenRevoked, now); err != nil {
		return false, err
	}
	return true, nil
}

// bringEnrolledMachineBack locks the machine, claims the delivery and revives the
// machine when the approval was granted after its retirement. Coming back closes
// every approved enrollment of the machine, so the claim is made before.
func (s *EnrollmentService) bringEnrolledMachineBack(ctx context.Context, machineID int64, enr domain.Enrollment, now time.Time) error {
	back, err := s.stores.Lifecycle.LockMachineReturn(ctx, machineID)
	if err != nil {
		return err
	}
	var granted time.Time
	if enr.DecidedAt != nil {
		granted = *enr.DecidedAt
	}
	if refusal := back.Check(granted); refusal != nil {
		return refusal
	}
	if err := s.claimDelivery(ctx, enr.ID, now); err != nil {
		return err
	}
	if back.RetiredAt == nil {
		return nil
	}
	return s.stores.Lifecycle.BringMachineBack(ctx, machineID, now)
}

// claimDelivery marks the enrollment delivered while it is still approved. A lost
// claim is a refusal, so the transaction delivers nothing.
func (s *EnrollmentService) claimDelivery(ctx context.Context, enrollmentID int64, now time.Time) error {
	err := s.stores.Enrollments.MarkEnrollmentDelivered(ctx, enrollmentID, now)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.EnrollmentDeliveredRefusal()
	}
	return err
}

// storeEnrollmentToken stores the hash of the delivered token.
func (s *EnrollmentService) storeEnrollmentToken(ctx context.Context, enrollmentID, machineID int64, tokenHash string, now time.Time) error {
	_, err := s.stores.Tokens.CreateMachineToken(ctx, domain.MachineToken{
		MachineID:    machineID,
		TokenHash:    tokenHash,
		IssuedAt:     now,
		IssuedVia:    "enrollment",
		EnrollmentID: &enrollmentID,
	})
	return err
}
