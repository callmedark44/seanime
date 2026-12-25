package util

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPasswordHashAndMigration(t *testing.T) {
	stored, err := HashPassword("correct horse")
	require.NoError(t, err)
	require.True(t, IsBcryptPasswordHash(stored))
	ok, upgrade := VerifyPassword(stored, "correct horse")
	require.True(t, ok)
	require.False(t, upgrade)
	ok, _ = VerifyPassword(stored, "wrong")
	require.False(t, ok)
	// The stored hash itself is not a password.
	ok, _ = VerifyPassword(stored, stored)
	require.False(t, ok)

	// Legacy SHA-256 config still logs in and asks for upgrade.
	legacy := HashSHA256Hex("correct horse")
	ok, upgrade = VerifyPassword(legacy, "correct horse")
	require.True(t, ok)
	require.True(t, upgrade)
	ok, _ = VerifyPassword(legacy, legacy)
	require.False(t, ok)

	// Plain-text legacy config.
	ok, upgrade = VerifyPassword("plain", "plain")
	require.True(t, ok)
	require.True(t, upgrade)
}

func TestAPIToken(t *testing.T) {
	token, err := GenerateAPIToken()
	require.NoError(t, err)
	hashes := []string{HashAPIToken(token)}
	require.True(t, VerifyAPIToken(token, hashes))
	require.False(t, VerifyAPIToken(hashes[0], hashes)) // stored hash is not usable
	require.False(t, VerifyAPIToken("", hashes))
}

func TestBoundToken(t *testing.T) {
	auth := NewHMACAuth("secret", time.Hour)
	tok, err := auth.GenerateBoundToken("/api/v1/image-proxy", "https://example.com/a.jpg", 10*time.Minute)
	require.NoError(t, err)
	_, err = auth.ValidateBoundToken(tok, "/api/v1/image-proxy", "https://example.com/a.jpg")
	require.NoError(t, err)
	_, err = auth.ValidateBoundToken(tok, "/api/v1/image-proxy", "https://example.com/b.jpg")
	require.Error(t, err)
	// Exact endpoint matching: no arbitrary prefix.
	_, err = auth.ValidateBoundToken(tok, "/api/v1/image-proxyx", "https://example.com/a.jpg")
	require.Error(t, err)
	// Sub-path at a "/" boundary still works (mediastream att fonts).
	att, err := auth.GenerateToken("/api/v1/mediastream/att")
	require.NoError(t, err)
	_, err = auth.ValidateToken(att, "/api/v1/mediastream/att/font.ttf")
	require.NoError(t, err)
	_, err = auth.ValidateToken(att, "/api/v1/mediastream/attachment")
	require.Error(t, err)
}
