package core

import (
	"seanime/internal/util"
	"time"

	"github.com/spf13/viper"
)

// Server auth design:
//   - The config stores a bcrypt hash of the password. It is never accepted
//     as a credential itself (no pass-the-hash).
//   - Login (password -> POST /api/v1/server-auth/login) issues a random
//     API token; only its SHA-256 hash is stored (server.apiTokenHashes).
//     Clients send it as X-Seanime-Token, as before, but the value is now
//     an unguessable token instead of the password hash.
//   - Scoped endpoint tokens (image proxy, streams, downloads) are signed
//     with a random secret (server.hmacSecret) independent of the password,
//     minted server-side, and only accepted for an allowlist of endpoints.

// maxAPITokens bounds stored login sessions; oldest are pruned first.
const maxAPITokens = 16

// VerifyServerPassword checks a plain password, upgrading a legacy stored
// hash (SHA-256 hex or plain text) to bcrypt on success.
func (a *App) VerifyServerPassword(password string) bool {
	if a.Config == nil || a.Config.Server.Password == "" {
		return false
	}
	ok, needsUpgrade := util.VerifyPassword(a.Config.Server.Password, password)
	if ok && needsUpgrade {
		a.authMu.Lock()
		defer a.authMu.Unlock()
		if hashed, err := util.HashPassword(password); err == nil {
			a.Config.Server.Password = hashed
			viper.Set("server.password", hashed)
			if err := viper.WriteConfig(); err != nil && a.Logger != nil {
				a.Logger.Warn().Err(err).Msg("app: Failed to persist upgraded server password hash")
			}
		}
	}
	return ok
}

// IssueAPIToken creates a new API token and stores only its hash.
func (a *App) IssueAPIToken() (string, error) {
	token, err := util.GenerateAPIToken()
	if err != nil {
		return "", err
	}
	a.authMu.Lock()
	defer a.authMu.Unlock()
	hashes := append(a.Config.Server.ApiTokenHashes, util.HashAPIToken(token))
	if len(hashes) > maxAPITokens {
		hashes = hashes[len(hashes)-maxAPITokens:]
	}
	a.Config.Server.ApiTokenHashes = hashes
	viper.Set("server.apiTokenHashes", hashes)
	if err := viper.WriteConfig(); err != nil && a.Logger != nil {
		a.Logger.Warn().Err(err).Msg("app: Failed to persist API token hash; session will not survive a restart")
	}
	return token, nil
}

func (a *App) VerifyAPIToken(token string) bool {
	if a.Config == nil {
		return false
	}
	a.authMu.Lock()
	defer a.authMu.Unlock()
	return util.VerifyAPIToken(token, a.Config.Server.ApiTokenHashes)
}

// GetServerHMACAuth returns an authenticator for scoped endpoint tokens,
// signed with the random server secret (never the password or its hash).
// The default TTL covers stream/download sessions; short-lived bound
// tokens (image proxy) pass an explicit TTL at generation time.
func (a *App) GetServerHMACAuth() *util.HMACAuth {
	a.authMu.Lock()
	defer a.authMu.Unlock()
	secret := ""
	if a.Config != nil {
		secret = a.Config.Server.HmacSecret
	}
	if secret == "" {
		// No password configured (or secret not persisted yet): use an
		// ephemeral secret so tokens are still unforgeable this run.
		if a.ephemeralHmacSecret == "" {
			if s, err := util.GenerateSecret(); err == nil {
				a.ephemeralHmacSecret = s
			}
		}
		secret = a.ephemeralHmacSecret
	}
	return util.NewHMACAuth(secret, 4*time.Hour)
}

func (a *App) GetClientIdentityHMACAuth() *util.HMACAuth {
	a.authMu.Lock()
	defer a.authMu.Unlock()
	if a.ClientIdentitySecret == "" {
		a.ClientIdentitySecret = util.GenerateCryptoID()
	}

	return util.NewHMACAuth(a.ClientIdentitySecret, 24*time.Hour)
}
