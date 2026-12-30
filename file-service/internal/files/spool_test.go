package files

import (
	"io"
	"strings"
	"testing"
)

func TestSpool(t *testing.T) {
	// 1. first file
	tmp1, hash1, size1, err := spool(strings.NewReader("oui"))
	if err != nil {
		t.Fatalf("spool first: %v", err)
	}
	t.Cleanup(func() { removeTemp(tmp1) })

	// 2. the same content again
	tmp2, hash2, _, err := spool(strings.NewReader("oui"))
	if err != nil {
		t.Fatalf("spool second: %v", err)
	}
	t.Cleanup(func() { removeTemp(tmp2) })

	if hash1 != hash2 {
		t.Fatalf("same content, different hashes: %s and %s", hash1, hash2)
	}

	// 3. different content ("non") → tmp3, hash3
	//    hash1 and hash3 must NOT be equal
	tmp3, hash3, _, err := spool(strings.NewReader("non"))
	if err != nil {
		t.Fatalf("spool third: %v", err)
	}
	t.Cleanup(func() { removeTemp(tmp3) })

	if hash3 == hash1 {
		t.Fatalf("different content, same hashed: %s and %s", hash1, hash3)
	}

	// 4. size1 must be 3
	if size1 != 3 {
		t.Fatalf("expected size 3. got %d", size1)
	}
	// 5. io.ReadAll(tmp1) must give "oui"
	body, err := io.ReadAll(tmp1)
	if err != nil {
		t.Fatalf("Error reading file body")
	}
	if string(body) != "oui" {
		t.Fatalf("expected oui. got %s", string(body))
	}
}
