package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var (
	_ structuresports.CrewRepository     = (*CrewRepo)(nil)
	_ structuresports.CrewLockRepository = (*CrewRepo)(nil)
	_ structuresports.CrewSeatRepository = (*CrewRepo)(nil)
	_ structuresports.SeatLoadRepository = (*CrewRepo)(nil)
	_ structuresports.ChangeRepository   = (*CrewRepo)(nil)
	_ structuresports.CallerRepository   = (*CrewRepo)(nil)
)

type CrewRepo struct {
	pool   *pgxpool.Pool
	crypto contentCrypto
}

func NewCrewRepo(pool *pgxpool.Pool) *CrewRepo {
	return &CrewRepo{pool: pool}
}

func (r *CrewRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *CrewRepo {
	r.crypto.configure(mode, ring)
	return r
}

func (r *CrewRepo) CreateCrew(ctx context.Context, ownerUserID int64, crew domain.Crew) (int64, error) {
	name, keyID, err := r.crypto.sealContentText(domain.OwnerContentScope("crews", "name", ownerUserID), crew.Name)
	if err != nil {
		return 0, fmt.Errorf("seal crews.name: %w", err)
	}
	var crewID int64
	err = QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		INSERT INTO crews (structure_id, version_number, repository_id, name, content_key_id, mode, created_at)
		SELECT v.structure_id, v.number, $4::bigint, $5::text, $6::text, $7::text, $8::timestamptz
		FROM structure_versions v
		JOIN structures st ON st.id = v.structure_id
		WHERE st.owner_user_id = $1 AND v.structure_id = $2 AND v.number = $3
		  AND ($4::bigint IS NULL
		       OR EXISTS (SELECT 1 FROM repositories p WHERE p.id = $4::bigint AND p.owner_user_id = $1))
		RETURNING id
	`, ownerUserID, crew.StructureID, crew.Version, crew.RepositoryID, name, keyID, string(crew.Mode), crew.CreatedAt).Scan(&crewID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("create a crew on version %d of structure %d: %w", crew.Version, crew.StructureID, err)
	}
	return crewID, nil
}

func (r *CrewRepo) GetCrew(ctx context.Context, ownerUserID, crewID int64) (domain.Crew, error) {
	crew, err := r.GetCrewAtWork(ctx, ownerUserID, crewID)
	return crew.Crew, err
}

func (r *CrewRepo) GetCrewAtWork(ctx context.Context, ownerUserID, crewID int64) (domain.CrewAtWork, error) {
	found, err := r.listCrews(ctx, ownerUserID, `c.id = $1`, crewID)
	if err != nil {
		return domain.CrewAtWork{}, err
	}
	if len(found) == 0 {
		return domain.CrewAtWork{}, fmt.Errorf("crew %d: %w", crewID, domain.ErrNotFound)
	}
	return found[0], nil
}

func (r *CrewRepo) ListCrews(ctx context.Context, ownerUserID int64) ([]domain.Crew, error) {
	found, err := r.listCrews(ctx, ownerUserID, `$1::bigint = 0`, 0)
	crews := make([]domain.Crew, 0, len(found))
	for _, crew := range found {
		crews = append(crews, crew.Crew)
	}
	return crews, err
}

func (r *CrewRepo) ListStructureCrews(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error) {
	return r.listCrews(ctx, ownerUserID, `c.structure_id = $1`, structureID)
}

func (r *CrewRepo) listCrews(ctx context.Context, ownerUserID int64, whereSQL string, whereID int64) ([]domain.CrewAtWork, error) {
	querier := QuerierFromContext(ctx, r.pool)
	crews := []domain.CrewAtWork{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var crew domain.CrewAtWork
		var name, mode, pausedBySeat string
		var keyID *string
		var held []byte
		if err := rows.Scan(&crew.ID, &crew.StructureID, &crew.Version, &crew.RepositoryID, &name, &keyID, &mode, &crew.CreatedAt,
			&crew.PausedAt, &pausedBySeat, &held, &crew.InstalledBy); err != nil {
			return err
		}
		var err error
		if crew.Name, err = r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), keyID, name); err != nil {
			return fmt.Errorf("open crews.name %d: %w", crew.ID, err)
		}
		if err := json.Unmarshal(held, &crew.Held); err != nil {
			return fmt.Errorf("decode the held seats of crew %d: %w", crew.ID, err)
		}
		crew.Mode = domain.CrewMode(mode)
		crew.PausedBySeat = domain.SeatKey(pausedBySeat)
		crews = append(crews, crew)
		return nil
	}, `
		SELECT c.id, c.structure_id, c.version_number, c.repository_id, c.name, c.content_key_id, c.mode, c.created_at,
		       c.paused_at, COALESCE(c.paused_by_seat, ''),
		       (SELECT COALESCE(jsonb_object_agg(held.seat_key, held.total), '{}'::jsonb)
		        FROM (SELECT h.seat_key, count(*) AS total FROM seat_holds h
		              WHERE h.crew_id = c.id AND h.seat_key IS NOT NULL AND h.ended_at IS NULL AND h.stops_since IS NULL
		              GROUP BY h.seat_key) held),
		       (SELECT ch.author_session_id
		        FROM structure_change_crews touched JOIN structure_changes ch ON ch.id = touched.change_id
		        WHERE touched.crew_id = c.id AND ch.gesture = 'install'
		        ORDER BY ch.id LIMIT 1)
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		WHERE st.owner_user_id = $2 AND c.removed_at IS NULL AND `+whereSQL+`
		ORDER BY c.id
	`, whereID, ownerUserID); err != nil {
		return nil, fmt.Errorf("list crews: %w", err)
	}
	if err := attachCrewAbsences(ctx, querier, crews); err != nil {
		return nil, err
	}
	return crews, nil
}
