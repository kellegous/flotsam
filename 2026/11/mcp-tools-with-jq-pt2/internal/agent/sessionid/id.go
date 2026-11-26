// Package sessionid generates fixed-width base62 session identifiers from 128 bits of random data.
package sessionid

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

const (
	// ByteLen is the number of random bytes per session id (128 bits).
	ByteLen = 16
	// EncLen is the fixed base62 string length for ByteLen bytes.
	EncLen = 22
)

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

var base62 = big.NewInt(62)

// New returns a new session id: 16 random bytes encoded as a 22-character base62 string.
func New() string {
	var b [ByteLen]byte
	_, _ = rand.Read(b[:])
	return Encode(b[:])
}

// Ensure returns id if non-empty after trimming; otherwise a new id.
func Ensure(id string) string {
	id = strings.TrimSpace(id)
	if id != "" {
		return id
	}
	return New()
}

// Encode renders 16 bytes as a fixed-width base62 string.
func Encode(b []byte) string {
	if len(b) != ByteLen {
		panic(fmt.Sprintf("sessionid: want %d bytes, got %d", ByteLen, len(b)))
	}
	n := new(big.Int).SetBytes(b)
	out := make([]byte, EncLen)
	for i := EncLen - 1; i >= 0; i-- {
		var rem big.Int
		n.DivMod(n, base62, &rem)
		out[i] = alphabet[rem.Int64()]
	}
	return string(out)
}
