package content_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
)

func zipFilesWith(t *testing.T, names ...string) []*zip.File {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("x"))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr.File
}

func TestWave4AZipPreviewRefusal(t *testing.T) {
	if got := contenthttp.ZipPreviewRefusal(zipFilesWith(t, "a.txt", "b.txt")); got != "" {
		t.Fatalf("small archive refused: %q", got)
	}
	many := make([]*zip.File, httpx.MaxZipPreviewEntries+1)
	for i := range many {
		many[i] = &zip.File{}
	}
	if got := contenthttp.ZipPreviewRefusal(many); got != "too_many_entries" {
		t.Fatalf("many entries = %q", got)
	}
	huge := []*zip.File{
		{FileHeader: zip.FileHeader{UncompressedSize64: httpx.MaxZipPreviewUncompressed / 2}},
		{FileHeader: zip.FileHeader{UncompressedSize64: httpx.MaxZipPreviewUncompressed/2 + 1}},
	}
	if got := contenthttp.ZipPreviewRefusal(huge); got != "uncompressed_too_large" {
		t.Fatalf("declared bomb = %q", got)
	}
	overflow := []*zip.File{
		{FileHeader: zip.FileHeader{UncompressedSize64: ^uint64(0)}},
		{FileHeader: zip.FileHeader{UncompressedSize64: 10}},
	}
	if got := contenthttp.ZipPreviewRefusal(overflow); got != "uncompressed_too_large" {
		t.Fatalf("overflowing sizes = %q", got)
	}
}

func TestWave4AMediaDecodePoolIsBounded(t *testing.T) {
	var releases []func()
	for i := 0; i < httpx.MediaDecodeConcurrency; i++ {
		rel, err := httpx.AcquireMediaDecode(context.Background())
		if err != nil {
			t.Fatalf("acquire %d: %v", i, err)
		}
		releases = append(releases, rel)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := httpx.AcquireMediaDecode(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("saturated pool err = %v, want deadline exceeded", err)
	}
	releases[0]()
	rel, err := httpx.AcquireMediaDecode(context.Background())
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	rel()
	releases[1]()
}

func TestWave4AThumbnailLimits(t *testing.T) {
	if contenthttp.MaxThumbnailPixels > 32_000_000 {
		t.Fatalf("thumbnail pixel ceiling %d is too high for bounded decoding", contenthttp.MaxThumbnailPixels)
	}
	if httpx.MaxWebPThumbnailBytes > httpx.MaxCacheableThumbBytes {
		t.Fatalf("WebP passthrough ceiling %d exceeds the cacheable thumbnail size", httpx.MaxWebPThumbnailBytes)
	}
}
