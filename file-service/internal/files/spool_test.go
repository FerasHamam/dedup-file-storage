package files

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"
)

func TestSpool(t *testing.T) {
	tests := map[string]struct {
		text string
		hash string // from: printf "hello" | shasum -a 256
	}{
		"short text": {"hello", "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"},
		"empty":      {"", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		// larger than the 32 KB that io.Copy moves at once
		"large text": {strings.Repeat("a", 1_000_000), "cdc76e5c9914fb9281a1c7e284d73e67f1809a48a497200e046d39ccc7112cd0"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			tmp, hash, size, err := spool(strings.NewReader(test.text))
			if err != nil {
				t.Fatalf("spool: %v", err)
			}
			t.Cleanup(func() { removeTemp(tmp) })

			if hash != test.hash {
				t.Errorf("got hash %s, want %s", hash, test.hash)
			}
			if size != int64(len(test.text)) {
				t.Errorf("got size %d, want %d", size, len(test.text))
			}
			data, err := io.ReadAll(tmp)
			if err != nil {
				t.Fatalf("read temporary file: %v", err)
			}
			if string(data) != test.text {
				t.Errorf("the temporary file has %d bytes, and they aren't the original content", len(data))
			}
		})
	}
}

func TestSpoolRemovesFileWhenReadingFails(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir) // spool puts its temporary files here
	broken := errors.New("connection lost")

	// some bytes arrive, then the connection breaks
	reader := io.MultiReader(strings.NewReader("half a file"), iotest.ErrReader(broken))
	if _, _, _, err := spool(reader); !errors.Is(err, broken) {
		t.Fatalf("got %v, want %v", err, broken)
	}
	checkEmpty(t, dir)
}

func TestRemoveTemp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)

	tmp, _, _, err := spool(strings.NewReader("hello"))
	if err != nil {
		t.Fatalf("spool: %v", err)
	}
	removeTemp(tmp)
	checkEmpty(t, dir)
}

func checkEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read folder: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("%d temporary files are left, want 0", len(entries))
	}
}
