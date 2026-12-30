package files

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// spool saves r to a temporary file and returns the file, its SHA-256 and its size.
// The caller must call removeTemp when it's done.
func spool(r io.Reader) (*os.File, string, int64, error) {
	tmp, err := os.CreateTemp("", "upload-*")
	if err != nil {
		return nil, "", 0, fmt.Errorf("create temporary file: %w", err)
	}

	hash := sha256.New()

	size, err := io.Copy(io.MultiWriter(tmp, hash), r)
	if err != nil {
		removeTemp(tmp)
		return nil, "", 0, fmt.Errorf("Spool -> %w", err)
	}

	_, err = tmp.Seek(0, io.SeekStart)
	if err != nil {
		removeTemp(tmp)
		return nil, "", 0, fmt.Errorf("Spool -> %w", err)
	}

	return tmp, hex.EncodeToString(hash.Sum(nil)), size, nil
}

func removeTemp(f *os.File) {
	f.Close()
	os.Remove(f.Name())
}
