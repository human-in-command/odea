package httpx

import (
	"reflect"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestTakeoversByCodeKeepsTheFirstLinkOfASuccessor(t *testing.T) {
	got := TakeoversByCode([]domain.SessionTakeover{
		{SuccessorCode: "c", PreviousCode: "b", PreviousRepo: "odea"},
		{SuccessorCode: "b", PreviousCode: "a", PreviousRepo: "odea"},
		{SuccessorCode: "c", PreviousCode: "older", PreviousRepo: "odea"},
	})
	want := map[string]apiv3.SessionTakeover{
		"c": {From: "b", Repo: "odea"},
		"b": {From: "a", Repo: "odea"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TakeoversByCode = %+v, want %+v", got, want)
	}
	if empty := TakeoversByCode(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("TakeoversByCode(nil) = %#v, want an empty map", empty)
	}
}

func TestTakeoversByCodeSkipsARelayThatKeptTheCode(t *testing.T) {
	t.Parallel()
	got := TakeoversByCode([]domain.SessionTakeover{
		{SuccessorCode: "kept", PreviousCode: "kept", PreviousRepo: "odea"},
		{SuccessorCode: "kept", PreviousCode: "older", PreviousRepo: "odea"},
	})
	if len(got) != 1 || got["kept"].From != "older" {
		t.Fatalf("takeovers = %+v, want the link to the older code", got)
	}
}
