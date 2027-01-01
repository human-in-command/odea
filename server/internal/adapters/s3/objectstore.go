package s3

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const (
	defaultRegion         = "us-east-1"
	defaultRequestTimeout = 30 * time.Second
	maxPresignTTL         = 7 * 24 * time.Hour
	defaultContentType    = "application/octet-stream"
	encryptedUserMetaKey  = "odea-encrypted"
)

type Config struct {
	Endpoint       string
	AccessKey      string
	SecretKey      string
	Bucket         string
	Region         string
	UseSSL         bool
	RequestTimeout time.Duration
	Transport      http.RoundTripper
}

type ObjectStore struct {
	client    *minio.Client
	bucket    string
	region    string
	timeout   time.Duration
	transport *http.Transport
}

var _ ports.ObjectStore = (*ObjectStore)(nil)

func NewObjectStore(cfg Config) (*ObjectStore, error) {
	if strings.TrimSpace(cfg.Endpoint) == "" {
		return nil, fmt.Errorf("s3: endpoint is required: %w", domain.ErrInvalidInput)
	}
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, fmt.Errorf("s3: bucket is required: %w", domain.ErrInvalidInput)
	}
	region := cfg.Region
	if region == "" {
		region = defaultRegion
	}
	timeout := cfg.RequestTimeout
	if timeout <= 0 {
		timeout = defaultRequestTimeout
	}

	var ownTransport *http.Transport
	rt := cfg.Transport
	if rt == nil {
		var err error
		ownTransport, err = minio.DefaultTransport(cfg.UseSSL)
		if err != nil {
			return nil, fmt.Errorf("s3: build transport: %w", err)
		}
		rt = ownTransport
	}

	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:     credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:    cfg.UseSSL,
		Region:    region,
		Transport: rt,
	})
	if err != nil {
		return nil, fmt.Errorf("s3: create client: %w", err)
	}

	return &ObjectStore{
		client:    client,
		bucket:    cfg.Bucket,
		region:    region,
		timeout:   timeout,
		transport: ownTransport,
	}, nil
}

func (s *ObjectStore) CloseIdleConnections() {
	if s != nil && s.transport != nil {
		s.transport.CloseIdleConnections()
	}
}

func (s *ObjectStore) EnsureBucket(ctx context.Context) error {
	reqCtx, cancel := s.withTimeout(ctx)
	defer cancel()

	exists, err := s.client.BucketExists(reqCtx, s.bucket)
	if err != nil {
		return fmt.Errorf("s3: check bucket %q: %w", s.bucket, err)
	}
	if exists {
		return nil
	}
	if err := s.client.MakeBucket(reqCtx, s.bucket, minio.MakeBucketOptions{Region: s.region}); err != nil {
		// Handle concurrent bucket creation gracefully.
		resp := minio.ToErrorResponse(err)
		if resp.Code == "BucketAlreadyOwnedByYou" || resp.Code == "BucketAlreadyExists" {
			return nil
		}
		return fmt.Errorf("s3: create bucket %q: %w", s.bucket, err)
	}
	return nil
}

// A size of -1 means it is unknown ahead of time.
func (s *ObjectStore) Put(ctx context.Context, key string, contentType string, size int64, body io.Reader) (ports.ObjectMeta, error) {
	return s.putObject(ctx, key, contentType, size, body, false)
}

// PutEncrypted streams ciphertext into S3 marked as encrypted at rest so
// PresignGet refuses direct unauthenticated object-store redirects (#1838).
func (s *ObjectStore) PutEncrypted(ctx context.Context, key string, size int64, body io.Reader) (ports.ObjectMeta, error) {
	return s.putObject(ctx, key, defaultContentType, size, body, true)
}

func (s *ObjectStore) putObject(ctx context.Context, key string, contentType string, size int64, body io.Reader, encrypted bool) (ports.ObjectMeta, error) {
	if err := validateObjectKey(key); err != nil {
		return ports.ObjectMeta{}, err
	}
	if body == nil {
		return ports.ObjectMeta{}, fmt.Errorf("s3: body reader is nil: %w", domain.ErrInvalidInput)
	}
	if contentType == "" {
		contentType = defaultContentType
	}

	reqCtx, cancel := s.withTimeout(ctx)
	defer cancel()

	hasher := sha256.New()
	tee := io.TeeReader(body, hasher)

	opts := minio.PutObjectOptions{
		ContentType: contentType,
	}
	if encrypted {
		opts.UserMetadata = map[string]string{encryptedUserMetaKey: "1"}
	}
	info, err := s.client.PutObject(reqCtx, s.bucket, key, tee, size, opts)
	if err != nil {
		return ports.ObjectMeta{}, mapMinIOError("put", key, err)
	}

	return ports.ObjectMeta{
		Key:         key,
		ContentType: contentType,
		SizeBytes:   info.Size,
		SHA256:      hex.EncodeToString(hasher.Sum(nil)),
		Encrypted:   encrypted,
	}, nil
}

