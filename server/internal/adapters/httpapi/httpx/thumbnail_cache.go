package httpx

import (
	"container/list"
	"context"
	"errors"
	"image"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"odea/server/internal/domain"
)

const (
	DefaultThumbCacheMaxBytes   int64 = 64 << 20 // 64 MiB
	DefaultThumbCacheMaxEntries       = 512
	MaxCacheableThumbBytes      int64 = 4 << 20 // 4 MiB per thumbnail
	DefaultThumbNegCacheTTL           = 5 * time.Minute
	defaultThumbNegMaxEntries         = 1024
)

type negThumbEntry struct {
	err       error
	expiresAt time.Time
}

// NonCacheableThumbError marks a transient thumbnail error that must not be negative-cached.
type NonCacheableThumbError struct {
	Err error
}

func (e NonCacheableThumbError) Error() string { return e.Err.Error() }
func (e NonCacheableThumbError) Unwrap() error { return e.Err }

func isCacheableThumbFailure(err error) bool {
	if err == nil {
		return false
	}
	var nonCacheable NonCacheableThumbError
	if errors.As(err, &nonCacheable) {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrMediaDecodeBusy) {
		return false
	}
	var ref *domain.Refusal
	if errors.As(err, &ref) {
		switch ref.Status {
		case http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
			return true
		default:
			return false
		}
	}
	return false
}

// CachedThumbnail holds a rendered thumbnail payload and its MIME content type.
type CachedThumbnail struct {
	ContentType string
	Data        []byte
}

type thumbCacheEntry struct {
	key   string
	value CachedThumbnail
	size  int64
}

type thumbInflight struct {
	done   chan struct{}
	value  CachedThumbnail
	err    error
	purged bool
}

// ThumbnailCache is a bounded content-addressed LRU cache for rendered media
// thumbnails with per-key in-flight request deduplication, short-TTL negative
// caching for permanent decoding failures, and optional on-disk persistence.
type ThumbnailCache struct {
	mu            sync.Mutex
	maxBytes      int64
	maxEntries    int
	curBytes      int64
	lru           *list.List
	items         map[string]*list.Element
	inflight      map[string]*thumbInflight
	negItems      map[string]negThumbEntry
	negTTL        time.Duration
	negMaxEntries int
	diskDir       string
	NowFn         func() time.Time
}

// NewThumbnailCache constructs a ThumbnailCache bounded by byte size and entry count.
func NewThumbnailCache(maxBytes int64, maxEntries int) *ThumbnailCache {
	if maxBytes <= 0 {
		maxBytes = DefaultThumbCacheMaxBytes
	}
	if maxEntries <= 0 {
		maxEntries = DefaultThumbCacheMaxEntries
	}
	return &ThumbnailCache{
		maxBytes:      maxBytes,
		maxEntries:    maxEntries,
		lru:           list.New(),
		items:         make(map[string]*list.Element),
		inflight:      make(map[string]*thumbInflight),
		negItems:      make(map[string]negThumbEntry),
		negTTL:        DefaultThumbNegCacheTTL,
		negMaxEntries: defaultThumbNegMaxEntries,
		NowFn:         time.Now,
	}
}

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

