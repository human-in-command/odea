package httpx

import (
	"bytes"
	"fmt"
	"os"
	"testing"
)

func diskThumbFiles(t *testing.T, dir string) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read disk cache dir: %v", err)
	}
	files := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			files[entry.Name()] = true
		}
	}
	return files
}

func TestThumbnailDiskCacheEvictsFilesWithMemory(t *testing.T) {
	dir := t.TempDir()
	cache := NewThumbnailCache(4<<10, 16)
	cache.SetDiskDir(dir)

	thumb := func(tag byte) CachedThumbnail {
		return CachedThumbnail{ContentType: "image/png", Data: bytes.Repeat([]byte{tag}, 1000)}
	}
	for i := 0; i < 5; i++ {
		cache.Put(fmt.Sprintf("sha-%d:m", i), thumb(byte(i+1)))
	}
	if _, ok := cache.Get("sha-0:m"); ok {
		t.Fatal("expected sha-0:m to be evicted from memory")
	}

	want := map[string]bool{
		"sha-1_m.png": true,
		"sha-2_m.png": true,
		"sha-3_m.png": true,
		"sha-4_m.png": true,
	}
	got := diskThumbFiles(t, dir)
	if len(got) != len(want) {
		t.Fatalf("disk cache files = %v, want exactly %v", got, want)
	}
	for name := range want {
		if !got[name] {
			t.Fatalf("expected %s on disk, got %v", name, got)
		}
	}
}

func TestThumbnailDiskCacheReplacesContentTypeWithoutStaleSibling(t *testing.T) {
	dir := t.TempDir()
	cache := NewThumbnailCache(1<<20, 16)
	cache.SetDiskDir(dir)
	cache.Put("sha-x:m", CachedThumbnail{ContentType: "image/png", Data: []byte("png-bytes")})
	cache.Put("sha-x:m", CachedThumbnail{ContentType: "image/jpeg", Data: []byte("jpeg-bytes")})

	files := diskThumbFiles(t, dir)
	if !files["sha-x_m.jpg"] {
		t.Fatalf("expected sha-x_m.jpg on disk, got %v", files)
	}
	if files["sha-x_m.png"] {
		t.Fatal("stale .png sibling still on disk after the cache entry changed type")
	}
	reloaded := NewThumbnailCache(1<<20, 16)
	reloaded.SetDiskDir(dir)
	got, ok := reloaded.Get("sha-x:m")
	if !ok || got.ContentType != "image/jpeg" || string(got.Data) != "jpeg-bytes" {
		t.Fatalf("disk reload = (%q, %q, %v), want jpeg-bytes", got.ContentType, got.Data, ok)
	}
}

func TestThumbnailDiskCacheReloadsAfterRestart(t *testing.T) {
	dir := t.TempDir()
	first := NewThumbnailCache(1<<20, 16)
	first.SetDiskDir(dir)
	first.Put("sha-y:m", CachedThumbnail{ContentType: "image/webp", Data: []byte("webp-bytes")})

	second := NewThumbnailCache(1<<20, 16)
	second.SetDiskDir(dir)
	got, ok := second.Get("sha-y:m")
	if !ok || got.ContentType != "image/webp" || string(got.Data) != "webp-bytes" {
		t.Fatalf("disk reload via Get = (%q, %q, %v), want webp-bytes", got.ContentType, got.Data, ok)
	}

	builds := 0
	got, err := second.GetOrBuild("sha-y:m", func() (CachedThumbnail, error) {
		builds++
		return CachedThumbnail{}, fmt.Errorf("rebuild must not run")
	})
	if err != nil || builds != 0 || string(got.Data) != "webp-bytes" {
		t.Fatalf("disk reload via GetOrBuild = (%q, %v), builds=%d", got.Data, err, builds)
	}
}
