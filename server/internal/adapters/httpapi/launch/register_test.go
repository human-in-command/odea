package launch

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"odea/server/internal/domain"
)

func completeCallbacks() Deps {
	return Deps{
		VerifyThreadLaunchAccess:  func(context.Context, domain.Actor, int64) error { return nil },
		RecordRepoApprovalRefusal: func(context.Context, domain.Actor, string, string, string, error) {},
		IsNewcomerGuideActive:     func(context.Context, domain.Actor) bool { return false },
		ServedVersionForMachine:   func(string) string { return "" },
		LaunchMachineFacts:        func(context.Context, int64) ([]domain.LaunchMachineFacts, error) { return nil, nil },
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
			want := "launchhttp.Register: " + field.Name + " is required"
			defer func() {
				if got := recover(); got != want {
					t.Fatalf("panic = %v, want %q", got, want)
				}
			}()
			Register(http.NewServeMux(), deps)
		})
	}
}
