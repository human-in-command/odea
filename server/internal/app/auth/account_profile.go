package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type ProfileChangeInput struct {
	UserID      int64
	UserLogin   string
	CookieToken string
	DisplayName *string
	Email       *string
	CurrentCode string
	RemoteIP    string
	UserAgent   string
}

func (s *Service) ChangeAccountProfile(ctx context.Context, input ProfileChangeInput) (domain.User, error) {
	if input.DisplayName == nil && input.Email == nil {
		return domain.User{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Send a display name, an e-mail address, or both.",
			"Send display_name, email, or both.",
			apiv3.FieldProblem{Name: "display_name", Problem: "missing"},
		)
	}
	var name *string
	if input.DisplayName != nil {
		value, refusal := domain.ValidateDisplayName(*input.DisplayName)
		if refusal != nil {
			return domain.User{}, refusal
		}
		name = &value
	}
	current, err := s.stores.Users.GetUserByID(ctx, input.UserID)
	if err != nil {
		return domain.User{}, fmt.Errorf("load user %d: %w", input.UserID, err)
	}
	var email *string
	if input.Email != nil {
		if refusal := current.Kind.EmailRefusal(); refusal != nil {
			return domain.User{}, refusal
		}
		value, refusal := domain.ValidateEmail(*input.Email)
		if refusal != nil {
			return domain.User{}, refusal
		}
		if !strings.EqualFold(value, current.Email) {
			email = &value
		}
	}
	if email == nil {
		return s.storeProfile(ctx, input.UserID, name, nil, nil)
	}
	return s.changeEmail(ctx, input, name, *email)
}

func (s *Service) changeEmail(ctx context.Context, input ProfileChangeInput, name *string, email string) (domain.User, error) {
	if input.CookieToken == "" {
		return domain.User{}, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Only a signed-in browser can change the e-mail address.",
			"Sign in to the web interface and change it there.",
		)
	}
	if strings.TrimSpace(input.CurrentCode) == "" {
		return domain.User{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Enter your current personal code to change the e-mail address.",
			"Send current_code with the new e-mail address.",
			apiv3.FieldProblem{Name: "current_code", Problem: "missing"},
		)
	}
	verified, err := s.verifyUserCode(ctx, input.UserID, input.UserLogin, input.CurrentCode, input.RemoteIP, input.UserAgent)
	if err != nil {
		return domain.User{}, err
	}
	owner, err := s.stores.EmailAuth.GetUserByEmail(ctx, email)
	switch {
	case errors.Is(err, domain.ErrNotFound):
	case err != nil:
		return domain.User{}, fmt.Errorf("look up the owner of the e-mail address: %w", err)
	case owner.ID != input.UserID:
		return domain.User{}, addressTaken()
	}
	return s.storeProfile(ctx, input.UserID, name, &email, verified)
}

func (s *Service) storeProfile(ctx context.Context, userID int64, name, email *string, verified []byte) (domain.User, error) {
	var out domain.User
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if email != nil {
			stored, err := s.codeStillStored(txCtx, userID, verified)
			if err != nil {
				return err
			}
			if !stored {
				return wrongCurrentCode()
			}
		}
		user, err := s.stores.Users.UpdateUserProfile(txCtx, userID, name, email)
		if errors.Is(err, domain.ErrConflict) {
			return addressTaken()
		}
		if err != nil {
			return fmt.Errorf("store the profile of user %d: %w", userID, err)
		}
		out = user
		return nil
	})
	if err != nil {
		return domain.User{}, err
	}
	return out, nil
}

func addressTaken() *domain.Refusal {
	return domain.Conflict(
		apiv3.CodeAddressTaken,
		"This e-mail address already belongs to another account.",
		"Enter an address that no other account uses.",
	)
}