// Get opens an object stream for key and eagerly verifies object existence so
// missing keys return domain.ErrNotFound immediately. The caller must close
// the returned io.ReadCloser when done.
func (s *ObjectStore) Get(ctx context.Context, key string) (io.ReadCloser, ports.ObjectMeta, error) {
	if err := validateObjectKey(key); err != nil {
		return nil, ports.ObjectMeta{}, err
	}

	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, ports.ObjectMeta{}, mapMinIOError("get", key, err)
	}

	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		return nil, ports.ObjectMeta{}, mapMinIOError("get", key, err)
	}

	return obj, objectMetaFromInfo(key, info), nil
}

func (s *ObjectStore) Head(ctx context.Context, key string) (ports.ObjectMeta, error) {
	if err := validateObjectKey(key); err != nil {
		return ports.ObjectMeta{}, err
	}

	reqCtx, cancel := s.withTimeout(ctx)
	defer cancel()

	info, err := s.client.StatObject(reqCtx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return ports.ObjectMeta{}, mapMinIOError("head", key, err)
	}
	return objectMetaFromInfo(key, info), nil
}

func (s *ObjectStore) Delete(ctx context.Context, key string) error {
	if err := validateObjectKey(key); err != nil {
		return err
	}

	reqCtx, cancel := s.withTimeout(ctx)
	defer cancel()

	if err := s.client.RemoveObject(reqCtx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return mapMinIOError("delete", key, err)
	}
	return nil
}

func (s *ObjectStore) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if err := validateObjectKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 || ttl > maxPresignTTL {
		return "", fmt.Errorf("s3: presign ttl %v must be within (0, 7d]: %w", ttl, domain.ErrInvalidInput)
	}

	reqCtx, cancel := s.withTimeout(ctx)
	defer cancel()

	info, err := s.client.StatObject(reqCtx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return "", mapMinIOError("presign_get", key, err)
	}
	if objectEncryptedFromInfo(info) {
		return "", fmt.Errorf("s3 presign_get %q: %w", key, ports.ErrPresignEncrypted)
	}

	u, err := s.client.PresignedGetObject(reqCtx, s.bucket, key, ttl, url.Values{})
	if err != nil {
		return "", mapMinIOError("presign_get", key, err)
	}
	return u.String(), nil
}

func (s *ObjectStore) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline || s.timeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, s.timeout)
}

func objectMetaFromInfo(key string, info minio.ObjectInfo) ports.ObjectMeta {
	ct := info.ContentType
	if ct == "" {
		ct = defaultContentType
	}
	var sum string
	if info.UserMetadata != nil {
		if v, ok := info.UserMetadata["sha256"]; ok {
			sum = v
		} else if v, ok := info.UserMetadata["Sha256"]; ok {
			sum = v
		}
	}
	return ports.ObjectMeta{
		Key:         key,
		ContentType: ct,
		SizeBytes:   info.Size,
		SHA256:      sum,
		Encrypted:   objectEncryptedFromInfo(info),
	}
}

func objectEncryptedFromInfo(info minio.ObjectInfo) bool {
	for k, v := range info.UserMetadata {
		if strings.EqualFold(strings.TrimSpace(k), encryptedUserMetaKey) {
			val := strings.TrimSpace(v)
			return val == "1" || strings.EqualFold(val, "true")
		}
	}
	return false
}

func validateObjectKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "\x00") {
		return fmt.Errorf("s3: invalid object key %q: %w", key, domain.ErrInvalidInput)
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == ".." {
			return fmt.Errorf("s3: path traversal in object key %q: %w", key, domain.ErrInvalidInput)
		}
	}
	return nil
}

func mapMinIOError(op, key string, err error) error {
	resp := minio.ToErrorResponse(err)
	if resp.Code == "NoSuchKey" || resp.Code == "NoSuchBucket" || resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("s3 %s %q: %w", op, key, domain.ErrNotFound)
	}
	return fmt.Errorf("s3 %s %q: %w", op, key, err)
}
