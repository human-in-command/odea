package httpx

import (
	"os"
	"path/filepath"
	"strings"
)

// SetDiskDir configures an optional on-disk cache directory for rendered thumbnails.
func (c *ThumbnailCache) SetDiskDir(dir string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.diskDir = strings.TrimSpace(dir)
	c.mu.Unlock()
}

func (c *ThumbnailCache) DiskDir() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.diskDir
}

func sanitizeThumbDiskKey(key string) string {
	var b strings.Builder
	b.Grow(len(key))
	for i := 0; i < len(key); i++ {
		ch := key[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' {
			b.WriteByte(ch)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), ".")
	if out == "" {
		return ""
	}
	return out
}

func thumbExtForContentType(ct string) string {
	switch ct {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ".jpg"
	}
}

func (c *ThumbnailCache) getDisk(diskDir, key string) (CachedThumbnail, bool) {
	if diskDir == "" {
		return CachedThumbnail{}, false
	}
	safe := sanitizeThumbDiskKey(key)
	if safe == "" {
		return CachedThumbnail{}, false
	}
	for _, candidate := range []struct {
		ext string
		ct  string
	}{
		{".jpg", "image/jpeg"},
		{".png", "image/png"},
		{".webp", "image/webp"},
	} {
		p := filepath.Join(diskDir, safe+candidate.ext)
		raw, err := os.ReadFile(p)
		if err == nil && len(raw) > 0 && int64(len(raw)) <= MaxCacheableThumbBytes {
			return CachedThumbnail{ContentType: candidate.ct, Data: raw}, true
		}
	}
	return CachedThumbnail{}, false
}

func (c *ThumbnailCache) putDisk(diskDir, key string, val CachedThumbnail) {
	if diskDir == "" || len(val.Data) == 0 || int64(len(val.Data)) > MaxCacheableThumbBytes {
		return
	}
	safe := sanitizeThumbDiskKey(key)
	if safe == "" {
		return
	}
	if err := os.MkdirAll(diskDir, 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(diskDir, ".thumb-*")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(val.Data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	_ = os.Chmod(tmpPath, 0o600)
	finalPath := filepath.Join(diskDir, safe+thumbExtForContentType(val.ContentType))
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	for _, ext := range []string{".jpg", ".png", ".webp"} {
		if ext == thumbExtForContentType(val.ContentType) {
			continue
		}
		_ = os.Remove(filepath.Join(diskDir, safe+ext))
	}
}

func purgeDiskKey(diskDir, key string) int {
	if diskDir == "" {
		return 0
	}
	safe := sanitizeThumbDiskKey(key)
	if safe == "" {
		return 0
	}
	removed := 0
	for _, ext := range []string{".jpg", ".png", ".webp"} {
		if os.Remove(filepath.Join(diskDir, safe+ext)) == nil {
			removed++
		}
	}
	return removed
}

func purgeDiskPrefix(diskDir, prefix string) int {
	safePrefix := sanitizeThumbDiskKey(prefix)
	if safePrefix == "" {
		return 0
	}
	entries, err := os.ReadDir(diskDir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), safePrefix) {
			if os.Remove(filepath.Join(diskDir, e.Name())) == nil {
				removed++
			}
		}
	}
	return removed
}
