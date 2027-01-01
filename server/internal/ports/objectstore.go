package ports

import (
	"context"
	"errors"
	"io"
	"time"

	"odea/server/internal/domain"
)

// Returned by methods a backend does not implement, e.g. PresignGet without presigned URLs.
var ErrUnsupported = errors.New("operation unsupported by backend")

// Presigned URLs are refused for encrypted objects (#1838).
var ErrPresignEncrypted = domain.ErrPresignEncrypted

type ObjectMeta struct {
	Key         string
	ContentType string
	SizeBytes   int64
	SHA256      string
	Encrypted   bool
}

// Writes happen outside PostgreSQL transactions: keys orphaned by a rolled-back transaction
// are reclaimed by a background GC sweep.
type ObjectStore interface {
	Put(ctx context.Context, key string, contentType string, size int64, body io.Reader) (ObjectMeta, error)
	PutEncrypted(ctx context.Context, key string, size int64, body io.Reader) (ObjectMeta, error)
	Get(ctx context.Context, key string) (io.ReadCloser, ObjectMeta, error)
	Head(ctx context.Context, key string) (ObjectMeta, error)
	Delete(ctx context.Context, key string) error
	// Refuses encrypted objects with ErrPresignEncrypted (#1838).
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}
