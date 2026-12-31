package orchestration

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const (
	defaultTokenRotationPeriod = 7 * 24 * time.Hour
	quotaBackoffBase           = 10 * time.Minute
	quotaBackoffCap            = time.Hour
	quotaReadSlotDuration      = 2 * time.Minute
	// quotaReadBackoffKey is the capabilities key of the pause between two meter
	// readings, kept apart from the account pause (#942).
	quotaReadBackoffKey = domain.QuotaReadBackoffKey
)

type quotaReadSlot struct {
	machine string
	until   time.Time
}

type quotaReadSlots struct {
	mu   sync.Mutex
	held map[int64]quotaReadSlot
}

func newQuotaReadSlots() *quotaReadSlots {
	return &quotaReadSlots{held: make(map[int64]quotaReadSlot)}
}

func (q *quotaReadSlots) FreeUp(accountID int64) {
	if q == nil {
		return
	}
	q.mu.Lock()
	delete(q.held, accountID)
	q.mu.Unlock()
}

// Next returns when the calling machine may read this account again:
// - allowed if it is in the future;
// - otherwise the end of another machine's active read slot if held;
// - otherwise, if request is true, grants a 2-minute slot to this machine and returns allowed (past or nil).
func (q *quotaReadSlots) Next(accountID int64, machine string, allowed *time.Time, now time.Time, request bool) *time.Time {
	if allowed != nil && allowed.After(now) {
		t := *allowed
		return &t
	}
	if q == nil {
		return allowed
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if h, ok := q.held[accountID]; ok && h.until.After(now) && h.machine != machine {
		t := h.until
		return &t
	}
	if request {
		q.held[accountID] = quotaReadSlot{machine: machine, until: now.Add(quotaReadSlotDuration)}
	}
	return allowed
}

func (q *quotaReadSlots) Holds(accountID int64, machine string, now time.Time) bool {
	if q == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	slot, ok := q.held[accountID]
	return ok && slot.machine == machine && slot.until.After(now)
}

type quotaBackoffState struct {
	N     int
	Until time.Time
}

func quotaBackoffDelay(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	d := quotaBackoffBase
	for i := 1; i < n; i++ {
		if d >= quotaBackoffCap {
			break
		}
		d *= 2
	}
	if d > quotaBackoffCap {
		return quotaBackoffCap
	}
	return d
}

func advanceQuotaBackoff(prev *quotaBackoffState, now time.Time) quotaBackoffState {
	n := 0
	if prev != nil && prev.N > 0 {
		n = prev.N
	}
	n++
	return quotaBackoffState{
		N:     n,
		Until: now.Add(quotaBackoffDelay(n)),
	}
}

// readQuotaBackoff reads the pause between two meter readings. It reads its own
// key only: a `backoff` left by a previous version, or written by a refusal,
// belongs to the account and never delays nor excuses a reading (#942).
func readQuotaBackoff(caps []byte) *quotaBackoffState {
	stored := domain.ReadCapabilities(caps).ReadBackoff
	if stored == nil {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, stored.Until)
	if err != nil {
		return nil
	}
	return &quotaBackoffState{N: max(stored.N, 0), Until: parsed.UTC()}
}

// writeQuotaBackoff writes or removes the reading pause, leaving every other
// capability key alone: the account pause (`backoff`) belongs to
// domain.WriteAccountBackoff, and a successful reading says nothing of the
// account's ability to work (#942).
func writeQuotaBackoff(caps []byte, st *quotaBackoffState) []byte {
	root := make(map[string]json.RawMessage)
	if len(caps) > 0 {
		_ = json.Unmarshal(caps, &root)
	}
	if root == nil {
		root = make(map[string]json.RawMessage)
	}
	if st == nil {
		delete(root, quotaReadBackoffKey)
	} else {
		entry, err := json.Marshal(apiv3.StoredBackoff{N: st.N, Until: st.Until.UTC().Format(time.RFC3339Nano)})
		if err != nil {
			return caps
		}
		root[quotaReadBackoffKey] = entry
	}
	b, err := json.Marshal(root)
	if err != nil {
		return caps
	}
	return b
}

// isQuotaRateLimited reports whether a failed quota reading was refused for its
// rate. The structured code decides; the text only speaks for a connector that
// sends no code, as a reason may mention 429 without being one.
func isQuotaRateLimited(code, errText string) bool {
	if strings.TrimSpace(code) != "" {
		return apiv3.NormalizeQuotaReadCode(code) == apiv3.QuotaReadRateLimited
	}
	return isQuotaRateLimitError(errText)
}

func isQuotaRateLimitError(errText string) bool {
	s := strings.ToLower(strings.TrimSpace(errText))
	if s == "" {
		return false
	}
	return strings.Contains(s, "(429)") || strings.Contains(s, " 429") || strings.Contains(s, "too many requests") || strings.Contains(s, "trop de requ")
}

func effectiveQuotaInterval(provider string, usage5h *float64) time.Duration {
	return domain.QuotaReadInterval(provider, usage5h)
}

func nextQuotaReading(lastMeasured *time.Time, backoffUntil *time.Time, provider string, usage5h *float64) *time.Time {
	delay := effectiveQuotaInterval(provider, usage5h)
	var best *time.Time
	if lastMeasured != nil && !lastMeasured.IsZero() {
		t := lastMeasured.UTC().Add(delay)
		best = &t
	}
	if backoffUntil != nil && !backoffUntil.IsZero() {
		t := backoffUntil.UTC()
		if best == nil || t.After(*best) {
			best = &t
		}
	}
	return best
}
