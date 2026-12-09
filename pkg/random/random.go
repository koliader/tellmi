// Package random generates test data for the services' and e2e tests.
package random

import (
	"math/rand"
	"strings"
)

const alphabet = "abcdefghijklmnopqrstuvwxyz"

func RandomInt(lo, hi int64) int64 {
	return lo + rand.Int63n(hi-lo+1)
}

func RandomString(n int) string {
	var sb strings.Builder
	k := len(alphabet)
	for range n {
		sb.WriteByte(alphabet[rand.Intn(k)])
	}
	return sb.String()
}

func RandomBool() bool {
	return RandomInt(0, 1) != 0
}
