package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/archigosee/faydapay-backend/internal/auth"
	"github.com/archigosee/faydapay-backend/internal/credit"
	"github.com/archigosee/faydapay-backend/internal/domain"
	"github.com/archigosee/faydapay-backend/internal/storage"
	"github.com/archigosee/faydapay-backend/internal/transport"
	"github.com/archigosee/faydapay-backend/internal/verification"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
)

func main() {
	// Load environment variables; fail-safe for containerized environments
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found; assuming environment variables are injected")
	}

	// Initialize Vault client for secret management
	vault, err := storage.NewVaultClient()
	if err != nil {
		log.Fatalf("Fatal: Vault client initialization failed: %v", err)
	}

	// Verify Vault connectivity and key access (Fail-Fast)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = vault.GetFaydaPrivateKey(ctx)
	if err != nil {
		log.Fatalf("Fatal: Failed to retrieve private key from Vault: %v", err)
	}
	fmt.Println("Secure connection to Vault established")

	// Configure OIDC service
	oidcService := &auth.OIDCService{
		ClientID:     os.Getenv("FAYDA_CLIENT_ID"),
		TokenURL:     os.Getenv("FAYDA_TOKEN_URL"),
		UserInfoURL:  os.Getenv("FAYDA_USERINFO_URL"),
		RedirectURI:  os.Getenv("FAYDA_REDIRECT_URI"),
		VaultService: vault,
	}

	// Initialize database connection
	// Note: Credentials should be managed via Vault in production environments
	dbHost := os.Getenv("DB_HOST")
	if dbHost == "" {
		dbHost = "localhost"
	}
	dbPort := os.Getenv("DB_PORT")
	if dbPort == "" {
		dbPort = "5432"
	}
	connStr := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		dbHost,
		dbPort,
		os.Getenv("POSTGRES_USER"),
		os.Getenv("POSTGRES_PASSWORD"),
		os.Getenv("POSTGRES_DB"),
	)

	userRepo, err := storage.NewPostgresRepo(connStr)
	if err != nil {
		log.Fatalf("❌ Database Connection Failed: %v", err)
	}
	log.Println("✅ Connected to PostgreSQL Database")

	// Initialize Credit Scoring Engine
	// Initialize Credit Scoring Engine
	telecomMock := &credit.MockTelecomProvider{}
	scoreEngine := &credit.ScoreEngine{
		Telecom:   telecomMock,
		Utilities: telecomMock, // Reusing mock for now
	}

	// Initialize B2B Verification Service
	b2bService := &verification.B2BService{
		UserRepo:    userRepo,
		ScoreEngine: scoreEngine,
	}

	// Initialize ServeMux (Router)
	mux := http.NewServeMux()

	// Register HTTP handlers

	// Landing Page: The "Web Handshake"
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		tmpl := template.Must(template.ParseFiles("web/templates/index.html"))
		if err := tmpl.Execute(w, nil); err != nil {
			log.Printf("Template Error: %v", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		}
	})

	// Login: Initiates OIDC flow via Fayda
	mux.HandleFunc("/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		// 1. Configuration (Replace with Sandbox details from NIDP)
		authEndpoint := os.Getenv("FAYDA_AUTH_URL")
		if authEndpoint == "" {
			authEndpoint = "https://esignet.id.et/authorize" // Fallback/Default
		}

		// Generate random state for CSRF protection
		state, err := generateRandomState()
		if err != nil {
			http.Error(w, "Failed to generate state", http.StatusInternalServerError)
			return
		}

		// Save state in a secure cookie
		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_state",
			Value:    state,
			Expires:  time.Now().Add(10 * time.Minute),
			HttpOnly: true,
			// Secure:   true, // Uncomment in production (HTTPS)
		})

		authURL := fmt.Sprintf("%s?client_id=%s&response_type=code&scope=openid profile address&redirect_uri=%s&state=%s",
			os.Getenv("FAYDA_AUTH_URL"),
			os.Getenv("FAYDA_CLIENT_ID"),
			os.Getenv("FAYDA_REDIRECT_URI"),
			state,
		)
		http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
	})

	// Credit Score Endpoint: Calculates eligibility based on alternative data
	mux.HandleFunc("/v1/credit/score", func(w http.ResponseWriter, r *http.Request) {
		sub := r.URL.Query().Get("sub")
		if sub == "" {
			http.Error(w, "Query parameter 'sub' is required", http.StatusBadRequest)
			return
		}

		profile, err := scoreEngine.CalculateScore(r.Context(), sub)
		if err != nil {
			log.Printf("Scoring Error: %v", err)
			http.Error(w, "Internal scoring error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(profile); err != nil {
			log.Printf("Encoding Error: %v", err)
		}
	})

	// B2B Verification Endpoint (Revenue Gateway)
	mux.HandleFunc("/v1/b2b/verify", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req domain.VerificationRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}

		res, err := b2bService.VerifyUser(r.Context(), req)
		if err != nil {
			log.Printf("B2B Verification Error: %v", err)
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(res); err != nil {
			log.Printf("B2B Encoding Error: %v", err)
		}
	})

	// Callback: Exchanges code for token
	mux.HandleFunc("/v1/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		// 1. CSRF Validation
		stateCookie, err := r.Cookie("oauth_state")
		if err != nil {
			http.Error(w, "State cookie missing", http.StatusBadRequest)
			return
		}

		queryState := r.URL.Query().Get("state")
		if queryState != stateCookie.Value {
			http.Error(w, "Invalid state (CSRF detected)", http.StatusForbidden)
			return
		}

		// Clear the cookie
		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_state",
			Value:    "",
			Expires:  time.Unix(0, 0),
			HttpOnly: true,
		})

		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "No code provided", http.StatusBadRequest)
			return
		}

		// 2. Exchange code for token securely using Vault-signed assertion
		token, err := oidcService.ExchangeCodeForToken(r.Context(), code)
		if err != nil {
			log.Printf("Auth Error: %v", err)
			http.Error(w, "Authentication failed", http.StatusInternalServerError)
			return
		}

		// 3. Fetch real user data from Fayda
		faydaUser, err := oidcService.GetUserInfo(r.Context(), token)
		if err != nil {
			log.Printf("User Info Error: %v", err)
			http.Error(w, "Failed to fetch profile", http.StatusInternalServerError)
			return
		}

		// User Onboarding & Verification
		// Idempotent check: Retrieved existing user or provision new record
		existingUser, err := userRepo.GetByFaydaSub(r.Context(), faydaUser.Sub)
		if err != nil {
			log.Printf("Database Error: %v", err)
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		if existingUser == nil {
			newUser := &domain.User{
				ID:         uuid.New().String(),
				FaydaSub:   faydaUser.Sub,
				FullName:   faydaUser.FullName,
				VerifiedAt: time.Now(),
			}

			// Persist new user with strict data minimization
			err = userRepo.Create(r.Context(), newUser)
			if err != nil {
				log.Printf("Failed to create user record: %v", err)
				http.Error(w, "Database error", http.StatusInternalServerError)
				return
			}
			log.Printf("New User Onboarded: %s", newUser.FullName)
		} else {
			log.Printf("User Return: %s", existingUser.FullName)
		}

		fmt.Fprintf(w, "Welcome to FaydaPay, %s! Your KYC is complete. You are legally onboarded.", faydaUser.FullName)
		log.Printf("[AUDIT] Verified User: %s (Sub: %s)", faydaUser.FullName, faydaUser.Sub)
	})

	// Wrap the router in middleware (Recovery outermost)
	// Compliance: Ensure 100% of requests are logged
	secureHandler := transport.RecoveryMiddleware(transport.LoggingMiddleware(mux))

	log.Println("🚀 FaydaPay Backend Hardened & Starting on :8080...")
	log.Fatal(http.ListenAndServe(":8080", secureHandler))
}

func generateRandomState() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}
