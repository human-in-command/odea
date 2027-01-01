package domain

import (
	"reflect"
	"testing"

	"odea/shared/apiv3"
)

// A field added without its line in WithLaunchDetails fails here.
func TestLaunchDetailsRoundTripEveryField(t *testing.T) {
	var want apiv3.LaunchRefusalDetails
	v := reflect.ValueOf(&want).Elem()
	for i := range v.NumField() {
		switch f := v.Field(i); f.Kind() {
		case reflect.Pointer:
			f.Set(reflect.New(f.Type().Elem()))
		case reflect.Slice:
			f.Set(reflect.ValueOf([]string{"m"}))
		default:
			t.Fatalf("field %s: unexpected kind %s", v.Type().Field(i).Name, f.Kind())
		}
	}
	ref := Conflict(apiv3.CodeInvalidField, "why", "do").WithLaunchDetails(want)
	if got := ref.LaunchDetails(); !reflect.DeepEqual(got, want) || len(ref.Details) != v.NumField() {
		t.Fatalf("details = %v, read back %+v", ref.Details, got)
	}
	odd := Conflict(apiv3.CodeInvalidField, "why", "do").WithDetail("tool", 5).WithDetail("machine", "host")
	if got := odd.LaunchDetails(); got.Machine == nil || *got.Machine != "host" {
		t.Fatalf("read = %+v, want the machine", got)
	}
}
