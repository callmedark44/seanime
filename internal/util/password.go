package util

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Stored server-password formats:
//   - "bcrypt:$2a$..." — current format (salted, slow KDF)
//   - 64 hex chars     — legacy unsalted SHA-256, accepted only so an
//     existing config can log in once and be upgraded; never written anymore
//
// The prefix removes the old ambiguity where a plain password that happened
// to be 64 hex chars was indistinguishable from a stored hash.
const bcryptPasswordPrefix = "bcrypt:"

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", err
	}
	return bcryptPasswordPrefix + string(hash), nil
}

func IsBcryptPasswordHash(stored string) bool {
	return strings.HasPrefix(stored, bcryptPasswordPrefix)
}

func IsLegacySHA256PasswordHash(stored string) bool {
	if len(stored) != 64 {
		return false
	}
	_, err := hex.DecodeString(stored)
	return err == nil
}

// VerifyPassword checks a plain password against the stored value.
// needsUpgrade is true when the stored value is a legacy format that should
// be replaced with HashPassword after a successful login.
func VerifyPassword(stored, password string) (ok bool, needsUpgrade bool) {
	if stored == "" || password == "" {
		return false, false
	}
	if IsBcryptPasswordHash(stored) {
		return bcrypt.CompareHashAndPassword([]byte(strings.TrimPrefix(stored, bcryptPasswordPrefix)), []byte(password)) == nil, false
	}
	if IsLegacySHA256PasswordHash(stored) {
		return subtle.ConstantTimeCompare([]byte(HashSHA256Hex(password)), []byte(stored)) == 1, true
	}
	// Plain-text value from a pre-hashing config.
	return subtle.ConstantTimeCompare([]byte(password), []byte(stored)) == 1, true
}

// API tokens are random, high-entropy credentials issued at login. Only
// their SHA-256 hash is stored, so leaking the config does not reveal a
// usable token (unlike the old scheme, where the stored password hash
// itself was the X-Seanime-Token credential).
func GenerateAPIToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func HashAPIToken(token string) string {
	return HashSHA256Hex(token)
}

func VerifyAPIToken(token string, storedHashes []string) bool {
	if token == "" {
		return false
	}
	hash := HashAPIToken(token)
	for _, stored := range storedHashes {
		if subtle.ConstantTimeCompare([]byte(hash), []byte(stored)) == 1 {
			return true
		}
	}
	return false
}

// GenerateSecret returns a random hex secret (e.g. the HMAC signing key,
// kept independent from the server password).
func GenerateSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
