package localstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const (
	ownerDirPerm  = 0o700
	ownerFilePerm = 0o600
)

type storedObjectMeta struct {
	Key         string `json:"key"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"`
	Encrypted   bool   `json:"encrypted"`
}

func (m storedObjectMeta) toPorts() ports.ObjectMeta {
	contentType := m.ContentType
	if contentType == "" {
		contentType = defaultContentType
	}
	return ports.ObjectMeta{
		Key:         m.Key,
		ContentType: contentType,
		SizeBytes:   m.SizeBytes,
		SHA256:      m.SHA256,
		Encrypted:   m.Encrypted,
	}
}

func ensureOwnerPerm(targetPath string, mode os.FileMode) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return os.Chmod(targetPath, mode)
}

func confinedJoin(root string, relPath string) (string, error) {
	cleanRoot := filepath.Clean(root)
	fullPath := filepath.Clean(filepath.Join(cleanRoot, relPath))
	prefix := cleanRoot + string(filepath.Separator)
	if !strings.HasPrefix(fullPath, prefix) {
		return "", fmt.Errorf("localstore: path escape refused: %w", domain.ErrInvalidInput)
	}
	return fullPath, nil
}

func rejectSymlinks(root string, relPath string) error {
	cleanRoot := filepath.Clean(root)
	prefix := cleanRoot + string(filepath.Separator)
	cleanRel := filepath.Clean(relPath)
	if cleanRel == "." || cleanRel == "" {
		return nil
	}
	parts := strings.Split(cleanRel, string(filepath.Separator))
	current := cleanRoot
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return fmt.Errorf("localstore: path escape refused: %w", domain.ErrInvalidInput)
		}
		current = filepath.Clean(filepath.Join(current, part))
		if !strings.HasPrefix(current, prefix) {
			return fmt.Errorf("localstore: path escape refused: %w", domain.ErrInvalidInput)
		}
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("localstore: stat %q: %w", part, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("localstore: symlink refused inside root: %w", domain.ErrInvalidInput)
		}
	}
	return nil
}

func mkdirAllPrivate(root string, relDir string) error {
	cleanRoot := filepath.Clean(root)
	prefix := cleanRoot + string(filepath.Separator)
	cleanRel := filepath.Clean(relDir)
	if cleanRel == "." || cleanRel == "" {
		return nil
	}
	parts := strings.Split(cleanRel, string(filepath.Separator))
	current := cleanRoot
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return fmt.Errorf("localstore: path escape refused: %w", domain.ErrInvalidInput)
		}
		current = filepath.Clean(filepath.Join(current, part))
		if !strings.HasPrefix(current, prefix) {
			return fmt.Errorf("localstore: path escape refused: %w", domain.ErrInvalidInput)
		}
		info, err := os.Lstat(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("localstore: symlink directory refused: %w", domain.ErrInvalidInput)
			}
			if !info.IsDir() {
				return fmt.Errorf("localstore: path conflict at %q: %w", part, domain.ErrInvalidInput)
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("localstore: stat dir %q: %w", part, err)
		}
		if err := os.Mkdir(current, ownerDirPerm); err != nil && !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("localstore: create dir %q: %w", part, err)
		}
		if err := ensureOwnerPerm(current, ownerDirPerm); err != nil {
			return fmt.Errorf("localstore: chmod dir %q: %w", part, err)
		}
	}
	return nil
}

func createPrivateTemp(tmpDir string, pattern string) (*os.File, string, error) {
	file, err := os.CreateTemp(tmpDir, pattern)
	if err != nil {
		return nil, "", fmt.Errorf("localstore: create temp file: %w", err)
	}
	name := file.Name()
	if err := ensureOwnerPerm(name, ownerFilePerm); err != nil {
		_ = file.Close()
		_ = os.Remove(name)
		return nil, "", fmt.Errorf("localstore: chmod temp file: %w", err)
	}
	return file, name, nil
}

func writeAtomicBytesTemp(tmpDir string, pattern string, payload []byte) (string, error) {
	file, tmpPath, err := createPrivateTemp(tmpDir, pattern)
	if err != nil {
		return "", err
	}
	if _, err := file.Write(payload); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("localstore: write temp file: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("localstore: sync temp file: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("localstore: close temp file: %w", err)
	}
	return tmpPath, nil
}

func writeStreamTemp(tmpDir string, body io.Reader, sink io.Writer) (string, int64, error) {
	file, tmpPath, err := createPrivateTemp(tmpDir, "obj-*")
	if err != nil {
		return "", 0, err
	}
	written, copyErr := io.Copy(io.MultiWriter(file, sink), body)
	if copyErr != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return "", 0, fmt.Errorf("localstore: write object body: %w", copyErr)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return "", 0, fmt.Errorf("localstore: sync object body: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", 0, fmt.Errorf("localstore: close object body: %w", err)
	}
	return tmpPath, written, nil
}

func readMetaFile(metaPath string, expectedKey string) (ports.ObjectMeta, error) {
	info, err := os.Lstat(metaPath)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return ports.ObjectMeta{}, fmt.Errorf("localstore: metadata symlink refused: %w", domain.ErrInvalidInput)
	}
	if !info.Mode().IsRegular() {
		return ports.ObjectMeta{}, fmt.Errorf("localstore: metadata is not a regular file: %w", domain.ErrInvalidInput)
	}
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	var stored storedObjectMeta
	if err := json.Unmarshal(raw, &stored); err != nil {
		return ports.ObjectMeta{}, fmt.Errorf("localstore: parse metadata: %w", err)
	}
	if stored.Key != expectedKey {
		return ports.ObjectMeta{}, fmt.Errorf("localstore: metadata key mismatch: %w", domain.ErrInvalidInput)
	}
	return stored.toPorts(), nil
}

func openRegularFile(filePath string) (*os.File, error) {
	info, err := os.Lstat(filePath)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("localstore: object symlink refused: %w", domain.ErrInvalidInput)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("localstore: object is not a regular file: %w", domain.ErrInvalidInput)
	}
	return os.Open(filePath)
}

func pruneEmptyParents(stopDir string, filePath string) {
	cleanStop := filepath.Clean(stopDir)
	prefix := cleanStop + string(filepath.Separator)
	current := filepath.Clean(filepath.Dir(filePath))
	for strings.HasPrefix(current, prefix) {
		if err := os.Remove(current); err != nil {
			return
		}
		current = filepath.Clean(filepath.Dir(current))
	}
}
