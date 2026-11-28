package domain

import (
	"errors"
	"io"
	"strings"
	"time"
)

// File is a file to write. Key is relative to the user's prefix
// (e.g. "learning/audio/42.mp3"); the file storage adds "users/{user_id}/".
type File struct {
	Key         string
	ContentType string
	Data        []byte
}

// FileObject is an opened stored file. The caller closes Body.
type FileObject struct {
	Key         string
	ContentType string
	Size        int64
	ModifiedAt  time.Time
	Body        io.ReadSeekCloser
}

// ValidateFileKey checks a key relative to the user's prefix.
func ValidateFileKey(key string) error {
	if key == "" {
		return errors.New("file key is required")
	}
	if strings.HasPrefix(key, "/") {
		return errors.New("file key must not start with /")
	}
	for _, segment := range strings.Split(key, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return errors.New("file key must not contain empty, . or .. segments")
		}
	}

	return nil
}
