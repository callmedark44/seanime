package updater

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
)

// updatePublicKey is the base64-encoded Ed25519 public key used to verify release
// signatures. Leave it empty to disable signature verification (digest verification
// still applies). Set it by editing this file or at build time:
//
//	go build -ldflags "-X seanime/internal/updater.updatePublicKey=<base64>"
//
// See docs/RELEASE_SIGNING.md for the signing process.
var updatePublicKey = ""

const maxSignatureBytes = 4096

// ErrUnsignedRelease is returned when signature verification is enabled but the
// release asset has no detached signature.
var ErrUnsignedRelease = errors.New("release asset is not signed")

// verifyFileSignature checks a release asset against its detached signature.
// The signature is the base64 Ed25519 signature over the SHA-256 digest of the file.
// It is a no-op when no public key is configured.
func verifyFileSignature(fp string, sigBase64 string) error {
	if updatePublicKey == "" {
		return nil
	}

	pub, err := base64.StdEncoding.DecodeString(updatePublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("invalid embedded update public key")
	}

	sig, err := base64.StdEncoding.DecodeString(sigBase64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("invalid release signature encoding")
	}

	file, err := os.Open(fp)
	if err != nil {
		return err
	}
	defer file.Close()

	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return err
	}

	if !ed25519.Verify(ed25519.PublicKey(pub), h.Sum(nil), sig) {
		return fmt.Errorf("release signature verification failed for %s", fp)
	}

	return nil
}
