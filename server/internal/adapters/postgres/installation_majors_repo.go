package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func resolveExistingSelectedMajor(ctx context.Context, querier Querier, machineID int64, tool string) (string, error) {
	var selected *string
	err := querier.QueryRow(ctx, `
		SELECT selected_major
		FROM installations
		WHERE machine_id = $1 AND lower(tool) = lower($2)
		LIMIT 1
		FOR UPDATE
	`, machineID, tool).Scan(&selected)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read selected major for %q on machine %d: %w", tool, machineID, err)
	}
	if selected == nil {
		return "", nil
	}
	return strings.TrimSpace(*selected), nil
}

func syncInstallationMajors(ctx context.Context, querier Querier, installationID int64, inst domain.Installation) error {
	majors := declaredMajorsToStore(inst)
	if len(majors) == 0 {
		if _, err := querier.Exec(ctx, `DELETE FROM installation_majors WHERE installation_id = $1`, installationID); err != nil {
			return fmt.Errorf("clear installation majors for installation %d: %w", installationID, err)
		}
		return nil
	}
	detectedAt := time.Now().UTC()
	if inst.MeasuredAt != nil {
		detectedAt = inst.MeasuredAt.UTC()
	}
	keep := make([]string, 0, len(majors))
	for _, m := range majors {
		compat := strings.TrimSpace(m.CompatStatus)
		if compat == "" {
			compat = domain.CompatStatusUnknown
		}
		if _, err := querier.Exec(ctx, `
			INSERT INTO installation_majors (
				installation_id, version_major, version, compat_status,
				tested_min_version, tested_max_version, untested_major, is_default, detected_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (installation_id, version_major) DO UPDATE
			SET version = EXCLUDED.version,
			    compat_status = EXCLUDED.compat_status,
			    tested_min_version = EXCLUDED.tested_min_version,
			    tested_max_version = EXCLUDED.tested_max_version,
			    untested_major = EXCLUDED.untested_major,
			    is_default = EXCLUDED.is_default,
			    detected_at = EXCLUDED.detected_at
		`, installationID, m.Major, m.Version, compat,
			nullableText(m.TestedMinVersion), nullableText(m.TestedMaxVersion),
			m.UntestedMajor, m.IsDefault, detectedAt); err != nil {
			return fmt.Errorf("upsert installation major %q for installation %d: %w", m.Major, installationID, err)
		}
		keep = append(keep, m.Major)
	}
	if _, err := querier.Exec(ctx, `
		DELETE FROM installation_majors
		WHERE installation_id = $1 AND NOT (version_major = ANY($2::text[]))
	`, installationID, keep); err != nil {
		return fmt.Errorf("prune installation majors for installation %d: %w", installationID, err)
	}
	return nil
}

func declaredMajorsToStore(inst domain.Installation) []domain.InstalledToolMajor {
	if len(inst.InstalledMajors) > 0 {
		out := make([]domain.InstalledToolMajor, 0, len(inst.InstalledMajors))
		for _, m := range inst.InstalledMajors {
			major := strings.TrimSpace(m.Major)
			ver := strings.TrimSpace(m.Version)
			if major == "" || ver == "" {
				continue
			}
			m.Major = major
			m.Version = ver
			out = append(out, m)
		}
		return out
	}
	major := strings.TrimSpace(inst.VersionMajor)
	ver := strings.TrimSpace(inst.Version)
	if major == "" || ver == "" {
		return nil
	}
	return []domain.InstalledToolMajor{{
		Major:            major,
		Version:          ver,
		CompatStatus:     inst.CompatStatus,
		TestedMinVersion: inst.TestedMinVersion,
		TestedMaxVersion: inst.TestedMaxVersion,
		UntestedMajor:    inst.UntestedMajor,
		IsDefault:        true,
	}}
}

func listInstallationMajorsByIDs(ctx context.Context, querier Querier, installationIDs []int64) (map[int64][]domain.InstalledToolMajor, error) {
	out := make(map[int64][]domain.InstalledToolMajor)
	if len(installationIDs) == 0 {
		return out, nil
	}
	rows, err := querier.Query(ctx, `
		SELECT im.installation_id, im.version_major, im.version, im.compat_status,
		       im.tested_min_version, im.tested_max_version, im.untested_major, im.is_default,
		       c.confirmed_by, c.confirmed_at
		FROM installation_majors im
		JOIN installations i ON i.id = im.installation_id
		LEFT JOIN tool_major_confirmations c
		  ON c.machine_id = i.machine_id AND c.tool = i.tool AND c.version_major = im.version_major
		WHERE im.installation_id = ANY($1::bigint[])
		ORDER BY im.installation_id ASC, im.version_major ASC
	`, installationIDs)
	if err != nil {
		return nil, fmt.Errorf("list installation majors: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			instID      int64
			major       domain.InstalledToolMajor
			testedMin   *string
			testedMax   *string
			confirmedBy *string
		)
		if err := rows.Scan(
			&instID, &major.Major, &major.Version, &major.CompatStatus,
			&testedMin, &testedMax, &major.UntestedMajor, &major.IsDefault,
			&confirmedBy, &major.MajorConfirmedAt,
		); err != nil {
			return nil, fmt.Errorf("scan installation major: %w", err)
		}
		if testedMin != nil {
			major.TestedMinVersion = *testedMin
		}
		if testedMax != nil {
			major.TestedMaxVersion = *testedMax
		}
		if confirmedBy != nil {
			major.MajorConfirmedBy = *confirmedBy
		}
		out[instID] = append(out[instID], major)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installation majors: %w", err)
	}
	for id, list := range out {
		out[id] = domain.SortInstalledToolMajors(list)
	}
	return out, nil
}
