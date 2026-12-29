package worker

import "context"

const lockKeyContentEncryption int64 = 0x61676f726100000e

type ContentEncryptionRunner interface {
	RunNextBatch(ctx context.Context) (int, error)
}

func (s *Service) SetContentEncryptionRunner(runner ContentEncryptionRunner) {
	if s == nil {
		return
	}
	s.contentEncryption = runner
}

func (s *Service) RunContentEncryptionTick(ctx context.Context) (int, error) {
	if s.contentEncryption == nil {
		return 0, nil
	}
	var changed int
	acquired, err := s.withTickLock(ctx, "content_encryption", lockKeyContentEncryption, func(lockCtx context.Context) error {
		var runErr error
		changed, runErr = s.contentEncryption.RunNextBatch(lockCtx)
		return runErr
	})
	if err != nil || !acquired {
		return 0, err
	}
	return changed, nil
}
