package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestReadFailed(t *testing.T) {
	if ReadFailed(nil) != nil {
		t.Fatal("no error must stay no error")
	}
	cause := errors.New("connection reset by the store")
	err := ReadFailed(fmt.Errorf("list quotas: %w", cause))
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, cause) {
		t.Fatalf("want an unavailable error wrapping the cause, got %v", err)
	}
	status, body := ToErrorResponse(err)
	if status != 503 || body.Error != apiv3.CodeServiceUnavailable {
		t.Fatalf("got %d/%s, want 503/%s", status, body.Error, apiv3.CodeServiceUnavailable)
	}
	if !strings.Contains(body.WhatToDo, "Retry") || !strings.Contains(body.Why, "nothing was done") {
		t.Fatalf("refusal = %+v, want: nothing was done, retry", body)
	}
	if strings.Contains(body.Why+body.WhatToDo, "connection reset") {
		t.Fatalf("the cause leaks to the client: %+v", body)
	}
	for _, kept := range []error{
		ErrNotFound, ErrConflict, fmt.Errorf("load: %w", ErrForbidden),
		Conflict(apiv3.CodeServiceUnavailable, "why", "what"),
	} {
		if got := ReadFailed(kept); !errors.Is(got, kept) || errors.Is(got, ErrUnavailable) {
			t.Fatalf("ReadFailed(%v) = %v, want it unchanged", kept, got)
		}
	}
	if !errors.Is(ReadFailed(context.Canceled), context.Canceled) {
		t.Fatal("a canceled request must stay recognisable")
	}
}
