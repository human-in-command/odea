package domain

import "strings"

func GuestAttachmentPolicy(storedCT string) (servedCT, disposition string, image bool) {
	servedCT, disposition = AttachmentDownloadPolicy(storedCT)
	image = disposition == "inline" && strings.HasPrefix(servedCT, "image/")
	if !image {
		disposition = "attachment"
	}
	return servedCT, disposition, image
}
