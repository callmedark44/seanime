// sign_release signs release assets with the Ed25519 update signing key.
// The detached signature (base64) is written to <file>.sig and covers the
// SHA-256 digest of the file. See docs/RELEASE_SIGNING.md.
//
//	go run ./codegen/sign_release -genkey -key update-signing-key.pem
//	go run ./codegen/sign_release -key update-signing-key.pem dist/*
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	var (
		keyPath = flag.String("key", "", "path to the Ed25519 private key (PEM, PKCS#8)")
		genKey  = flag.Bool("genkey", false, "generate a new key pair at -key and print the public key")
		outPath = flag.String("out", "", "signature output path (default <file>.sig); single input only")
	)
	flag.Parse()

	if *keyPath == "" {
		fail("missing -key")
	}

	if *genKey {
		if err := generateKey(*keyPath); err != nil {
			fail(err.Error())
		}
		return
	}

	priv, err := loadPrivateKey(*keyPath)
	if err != nil {
		fail(err.Error())
	}

	files := flag.Args()
	if len(files) == 0 {
		fail("no files to sign")
	}
	if *outPath != "" && len(files) > 1 {
		fail("-out can only be used with a single file")
	}

	for _, fp := range files {
		sig, err := signFile(priv, fp)
		if err != nil {
			fail(err.Error())
		}
		out := *outPath
		if out == "" {
			out = fp + ".sig"
		}
		if err := os.WriteFile(out, []byte(sig+"\n"), 0o644); err != nil {
			fail(err.Error())
		}
		fmt.Printf("%s -> %s\n", fp, out)
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "sign_release:", msg)
	os.Exit(1)
}

func generateKey(fp string) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}

	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}

	block := &pem.Block{Type: "PRIVATE KEY", Bytes: der}
	if err := os.WriteFile(fp, pem.EncodeToMemory(block), 0o600); err != nil {
		return err
	}

	fmt.Printf("private key written to %s (keep it secret; never commit it)\n", fp)
	fmt.Printf("public key (embed in internal/updater): %s\n", base64.StdEncoding.EncodeToString(pub))
	return nil
}

func loadPrivateKey(fp string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(fp)
	if err != nil {
		return nil, err
	}

	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%s: no PEM block found", fp)
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}

	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s: not an Ed25519 private key", fp)
	}

	return priv, nil
}

func signFile(priv ed25519.PrivateKey, fp string) (string, error) {
	f, err := os.Open(fp)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, h.Sum(nil))), nil
}
