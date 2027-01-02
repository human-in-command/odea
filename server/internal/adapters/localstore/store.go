package localstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const defaultContentType = "application/octet-stream"

type Store struct {
	root string
	mu   sync.RWMutex
}

var _ ports.ObjectStore = (*Store)(nil)

func New(rootDir string) (*Store, error) {
	trimmed := strings.TrimSpace(rootDir)
	if trimmed == "" {
		return nil, fmt.Errorf("localstore: root directory is required: %w", domain.ErrInvalidInput)
	}
	absRoot, err := filepath.Abs(filepath.Clean(trimmed))
	if err != nil {
		return nil, fmt.Errorf("localstore: resolve root directory: %w", err)
	}
	if info, statErr := os.Lstat(absRoot); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("localstore: root directory must not be a symlink: %w", domain.ErrInvalidInput)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("localstore: root path is not a directory: %w", domain.ErrInvalidInput)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return nil, fmt.Errorf("localstore: stat root directory: %w", statErr)
	}
	if err := os.MkdirAll(absRoot, ownerDirPerm); err != nil {
		return nil, fmt.Errorf("localstore: create root directory: %w", err)
	}
	if err := ensureOwnerPerm(absRoot, ownerDirPerm); err != nil {
		return nil, fmt.Errorf("localstore: chmod root directory: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, fmt.Errorf("localstore: canonicalize root directory: %w", err)
	}
	for _, subDir := range []string{objectsDirName, metaDirName, tmpDirName} {
		if err := mkdirAllPrivate(realRoot, subDir); err != nil {
			return nil, err
		}
	}
	return &Store{root: realRoot}, nil
}

func (s *Store) Put(ctx context.Context, key string, contentType string, _ int64, body io.Reader) (ports.ObjectMeta, error) {
	return s.putObject(ctx, key, contentType, body, false)
}

func (s *Store) PutEncrypted(ctx context.Context, key string, _ int64, body io.Reader) (ports.ObjectMeta, error) {
	return s.putObject(ctx, key, defaultContentType, body, true)
}

func (s *Store) putObject(ctx context.Context, key string, contentType string, body io.Reader, encrypted bool) (ports.ObjectMeta, error) {
	if err := ctx.Err(); err != nil {
		return ports.ObjectMeta{}, err
	}
	segments, err := validateObjectKey(key)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	if body == nil {
		return ports.ObjectMeta{}, fmt.Errorf("localstore: body reader is nil: %w", domain.ErrInvalidInput)
	}
	if contentType == "" {
		contentType = defaultContentType
	}
	if err := rejectSymlinks(s.root, tmpDirName); err != nil {
		return ports.ObjectMeta{}, err
	}
	tmpDir := filepath.Join(s.root, tmpDirName)
	hasher := sha256.New()
	dataTmp, written, err := writeStreamTemp(tmpDir, body, hasher)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	defer func() { _ = os.Remove(dataTmp) }()

	meta := ports.ObjectMeta{
		Key:         key,
		ContentType: contentType,
		SizeBytes:   written,
		SHA256:      hex.EncodeToString(hasher.Sum(nil)),
		Encrypted:   encrypted,
	}
	rawMeta, err := json.Marshal(storedObjectMeta{
		Key:         meta.Key,
		ContentType: meta.ContentType,
		SizeBytes:   meta.SizeBytes,
		SHA256:      meta.SHA256,
		Encrypted:   meta.Encrypted,
	})
	if err != nil {
		return ports.ObjectMeta{}, fmt.Errorf("localstore: marshal metadata: %w", err)
	}
	metaTmp, err := writeAtomicBytesTemp(tmpDir, "meta-*", rawMeta)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	defer func() { _ = os.Remove(metaTmp) }()

	dataRel, metaRel := objectRelativePaths(segments)
	if err := s.commitFiles(dataRel, metaRel, dataTmp, metaTmp); err != nil {
		return ports.ObjectMeta{}, err
	}
	return meta, nil
}

func (s *Store) commitFiles(dataRel, metaRel, dataTmp, metaTmp string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSymlinks(s.root, dataRel); err != nil {
		return err
	}
	if err := rejectSymlinks(s.root, metaRel); err != nil {
		return err
	}
	if err := mkdirAllPrivate(s.root, filepath.Dir(dataRel)); err != nil {
		return err
	}
	if err := mkdirAllPrivate(s.root, filepath.Dir(metaRel)); err != nil {
		return err
	}
	dataPath, err := confinedJoin(s.root, dataRel)
	if err != nil {
		return err
	}
	metaPath, err := confinedJoin(s.root, metaRel)
	if err != nil {
		return err
	}
	_, statErr := os.Lstat(metaPath)
	isNew := errors.Is(statErr, os.ErrNotExist)
	if err := os.Rename(dataTmp, dataPath); err != nil {
		return fmt.Errorf("localstore: commit object file: %w", err)
	}
	if err := os.Rename(metaTmp, metaPath); err != nil {
		if isNew {
			_ = os.Remove(dataPath)
		}
		return fmt.Errorf("localstore: commit metadata file: %w", err)
	}
	return nil
}

