package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"odea/server/internal/domain"
)

type fakeSanitizeQuerier struct {
	metaRows []systemMsgAgentMeta
}

func (f *fakeSanitizeQuerier) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (f *fakeSanitizeQuerier) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "a.name, m.name") && strings.Contains(sql, "FROM agents a") {
		return &fakeAgentMetaRows{rows: f.metaRows, idx: -1}, nil
	}
	return nil, errors.New("unused query in unit stub")
}

func (f *fakeSanitizeQuerier) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

type fakeAgentMetaRows struct {
	pgx.Rows
	rows []systemMsgAgentMeta
	idx  int
}

func (r *fakeAgentMetaRows) Next() bool {
	r.idx++
	return r.idx < len(r.rows)
}

func (r *fakeAgentMetaRows) Scan(dest ...any) error {
	row := r.rows[r.idx]
	*(dest[0].(*int64)) = row.id
	*(dest[1].(*string)) = row.name
	*(dest[2].(*string)) = row.machine
	*(dest[3].(*string)) = row.agentType
	*(dest[4].(*int64)) = row.ownerID
	*(dest[5].(*string)) = row.ownerName
	return nil
}

func (r *fakeAgentMetaRows) Close() {}
func (r *fakeAgentMetaRows) Err() error {
	return nil
}

func TestSanitizeDeliverySystemMessages_MasksForeignBreadcrumbAndKeepsSameOwner(t *testing.T) {
	q := &fakeSanitizeQuerier{
		metaRows: []systemMsgAgentMeta{
			{
				id:        42,
				name:      "private-lab-gemini",
				machine:   "alice-laptop",
				agentType: "gemini",
				ownerID:   100,
				ownerName: "Alice",
			},
		},
	}

	rawLine := "private-lab-gemini@alice-laptop left thread #1 without answering 1 request(s)"
	makeItems := func() []domain.DeliveryItem {
		return []domain.DeliveryItem{
			{
				Kind:           string(domain.DeliveryItemKindBreadcrumb),
				BreadcrumbID:   8,
				BreadcrumbKind: string(domain.BreadcrumbKindSignal),
				ThreadID:       1,
				AuthorAgentID:  42,
				Content:        rawLine,
			},
		}
	}

	// Third-party viewer (owner 200 != 100): private folder and machine must be masked.
	foreignItems := makeItems()
	sanitizeDeliverySystemMessages(context.Background(), q, 200, foreignItems, nil)
	gotForeign := foreignItems[0].Content
	for _, secret := range []string{"private-lab-gemini", "private-lab", "alice-laptop"} {
		if strings.Contains(gotForeign, secret) {
			t.Fatalf("foreign breadcrumb leaked %q: %q", secret, gotForeign)
		}
	}
	if !strings.Contains(gotForeign, "left thread #1 without answering 1 request(s)") {
		t.Fatalf("foreign breadcrumb lost action text: %q", gotForeign)
	}
	if !strings.Contains(gotForeign, "agent of Alice") {
		t.Fatalf("expected public name in foreign breadcrumb, got %q", gotForeign)
	}

	// Same-owner viewer (owner 100 == 100): handle stays intact.
	sameOwnerItems := makeItems()
	sanitizeDeliverySystemMessages(context.Background(), q, 100, sameOwnerItems, nil)
	if sameOwnerItems[0].Content != rawLine {
		t.Fatalf("same-owner breadcrumb = %q, want %q", sameOwnerItems[0].Content, rawLine)
	}
}
