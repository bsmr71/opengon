package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"strings"

	"opengon/internal/supporter"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "init":
		fs := flag.NewFlagSet("init", flag.ExitOnError)
		out := fs.String("out", "opengon-supporter.key", "Private key output path (keep secret, gitignored)")
		_ = fs.Parse(os.Args[2:])

		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fatal(err)
		}
		if err := os.WriteFile(*out, []byte(hex.EncodeToString(priv)+"\n"), 0o600); err != nil {
			fatal(err)
		}
		fmt.Printf("Private key saved to: %s (DO NOT COMMIT THIS FILE)\n", *out)
		fmt.Printf("Public key hex: %s\n", hex.EncodeToString(pub))

	case "issue":
		fs := flag.NewFlagSet("issue", flag.ExitOnError)
		keyFile := fs.String("keyfile", "opengon-supporter.key", "Path to Ed25519 private key hex file")
		name := fs.String("name", "", "Supporter display name (required)")
		tier := fs.String("tier", "supporter", "Tier: supporter | sponsor | backer")
		_ = fs.Parse(os.Args[2:])

		if strings.TrimSpace(*name) == "" {
			fatal(fmt.Errorf("-name is required"))
		}
		raw, err := os.ReadFile(*keyFile)
		if err != nil {
			fatal(err)
		}
		privBytes, err := hex.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil {
			fatal(err)
		}
		key, err := supporter.SignKey(ed25519.PrivateKey(privBytes), *name, supporter.Tier(*tier))
		if err != nil {
			fatal(err)
		}
		fmt.Println(key)

	case "verify":
		fs := flag.NewFlagSet("verify", flag.ExitOnError)
		key := fs.String("key", "", "Supporter key to verify")
		_ = fs.Parse(os.Args[2:])

		pub, err := hex.DecodeString(supporter.DefaultPublicKeyHex)
		if err != nil {
			fatal(err)
		}
		st, err := supporter.VerifyOfflineKeyWithPub(*key, ed25519.PublicKey(pub))
		if err != nil {
			fatal(err)
		}
		fmt.Printf("VALID — Name: %s | Tier: %s | Issued: %s\n", st.Name, st.TierLabel, st.IssuedAt)

	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("OpenGon Supporter Keygen CLI")
	fmt.Println("  opengon-keygen init   [-out opengon-supporter.key]")
	fmt.Println("  opengon-keygen issue  -name \"Budi\" -tier supporter|sponsor|backer")
	fmt.Println("  opengon-keygen verify -key \"OG-SUP-...\"")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)
	os.Exit(1)
}
