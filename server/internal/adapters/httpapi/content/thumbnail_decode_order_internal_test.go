package content

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestRenderThumbnailWithDecodeSlotAcquiresBeforeOpen(t *testing.T) {
	acquired := make(chan struct{})
	release := make(chan struct{})
	acquire := func(context.Context) (func(), error) {
		close(acquired)
		<-release
		return func() {}, nil
	}
	openCalled := make(chan struct{}, 1)
	renderCalled := make(chan struct{}, 1)
	done := make(chan error, 1)

	go func() {
		_, err := renderThumbnailWithDecodeSlot(
			context.Background(),
			domain.Attachment{ContentType: "image/png"},
			240, 1,
			acquire,
			func(context.Context, domain.Attachment) (io.ReadCloser, error) {
				openCalled <- struct{}{}
				return io.NopCloser(strings.NewReader("png")), nil
			},
			func(rc io.ReadCloser, maxSide, page int) (httpx.CachedThumbnail, error) {
				renderCalled <- struct{}{}
				data, err := io.ReadAll(rc)
				if err != nil {
					return httpx.CachedThumbnail{}, err
				}
				return httpx.CachedThumbnail{ContentType: "image/png", Data: data}, nil
			},
		)
		done <- err
	}()

	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("decode slot was not acquired")
	}
	select {
	case <-openCalled:
		t.Fatal("object was opened before the decode slot was acquired")
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	select {
	case <-openCalled:
	case <-time.After(time.Second):
		t.Fatal("object was not opened after the decode slot was acquired")
	}
	select {
	case <-renderCalled:
	case <-time.After(time.Second):
		t.Fatal("thumbnail was not rendered after the object was opened")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("thumbnail build failed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("thumbnail build did not finish")
	}
}
