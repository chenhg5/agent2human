package domain

import "bytes"

// MaxAvatarBytes bounds an avatar image.
const MaxAvatarBytes = 256 << 10

// AvatarTypes are the image types accepted for avatars, by extension.
var AvatarTypes = map[string]string{"png": "image/png", "jpg": "image/jpeg", "webp": "image/webp"}

// ImageType tells a PNG, JPEG or WebP image by its first bytes (never by a
// file name) and returns its extension, or "" for anything else.
func ImageType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg"
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "webp"
	}
	return ""
}
