package domain

import "errors"

const MaxAttachmentBytes int64 = 10 << 20

var ErrAttachmentTooLarge = errors.New("attachment exceeds 10 MiB")
