package postgres

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.CrewDocumentRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ListCrewDocuments(ctx context.Context, crewID int64) (map[domain.PlanDocumentKey]int64, error) {
	documents := map[domain.PlanDocumentKey]int64{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var key string
		var documentID int64
		if err := rows.Scan(&key, &documentID); err != nil {
			return err
		}
		documents[domain.PlanDocumentKey(key)] = documentID
		return nil
	}, `SELECT document_key, document_id FROM crew_documents WHERE crew_id = $1`, crewID); err != nil {
		return nil, fmt.Errorf("list the documents of crew %d: %w", crewID, err)
	}
	return documents, nil
}

func (r *CrewRepo) SaveCrewDocuments(ctx context.Context, crewID int64, documents map[domain.PlanDocumentKey]int64) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `DELETE FROM crew_documents WHERE crew_id = $1`, crewID); err != nil {
		return fmt.Errorf("clear the documents of crew %d: %w", crewID, err)
	}
	for _, key := range slices.Sorted(maps.Keys(documents)) {
		if _, err := querier.Exec(ctx, `
			INSERT INTO crew_documents (crew_id, document_key, document_id) VALUES ($1, $2, $3)
		`, crewID, string(key), documents[key]); err != nil {
			return fmt.Errorf("name document %d in crew %d: %w", documents[key], crewID, err)
		}
	}
	return nil
}
