package postgres

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const (
	maxChannelLen       = 63
	maxNotifyBytes      = 7900
	defaultSubBufSize   = 64
	defaultInitialDelay = 50 * time.Millisecond
	defaultMaxDelay     = 5 * time.Second
)

type eventEnvelope struct {
	Type       string    `json:"type"`
	Payload    []byte    `json:"payload,omitempty"`
	OccurredAt time.Time `json:"occurred_at"`
}

type EventBusOption func(*EventBus)

func WithReconnectBackoff(initial, maxDelay time.Duration) EventBusOption {
	return func(b *EventBus) {
		if initial > 0 {
			b.initialBackoff = initial
		}
		if maxDelay > 0 {
			b.maxBackoff = maxDelay
		}
	}
}

// Subscribing uses one dedicated connection outside the pool, since LISTEN is bound to a session.
type EventBus struct {
	pool           *pgxpool.Pool
	connConfig     *pgx.ConnConfig
	bufSize        int
	initialBackoff time.Duration
	maxBackoff     time.Duration

	rootCtx    context.Context
	rootCancel context.CancelFunc

	mu         sync.RWMutex
	closed     bool
	started    bool
	subsByChan map[string]map[*subscription]struct{}
	allSubs    map[*subscription]struct{}

	syncCh chan chan error

	wakeMu     sync.Mutex
	waitCancel context.CancelFunc

	wg sync.WaitGroup
}

var _ ports.EventBus = (*EventBus)(nil)

// Call Close on shutdown to release the dedicated listener connection.
func NewEventBus(pool *pgxpool.Pool, opts ...EventBusOption) *EventBus {
	rootCtx, rootCancel := context.WithCancel(context.Background())
	var connCfg *pgx.ConnConfig
	if pool != nil && pool.Config() != nil && pool.Config().ConnConfig != nil {
		connCfg = pool.Config().ConnConfig.Copy()
	}
	b := &EventBus{
		pool:           pool,
		connConfig:     connCfg,
		bufSize:        defaultSubBufSize,
		initialBackoff: defaultInitialDelay,
		maxBackoff:     defaultMaxDelay,
		rootCtx:        rootCtx,
		rootCancel:     rootCancel,
		subsByChan:     make(map[string]map[*subscription]struct{}),
		allSubs:        make(map[*subscription]struct{}),
		syncCh:         make(chan chan error, 64),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}
	return b
}

func (b *EventBus) Publish(ctx context.Context, channel string, event ports.Event) error {
	if b == nil || b.pool == nil {
		return fmt.Errorf("postgres eventbus: nil pool")
	}
	if err := validateChannelName(channel); err != nil {
		return err
	}

	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	encoded, err := encodeEventEnvelope(eventEnvelope{
		Type:       event.Type,
		Payload:    event.Payload,
		OccurredAt: occurredAt.UTC(),
	})
	if err != nil {
		return err
	}

	if _, err := b.pool.Exec(ctx, `SELECT pg_notify($1, $2)`, channel, string(encoded)); err != nil {
		return fmt.Errorf("postgres eventbus: notify %q: %w", channel, err)
	}
	return nil
}

// Returns once LISTEN is active on every channel, so a publish after it is not missed.
func (b *EventBus) Subscribe(ctx context.Context, channels ...string) (ports.Subscription, error) {
	if b == nil || b.pool == nil || b.connConfig == nil {
		return nil, fmt.Errorf("postgres eventbus: nil pool or connection config")
	}
	if len(channels) == 0 {
		return nil, fmt.Errorf("postgres eventbus: at least one channel is required: %w", domain.ErrInvalidInput)
	}

	unique := make([]string, 0, len(channels))
	seen := make(map[string]struct{}, len(channels))
	for _, ch := range channels {
		if err := validateChannelName(ch); err != nil {
			return nil, err
		}
		if _, ok := seen[ch]; !ok {
			seen[ch] = struct{}{}
			unique = append(unique, ch)
		}
	}

	sub := &subscription{
		bus:      b,
		channels: unique,
		ch:       make(chan ports.Event, b.bufSize),
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, fmt.Errorf("postgres eventbus: closed")
	}
	if !b.started {
		b.started = true
		b.wg.Add(1)
		go b.runLoop()
	}

	for _, ch := range unique {
		set := b.subsByChan[ch]
		if set == nil {
			set = make(map[*subscription]struct{})
			b.subsByChan[ch] = set
		}
		set[sub] = struct{}{}
	}
	b.allSubs[sub] = struct{}{}
	b.mu.Unlock()

	// Wait even when the channel already has a subscriber: its own LISTEN may
	// still be on its way.
	if err := b.sync(ctx); err != nil {
		_ = sub.Close()
		return nil, err
	}

	stop := context.AfterFunc(ctx, func() {
		_ = sub.Close()
	})
	b.mu.Lock()
	if sub.closed { // connection lost since the sync
		stop()
	} else {
		sub.stopCtx = stop
	}
	b.mu.Unlock()
	return sub, nil
}

func (b *EventBus) Close() error {
	if b == nil {
		return nil
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		b.wg.Wait()
		return nil
	}
	b.closed = true
	b.closeAllLocked()
	b.mu.Unlock()

	b.rootCancel()
	b.wakeWaiter()
	b.wg.Wait()
	return nil
}

