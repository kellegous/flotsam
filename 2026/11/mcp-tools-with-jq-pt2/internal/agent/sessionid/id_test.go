package sessionid

import (
	"math/big"
	"strings"
	"testing"
)

func TestEncodeFixedWidth(t *testing.T) {
	zero := make([]byte, ByteLen)
	s := Encode(zero)
	if len(s) != EncLen {
		t.Fatalf("len = %d, want %d", len(s), EncLen)
	}
	if s != strings.Repeat("0", EncLen) {
		t.Fatalf("zero encode = %q", s)
	}

	max := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
	maxBytes := max.Bytes()
	var b [ByteLen]byte
	copy(b[ByteLen-len(maxBytes):], maxBytes)
	s = Encode(b[:])
	if len(s) != EncLen {
		t.Fatalf("max len = %d", len(s))
	}
}

func TestNewFormat(t *testing.T) {
	seen := make(map[string]struct{})
	for i := 0; i < 100; i++ {
		s := New()
		if len(s) != EncLen {
			t.Fatalf("len(%q) = %d", s, len(s))
		}
		for _, r := range s {
			if !strings.ContainsRune(alphabet, r) {
				t.Fatalf("invalid char %q in %q", r, s)
			}
		}
		if _, ok := seen[s]; ok {
			t.Fatalf("duplicate id %q", s)
		}
		seen[s] = struct{}{}
	}
}
