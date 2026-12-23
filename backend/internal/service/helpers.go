package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"math/big"
)

const slugAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// GenerateSlug creates a crypto-random URL-safe slug of the given length.
func GenerateSlug(length int) (string, error) {
	b := make([]byte, length)
	max := big.NewInt(int64(len(slugAlphabet)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = slugAlphabet[n.Int64()]
	}
	return string(b), nil
}

// HashVoter computes a deterministic SHA-256 hash of (pollID + ":" + voterToken).
func HashVoter(pollID, voterToken string) string {
	if voterToken == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(pollID + ":" + voterToken))
	return hex.EncodeToString(sum[:])
}

// HashIP computes a privacy-preserving SHA-256 hash of a client IP address.
func HashIP(ip string) string {
	sum := sha256.Sum256([]byte("ip:" + ip))
	return hex.EncodeToString(sum[:16])
}
