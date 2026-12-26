package gemini

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func TestDeliveryRetryTimerDeduplicatedAndCancelledOnClose(t *testing.T) {
	backupResume := resumeWait
	resumeWait = time.Hour
	t.Cleanup(func() { resumeWait = backupResume })

	a := trialAgent(t)
	c := &conversation{Key: "k-timer", Job: "k-timer", awaitsFirst: true, inACPTurn: true}
	a.retain(c)
	l := &agentDelivery{tool: a, key: c.Key}
	a.deliveries.Keep(c.Key, l)

	for i := range 10 {
		if err := l.Deliver("msg", &contract.DeliveryMessage{ID: fmt.Sprintf("m-%d", i), Thread: "1"}); err != nil {
			t.Fatal(err)
		}
	}
	a.jobs.Wait()

	l.mu.Lock()
	firstTimer := l.retryTimer
	l.mu.Unlock()
	if firstTimer == nil {
		t.Fatal("expected single retryTimer to be armed while conversation is busy")
	}

	// Triggering additional pushes while busy must not replace or multiply the timer.
	for range 5 {
		l.restart()
	}
	a.jobs.Wait()

	l.mu.Lock()
	sameTimer := l.retryTimer == firstTimer
	l.mu.Unlock()
	if !sameTimer {
		t.Fatal("expected existing retryTimer to be reused without churn")
	}

	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	l.mu.Lock()
	afterClose := l.retryTimer
	closed := l.closed
	l.mu.Unlock()
	if !closed || afterClose != nil {
		t.Fatalf("Close must stop and clear retryTimer: closed=%v timer=%v", closed, afterClose)
	}
}

func TestDeliveryAcksTwoGenerationSlidingEviction(t *testing.T) {
	a := trialAgent(t)
	c := &conversation{Key: "k-acks", Job: "k-acks", awaitsFirst: true}
	a.retain(c)
	l := &agentDelivery{tool: a, key: c.Key}
	defer l.Close()

	// Fill first generation (1..512) then spill 100 more into current generation.
	for i := 1; i <= ackGenerationSize+100; i++ {
		l.markEntered([]string{fmt.Sprintf("id-%d", i)})
	}
	l.mu.Lock()
	curLen := len(l.acks)
	prevLen := len(l.acksPrev)
	stillHasOld := l.isAckedLocked("id-1")
	stillHasBoundary := l.isAckedLocked(fmt.Sprintf("id-%d", ackGenerationSize))
	stillHasNew := l.isAckedLocked(fmt.Sprintf("id-%d", ackGenerationSize+100))
	l.mu.Unlock()

	if prevLen != ackGenerationSize || curLen != 100 {
		t.Fatalf("unexpected generation sizes: prev=%d cur=%d", prevLen, curLen)
	}
	if !stillHasOld || !stillHasBoundary || !stillHasNew {
		t.Fatalf("expected two-generation retention without abrupt wipe: old=%v boundary=%v new=%v",
			stillHasOld, stillHasBoundary, stillHasNew)
	}

	// Duplicate Deliver of an ID from prev generation must still be deduplicated.
	if err := l.Deliver("dup", &contract.DeliveryMessage{ID: "id-1", Thread: "1"}); err != nil {
		t.Fatal(err)
	}
	l.mu.Lock()
	queued := len(l.file)
	l.mu.Unlock()
	if queued != 0 {
		t.Fatalf("duplicate ID in prev generation must not be queued, got %d", queued)
	}

	// Pushing another full generation evicts gen 1 while keeping gen 2 intact.
	for i := ackGenerationSize + 101; i <= 2*ackGenerationSize+1; i++ {
		l.markEntered([]string{fmt.Sprintf("id-%d", i)})
	}
	l.mu.Lock()
	evictedGen1 := !l.isAckedLocked("id-1")
	keptGen2 := l.isAckedLocked(fmt.Sprintf("id-%d", ackGenerationSize+1))
	l.mu.Unlock()
	if !evictedGen1 || !keptGen2 {
		t.Fatalf("expected sliding eviction of oldest generation only: evictedGen1=%v keptGen2=%v",
			evictedGen1, keptGen2)
	}
}

func TestDeliveryTimerAndAcksConcurrentRaceFree(t *testing.T) {
	backupResume := resumeWait
	resumeWait = 5 * time.Millisecond
	t.Cleanup(func() { resumeWait = backupResume })

	a := trialAgent(t)
	c := &conversation{Key: "k-deliv-race", Job: "k-deliv-race", awaitsFirst: true, inACPTurn: true}
	a.retain(c)
	l := &agentDelivery{tool: a, key: c.Key}
	a.deliveries.Keep(c.Key, l)

	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := range 200 {
				id := fmt.Sprintf("w%d-%d", worker, i)
				_ = l.Deliver("msg", &contract.DeliveryMessage{ID: id, Thread: "1"})
				if i%3 == 0 {
					l.confirmACPEntry([]string{id})
				}
			}
		}(w)
	}
	wg.Wait()
	_ = l.Close()
	a.jobs.Wait()
}
