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
	if svcs.handoffs == nil {
		t.Fatal("newServices returned nil handoff service")
	}
	worker := newWorker(cfg, clk, logger, nil, repos, svcs, st)
	workerSvc := worker.svc
	if workerSvc == nil {
		t.Fatal("newWorker returned nil worker service")
	}
	deps := newHTTPDependencies(cfg, clk, logger, context.Background(), nil, false, nil, nil, repos, svcs, worker, st, buildInfo{version: "test", commit: "test"})

	orchestrationPtr := reflect.ValueOf(svcs.orchestration).Pointer()
	handoffsPtr := reflect.ValueOf(svcs.handoffs).Pointer()
	if deps.Orchestration != svcs.orchestration {
		t.Fatalf("httpapi.Dependencies.Orchestration = %p, want %p", deps.Orchestration, svcs.orchestration)
	}
	if deps.Handoffs != svcs.handoffs {
		t.Fatalf("httpapi.Dependencies.Handoffs = %p, want %p", deps.Handoffs, svcs.handoffs)
	}

	// In-memory state lives directly on that single *orchestrationapp.Service instance.
	if quotaSlots := reflectFieldValue(svcs.orchestration, "quotaSlots"); !quotaSlots.IsValid() || quotaSlots.IsNil() {
		t.Fatal("orchestration service quotaSlots is nil")
	}
	if f := reflectFieldValue(svcs.handoffs, "autoRefusalUntil"); !f.IsValid() {
		t.Fatal("handoff service missing expected in-memory state field \"autoRefusalUntil\"")
	}
	if deps.Runtime != svcs.runtime {
		t.Fatalf("httpapi.Dependencies.Runtime = %p, want %p", deps.Runtime, svcs.runtime)
	}
	if f := reflectFieldValue(svcs.runtime, "reconnectCodes"); !f.IsValid() {
		t.Fatal("runtime service missing expected in-memory state field \"reconnectCodes\"")
	}

	for _, tc := range []struct {
		name   string
		target any
		field  string
		want   uintptr
	}{
		{"OrchestrationService.handoffs", svcs.orchestration, "handoffs", handoffsPtr},
		{"HandoffService.launches", svcs.handoffs, "launches", orchestrationPtr},
		{"RuntimeService.handoffs", svcs.runtime, "handoffs", handoffsPtr},
		{"RuntimeService.launches", svcs.runtime, "launches", orchestrationPtr},
		{"WorkerService.warmHibernate", worker.svc, "warmHibernate", handoffsPtr},
		{"WorkerService.launches", worker.svc, "launches", orchestrationPtr},
		{"WorkerService.handoffRescuer", worker.svc, "handoffRescuer", handoffsPtr},
		{"WorkerService.handoffNoteReminder", worker.svc, "handoffNoteReminder", handoffsPtr},
		{"WorkerService.autoHandoffDrainer", worker.svc, "autoHandoffDrainer", handoffsPtr},
		{"MessagingService.hibernatedWaker", svcs.messaging, "hibernatedWaker", handoffsPtr},
		{"SessionService.spawnAttacher", svcs.sessions, "spawnAttacher", orchestrationPtr},
	} {
		got := reflectFieldValue(tc.target, tc.field)
		if !got.IsValid() {
			t.Fatalf("%s is invalid or nil", tc.name)
		}
		if got.Pointer() != tc.want {
			t.Fatalf("%s = %#x, want the single instance %#x", tc.name, got.Pointer(), tc.want)
		}
	}
}
