package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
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
	found, err := r.listCrews(ctx, ownerUserID, &crewID)
	if err != nil {
		return domain.Crew{}, err
	}
	if len(found) == 0 {
		return domain.Crew{}, fmt.Errorf("crew %d: %w", crewID, domain.ErrNotFound)
	}
	return found[0], nil
}

func (r *CrewRepo) ListCrews(ctx context.Context, ownerUserID int64) ([]domain.Crew, error) {
	return r.listCrews(ctx, ownerUserID, nil)
}

func (r *CrewRepo) listCrews(ctx context.Context, ownerUserID int64, crewID *int64) ([]domain.Crew, error) {
	crews := []domain.Crew{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var crew domain.Crew
		var name, mode string
		var keyID *string
		if err := rows.Scan(&crew.ID, &crew.StructureID, &crew.Version, &crew.RepositoryID, &name, &keyID, &mode, &crew.CreatedAt); err != nil {
			return err
		}
		var err error
		if crew.Name, err = r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), keyID, name); err != nil {
			return fmt.Errorf("open crews.name %d: %w", crew.ID, err)
		}
		crew.Mode = domain.CrewMode(mode)
		crews = append(crews, crew)
		return nil
	}, `
		SELECT c.id, c.structure_id, c.version_number, c.repository_id, c.name, c.content_key_id, c.mode, c.created_at
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		WHERE st.owner_user_id = $1 AND ($2::bigint IS NULL OR c.id = $2)
		ORDER BY c.id
	`, ownerUserID, crewID); err != nil {
		return nil, fmt.Errorf("list crews: %w", err)
	}
	return crews, nil
}
