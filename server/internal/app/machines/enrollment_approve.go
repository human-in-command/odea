package machines

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// ApproveEnrollmentOptions holds optional parameters for approving an enrollment.
type ApproveEnrollmentOptions struct {
	Machine string
	Replace bool
}

// ApproveEnrollmentWithOptions validates ownership, machine kind, and active-token
// replacement rules before approving a pending enrollment.
func (s *EnrollmentService) ApproveEnrollmentWithOptions(ctx context.Context, actor domain.Actor, rawCode string, opts ApproveEnrollmentOptions) (domain.Enrollment, error) {
	if !actor.CanAdmin() {
		return domain.Enrollment{}, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Operator privileges are required to approve enrollments.",
			"Authenticate as a platform operator and retry.",
		)
	}
	code := domain.NormalizeUserCode(rawCode)
	if len(code) != 6 {
		return domain.Enrollment{}, domain.InvalidInput(
			apiv3.CodeMalformedCode,
			"Enrollment code must be 6 alphanumeric characters.",
			"Check the enrollment code and retry.",
		)
	}

	now := s.clock.Now().UTC()
	var updated domain.Enrollment
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		enr, target, err := s.approvableEnrollment(txCtx, code, opts.Machine, now)
		if err != nil {
			return err
		}
		if err := s.checkEnrollmentApprover(txCtx, actor, enr); err != nil {
			return err
		}
		if err := s.checkApprovalTarget(txCtx, actor.UserID, target, enr.Kind, opts.Replace, now); err != nil {
			return err
		}
		updated, err = s.recordApproval(txCtx, actor, enr.ID, target, opts.Replace, now)
		return err
	})
	if err != nil {
		return domain.Enrollment{}, err
	}
	return updated, nil
}

// approvableEnrollment reads a still undecided enrollment and the machine name
// its approval targets.
func (s *EnrollmentService) approvableEnrollment(ctx context.Context, code, renamed string, now time.Time) (domain.Enrollment, string, error) {
	enr, err := s.stores.Enrollments.GetEnrollmentByUserCode(ctx, code)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return enr, "", domain.NotFound(
				apiv3.CodeUnknownCode,
				"Enrollment code was not found.",
				"Verify the code or start a new enrollment.",
			)
		}
		return enr, "", err
	}
	if refusal := domain.EnrollmentApprovalRefusal(enr, now); refusal != nil {
		return enr, "", refusal
	}
	target := strings.TrimSpace(renamed)
	if target == "" {
		target = enr.MachineName
	}
	target, refusal := domain.ValidateMachineName(target)
	if refusal != nil {
		return enr, "", refusal
	}
	return enr, target, nil
}

// checkEnrollmentApprover verifies the requested account is the approving actor's.
func (s *EnrollmentService) checkEnrollmentApprover(ctx context.Context, actor domain.Actor, enr domain.Enrollment) error {
	requested, refusal := domain.EnrollmentTargetAccount(enr)
	if refusal != nil {
		return refusal
	}
	approver := strings.ToLower(strings.TrimSpace(actor.UserLogin))
	if approver == "" && actor.UserID > 0 {
		if u, err := s.auth.GetUserByID(ctx, actor.UserID); err == nil {
			approver = strings.ToLower(strings.TrimSpace(u.Login))
		}
	}
	if refusal := domain.EnrollmentApproverRefusal(enr, requested, approver, actor.UserID); refusal != nil {
		return refusal
	}
	return nil
}

// checkApprovalTarget guards an already known machine: its kind, whether it may
// come back, and whether it holds a token the approval does not replace.
func (s *EnrollmentService) checkApprovalTarget(ctx context.Context, ownerID int64, name, kind string, replace bool, now time.Time) error {
	if ownerID <= 0 {
		return nil
	}
	existing, err := s.stores.Machines.GetMachineByOwnerAndName(ctx, ownerID, name)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if refusal := domain.EnrollmentApprovalMachineRefusal(existing, name, kind); refusal != nil {
		return refusal
	}
	back, err := s.stores.Lifecycle.LockMachineReturn(ctx, existing.ID)
	if err != nil {
		return err
	}
	if refusal := back.Check(now); refusal != nil {
		return refusal
	}
	hasActive, err := s.stores.Tokens.HasActiveMachineToken(ctx, existing.ID)
	if err != nil {
		return err
	}
	if hasActive && !replace {
		return domain.Conflict(
			apiv3.CodeMachineActive,
			fmt.Sprintf("Machine %q already has an active token.", name),
			"Approve with replace=true to revoke the current token on delivery, or choose another machine name.",
		)
	}
	return nil
}

// recordApproval writes the decision, unless the enrollment was decided meanwhile.
func (s *EnrollmentService) recordApproval(ctx context.Context, actor domain.Actor, id int64, machine string, replace bool, now time.Time) (domain.Enrollment, error) {
	decidedBy := actor.UserLogin
	if decidedBy == "" {
		decidedBy = actor.Handle()
	}
	updated, err := s.stores.Decisions.ApproveEnrollmentWithOptions(ctx, id, actor.UserID, machine, replace, decidedBy, now)
	if errors.Is(err, domain.ErrNotFound) {
		return updated, domain.Conflict(
			apiv3.CodeAlreadyDecided,
			"Enrollment was already decided.",
			"Refresh the enrollment list.",
		)
	}
	return updated, err
}
