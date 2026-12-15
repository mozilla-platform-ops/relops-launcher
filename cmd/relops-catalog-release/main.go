// relops-catalog-release prepares signed catalog assets without publishing them.
package main

import (
	"crypto/mldsa"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mozilla-platform-ops/relops-launcher/internal/catalog"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("relops-catalog-release", flag.ContinueOnError)
	keygen := flags.Bool("keygen", false, "generate an ML-DSA-65 catalog key pair (never overwrite)")
	private := flags.String("private-key", "", "catalog private key path outside the repository")
	public := flags.String("public-key", "catalog-public-key.txt", "catalog public key path")
	dir := flags.String("dir", "", "output directory for signed catalog assets")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *private == "" {
		return fmt.Errorf("expected --private-key")
	}
	if *keygen {
		if *dir != "" {
			return fmt.Errorf("--dir applies only when signing a catalog")
		}
		return generateKeys(*private, *public)
	}
	if *dir == "" {
		return fmt.Errorf("--dir is required when signing a catalog")
	}
	key, err := os.ReadFile(*private)
	if err != nil {
		return err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(key)))
	if err != nil {
		return fmt.Errorf("invalid catalog private key")
	}
	priv, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return fmt.Errorf("invalid ML-DSA-65 catalog private key: %w", err)
	}
	pub, err := os.ReadFile(*public)
	if err != nil {
		return err
	}
	data, err := os.ReadFile("quick_site/tools.json")
	if err != nil {
		return err
	}
	sig, err := priv.Sign(nil, data, nil)
	if err != nil {
		return fmt.Errorf("sign catalog: %w", err)
	}
	signature := []byte(base64.StdEncoding.EncodeToString(sig) + "\n")
	verified, err := catalog.VerifyRelease(data, signature, string(pub))
	if err != nil {
		return fmt.Errorf("verify catalog with the configured public key: %w", err)
	}
	if err := os.WriteFile(filepath.Join(*dir, "catalog.json"), data, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*dir, "catalog.json.sig"), signature, 0644); err != nil {
		return err
	}
	fmt.Println("catalog-" + verified.Revision)
	return nil
}

func generateKeys(privatePath, publicPath string) error {
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return err
	}
	private, err := os.OpenFile(privatePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer private.Close()
	public, err := os.OpenFile(publicPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		_ = os.Remove(privatePath)
		return err
	}
	defer public.Close()
	complete := false
	defer func() {
		if !complete {
			_ = os.Remove(privatePath)
			_ = os.Remove(publicPath)
		}
	}()
	if _, err := fmt.Fprintln(private, base64.StdEncoding.EncodeToString(key.Bytes())); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(public, base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())); err != nil {
		return err
	}
	if err := private.Close(); err != nil {
		return err
	}
	if err := public.Close(); err != nil {
		return err
	}
	complete = true
	return nil
}
