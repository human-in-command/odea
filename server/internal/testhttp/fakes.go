package testhttp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"sync"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type RecordingEventBus struct {
	Mu       sync.Mutex
	Channels []string
	Events   []ports.Event
}

func (b *RecordingEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	b.Channels = append(b.Channels, channel)
	b.Events = append(b.Events, ev)
	return nil
}

func (b *RecordingEventBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, ports.ErrUnsupported
}

func (b *RecordingEventBus) HasChannel(ch string) bool {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	for _, c := range b.Channels {
		if c == ch {
			return true
		}
	}
	return false
}

type memReadSeekCloser struct {
	*bytes.Reader
}

func (memReadSeekCloser) Close() error { return nil }

type MemObjectStore struct {
	mu        sync.Mutex
	data      map[string][]byte
	encrypted map[string]bool
}

func (m *MemObjectStore) Put(_ context.Context, key, contentType string, _ int64, body io.Reader) (ports.ObjectMeta, error) {
	return m.putObject(key, contentType, body, false)
}

func (m *MemObjectStore) PutEncrypted(_ context.Context, key string, _ int64, body io.Reader) (ports.ObjectMeta, error) {
	return m.putObject(key, "application/octet-stream", body, true)
}

func (m *MemObjectStore) putObject(key, contentType string, body io.Reader, encrypted bool) (ports.ObjectMeta, error) {
	raw, err := io.ReadAll(body)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	sum := sha256.Sum256(raw)
	m.mu.Lock()
	m.data[key] = raw
	if m.encrypted == nil {
		m.encrypted = make(map[string]bool)
	}
	m.encrypted[key] = encrypted
	m.mu.Unlock()
	return ports.ObjectMeta{
		Key:         key,
		ContentType: contentType,
		SizeBytes:   int64(len(raw)),
		SHA256:      hex.EncodeToString(sum[:]),
		Encrypted:   encrypted,
	}, nil
}

func (m *MemObjectStore) Get(_ context.Context, key string) (io.ReadCloser, ports.ObjectMeta, error) {
	m.mu.Lock()
	raw, ok := m.data[key]
	enc := m.encrypted[key]
	m.mu.Unlock()
	if !ok {
		return nil, ports.ObjectMeta{}, domain.ErrNotFound
	}
	return memReadSeekCloser{bytes.NewReader(raw)}, ports.ObjectMeta{Key: key, SizeBytes: int64(len(raw)), Encrypted: enc}, nil
}

func (m *MemObjectStore) Head(_ context.Context, key string) (ports.ObjectMeta, error) {
	m.mu.Lock()
	raw, ok := m.data[key]
	enc := m.encrypted[key]
	m.mu.Unlock()
	if !ok {
		return ports.ObjectMeta{}, domain.ErrNotFound
	}
	return ports.ObjectMeta{Key: key, SizeBytes: int64(len(raw)), Encrypted: enc}, nil
}

func (m *MemObjectStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	delete(m.data, key)
	delete(m.encrypted, key)
	m.mu.Unlock()
	return nil
}

func (m *MemObjectStore) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	m.mu.Lock()
	enc := m.encrypted[key]
	m.mu.Unlock()
	if enc {
		return "", ports.ErrPresignEncrypted
	}
	return "", ports.ErrUnsupported
}

type NoopTxManager struct{}

func (NoopTxManager) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (NoopTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type FakeAuthRepo struct {
	Sessions map[string]struct {
		Session domain.UISession
		Account domain.User
	}
}

func (f *FakeAuthRepo) CountUsers(context.Context) (int64, error) { return 1, nil }

func (f *FakeAuthRepo) CreateUser(context.Context, domain.User) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func (f *FakeAuthRepo) GetUserByID(context.Context, int64) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func (f *FakeAuthRepo) GetUserByLogin(context.Context, string) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func (f *FakeAuthRepo) GetUserByEmail(context.Context, string) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func (f *FakeAuthRepo) GetSoleActivePerson(context.Context) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func (f *FakeAuthRepo) UpdateUserProfile(context.Context, int64, *string, *string) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}

func (f *FakeAuthRepo) CreateOrganization(context.Context, string) (domain.Organization, error) {
	return domain.Organization{}, domain.ErrNotFound
}

func (f *FakeAuthRepo) CreateMembership(context.Context, int64, int64, string) error { return nil }

func (f *FakeAuthRepo) CreateTeam(context.Context, int64, string, bool) (domain.Team, error) {
	return domain.Team{}, domain.ErrNotFound
}

func (f *FakeAuthRepo) AddTeamMember(context.Context, int64, int64) error { return nil }

func (f *FakeAuthRepo) RecordAdminEntries(context.Context, []domain.AuditLogEntry) error { return nil }

func (f *FakeAuthRepo) UpsertCodeAuthFactor(context.Context, int64, []byte) error { return nil }

func (f *FakeAuthRepo) GetCodeAuthFactor(context.Context, int64) ([]byte, error) {
	return nil, domain.ErrNotFound
}

func (f *FakeAuthRepo) CreateUISession(context.Context, domain.UISession) error { return nil }

func (f *FakeAuthRepo) DeleteUISessionByTokenHash(_ context.Context, tokenHash string) error {
	delete(f.Sessions, tokenHash)
	return nil
}

func (f *FakeAuthRepo) RecordUILogin(context.Context, *int64, bool, string, string, string, string) error {
	return nil
}

func (f *FakeAuthRepo) GetUISessionByTokenHash(_ context.Context, tokenHash string) (domain.UISession, domain.User, error) {
	entry, ok := f.Sessions[tokenHash]
	if !ok {
		return domain.UISession{}, domain.User{}, domain.ErrNotFound
	}
	return entry.Session, entry.Account, nil
}

type MemEventBus struct {
	mu   sync.Mutex
	subs map[string]map[*MemSub]struct{}
}

func (b *MemEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ev.Channel == "" {
		ev.Channel = channel
	}
	for sub := range b.subs[channel] {
		select {
		case sub.ch <- ev:
		default:
		}
	}
	return nil
}

func (b *MemEventBus) Subscribe(_ context.Context, channels ...string) (ports.Subscription, error) {
	sub := &MemSub{
		bus:      b,
		channels: append([]string(nil), channels...),
		ch:       make(chan ports.Event, 16),
	}
	b.mu.Lock()
	for _, ch := range channels {
		if b.subs[ch] == nil {
			b.subs[ch] = make(map[*MemSub]struct{})
		}
		b.subs[ch][sub] = struct{}{}
	}
	b.mu.Unlock()
	return sub, nil
}

type MemSub struct {
	bus      *MemEventBus
	channels []string
	ch       chan ports.Event
	once     sync.Once
}

func (s *MemSub) Events() <-chan ports.Event { return s.ch }

func (s *MemSub) Close() error {
	s.once.Do(func() {
		s.bus.mu.Lock()
		for _, ch := range s.channels {
			delete(s.bus.subs[ch], s)
			if len(s.bus.subs[ch]) == 0 {
				delete(s.bus.subs, ch)
			}
		}
		s.bus.mu.Unlock()
		close(s.ch)
	})
	return nil
}

func NewMemObjectStore() *MemObjectStore {
	return &MemObjectStore{
		data:      make(map[string][]byte),
		encrypted: make(map[string]bool),
	}
}

func NewMemEventBus() *MemEventBus {
	return &MemEventBus{subs: make(map[string]map[*MemSub]struct{})}
}
