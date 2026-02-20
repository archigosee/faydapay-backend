package storage

import (
	"context"
	"fmt"
	"os"

	"github.com/hashicorp/vault/api"
)

type VaultClient struct {
	client *api.Client
}

// NewVaultClient initializes a connection using environment variables
func NewVaultClient() (*VaultClient, error) {
	config := api.DefaultConfig()

	// Read from .env or system environment
	config.Address = os.Getenv("VAULT_ADDR") // e.g., http://127.0.0.1:8200

	client, err := api.NewClient(config)
	if err != nil {
		return nil, fmt.Errorf("unable to initialize Vault client: %w", err)
	}

	// Set the token (we use the root token for now, but in production, we use AppRole)
	client.SetToken(os.Getenv("VAULT_TOKEN"))

	return &VaultClient{client: client}, nil
}

// GetFaydaPrivateKey retrieves the RSA key we stored earlier
func (v *VaultClient) GetFaydaPrivateKey(ctx context.Context) (string, error) {
	path := os.Getenv("VAULT_FAYDA_KEYS_PATH")
	if path == "" {
		path = "secret/data/faydapay/keys"
	}
	secret, err := v.client.Logical().Read(path)
	if err != nil {
		return "", fmt.Errorf("failed to read secret from vault: %w", err)
	}

	if secret == nil || secret.Data["data"] == nil {
		return "", fmt.Errorf("secret not found at path")
	}

	// Extract the nested 'private_key' field from KV v2 response
	data := secret.Data["data"].(map[string]interface{})
	key, ok := data["private_key"].(string)
	if !ok {
		return "", fmt.Errorf("private_key field is missing or not a string")
	}

	return key, nil
}
