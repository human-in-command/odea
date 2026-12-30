package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

type countingTransport struct{ requests int }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.requests++
	return nil, errors.New("no network in tests")
}

type freeLocks struct{ workerports.LockRepository }

func (freeLocks) WithAdvisoryLock(ctx context.Context, _ int64, fn func(context.Context) error) (bool, error) {
	return true, fn(ctx)
}

type volatileStore struct {
	ports.PresenceStore
	ports.ExpiryPurger
	values map[string][]byte
}

func (v volatileStore) SetKV(_ context.Context, key string, value []byte, _ time.Duration) error {
	v.values[key] = value
	return nil
}

func (v volatileStore) GetKV(_ context.Context, key string) ([]byte, bool, error) {
	value, ok := v.values[key]
	return value, ok, nil
}

func (v volatileStore) GetAndDeleteKV(ctx context.Context, key string) ([]byte, bool, error) {
	return v.GetKV(ctx, key)
}

func TestUpdateCheckAsksOnlyWhenTurnedOn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		transport := &countingTransport{}
		shared := volatileStore{values: map[string][]byte{}}
		clk := ports.NewFakeClock(time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC))
		worker := workerapp.NewService(nil, workerapp.Stores{Locks: freeLocks{}}, nil, shared, clk, nil, workerapp.DefaultConfig())
		svc := wireUpdateCheck(worker, enabled, &http.Client{Transport: transport}, shared, clk, "1.3.0")

		_, tickErr := worker.RunUpdateCheckTick(context.Background())
		status, err := svc.Status(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !enabled && (transport.requests != 0 || tickErr != nil || status.State != domain.UpdateCheckDisabled) {
			t.Fatalf("off: %d requests, %v, state %q", transport.requests, tickErr, status.State)
		}
		if enabled && (transport.requests != 1 || tickErr == nil || status.State != domain.UpdateCheckUnavailable) {
			t.Fatalf("on: %d requests, %v, state %q", transport.requests, tickErr, status.State)
		}
	}
}

func TestUpdateCheckSettingIsOffByDefault(t *testing.T) {
	for raw, want := range map[string]bool{"": false, "false": false, "true": true, "1": true} {
		cfg, err := parseConfig(nil, func(key string) string {
			if key == "ODEA_UPDATE_CHECK" {
				return raw
			}
			return ""
		})
		if err != nil || cfg.UpdateCheck != want {
			t.Fatalf("ODEA_UPDATE_CHECK=%q: %v, %v", raw, cfg.UpdateCheck, err)
		}
	}
}
