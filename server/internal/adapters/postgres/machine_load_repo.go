package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

// MachineLoadRepo implements ports.MachineLoadRepository against PostgreSQL.
type MachineLoadRepo struct {
	pool *pgxpool.Pool
}

var _ machinesports.MachineLoadRepository = (*MachineLoadRepo)(nil)

// NewMachineLoadRepo creates a MachineLoadRepo bound to pool.
func NewMachineLoadRepo(pool *pgxpool.Pool) *MachineLoadRepo {
	return &MachineLoadRepo{pool: pool}
}

// AddMachineLoad stores a batch in one statement, all or nothing.
func (r *MachineLoadRepo) AddMachineLoad(ctx context.Context, machineID int64, samples []domain.MachineLoadSample) (int64, error) {
	if len(samples) == 0 {
		return 0, nil
	}
	n := len(samples)
	minutes := make([]time.Time, n)
	cpu, cpuMax := make([]*float64, n), make([]*float64, n)
	count, used, total := make([]*int32, n), make([]*int64, n), make([]*int64, n)
	gpus := make([]*string, n)
	for i, s := range samples {
		minutes[i] = s.Minute.UTC()
		cpu[i], cpuMax[i] = s.CPUPercent, s.CPUPercentMax
		if s.CPUCount != nil {
			c := int32(*s.CPUCount)
			count[i] = &c
		}
		used[i], total[i] = s.MemoryUsedBytes, s.MemoryTotalBytes
		if len(s.GPUs) > 0 {
			raw, err := json.Marshal(s.GPUs)
			if err != nil {
				return 0, fmt.Errorf("encode machine load gpus: %w", err)
			}
			g := string(raw)
			gpus[i] = &g
		}
	}
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO machine_load (machine_id, minute, cpu_percent, cpu_percent_max, cpu_count,
		                          memory_used_bytes, memory_total_bytes, gpus)
		SELECT $1::bigint, t.minute, t.cpu_percent, t.cpu_percent_max, t.cpu_count,
		       t.memory_used_bytes, t.memory_total_bytes, t.gpus::jsonb
		FROM unnest($2::timestamptz[], $3::float8[], $4::float8[], $5::int4[],
		            $6::int8[], $7::int8[], $8::text[])
		     AS t(minute, cpu_percent, cpu_percent_max, cpu_count,
		          memory_used_bytes, memory_total_bytes, gpus)
		ON CONFLICT (machine_id, minute) DO NOTHING
	`, machineID, minutes, cpu, cpuMax, count, used, total, gpus)
	if err != nil {
		return 0, fmt.Errorf("add machine load of machine %d: %w", machineID, err)
	}
	return tag.RowsAffected(), nil
}

// ListMachineLoad reads the minutes of the machines since a time, and each
// machine's latest minute, so that a stale load is still known to exist. The
// window is a range on the primary key; the latest minute is one index probe per
// machine, never a scan of its history.
func (r *MachineLoadRepo) ListMachineLoad(ctx context.Context, machineIDs []int64, since time.Time) (map[int64][]domain.MachineLoadSample, error) {
	out := make(map[int64][]domain.MachineLoadSample, len(machineIDs))
	if len(machineIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT m.machine_id, m.minute, m.cpu_percent, m.cpu_percent_max, m.cpu_count,
		       m.memory_used_bytes, m.memory_total_bytes, m.gpus
		FROM machine_load m
		WHERE m.machine_id = ANY($1::bigint[])
		  AND m.minute >= $2::timestamptz
		UNION
		SELECT l.machine_id, l.minute, l.cpu_percent, l.cpu_percent_max, l.cpu_count,
		       l.memory_used_bytes, l.memory_total_bytes, l.gpus
		FROM unnest($1::bigint[]) AS ids(machine_id)
		CROSS JOIN LATERAL (
			SELECT m.machine_id, m.minute, m.cpu_percent, m.cpu_percent_max, m.cpu_count,
			       m.memory_used_bytes, m.memory_total_bytes, m.gpus
			FROM machine_load m
			WHERE m.machine_id = ids.machine_id
			ORDER BY m.minute DESC
			LIMIT 1
		) l
		ORDER BY machine_id, minute
	`, machineIDs, since.UTC())
	if err != nil {
		return nil, fmt.Errorf("query machine load: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			machineID int64
			s         domain.MachineLoadSample
			count     *int32
			gpus      []byte
		)
		if err := rows.Scan(&machineID, &s.Minute, &s.CPUPercent, &s.CPUPercentMax, &count,
			&s.MemoryUsedBytes, &s.MemoryTotalBytes, &gpus); err != nil {
			return nil, fmt.Errorf("scan machine load: %w", err)
		}
		if count != nil {
			c := int(*count)
			s.CPUCount = &c
		}
		if len(gpus) > 0 {
			if err := json.Unmarshal(gpus, &s.GPUs); err != nil {
				return nil, fmt.Errorf("decode machine load gpus of machine %d: %w", machineID, err)
			}
		}
		out[machineID] = append(out[machineID], s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machine load: %w", err)
	}
	return out, nil
}
