package messaging

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"odea/server/internal/domain"
)

func completeCallbacks() Deps {
	return Deps{
		ClaimAgentNews:          func(context.Context, domain.Actor) ([]domain.AgentNews, error) { return nil, nil },
		RequestedSessionLevels:  func(context.Context, []int64) map[int64]string { return nil },
		ListOwnedHandoffIDs:     func(context.Context, int64, []int64) (map[int64]bool, error) { return nil, nil },
		GetSessionThreadReceipt: func(context.Context, int64, int64) (int64, bool) { return 0, false },
		ListThreadTeamNames:     func(context.Context, []int64) (map[int64]string, error) { return nil, nil },
		LoadVisibleThread:       func(context.Context, int64, int64) (domain.ThreadSummary, error) { return domain.ThreadSummary{}, nil },
		LoadThreadForAction: func(context.Context, domain.Actor, int64, bool) (domain.ThreadSummary, error) {
			return domain.ThreadSummary{}, nil
		},
		LookupActionActor: func(context.Context, domain.Actor) (int64, *int64, string, error) { return 0, nil, "", nil },
		EnsureHumanAgent:  func(context.Context, domain.Actor) (int64, string, error) { return 0, "", nil },
		RequireUIOperator: func(*http.Request) (domain.Actor, error) { return domain.Actor{}, nil },
		ListWaitingAgreements: func(context.Context, domain.Actor) ([]domain.WaitingAgreement, error) {
			return nil, nil
		},
	}
}

func TestRegisterRefusesMissingCallback(t *testing.T) {
	t.Parallel()
	Register(http.NewServeMux(), completeCallbacks())

	fields := reflect.TypeOf(Deps{})
	for i := range fields.NumField() {
		field := fields.Field(i)
		if field.Type.Kind() != reflect.Func {
			continue
		}
		t.Run(field.Name, func(t *testing.T) {
			t.Parallel()
			deps := completeCallbacks()
			reflect.ValueOf(&deps).Elem().FieldByName(field.Name).SetZero()
			want := "messaginghttp.Register: " + field.Name + " is required"
			defer func() {
				if got := recover(); got != want {
					t.Fatalf("panic = %v, want %q", got, want)
				}
			}()
			Register(http.NewServeMux(), deps)
		})
	}
}
