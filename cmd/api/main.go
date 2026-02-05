package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/archigosee/faydapay-backend/internal/auth"
	"github.com/archigosee/faydapay-backend/internal/storage"
	"github.com/joho/godotenv"
)

func main() {
	// 0. Load .env file
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	// 1. Initialize Vault
	vault, err := storage.NewVaultClient()
	if err != nil {
		log.Fatalf("❌ Security Failure: %v", err)
	}

	// 2. Test fetching the key at startup (Fail-Fast principle)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = vault.GetFaydaPrivateKey(ctx)
	if err != nil {
		log.Fatalf("❌ Vault Key Retrieval Failed: %v", err)
	}
	fmt.Println("✅ Securely connected to Vault and verified Private Key access.")

	// 3. Initialize OIDC Service
	oidcService := &auth.OIDCService{
		ClientID:     os.Getenv("FAYDA_CLIENT_ID"),
		TokenURL:     os.Getenv("FAYDA_TOKEN_URL"),
		UserInfoURL:  os.Getenv("FAYDA_USERINFO_URL"),
		RedirectURI:  os.Getenv("FAYDA_REDIRECT_URI"),
		VaultService: vault,
	}

	// 4. Register Routes
	// Login: Redirects user to Fayda
	http.HandleFunc("/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		// In production, use state to prevent CSRF
		authURL := fmt.Sprintf("%s?client_id=%s&response_type=code&scope=openid profile address&redirect_uri=%s&state=random_string",
			os.Getenv("FAYDA_AUTH_URL"),
			os.Getenv("FAYDA_CLIENT_ID"),
			os.Getenv("FAYDA_REDIRECT_URI"),
		)
		http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
	})

	// Callback: Exchanges code for token
	http.HandleFunc("/v1/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "No code provided", http.StatusBadRequest)
			return
		}

		// Exchange code for token securely using Vault-signed assertion
		token, err := oidcService.ExchangeCodeForToken(r.Context(), code)
		if err != nil {
			log.Printf("Auth Error: %v", err)
			http.Error(w, "Authentication failed", http.StatusInternalServerError)
			return
		}

		fmt.Fprintf(w, "Success! You are now verified. Access Token: %s", token)
	})

	log.Println("🚀 FaydaPay Backend starting on :8080...")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
