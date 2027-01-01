package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *StructureRepo) AddStructureVersion(ctx context.Context, ownerUserID int64, version domain.StructureVersion) (int, error) {
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := lockOwnedStructure(txCtx, querier, ownerUserID, version.StructureID); err != nil {
			return err
		}
		if err := querier.QueryRow(txCtx, `
			SELECT COALESCE(max(number), 0) + 1 FROM structure_versions WHERE structure_id = $1
		`, version.StructureID).Scan(&version.Number); err != nil {
			return fmt.Errorf("number a version of structure %d: %w", version.StructureID, err)
		}
		return r.insertStructureVersion(txCtx, querier, ownerUserID, version)
	})
	if err != nil {
		return 0, err
	}
	return version.Number, nil
}

func (r *StructureRepo) ValidateStructureVersion(ctx context.Context, ownerUserID, structureID int64, number int, now time.Time) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := lockOwnedStructure(txCtx, querier, ownerUserID, structureID); err != nil {
			return err
		}
		version := domain.StructureVersion{StructureID: structureID, Number: number}
		var lastValidated int
		err := querier.QueryRow(txCtx, `
			SELECT v.validated_at,
			       (SELECT COALESCE(max(o.number), 0) FROM structure_versions o
			        WHERE o.structure_id = v.structure_id AND o.validated_at IS NOT NULL)
			FROM structure_versions v
			WHERE v.structure_id = $1 AND v.number = $2
		`, structureID, number).Scan(&version.ValidatedAt, &lastValidated)
		if errors.Is(err, pgx.ErrNoRows) {
			err = domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read version %d of structure %d: %w", number, structureID, err)
		}
		if !version.CanBeValidated(lastValidated) {
			return fmt.Errorf("validate version %d of structure %d: %w", number, structureID, domain.ErrConflict)
		}
		if _, err := querier.Exec(txCtx, `
			UPDATE structure_versions SET validated_at = $3 WHERE structure_id = $1 AND number = $2
		`, structureID, number, now); err != nil {
			return fmt.Errorf("validate version %d of structure %d: %w", number, structureID, err)
		}
		return nil
	})
}

func (r *StructureRepo) GetStructureVersion(ctx context.Context, ownerUserID, structureID int64, number int) (domain.StructureVersion, error) {
	found, err := r.listStructureVersions(ctx, ownerUserID, structureID, &number)
	if err != nil {
		return domain.StructureVersion{}, err
	}
	return found[0], nil
}

func (r *StructureRepo) ListStructureVersions(ctx context.Context, ownerUserID, structureID int64) ([]domain.StructureVersion, error) {
	return r.listStructureVersions(ctx, ownerUserID, structureID, nil)
}

func (r *StructureRepo) insertStructureVersion(ctx context.Context, querier Querier, ownerUserID int64, version domain.StructureVersion) error {
	encoded, err := json.Marshal(version.Plan)
	if err != nil {
		return fmt.Errorf("encode the plan of structure %d: %w", version.StructureID, err)
	}
	name, _, err := r.crypto.sealContentText(domain.OwnerContentScope("structure_versions", "name", ownerUserID), version.Name)
	if err != nil {
		return fmt.Errorf("seal structure_versions.name: %w", err)
	}
	purpose, _, err := r.crypto.sealContentText(domain.OwnerContentScope("structure_versions", "purpose", ownerUserID), version.Purpose)
	if err != nil {
		return fmt.Errorf("seal structure_versions.purpose: %w", err)
	}
	plan, keyID, err := r.crypto.sealContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), string(encoded))
	if err != nil {
		return fmt.Errorf("seal structure_versions.plan: %w", err)
	}
	reason, _, err := r.crypto.sealOptionalContentTextPtr(domain.OwnerContentScope("structure_versions", "reason", ownerUserID), nonEmptyStringPtr(version.Reason))
	if err != nil {
		return fmt.Errorf("seal structure_versions.reason: %w", err)
	}
	var versionID int64
	if err := querier.QueryRow(ctx, `
		INSERT INTO structure_versions (structure_id, number, name, purpose, plan, reason, content_key_id, author_session_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, version.StructureID, version.Number, name, purpose, plan, reason, keyID, version.AuthorSessionID, version.CreatedAt).Scan(&versionID); err != nil {
		return fmt.Errorf("insert version %d of structure %d: %w", version.Number, version.StructureID, err)
	}
	if len(version.Documents) == 0 {
		return nil
	}
	keys := make([]string, 0, len(version.Documents))
	documents := make([]int64, 0, len(version.Documents))
	for key, documentID := range version.Documents {
		keys, documents = append(keys, string(key)), append(documents, documentID)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO structure_version_documents (version_id, document_key, document_id)
		SELECT $1::bigint, named.key, named.document
		FROM unnest($2::text[], $3::bigint[]) AS named(key, document)
	`, versionID, keys, documents); err != nil {
		return fmt.Errorf("insert the default documents of version %d of structure %d: %w", version.Number, version.StructureID, err)
	}
	return nil
}

func (r *StructureRepo) listStructureVersions(ctx context.Context, ownerUserID, structureID int64, number *int) ([]domain.StructureVersion, error) {
	var versions []domain.StructureVersion
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		version := domain.StructureVersion{StructureID: structureID}
		var name, purpose, plan string
		var reason, keyID *string
		var documents []byte
		if err := rows.Scan(&version.Number, &name, &purpose, &plan, &reason, &keyID, &version.AuthorSessionID,
			&version.CreatedAt, &version.ValidatedAt, &documents); err != nil {
			return err
		}
		var err error
		if version.Name, err = r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "name", ownerUserID), keyID, name); err != nil {
			return fmt.Errorf("open structure_versions.name: %w", err)
		}
		if version.Purpose, err = r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "purpose", ownerUserID), keyID, purpose); err != nil {
			return fmt.Errorf("open structure_versions.purpose: %w", err)
		}
		opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), keyID, plan)
		if err != nil {
			return fmt.Errorf("open structure_versions.plan: %w", err)
		}
		if err := json.Unmarshal([]byte(opened), &version.Plan); err != nil {
			return fmt.Errorf("decode structure_versions.plan: %w", err)
		}
		if version.Reason, err = r.crypto.readOptionalContentText(domain.OwnerContentScope("structure_versions", "reason", ownerUserID), keyID, reason); err != nil {
			return fmt.Errorf("open structure_versions.reason: %w", err)
		}
		if err := json.Unmarshal(documents, &version.Documents); err != nil {
			return fmt.Errorf("decode the default documents: %w", err)
		}
		versions = append(versions, version)
		return nil
	}, `
		SELECT v.number, v.name, v.purpose, v.plan, v.reason, v.content_key_id, v.author_session_id, v.created_at, v.validated_at,
		       (SELECT COALESCE(jsonb_object_agg(d.document_key, d.document_id), '{}'::jsonb)
		        FROM structure_version_documents d WHERE d.version_id = v.id)
		FROM structure_versions v
		JOIN structures st ON st.id = v.structure_id
		WHERE st.owner_user_id = $1 AND st.id = $2 AND ($3::int IS NULL OR v.number = $3)
		ORDER BY v.number
	`, ownerUserID, structureID, number); err != nil {
		return nil, fmt.Errorf("read the versions of structure %d: %w", structureID, err)
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("versions of structure %d: %w", structureID, domain.ErrNotFound)
	}
	return versions, nil
}
