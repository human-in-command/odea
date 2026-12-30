package content

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"odea/server/internal/domain"
)

func completeCallbacks() Deps {
	return Deps{
		LoadVisibleThread: func(context.Context, int64, int64) (domain.ThreadSummary, error) {
			return domain.ThreadSummary{}, nil
		},
		EnsureHumanAgent:           func(context.Context, domain.Actor) (int64, string, error) { return 0, "", nil },
		LookupHumanDisplayName:     func(context.Context, int64) string { return "" },
		PublishThreadMessageWakeup: func(context.Context, int64, int64, string) {},
		WakeHibernatedThread:       func(context.Context, int64) {},
		WakeHibernatedLine:         func(context.Context, int64, int64) {},
		ListGuestMessageMeta:       func(context.Context, []int64) ([]GuestMessageMetaRow, error) { return nil, nil },
		LoadDeckReaders:            func(context.Context, int64, []int64) (map[int64]domain.DeckReader, error) { return nil, nil },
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
			want := "contenthttp.Register: " + field.Name + " is required"
			defer func() {
				if got := recover(); got != want {
					t.Fatalf("panic = %v, want %q", got, want)
				}
			}()
			Register(http.NewServeMux(), deps)
		})
	}
}