func (c *ThumbnailCache) now() time.Time {
	if c != nil && c.NowFn != nil {
		return c.NowFn()
	}
	return time.Now()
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

func (c *ThumbnailCache) Get(key string) (CachedThumbnail, bool) {
	if c == nil || key == "" {
		return CachedThumbnail{}, false
	}
	c.mu.Lock()
	if el, ok := c.items[key]; ok {
		c.lru.MoveToFront(el)
		val := el.Value.(*thumbCacheEntry).value
		c.mu.Unlock()
		return val, true
	}
	diskDir := c.diskDir
	c.mu.Unlock()

	if val, ok := c.getDisk(diskDir, key); ok {
		c.remember(key, val, false)
		return val, true
	}
	return CachedThumbnail{}, false
}

func (c *ThumbnailCache) Put(key string, val CachedThumbnail) {
	if c == nil || key == "" || len(val.Data) == 0 {
		return
	}
	size := int64(len(val.Data))
	if size > MaxCacheableThumbBytes || size > c.maxBytes {
		return
	}
	c.remember(key, val, true)
}

func (c *ThumbnailCache) remember(key string, val CachedThumbnail, persist bool) {
	evicted, diskDir := c.putMemory(key, val)
	for _, evictedKey := range evicted {
		purgeDiskKey(diskDir, evictedKey)
	}
	if persist {
		c.putDisk(diskDir, key, val)
	}
}

func (c *ThumbnailCache) putMemory(key string, val CachedThumbnail) ([]string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	diskDir := c.diskDir
	if int64(len(val.Data)) > c.maxBytes {
		return nil, diskDir
	}
	delete(c.negItems, key)
	if el, ok := c.items[key]; ok {
		entry := el.Value.(*thumbCacheEntry)
		c.curBytes -= entry.size
		entry.value = val
		entry.size = int64(len(val.Data))
		c.curBytes += entry.size
		c.lru.MoveToFront(el)
		return nil, diskDir
	}
	entry := &thumbCacheEntry{key: key, value: val, size: int64(len(val.Data))}
	el := c.lru.PushFront(entry)
	c.items[key] = el
	c.curBytes += entry.size
	evicted := make([]string, 0, 2)
	for (c.curBytes > c.maxBytes || c.lru.Len() > c.maxEntries) && c.lru.Len() > 0 {
		back := c.lru.Back()
		if back == nil {
			break
		}
		c.lru.Remove(back)
		old := back.Value.(*thumbCacheEntry)
		delete(c.items, old.key)
		c.curBytes -= old.size
		evicted = append(evicted, old.key)
	}
	return evicted, diskDir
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

func (c *ThumbnailCache) putNegative(key string, err error) {
	if c == nil || key == "" || !isCacheableThumbFailure(err) {
		return
	}
	now := c.now()
	ttl := c.negTTL
	if ttl <= 0 {
		ttl = DefaultThumbNegCacheTTL
	}
	maxNeg := c.negMaxEntries
	if maxNeg <= 0 {
		maxNeg = defaultThumbNegMaxEntries
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.negItems == nil {
		c.negItems = make(map[string]negThumbEntry)
	}
	if len(c.negItems) >= maxNeg {
		for k, v := range c.negItems {
			if !now.Before(v.expiresAt) {
				delete(c.negItems, k)
			}
		}
		if len(c.negItems) >= maxNeg {
			for k := range c.negItems {
				delete(c.negItems, k)
				if len(c.negItems) < maxNeg {
					break
				}
			}
		}
	}
	c.negItems[key] = negThumbEntry{err: err, expiresAt: now.Add(ttl)}
}

// PurgePrefix evicts every cached thumbnail (memory, negative, and disk) whose
// key starts with prefix and prevents any matching in-flight build from
// repopulating the cache.
func (c *ThumbnailCache) PurgePrefix(prefix string) int {
	if c == nil || prefix == "" {
		return 0
	}
	c.mu.Lock()
	removed := 0
	for key, el := range c.items {
		if strings.HasPrefix(key, prefix) {
			c.lru.Remove(el)
			entry := el.Value.(*thumbCacheEntry)
			delete(c.items, key)
			c.curBytes -= entry.size
			removed++
		}
	}
	if c.curBytes < 0 {
		c.curBytes = 0
	}
	for key := range c.negItems {
		if strings.HasPrefix(key, prefix) {
			delete(c.negItems, key)
			removed++
		}
	}
	for key, call := range c.inflight {
		if strings.HasPrefix(key, prefix) {
			call.purged = true
		}
	}
	diskDir := c.diskDir
	c.mu.Unlock()

	if diskDir != "" {
		removed += purgeDiskPrefix(diskDir, prefix)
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

// GetOrBuild returns a cached thumbnail or coalesces concurrent builds for the
// same content-addressed key so burst requests decode and encode only once.
func (c *ThumbnailCache) GetOrBuild(key string, build func() (CachedThumbnail, error)) (CachedThumbnail, error) {
	if c == nil || key == "" {
		return build()
	}
	now := c.now()
	c.mu.Lock()
	if el, ok := c.items[key]; ok {
		c.lru.MoveToFront(el)
		val := el.Value.(*thumbCacheEntry).value
		c.mu.Unlock()
		return val, nil
	}
	if neg, ok := c.negItems[key]; ok {
		if now.Before(neg.expiresAt) {
			c.mu.Unlock()
			return CachedThumbnail{}, neg.err
		}
		delete(c.negItems, key)
	}
	diskDir := c.diskDir
	c.mu.Unlock()

	if val, ok := c.getDisk(diskDir, key); ok {
		c.remember(key, val, false)
		return val, nil
	}

	c.mu.Lock()
	if el, ok := c.items[key]; ok {
		c.lru.MoveToFront(el)
		val := el.Value.(*thumbCacheEntry).value
		c.mu.Unlock()
		return val, nil
	}
	if neg, ok := c.negItems[key]; ok {
		if c.now().Before(neg.expiresAt) {
			c.mu.Unlock()
			return CachedThumbnail{}, neg.err
		}
		delete(c.negItems, key)
	}
	if call, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-call.done
		return call.value, call.err
	}
	call := &thumbInflight{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	val, err := build()
	call.value = val
	call.err = err

	c.mu.Lock()
	delete(c.inflight, key)
	wasPurged := call.purged
	c.mu.Unlock()
	close(call.done)

	if err == nil && !wasPurged {
		c.Put(key, val)
	} else if err != nil && !wasPurged {
		c.putNegative(key, err)
	}
	return val, err
}

// ResizeImageMaxSide scales src down so its longer edge is at most maxSide pixels.
func ResizeImageMaxSide(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || (sw <= maxSide && sh <= maxSide) {
		return src
	}
	var dw, dh int
	if sw >= sh {
		dw = maxSide
		dh = max(1, sh*maxSide/sw)
	} else {
		dh = maxSide
		dw = max(1, sw*maxSide/sh)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))

	switch s := src.(type) {
	case *image.NRGBA:
		resizeNRGBA(dst, s, b, sw, sh, dw, dh)
	case *image.RGBA:
		resizeRGBA(dst, s, b, sw, sh, dw, dh)
	case *image.YCbCr:
		resizeYCbCr(dst, s, b, sw, sh, dw, dh)
	default:
		resizeGeneric(dst, src, b, sw, sh, dw, dh)
	}
	return dst
}

func resizeNRGBA(dst *image.NRGBA, s *image.NRGBA, b image.Rectangle, sw, sh, dw, dh int) {
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		sRow := (sy - s.Rect.Min.Y) * s.Stride
		dRow := y * dst.Stride
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			si := sRow + (sx-s.Rect.Min.X)*4
			di := dRow + x*4
			copy(dst.Pix[di:di+4], s.Pix[si:si+4])
		}
	}
}

func resizeRGBA(dst *image.NRGBA, s *image.RGBA, b image.Rectangle, sw, sh, dw, dh int) {
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		sRow := (sy - s.Rect.Min.Y) * s.Stride
		dRow := y * dst.Stride
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			si := sRow + (sx-s.Rect.Min.X)*4
			di := dRow + x*4
			a := s.Pix[si+3]
			switch a {
			case 0xff:
				dst.Pix[di] = s.Pix[si]
				dst.Pix[di+1] = s.Pix[si+1]
				dst.Pix[di+2] = s.Pix[si+2]
				dst.Pix[di+3] = 0xff
			case 0:
				dst.Pix[di] = 0
				dst.Pix[di+1] = 0
				dst.Pix[di+2] = 0
				dst.Pix[di+3] = 0
			default:
				r := uint32(s.Pix[si]) * 0xffff / uint32(a)
				g := uint32(s.Pix[si+1]) * 0xffff / uint32(a)
				b := uint32(s.Pix[si+2]) * 0xffff / uint32(a)
				dst.Pix[di] = uint8(r >> 8)
				dst.Pix[di+1] = uint8(g >> 8)
				dst.Pix[di+2] = uint8(b >> 8)
				dst.Pix[di+3] = a
			}
		}
	}
}

