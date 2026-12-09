package updater

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/require"
)

func TestVerifyFileSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	prev := updatePublicKey
	updatePublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { updatePublicKey = prev })

	content := []byte("release asset payload")
	fp := filepath.Join(t.TempDir(), "seanime.tar.gz")
	require.NoError(t, os.WriteFile(fp, content, 0o644))

	sum := sha256.Sum256(content)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sum[:]))

	require.NoError(t, verifyFileSignature(fp, sig))

	require.NoError(t, os.WriteFile(fp, []byte("tampered"), 0o644))
	require.Error(t, verifyFileSignature(fp, sig))

	require.Error(t, verifyFileSignature(fp, "not-base64"))
}

func TestUpdater_DownloadAssetRejectsUnsignedRelease(t *testing.T) {
	fixture := newUpdaterTestFixture(t)
	updater := fixture.newUpdater("0.2.0", nil)

	pub, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	prev := updatePublicKey
	updatePublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { updatePublicKey = prev })

	release, err := updater.GetLatestRelease("github")
	require.NoError(t, err)

	asset, ok := lo.Find(release.Assets, func(asset ReleaseAsset) bool {
		return strings.HasSuffix(asset.BrowserDownloadUrl, "Windows_x86_64.zip")
	})
	require.True(t, ok)

	_, err = updater.DownloadLatestRelease(asset.BrowserDownloadUrl, t.TempDir())
	require.ErrorIs(t, err, ErrUnsignedRelease)
}

func TestVerifyFileSignatureDisabledWithoutKey(t *testing.T) {
	prev := updatePublicKey
	updatePublicKey = ""
	t.Cleanup(func() { updatePublicKey = prev })

	require.NoError(t, verifyFileSignature("does-not-exist", "whatever"))
}