func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, ports.ObjectMeta, error) {
	if err := ctx.Err(); err != nil {
		return nil, ports.ObjectMeta{}, err
	}
	segments, err := validateObjectKey(key)
	if err != nil {
		return nil, ports.ObjectMeta{}, err
	}
	dataRel, metaRel := objectRelativePaths(segments)
	metaPath, err := confinedJoin(s.root, metaRel)
	if err != nil {
		return nil, ports.ObjectMeta{}, err
	}
	dataPath, err := confinedJoin(s.root, dataRel)
	if err != nil {
		return nil, ports.ObjectMeta{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := rejectSymlinks(s.root, metaRel); err != nil {
		return nil, ports.ObjectMeta{}, err
	}
	if err := rejectSymlinks(s.root, dataRel); err != nil {
		return nil, ports.ObjectMeta{}, err
	}
	meta, err := readMetaFile(metaPath, key)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ports.ObjectMeta{}, fmt.Errorf("localstore get %q: %w", key, domain.ErrNotFound)
		}
		return nil, ports.ObjectMeta{}, err
	}
	file, err := openRegularFile(dataPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ports.ObjectMeta{}, fmt.Errorf("localstore get %q: %w", key, domain.ErrNotFound)
		}
		return nil, ports.ObjectMeta{}, err
	}
	return file, meta, nil
}

func (s *Store) Head(ctx context.Context, key string) (ports.ObjectMeta, error) {
	if err := ctx.Err(); err != nil {
		return ports.ObjectMeta{}, err
	}
	segments, err := validateObjectKey(key)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	dataRel, metaRel := objectRelativePaths(segments)
	metaPath, err := confinedJoin(s.root, metaRel)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	dataPath, err := confinedJoin(s.root, dataRel)
	if err != nil {
		return ports.ObjectMeta{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := rejectSymlinks(s.root, metaRel); err != nil {
		return ports.ObjectMeta{}, err
	}
	if err := rejectSymlinks(s.root, dataRel); err != nil {
		return ports.ObjectMeta{}, err
	}
	meta, err := readMetaFile(metaPath, key)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ports.ObjectMeta{}, fmt.Errorf("localstore head %q: %w", key, domain.ErrNotFound)
		}
		return ports.ObjectMeta{}, err
	}
	dataInfo, err := os.Lstat(dataPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ports.ObjectMeta{}, fmt.Errorf("localstore head %q: %w", key, domain.ErrNotFound)
		}
		return ports.ObjectMeta{}, err
	}
	if dataInfo.Mode()&os.ModeSymlink != 0 || !dataInfo.Mode().IsRegular() {
		return ports.ObjectMeta{}, fmt.Errorf("localstore: object is not a regular file: %w", domain.ErrInvalidInput)
	}
	return meta, nil
}

func (s *Store) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	segments, err := validateObjectKey(key)
	if err != nil {
		return err
	}
	dataRel, metaRel := objectRelativePaths(segments)
	metaPath, err := confinedJoin(s.root, metaRel)
	if err != nil {
		return err
	}
	dataPath, err := confinedJoin(s.root, dataRel)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := rejectSymlinks(s.root, metaRel); err != nil {
		return err
	}
	if err := rejectSymlinks(s.root, dataRel); err != nil {
		return err
	}
	if err := os.Remove(metaPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("localstore delete metadata %q: %w", key, err)
	}
	if err := os.Remove(dataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("localstore delete object %q: %w", key, err)
	}
	pruneEmptyParents(filepath.Join(s.root, metaDirName), metaPath)
	pruneEmptyParents(filepath.Join(s.root, objectsDirName), dataPath)
	return nil
}

func (s *Store) PresignGet(ctx context.Context, key string, _ time.Duration) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	segments, err := validateObjectKey(key)
	if err != nil {
		return "", err
	}
	dataRel, metaRel := objectRelativePaths(segments)
	metaPath, err := confinedJoin(s.root, metaRel)
	if err != nil {
		return "", err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := rejectSymlinks(s.root, metaRel); err != nil {
		return "", err
	}
	if err := rejectSymlinks(s.root, dataRel); err != nil {
		return "", err
	}
	meta, err := readMetaFile(metaPath, key)
	if err == nil && meta.Encrypted {
		return "", fmt.Errorf("localstore presign_get %q: %w", key, ports.ErrPresignEncrypted)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return "", ports.ErrUnsupported
}
