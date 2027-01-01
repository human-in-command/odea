package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var (
	_ structuresports.StructureRepository = (*StructureRepo)(nil)
	_ structuresports.VersionRepository   = (*StructureRepo)(nil)
	_ structuresports.DocumentRepository  = (*StructureRepo)(nil)
)

type StructureRepo struct {
	pool   *pgxpool.Pool
	crypto contentCrypto
}

func NewStructureRepo(pool *pgxpool.Pool) *StructureRepo {
	return &StructureRepo{pool: pool}
}

func (r *StructureRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *StructureRepo {
	r.crypto.configure(mode, ring)
	return r
}

func (r *StructureRepo) CreateStructure(ctx context.Context, structure domain.StructureRecord, first domain.StructureVersion) (int64, error) {
	var structureID int64
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := querier.QueryRow(txCtx, `
			INSERT INTO structures (owner_user_id, created_at) VALUES ($1, $2) RETURNING id
		`, structure.OwnerUserID, structure.CreatedAt).Scan(&structureID); err != nil {
			return fmt.Errorf("insert structure: %w", err)
		}
		if err := saveStructurePositions(txCtx, querier, structureID, structure.Layout); err != nil {
			return err
		}
		first.StructureID, first.Number = structureID, 1
		return r.insertStructureVersion(txCtx, querier, structure.OwnerUserID, first)
	})
	if err != nil {
		return 0, err
	}
	return structureID, nil
}

func (r *StructureRepo) GetStructure(ctx context.Context, ownerUserID, structureID int64) (domain.StructureRecord, error) {
	found, err := r.listStructures(ctx, ownerUserID, &structureID)
	if err != nil {
		return domain.StructureRecord{}, err
	}
	if len(found) == 0 {
		return domain.StructureRecord{}, fmt.Errorf("structure %d: %w", structureID, domain.ErrNotFound)
	}
	return found[0], nil
}

func (r *StructureRepo) ListStructures(ctx context.Context, ownerUserID int64) ([]domain.StructureRecord, error) {
	return r.listStructures(ctx, ownerUserID, nil)
}

func (r *StructureRepo) listStructures(ctx context.Context, ownerUserID int64, structureID *int64) ([]domain.StructureRecord, error) {
	querier := QuerierFromContext(ctx, r.pool)
	structures := []domain.StructureRecord{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var structure domain.StructureRecord
		var name, purpose string
		var keyID *string
		if err := rows.Scan(&structure.ID, &structure.OwnerUserID, &name, &purpose, &keyID, &structure.CreatedAt,
			&structure.LastVersion, &structure.LastValidated, &structure.LastOpen, &structure.IsHeldBack, &structure.ArchivedAt); err != nil {
			return err
		}
		var err error
		if structure.Name, err = r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "name", ownerUserID), keyID, name); err != nil {
			return fmt.Errorf("open structure_versions.name of structure %d: %w", structure.ID, err)
		}
		if structure.Purpose, err = r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "purpose", ownerUserID), keyID, purpose); err != nil {
			return fmt.Errorf("open structure_versions.purpose of structure %d: %w", structure.ID, err)
		}
		structures = append(structures, structure)
		return nil
	}, `
		SELECT st.id, st.owner_user_id, shown.name, shown.purpose, shown.content_key_id, st.created_at,
		       numbers.last, COALESCE(numbers.last_validated, 0), COALESCE(numbers.last_open, 0),
		       COALESCE((SELECT asked.state <> 'applied' FROM structure_changes asked
		                 WHERE asked.structure_id = st.id AND asked.version_number = shown.number AND asked.gesture = 'validate'
		                 ORDER BY asked.id DESC LIMIT 1), false),
		       st.archived_at
		FROM structures st
		CROSS JOIN LATERAL (
			SELECT max(v.number) AS last, max(v.number) FILTER (WHERE v.validated_at IS NOT NULL) AS last_validated,
			       max(v.number) FILTER (WHERE NOT EXISTS (
			           SELECT 1 FROM structure_changes held
			           WHERE held.structure_id = v.structure_id AND held.version_number = v.number
			             AND held.gesture = 'edit_draft' AND held.state <> 'applied')) AS last_open
			FROM structure_versions v WHERE v.structure_id = st.id
		) numbers
		JOIN structure_versions shown
		  ON shown.structure_id = st.id AND shown.number = COALESCE(numbers.last_validated, numbers.last_open, numbers.last)
		WHERE st.owner_user_id = $1 AND ($2::bigint IS NULL OR st.id = $2)
		ORDER BY st.id
	`, ownerUserID, structureID); err != nil {
		return nil, fmt.Errorf("list structures: %w", err)
	}
	if err := loadStructureLayouts(ctx, querier, structures); err != nil {
		return nil, err
	}
	return structures, nil
}

