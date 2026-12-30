package domain

import "testing"

func TestGuestAttachmentPolicyOpensOnlyImagesInPlace(t *testing.T) {
	for _, tc := range []struct {
		stored, served, disposition string
		image                       bool
	}{
		{"image/png", "image/png", "inline", true},
		{"image/webp", "image/webp", "inline", true},
		{"image/svg+xml", "text/plain; charset=utf-8", "attachment", false},
		{"text/html", "text/plain; charset=utf-8", "attachment", false},
		{"text/plain", "text/plain; charset=utf-8", "attachment", false},
		{"video/mp4", "video/mp4", "attachment", false},
		{"application/pdf", "application/pdf", "attachment", false},
		{"", "application/octet-stream", "attachment", false},
	} {
		served, disposition, image := GuestAttachmentPolicy(tc.stored)
		if served != tc.served || disposition != tc.disposition || image != tc.image {
			t.Errorf("GuestAttachmentPolicy(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.stored, served, disposition, image, tc.served, tc.disposition, tc.image)
		}
	}
}
