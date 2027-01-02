package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	contentports "odea/server/internal/ports/content"
	"odea/server/internal/reqcache"
)

const (
	deckFactSelfAgents  = "self_agents"
	deckFactToReview    = "to_review"
	deckFactNews        = "news"
	deckFactThreads     = "threads"
	deckFactTurnBlocks  = "turn_blocks"
	deckFactTurnRemarks = "turn_remarks"
)

type deckRowSource interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

type deckFactSource struct {
	name    string
	columns int
	sql     string
}

func deckFactSources() []deckFactSource {
	return []deckFactSource{
		{deckFactSelfAgents, 1, humanSelfAgentsSQL("$1")},
		{deckFactToReview, 11, deckToReviewSQL("$2")},
		{deckFactNews, 5, deckNewsSQL("$1", "$2", "$3", "$4", "$5")},
		{deckFactThreads, 12, visibleDeckThreadsSQL("$1", "$2")},
		{deckFactTurnBlocks, deckTurnBlocksColumnCount, deckTurnBlocksSQL("$2")},
		{deckFactTurnRemarks, 6, deckTurnRemarksSQL("$2")},
	}
}

func deckFactsQuery() string {
	sources := deckFactSources()
	parts := make([]string, len(sources))
	for i, s := range sources {
		columns := make([]string, s.columns)
		for c := range columns {
			columns[c] = fmt.Sprintf("c%d", c)
		}
		list := strings.Join(columns, ", ")
		parts[i] = fmt.Sprintf("(SELECT jsonb_agg(jsonb_build_array(%s)) FROM (%s) AS f%d(%s))", list, s.sql, i, list)
	}
	return "SELECT " + strings.Join(parts, ",\n")
}

func (r *ContentRepo) preloadDeckInboxFacts(ctx context.Context, userID int64, rows []contentports.DeckInboxQueryRow) {
	facts := reqcache.DeckInboxFrom(ctx)
	if facts == nil || len(rows) == 0 {
		return
	}
	if err := r.loadDeckInboxFacts(ctx, facts, userID, rows); err != nil {
		slog.WarnContext(ctx, "deck inbox facts read one by one", "error", err)
	}
}

func (r *ContentRepo) loadDeckInboxFacts(ctx context.Context, facts *reqcache.DeckInboxFacts, userID int64, rows []contentports.DeckInboxQueryRow) error {
	ids := make([]int64, 0, len(rows))
	wanted := make(map[int64]bool, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		wanted[row.ID] = true
	}
	sources := deckFactSources()
	raw := make([][]byte, len(sources))
	targets := make([]any, len(sources))
	for i := range raw {
		targets[i] = &raw[i]
	}
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, deckFactsQuery(), userID, ids,
		string(contentports.DeckNewsAdd), string(contentports.DeckNewsMod), string(contentports.DeckNewsRemark),
	).Scan(targets...)
	if err != nil {
		return fmt.Errorf("query deck inbox facts: %w", err)
	}
	decoded := make(map[string][][]json.RawMessage, len(sources))
	for i, s := range sources {
		if len(raw[i]) == 0 {
			continue
		}
		var list [][]json.RawMessage
		if err := json.Unmarshal(raw[i], &list); err != nil {
			return fmt.Errorf("decode deck inbox %s: %w", s.name, err)
		}
		decoded[s.name] = list
	}
	facts.Loaded, facts.UserID, facts.DeckIDs, facts.Sources = true, userID, wanted, decoded
	facts.PreviewBlocks, facts.PrepBlocks = nil, nil
	return nil
}

func deckFactsCover(facts *reqcache.DeckInboxFacts, deckIDs []int64) bool {
	for _, id := range deckIDs {
		if !facts.DeckIDs[id] {
			return false
		}
	}
	return true
}

func (r *ContentRepo) deckRows(ctx context.Context, source string, deckColumn int, deckIDs []int64, query string, args ...any) (deckRowSource, error) {
	if facts := reqcache.DeckInboxFrom(ctx); facts != nil && facts.Loaded {
		if rows, ok := loadedDeckRows(facts, source, deckColumn, deckIDs); ok {
			return rows, nil
		}
	}
	return r.queryDeckRows(ctx, query, args...)
}

func (r *ContentRepo) viewerDeckRows(ctx context.Context, userID int64, source string, deckColumn int, deckIDs []int64, query string, args ...any) (deckRowSource, error) {
	if facts := reqcache.DeckInboxFrom(ctx); facts != nil && facts.UserID != userID {
		return r.queryDeckRows(ctx, query, args...)
	}
	return r.deckRows(ctx, source, deckColumn, deckIDs, query, args...)
}

func (r *ContentRepo) queryDeckRows(ctx context.Context, query string, args ...any) (deckRowSource, error) {
	return asDeckRows(QuerierFromContext(ctx, r.pool).Query(ctx, query, args...))
}

func asDeckRows(rows pgx.Rows, err error) (deckRowSource, error) {
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func loadedDeckRows(facts *reqcache.DeckInboxFacts, source string, deckColumn int, deckIDs []int64) (*loadedRows, bool) {
	asked := make(map[int64]bool, len(deckIDs))
	for _, id := range deckIDs {
		if !facts.DeckIDs[id] {
			return nil, false
		}
		asked[id] = true
	}
	out := &loadedRows{at: -1}
	for _, row := range facts.Sources[source] {
		if deckColumn >= 0 {
			var id int64
			if err := json.Unmarshal(row[deckColumn], &id); err != nil {
				return nil, false
			}
			if !asked[id] {
				continue
			}
		}
		out.rows = append(out.rows, row)
	}
	return out, true
}

type loadedRows struct {
	rows [][]json.RawMessage
	at   int
}

func (l *loadedRows) Next() bool {
	l.at++
	return l.at < len(l.rows)
}

func (l *loadedRows) Scan(dest ...any) error {
	row := l.rows[l.at]
	if len(dest) != len(row) {
		return fmt.Errorf("scan %d columns into %d values", len(row), len(dest))
	}
	for i, target := range dest {
		if err := scanJSONColumn(row[i], target); err != nil {
			return fmt.Errorf("scan column %d: %w", i, err)
		}
	}
	return nil
}

func (l *loadedRows) Err() error { return nil }

func (l *loadedRows) Close() {}

// A column is read as the driver reads it: jsonb keeps its text, a time is local.
func scanJSONColumn(raw json.RawMessage, target any) error {
	if bytes, ok := target.(*[]byte); ok {
		*bytes = nil
		if string(raw) != "null" {
			*bytes = []byte(raw)
		}
		return nil
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return err
	}
	switch at := target.(type) {
	case *time.Time:
		*at = at.Local()
	case **time.Time:
		if *at != nil {
			local := (*at).Local()
			*at = &local
		}
	}
	return nil
}
