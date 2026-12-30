package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

const lockKeyUpdateCheck int64 = 0x61676f726100000f

func (s *Service) SetUpdateChecker(checker *UpdateChecker) {
	if s == nil {
		return
	}
	s.updateCheck = checker
}

func (s *Service) RunUpdateCheckTick(ctx context.Context) (int, error) {
	if s.updateCheck == nil {
		return 0, nil
	}
	var asked int
	acquired, err := s.withTickLock(ctx, "update_check", lockKeyUpdateCheck, func(lockCtx context.Context) error {
		var runErr error
		asked, runErr = s.updateCheck.RunIfDue(lockCtx)
		return runErr
	})
	if err != nil || !acquired {
		return 0, err
	}
	return asked, nil
}

const (
	updateRecordKey = "update_check:latest_release"
	updateRecordTTL = 90 * 24 * time.Hour
)

type UpdateChecker struct {
	source  workerports.ReleaseSource
	shared  ports.KVStore
	clock   ports.Clock
	current string
}

func NewUpdateChecker(source workerports.ReleaseSource, shared ports.KVStore, clock ports.Clock, currentVersion string) *UpdateChecker {
	return &UpdateChecker{source: source, shared: shared, clock: clock, current: currentVersion}
}

func (c *UpdateChecker) RunIfDue(ctx context.Context) (int, error) {
	if c.source == nil {
		return 0, nil
	}
	record, err := c.read(ctx)
	if err != nil {
		return 0, err
	}
	now := c.clock.Now().UTC()
	if !record.Due(now) {
		return 0, nil
	}
	record = record.Attempted(now)
	if err := c.write(ctx, record); err != nil {
		return 0, err
	}
	latest, askErr := c.source.LatestRelease(ctx)
	if askErr != nil {
		record = record.Failed(now)
	} else {
		record = record.Succeeded(now, latest)
	}
	if err := c.write(ctx, record); err != nil {
		return 1, err
	}
	return 1, askErr
}

func (c *UpdateChecker) Status(ctx context.Context) (domain.UpdateStatus, error) {
	enabled := c.source != nil
	now := c.clock.Now().UTC()
	if !enabled {
		return domain.EvaluateUpdate(false, c.current, domain.UpdateCheckRecord{}, now), nil
	}
	record, err := c.read(ctx)
	if err != nil {
		return domain.UpdateStatus{State: domain.UpdateCheckUnavailable}, err
	}
	return domain.EvaluateUpdate(true, c.current, record, now), nil
}

func (c *UpdateChecker) read(ctx context.Context) (domain.UpdateCheckRecord, error) {
	var record domain.UpdateCheckRecord
	raw, found, err := c.shared.GetKV(ctx, updateRecordKey)
	if err != nil {
		return record, fmt.Errorf("read update check record: %w", err)
	}
	if !found {
		return record, nil
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		return domain.UpdateCheckRecord{}, fmt.Errorf("decode update check record: %w", err)
	}
	return record, nil
}

func (c *UpdateChecker) write(ctx context.Context, record domain.UpdateCheckRecord) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode update check record: %w", err)
	}
	if err := c.shared.SetKV(ctx, updateRecordKey, raw, updateRecordTTL); err != nil {
		return fmt.Errorf("write update check record: %w", err)
	}
	return nil
}
