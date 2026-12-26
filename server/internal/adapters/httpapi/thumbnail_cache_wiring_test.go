package httpapi

import (
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
)

func TestNewRouterWiresThumbnailCacheDiskDir(t *testing.T) {
	dir := t.TempDir()
	rt, _ := newRouter(Dependencies{ThumbnailCacheDir: dir})
	if got := rt.thumbCache.DiskDir(); got != dir {
		t.Fatalf("thumbnail cache disk dir = %q, want %q", got, dir)
	}

	key := "sha-test:m"
	rt.thumbCache.Put(key, httpx.CachedThumbnail{ContentType: "image/png", Data: []byte("png-bytes")})
	reloaded, _ := newRouter(Dependencies{ThumbnailCacheDir: dir})
	got, ok := reloaded.thumbCache.Get(key)
	if !ok || got.ContentType != "image/png" || string(got.Data) != "png-bytes" {
		t.Fatalf("thumbnail did not reload from disk: ok=%v val=%+v", ok, got)
	}
}
