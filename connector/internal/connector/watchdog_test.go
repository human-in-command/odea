package connector

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/machine"
)

type memoryRoundTripper func(*http.Request) (*http.Response, error)

func (f memoryRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLoopWatchdogTicksWhileHealthyAndStopsWhenWedged(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	var sent []string
	watchdog := newLoopWatchdog(60*time.Second, func(state string) error {
		sent = append(sent, state)
		return nil
	}, func() time.Time { return now })

	now = now.Add(40 * time.Second)
	if !watchdog.tick() {
		t.Fatal("expected watchdog tick after 40s long-poll")
	}
	watchdog.beat()
	now = now.Add(60 * time.Second)
	if !watchdog.tick() {
		t.Fatal("expected watchdog tick during 60s offline backoff")
	}

	now = now.Add(31 * time.Second)
	if watchdog.tick() {
		t.Fatal("expected wedged loop to stop sending WATCHDOG=1")
	}
	if len(sent) != 2 || sent[0] != "WATCHDOG=1" || sent[1] != "WATCHDOG=1" {
		t.Fatalf("unexpected watchdog notifications: %v", sent)
	}
}

func TestRunLoopNotifiesReadyBeforeNetworkAndDrivesWatchdog(t *testing.T) {
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()

	reqStarted := make(chan struct{}, 1)
	releaseReq := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseReq) }) }
	defer release()

	api.Transport.RegisterProtocol("memory", memoryRoundTripper(func(r *http.Request) (*http.Response, error) {
		select {
		case reqStarted <- struct{}{}:
		default:
		}
		<-releaseReq
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":"stopping"}`)),
		}, nil
	}))

	var mu sync.Mutex
	var notes []string
	readyCh := make(chan struct{})
	watchdogCh := make(chan struct{}, 4)

	conn := New(&config.MachineConfig{URL: "memory://odea"}, "tok", machine.LocalePath(), func(string) {})
	conn.Tools = nil
	conn.Catalog = nil
	conn.discoveredAt = time.Now()
	conn.WatchdogInterval = 100 * time.Millisecond
	conn.Notify = func(state string) error {
		mu.Lock()
		notes = append(notes, state)
		mu.Unlock()
		switch state {
		case "READY=1":
			select {
			case <-readyCh:
			default:
				close(readyCh)
			}
		case "WATCHDOG=1":
			select {
			case watchdogCh <- struct{}{}:
			default:
			}
		}
		return nil
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		conn.runLoop(stop)
		close(done)
	}()

	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("READY=1 was not emitted before network call")
	}
	select {
	case <-reqStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("expected loop to issue actions request")
	}
	select {
	case <-watchdogCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected WATCHDOG=1 tick while loop is alive")
	}

	close(stop)
	release()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runLoop did not exit after stop")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(notes) == 0 || notes[0] != "READY=1" {
		t.Fatalf("expected READY=1 first, got %v", notes)
	}
}