func (b *EventBus) sync(ctx context.Context) error {
	done := make(chan error, 1)
	select {
	case b.syncCh <- done:
		b.wakeWaiter()
	case <-ctx.Done():
		return ctx.Err()
	case <-b.rootCtx.Done():
		return fmt.Errorf("postgres eventbus: closed")
	}

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-b.rootCtx.Done():
		return fmt.Errorf("postgres eventbus: closed")
	}
}

func (b *EventBus) wakeWaiter() {
	b.wakeMu.Lock()
	cancel := b.waitCancel
	b.wakeMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (b *EventBus) channelDiff(listening map[string]struct{}) (missing, extra []string) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.subsByChan {
		if _, ok := listening[ch]; !ok {
			missing = append(missing, ch)
		}
	}
	for ch := range listening {
		if _, ok := b.subsByChan[ch]; !ok {
			extra = append(extra, ch)
		}
	}
	return missing, extra
}

// Caller must hold b.mu.
func (b *EventBus) closeAllLocked() {
	for s := range b.allSubs {
		s.closeLocked()
	}
	b.subsByChan = make(map[string]map[*subscription]struct{})
	b.allSubs = make(map[*subscription]struct{})
}

// Events published while the connection is down are lost, so each waiter must read durable state again.
func (b *EventBus) connectionLost() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closeAllLocked()
}

func (b *EventBus) dispatch(channel string, ev ports.Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return
	}
	subs := b.subsByChan[channel]
	for s := range subs {
		if s.closed {
			continue
		}
		select {
		case s.ch <- ev:
		default:
			// At-most-once semantics: drop for slow consumers rather than
			// stalling the shared listener loop.
		}
	}
}

func (b *EventBus) runLoop() {
	defer b.wg.Done()

	attempt := 0
	for {
		if b.rootCtx.Err() != nil {
			b.failPendingSyncs(fmt.Errorf("postgres eventbus: closed"))
			return
		}

		conn, err := pgx.ConnectConfig(b.rootCtx, b.connConfig.Copy())
		if err != nil {
			if b.rootCtx.Err() != nil {
				b.failPendingSyncs(fmt.Errorf("postgres eventbus: closed"))
				return
			}
			delay := backoffDelay(attempt, b.initialBackoff, b.maxBackoff)
			attempt++
			if !sleepContext(b.rootCtx, delay) {
				b.failPendingSyncs(fmt.Errorf("postgres eventbus: closed"))
				return
			}
			continue
		}

		attempt = 0
		b.serveConn(conn)
		b.closeConn(conn)
		b.connectionLost()
	}
}

func (b *EventBus) serveConn(conn *pgx.Conn) {
	listening := make(map[string]struct{})
	if err := b.syncChannels(conn, listening); err != nil {
		return
	}
	for {
		if err := b.drainSyncs(conn, listening); err != nil {
			return
		}
		if b.rootCtx.Err() != nil {
			return
		}

		waitCtx, waitCancel := context.WithCancel(b.rootCtx)
		b.wakeMu.Lock()
		b.waitCancel = waitCancel
		hasPending := len(b.syncCh) > 0
		b.wakeMu.Unlock()

		if hasPending {
			b.clearWaitCancel()
			waitCancel()
			continue
		}

		notif, err := conn.WaitForNotification(waitCtx)
		b.clearWaitCancel()
		waitCancel()

		if err != nil {
			if b.rootCtx.Err() != nil {
				return
			}
			// If waitCtx was cancelled intentionally by wakeWaiter and the
			// connection is still open, loop around to serve sync requests.
			if waitCtx.Err() != nil && !conn.IsClosed() {
				continue
			}
			return
		}

		if notif != nil {
			ev, decErr := decodeEventEnvelope(notif.Channel, []byte(notif.Payload))
			if decErr == nil {
				b.dispatch(notif.Channel, ev)
			}
		}
	}
}

func (b *EventBus) clearWaitCancel() {
	b.wakeMu.Lock()
	b.waitCancel = nil
	b.wakeMu.Unlock()
}

func (b *EventBus) drainSyncs(conn *pgx.Conn, listening map[string]struct{}) error {
	for {
		select {
		case done := <-b.syncCh:
			err := b.syncChannels(conn, listening)
			done <- err
			if err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

// syncChannels is the only place that issues LISTEN and UNLISTEN, always from
// the listener goroutine and from the subscriptions as they are now: the two
// can never be applied in the wrong order.
func (b *EventBus) syncChannels(conn *pgx.Conn, listening map[string]struct{}) error {
	missing, extra := b.channelDiff(listening)
	for _, ch := range missing {
		if _, err := conn.Exec(b.rootCtx, "LISTEN "+ch); err != nil {
			return fmt.Errorf("postgres eventbus: listen %s: %w", ch, err)
		}
		listening[ch] = struct{}{}
	}
	for _, ch := range extra {
		if _, err := conn.Exec(b.rootCtx, "UNLISTEN "+ch); err != nil {
			return fmt.Errorf("postgres eventbus: unlisten %s: %w", ch, err)
		}
		delete(listening, ch)
	}
	return nil
}

func (b *EventBus) failPendingSyncs(err error) {
	for {
		select {
		case done := <-b.syncCh:
			done <- err
		default:
			return
		}
	}
}

func (b *EventBus) closeConn(conn *pgx.Conn) {
	if conn == nil {
		return
	}
	closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = conn.Close(closeCtx)
}
