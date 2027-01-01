package postgres

import (
	"context"
	"fmt"
)

func moveStructureObservations(ctx context.Context, querier Querier, from, into int64) error {
	if _, err := querier.Exec(ctx, `UPDATE structure_observations SET author_lineage_id = $2 WHERE author_lineage_id = $1`, from, into); err != nil {
		return fmt.Errorf("move the observations of lineage %d to lineage %d: %w", from, into, err)
	}
	return nil
}