func (r *StructureRepo) SaveStructureLayout(ctx context.Context, ownerUserID, structureID int64, layout domain.StructureLayout) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := lockOwnedStructure(txCtx, querier, ownerUserID, structureID); err != nil {
			return err
		}
		return saveStructurePositions(txCtx, querier, structureID, layout)
	})
}

func (r *StructureRepo) SetStructureArchived(ctx context.Context, ownerUserID, structureID int64, archivedAt *time.Time) error {
	changed, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE structures SET archived_at = $3 WHERE id = $1 AND owner_user_id = $2
	`, structureID, ownerUserID, archivedAt)
	if err == nil && changed.RowsAffected() == 0 {
		err = domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("archive or restore structure %d: %w", structureID, err)
	}
	return nil
}

func (r *StructureRepo) LockStructure(ctx context.Context, ownerUserID, structureID int64) error {
	return lockOwnedStructure(ctx, QuerierFromContext(ctx, r.pool), ownerUserID, structureID)
}

func lockOwnedStructure(ctx context.Context, querier Querier, ownerUserID, structureID int64) error {
	var locked int64
	err := querier.QueryRow(ctx, `
		SELECT id FROM structures WHERE id = $1 AND owner_user_id = $2 FOR NO KEY UPDATE
	`, structureID, ownerUserID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock structure %d: %w", structureID, err)
	}
	return nil
}

func saveStructurePositions(ctx context.Context, querier Querier, structureID int64, layout domain.StructureLayout) error {
	if err := layout.Check(); err != nil {
		return fmt.Errorf("save the positions of structure %d: %w", structureID, err)
	}
	var kinds, keys []string
	var across, down []float64
	add := func(kind domain.SheetBlockKind, key string, position domain.SheetPosition) {
		kinds, keys = append(kinds, string(kind)), append(keys, key)
		across, down = append(across, position.X), append(down, position.Y)
	}
	for key, position := range layout.Seats {
		add(domain.SheetBlockSeat, string(key), position)
	}
	for key, position := range layout.Threads {
		add(domain.SheetBlockThread, string(key), position)
	}
	if len(keys) == 0 {
		return nil
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO structure_positions (structure_id, block_kind, block_key, x, y)
		SELECT $1::bigint, placed.kind, placed.key, placed.x, placed.y
		FROM unnest($2::text[], $3::text[], $4::float8[], $5::float8[]) AS placed(kind, key, x, y)
		ON CONFLICT (structure_id, block_kind, block_key) DO UPDATE SET x = EXCLUDED.x, y = EXCLUDED.y
	`, structureID, kinds, keys, across, down); err != nil {
		return fmt.Errorf("save the positions of structure %d: %w", structureID, err)
	}
	return nil
}

func loadStructureLayouts(ctx context.Context, querier Querier, structures []domain.StructureRecord) error {
	if len(structures) == 0 {
		return nil
	}
	ids := make([]int64, len(structures))
	byID := make(map[int64]*domain.StructureLayout, len(structures))
	for index := range structures {
		ids[index] = structures[index].ID
		structures[index].Layout = domain.StructureLayout{
			Seats: map[domain.SeatKey]domain.SheetPosition{}, Threads: map[domain.PlanThreadKey]domain.SheetPosition{},
		}
		byID[structures[index].ID] = &structures[index].Layout
	}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var structureID int64
		var kind, key string
		var position domain.SheetPosition
		if err := rows.Scan(&structureID, &kind, &key, &position.X, &position.Y); err != nil {
			return err
		}
		if domain.SheetBlockKind(kind) == domain.SheetBlockSeat {
			byID[structureID].Seats[domain.SeatKey(key)] = position
		} else {
			byID[structureID].Threads[domain.PlanThreadKey(key)] = position
		}
		return nil
	}, `
		SELECT structure_id, block_kind, block_key, x, y
		FROM structure_positions
		WHERE structure_id = ANY($1::bigint[])
	`, ids); err != nil {
		return fmt.Errorf("read the positions of structures: %w", err)
	}
	return nil
}
