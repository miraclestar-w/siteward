package api

import "dcim/internal/service"

func sniffSafeAttachmentType(head []byte, ext string) (string, string, bool) {
	return service.SniffAttachmentType(head, ext)
}