func resizeYCbCr(dst *image.NRGBA, s *image.YCbCr, b image.Rectangle, sw, sh, dw, dh int) {
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		dRow := y * dst.Stride
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			yi := s.YOffset(sx, sy)
			ci := s.COffset(sx, sy)
			r, g, bl := color.YCbCrToRGB(s.Y[yi], s.Cb[ci], s.Cr[ci])
			di := dRow + x*4
			dst.Pix[di] = r
			dst.Pix[di+1] = g
			dst.Pix[di+2] = bl
			dst.Pix[di+3] = 0xff
		}
	}
}

func resizeGeneric(dst *image.NRGBA, src image.Image, b image.Rectangle, sw, sh, dw, dh int) {
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
}

// Bounds for server-side media decoding. They keep a single request from pinning an
// unbounded amount of memory or CPU: decodes share a small global pool, images
// are checked by header before any pixel is decoded, and archive previews only
// read the central directory of a bounded archive.
const (
	MediaDecodeConcurrency = 2
	MediaDecodeWait        = 10 * time.Second

	// MaxThumbnailSourceBytes caps the encoded source read for a thumbnail.
	MaxThumbnailSourceBytes int64 = 25 << 20
	// MaxWebPThumbnailBytes caps a WebP served as its own thumbnail: no WebP
	// decoder is available, so the original is returned only when it is small.
	MaxWebPThumbnailBytes int64 = 4 << 20

	MaxZipPreviewArchiveBytes int64  = 25 << 20
	MaxZipPreviewEntries             = 10000
	MaxZipPreviewUncompressed uint64 = 1 << 30
)

var mediaDecodeSem = make(chan struct{}, MediaDecodeConcurrency)

// AcquireMediaDecode reserves a slot of the global decoding pool. The returned
// function releases it. It fails when the context ends or the wait is too long.
func AcquireMediaDecode(ctx context.Context) (func(), error) {
	timer := time.NewTimer(MediaDecodeWait)
	defer timer.Stop()
	select {
	case mediaDecodeSem <- struct{}{}:
		return func() { <-mediaDecodeSem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrMediaDecodeBusy
	}
}

// ErrMediaDecodeBusy is returned when the thumbnail decode pool is saturated.
var ErrMediaDecodeBusy = errors.New("media decoding is busy")
