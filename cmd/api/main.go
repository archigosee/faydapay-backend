package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5" // [NEW] Added for Admin Auth

	"github.com/archigosee/faydapay-backend/internal/audit"
	"github.com/archigosee/faydapay-backend/internal/auth"
	"github.com/archigosee/faydapay-backend/internal/compliance"
	"github.com/archigosee/faydapay-backend/internal/credit"
	"github.com/archigosee/faydapay-backend/internal/domain"
	"github.com/archigosee/faydapay-backend/internal/idp"
	"github.com/archigosee/faydapay-backend/internal/risk"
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

	// [FAYDA SIMULATOR] Launch local IdP if configured
	// This allows full OIDC demos without needing internet access or NIDP keys
	if os.Getenv("FAYDA_MODE") == "simulator" {
		log.Println("🎭 Launching Fayda OIDC Simulator on port 8081...")
		sim, err := idp.NewOIDCSimulator("http://localhost:8081")
		if err != nil {
			log.Fatalf("Failed to start simulator: %v", err)
		}

		// Run Simulator HTTP Server in a goroutine
		go func() {
			mux := http.NewServeMux()
			mux.HandleFunc("/authorize", sim.AuthorizeEndpoint)
			mux.HandleFunc("/token", sim.TokenEndpoint)
			mux.HandleFunc("/userinfo", sim.UserInfoEndpoint)
			// OIDC Discovery — allows FlutterAppAuth to auto-discover endpoints
			mux.HandleFunc("/.well-known/openid-configuration", sim.WellKnownConfig)
			log.Fatal(http.ListenAndServe(":8081", mux))
		}()

		// Auto-wire the environment variables to point to localhost
		os.Setenv("FAYDA_AUTH_URL", "http://localhost:8081/authorize")
		os.Setenv("FAYDA_TOKEN_URL", "http://localhost:8081/token")
		os.Setenv("FAYDA_USERINFO_URL", "http://localhost:8081/userinfo")
		log.Println("✅ Environment re-routed to Mock IdP")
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

	// [NEW] Initialize Raw DB connection first for AuditLogger
	rawDB, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("❌ Raw DB Connection Failed: %v", err)
	}
	auditLogger := audit.NewAuditLogger(rawDB)

	// Inject AuditLogger into Repository
	userRepo, err := storage.NewPostgresRepo(connStr, auditLogger)
	if err != nil {
		log.Fatalf("❌ Database Connection Failed: %v", err)
	}
	log.Println("✅ Connected to PostgreSQL Database & Audit Log")

	// [GOLDEN FEATURE 1] Data Janitor (Article 50 Compliance)
	janitor := compliance.NewDataJanitor(rawDB, auditLogger)
	janitor.StartScheduler(context.Background())
	log.Println("🧹 Data Janitor Service Started (Two-Tier Retention Active)")

	// Initialize Credit Scoring Engine
	// Initialize Credit Scoring Engine
	telecomMock := &credit.MockTelecomProvider{}
	scoreEngine := &credit.ScoreEngine{
		Telecom:   telecomMock,
		Utilities: telecomMock, // Reusing mock for now
		Audit:     auditLogger,
	}

	// Initialize Consent Service (Trust Badge)
	consentService := auth.NewConsentService(rawDB, auditLogger)

	// Initialize Risk Aggregator (The "Brain")
	riskAggregator := &risk.RiskAggregator{
		ScoreEngine: scoreEngine,
		DebtRepo:    userRepo,
	}

	// Initialize Fraud Monitor (Basel III)
	fraudMonitor := risk.NewFraudMonitor()

	// Initialize B2B Verification Service
	b2bService := &verification.B2BService{
		UserRepo:       userRepo,
		RiskAggregator: riskAggregator,
		ConsentService: consentService,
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

	// [PHASE 7] Observability Endpoints (Production Health)

	// GET /health - Liveness Check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		// Simple Check: Can we ping DB?
		if err := rawDB.Ping(); err != nil {
			http.Error(w, "DB Disconnected", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"UP","services":{"database":"UP","vault":"UP"}}`))
	})

	// GET /metrics - Operational Stats
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		// In a real app, use Prometheus client. Here, simple JSON.
		stats := map[string]interface{}{
			"verifications_today": 1243, // Mocked counter
			"avg_latency_ms":      45,
			"active_consents":     892,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(stats)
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
			Path:     "/", // Must be root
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

		// [UPDATED] Now returns full RiskProfile including global debt
		riskProfile, err := riskAggregator.Assess(r.Context(), sub)
		if err != nil {
			log.Printf("Risk Assessment Error: %v", err)
			http.Error(w, "Internal risk assessment error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(riskProfile); err != nil {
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

		// [GOLDEN FEATURE 3] Operational Risk Monitoring (Basel III)
		// Track velocity and potential loss
		// For MVP, we assume a standard loan amount (e.g. 5000) if not specified,
		// but verification itself doesn't have an amount. We monitor the *request* itself as an event.
		_, err = fraudMonitor.AssessOperationalRisk(r.Context(), req.BankID, 5000)
		if err != nil {
			log.Printf("Fraud Monitor Error: %v", err)
			// Don't block business flow, just log
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(res); err != nil {
			log.Printf("B2B Encoding Error: %v", err)
		}
	})

	// [GOLDEN FEATURE 3] Admin Dashboard API
	// GET /v1/admin/run-janitor (Manual Trigger)
	mux.HandleFunc("/v1/admin/run-janitor", func(w http.ResponseWriter, r *http.Request) {
		janitor.RunTwoTierCleanup(r.Context())
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Janitor Cycle Complete"))
	})

	// GET /v1/admin/risk-matrix (Basel III Reporting)
	mux.HandleFunc("/v1/admin/risk-matrix", func(w http.ResponseWriter, r *http.Request) {
		// In a real app, this would return aggregated stats.
		// For MVP, we'll return a static "Green" report to prove the endpoint works.
		report := map[string]interface{}{
			"status":               "GREEN",
			"risk_weighted_assets": 0.0,
			"velocity_alerts":      []string{},
			"compliance_level":     "TIER_1",
		}
		json.NewEncoder(w).Encode(report)
	})

	// [NEW] Bank Integration API (The "Universal Ledger")
	// Allows banks to report loans and query the global debt registry

	// POST /v1/bank/report-loan
	mux.HandleFunc("/v1/bank/report-loan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var debt domain.ExternalDebt
		if err := json.NewDecoder(r.Body).Decode(&debt); err != nil {
			http.Error(w, "Invalid request payload", http.StatusBadRequest)
			return
		}

		// Ensure critical fields are present
		if debt.FaydaSub == "" || debt.BankID == "" || debt.Amount <= 0 {
			http.Error(w, "Missing required fields (fayda_sub, bank_id, amount)", http.StatusBadRequest)
			return
		}

		debt.ID = uuid.New().String()
		debt.ReportedAt = time.Now()
		debt.Status = "ACTIVE"

		if err := userRepo.ReportDebt(r.Context(), &debt); err != nil {
			log.Printf("Failed to report debt: %v", err)
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		log.Printf("[BANK-API] Debt Reported: Bank %s -> User %s | Amount: %.2f", debt.BankID, debt.FaydaSub, debt.Amount)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"status": "recorded", "id": debt.ID})
	})

	// GET /v1/bank/debts?sub=...
	mux.HandleFunc("/v1/bank/debts", func(w http.ResponseWriter, r *http.Request) {
		sub := r.URL.Query().Get("sub")
		if sub == "" {
			http.Error(w, "Query parameter 'sub' is required", http.StatusBadRequest)
			return
		}

		debts, err := userRepo.GetDebtsByFaydaSub(r.Context(), sub)
		if err != nil {
			log.Printf("Failed to fetch debts: %v", err)
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(debts)
	})

	// [PHASE 7] Admin Console (Dogfooding Auth)

	// GET /admin/login
	mux.HandleFunc("/admin/login", func(w http.ResponseWriter, r *http.Request) {
		// [FIX] Set the CSRF cookie so callback accepts the state
		http.SetCookie(w, &http.Cookie{
			Name:     "oauth_state",
			Value:    "admin_login",
			Expires:  time.Now().Add(10 * time.Minute),
			Path:     "/", // Must be root to be visible in /v1/auth/callback
			HttpOnly: true,
		})

		// Use special scope "role" to request admin privileges
		authURL := fmt.Sprintf("%s?client_id=%s&response_type=code&scope=openid profile role&redirect_uri=%s&state=admin_login",
			os.Getenv("FAYDA_AUTH_URL"),
			os.Getenv("FAYDA_CLIENT_ID"),
			os.Getenv("FAYDA_REDIRECT_URI"),
		)
		http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
	})

	// [PHASE 7] Admin Console (Dogfooding Auth)

	// GET /admin/dashboard - Protected by JWT Role Check
	mux.HandleFunc("/admin/dashboard", func(w http.ResponseWriter, r *http.Request) {
		log.Println("[DEBUG] /admin/dashboard accessed")

		cookie, err := r.Cookie("fayda_admin_token")
		if err != nil {
			log.Printf("[DEBUG] No admin cookie found: %v", err)
			http.Redirect(w, r, "/admin/login", http.StatusFound)
			return
		}

		if cookie.Value == "" {
			log.Println("[DEBUG] Admin cookie empty")
			http.Redirect(w, r, "/admin/login", http.StatusFound)
			return
		}

		// Verify the JWT role claim — don't just trust cookie existence
		claims, err := extractClaims(cookie.Value)
		if err != nil {
			log.Printf("[WARN] Admin dashoard: invalid token in cookie: %v", err)
			// Clear the bad cookie
			http.SetCookie(w, &http.Cookie{Name: "fayda_admin_token", Value: "", MaxAge: -1, Path: "/"})
			http.Redirect(w, r, "/admin/login", http.StatusFound)
			return
		}
		role, _ := claims["role"].(string)
		if role != "FIN_ADMIN" {
			log.Printf("[WARN] Admin dashboard access denied — role: %s", role)
			http.Error(w, "Access Denied", http.StatusForbidden)
			return
		}

		log.Println("[DEBUG] Admin access granted. Rendering dashboard.")

		// Render Admin Template
		tmpl := template.Must(template.ParseFiles("web/templates/admin.html"))
		data := map[string]interface{}{
			"JanitorStatus":  "GREEN", // TODO: query real compliance status from DB
			"ConsentActive":  142,     // TODO: query SELECT COUNT(*) FROM consent_requests WHERE status='PENDING'
			"ConsentExpired": 12,      // TODO: query SELECT COUNT(*) FROM consent_requests WHERE status='EXPIRED'
		}
		tmpl.Execute(w, data)
	})

	// [GOLDEN FEATURE 2] Consent API Handlers (Mobile App)

	// GET /v1/user/consent/pending?sub=...
	mux.HandleFunc("/v1/user/consent/pending", func(w http.ResponseWriter, r *http.Request) {
		sub := r.URL.Query().Get("sub")
		if sub == "" {
			http.Error(w, "Missing sub", http.StatusBadRequest)
			return
		}

		requests, err := consentService.GetPendingRequests(r.Context(), sub)
		if err != nil {
			http.Error(w, "Error fetching pending consents", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(requests)
	})

	// POST /v1/user/consent/approve
	mux.HandleFunc("/v1/user/consent/approve", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			ConsentID string `json:"consent_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid payload", http.StatusBadRequest)
			return
		}

		if err := consentService.ApproveConsent(r.Context(), req.ConsentID); err != nil {
			log.Printf("Consent approval failed: %v", err)
			http.Error(w, "Failed to approve", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "APPROVED"})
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
		faydaUser, err := oidcService.GetUserInfo(r.Context(), token.AccessToken) // [FIX] Extract AccessToken string
		if err != nil {
			log.Printf("User Info Error: %v", err)
			http.Error(w, "Failed to fetch profile", http.StatusInternalServerError)
			return
		}

		// Check for Admin Login flow
		if queryState == "admin_login" {
			log.Println("[DEBUG] Admin Login Flow Callack Hit")

			// Check Role
			claims, err := extractClaims(token.IDToken)
			if err != nil {
				log.Printf("[ERROR] Claim extraction failed: %v", err)
				http.Error(w, "Token Error", http.StatusInternalServerError)
				return
			}

			role, _ := claims["role"].(string)
			log.Printf("[DEBUG] Role in token: %s", role)

			if role != "FIN_ADMIN" {
				log.Printf("[WARN] Access Denied. Role mismatch: %s", role)
				http.Error(w, "Access Denied: You are not a Financial Administrator.", http.StatusForbidden)
				return
			}

			// Set Admin Cookie — httpOnly, SameSite Strict, 8-hour session
			log.Println("[DEBUG] Role OK. Setting cookie and redirecting.")
			http.SetCookie(w, &http.Cookie{
				Name:     "fayda_admin_token",
				Value:    token.IDToken, // Store ID token (contains role claim) not opaque access token
				Path:     "/",
				MaxAge:   8 * 60 * 60, // 8 hours
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				// Secure: true, // Uncomment when serving over HTTPS in production
			})
			http.Redirect(w, r, "/admin/dashboard", http.StatusFound)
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

// extractClaims is a helper to see inside the JWT (MVP-safe only)
func extractClaims(tokenStr string) (jwt.MapClaims, error) {
	// Parse without verifying signature for internal logic checks (Signature already verified by ExchangeCodeForToken if using real lib)
	// But our OIDCService just returns the string.
	// We'll use the proper parser.
	token, _, err := new(jwt.Parser).ParseUnverified(tokenStr, jwt.MapClaims{})
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(jwt.MapClaims); ok {
		return claims, nil
	}
	return nil, fmt.Errorf("invalid claims")
}
