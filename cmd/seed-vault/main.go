// Seed Vault with an RSA key for FaydaPay backend (dev/simulator).
// Usage: from repo root, run: go run ./cmd/seed-vault
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log"
	"os"

	"github.com/hashicorp/vault/api"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env found; using env vars")
	}
	addr := os.Getenv("VAULT_ADDR")
	if addr == "" {
		addr = "http://127.0.0.1:8200"
	}
	token := os.Getenv("VAULT_TOKEN")
	if token == "" {
		log.Fatal("VAULT_TOKEN is required")
	}

	config := api.DefaultConfig()
	config.Address = addr
	client, err := api.NewClient(config)
	if err != nil {
		log.Fatalf("Vault client: %v", err)
	}
	client.SetToken(token)

	// Generate RSA 2048 (PKCS#1 for backend's x509.ParsePKCS1PrivateKey)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		log.Fatalf("Generate key: %v", err)
	}
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	pemBytes := pem.EncodeToMemory(block)
	if pemBytes == nil {
		log.Fatal("PEM encode failed")
	}
	privateKey := string(pemBytes)

	// Ensure KV v2 at "kv"
	mounts, err := client.Sys().ListMounts()
	if err != nil {
		log.Fatalf("List mounts: %v", err)
	}
	if _, ok := mounts["kv/"]; !ok {
		err = client.Sys().Mount("kv", &api.MountInput{Type: "kv", Options: map[string]string{"version": "2"}})
		if err != nil {
			log.Fatalf("Enable kv: %v", err)
		}
		log.Println("Mounted kv/ (KV v2)")
	}

	// Write secret
	path := "kv/data/faydapay/keys"
	_, err = client.Logical().Write(path, map[string]interface{}{
		"data": map[string]interface{}{
			"private_key": privateKey,
		},
	})
	if err != nil {
		log.Fatalf("Write secret: %v", err)
	}
	fmt.Println("Vault seeded at", path)
}
