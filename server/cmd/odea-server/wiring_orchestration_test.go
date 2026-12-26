package main

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/ports"
)

func reflectFieldValue(v any, field string) reflect.Value {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	f := rv.FieldByName(field)
	if !f.IsValid() {
		return reflect.Value{}
	}
	if f.Kind() == reflect.Interface {
		if f.IsNil() {
			return reflect.Value{}
		}
		f = f.Elem()
	}
	return f
}

func TestWiringSharesSingleOrchestrationInstance(t *testing.T) {
	t.Parallel()

	clk := ports.NewFakeClock(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cfg := config{Location: time.UTC}
	st := stores{}
	repos := repositories{}

	svcs := newServices(cfg, logger, clk, repos, st)
	if svcs.orchestration == nil {
		t.Fatal("newServices returned nil orchestration service")
	}
	worker := newWorker(cfg, clk, logger, nil, repos, svcs, st)
	workerSvc := worker.svc
	if workerSvc == nil {
		t.Fatal("newWorker returned nil worker service")
	}
	deps := newHTTPDependencies(cfg, clk, logger, context.Background(), nil, false, nil, nil, repos, svcs, worker, st, buildInfo{version: "test", commit: "test"})

	wantPtr := reflect.ValueOf(svcs.orchestration).Pointer()
	if deps.Orchestration != svcs.orchestration {
		t.Fatalf("httpapi.Dependencies.Orchestration = %p, want %p", deps.Orchestration, svcs.orchestration)
	}

	// In-memory state lives directly on that single *orchestrationapp.Service instance.
	if quotaSlots := reflectFieldValue(svcs.orchestration, "quotaSlots"); !quotaSlots.IsValid() || quotaSlots.IsNil() {
		t.Fatal("orchestration service quotaSlots is nil")
	}
	for _, fieldName := range []string{"autoRefusalUntil", "reconnectCodes"} {
		if f := reflectFieldValue(svcs.orchestration, fieldName); !f.IsValid() {
			t.Fatalf("orchestration service missing expected in-memory state field %q", fieldName)
		}
	}

	for _, tc := range []struct {
		name   string
		target any
		field  string
	}{
		{"WorkerService.warmHibernate", worker.svc, "warmHibernate"},
		{"WorkerService.handoffRescuer", worker.svc, "handoffRescuer"},
		{"WorkerService.handoffNoteReminder", worker.svc, "handoffNoteReminder"},
		{"WorkerService.autoHandoffDrainer", worker.svc, "autoHandoffDrainer"},
		{"MessagingService.hibernatedWaker", svcs.messaging, "hibernatedWaker"},
		{"SessionService.spawnAttacher", svcs.sessions, "spawnAttacher"},
	} {
		got := reflectFieldValue(tc.target, tc.field)
		if !got.IsValid() {
			t.Fatalf("%s is invalid or nil", tc.name)
		}
		if got.Pointer() != wantPtr {
			t.Fatalf("%s = %#x, want single orchestration instance %#x", tc.name, got.Pointer(), wantPtr)
		}
	}
}
