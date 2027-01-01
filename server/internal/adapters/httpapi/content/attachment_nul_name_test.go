package content

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"odea/server/internal/domain"
)

// A NUL in an attachment name is refused, naming `name` (GH #2197).
func TestMultipartAttachmentRefusesNULInFilename(t *testing.T) {
	// The MIME parser rejects a NUL in a header, so the test parses a clean name first and
	// rewrites the header afterwards.
	var mpBuf bytes.Buffer
	mpw := multipart.NewWriter(&mpBuf)
	part, err := mpw.CreateFormFile("file", "plan.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := mpw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", "/api/v3/attachments", &mpBuf)
	req.Header.Set("Content-Type", mpw.FormDataContentType())
	if err := req.ParseMultipartForm(32 << 20); err != nil {
		t.Fatal(err)
	}
	req.MultipartForm.File["file"][0].Filename = "pl\x00an.png"
	_, err = extractMultipartAttachment(httptest.NewRecorder(), req)
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("expected a refusal, got %v", err)
	}
	if refusal.Status != 422 || !errors.Is(refusal.Kind, domain.ErrInvalidInput) {
		t.Fatalf("refusal = %d %v, want 422 invalid input", refusal.Status, refusal.Kind)
	}
	if want := "`name` holds a NUL character (U+0000), which Odea cannot store."; refusal.Why != want {
		t.Fatalf("why = %q, want %q", refusal.Why, want)
	}
}
