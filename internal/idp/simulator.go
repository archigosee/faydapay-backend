package idp

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"time"

	"crypto/rand"
	"crypto/rsa"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type OIDCSimulator struct {
	PrivateKey *rsa.PrivateKey
	Issuer     string
}

func NewOIDCSimulator(issuer string) (*OIDCSimulator, error) {
	// Generate a new RSA key pair for signing tokens.
	// In production this is replaced by the Vault-backed key.
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("failed to generate RSA key: %w", err)
	}

	return &OIDCSimulator{
		PrivateKey: privateKey,
		Issuer:     issuer,
	}, nil
}

func (s *OIDCSimulator) GenerateIDToken(citizen Citizen, clientID string) (string, error) {
	claims := jwt.MapClaims{
		"iss":  s.Issuer,
		"sub":  citizen.Sub,
		"aud":  clientID,
		"exp":  time.Now().Add(time.Hour).Unix(),
		"iat":  time.Now().Unix(),
		"name": citizen.Name,
		"role": citizen.Role, // Used for RBAC in admin console
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	return token.SignedString(s.PrivateKey)
}

// ─── HTTP Handlers ────────────────────────────────────────────────────────────

// AuthorizeEndpoint renders the Fayda-branded citizen selection UI.
// In production this is replaced by the real eSignet biometric PIN page.
//
// GET /authorize?client_id=...&redirect_uri=...&state=...&scope=...
func (s *OIDCSimulator) AuthorizeEndpoint(w http.ResponseWriter, r *http.Request) {
	clientID := r.URL.Query().Get("client_id")
	redirectURI := r.URL.Query().Get("redirect_uri")
	state := r.URL.Query().Get("state")
	scope := r.URL.Query().Get("scope")

	if clientID == "" || redirectURI == "" || state == "" {
		http.Error(w, "Missing required parameters: client_id, redirect_uri, state", http.StatusBadRequest)
		return
	}

	// Render the Fayda-branded login page.
	// The HTML form buttons call back to /authorize with an extra ?confirm=<code> param.
	tmpl, err := template.ParseFiles("web/templates/simulator_login.html")
	if err != nil {
		// Fallback: if template missing, auto-select Abebe (backward-compat)
		targetURL := fmt.Sprintf("%s?code=mock_auth_code_for_abebe&state=%s", redirectURI, state)
		http.Redirect(w, r, targetURL, http.StatusFound)
		return
	}

	data := map[string]string{
		"ClientID":    clientID,
		"RedirectURI": redirectURI,
		"State":       state,
		"Scope":       scope,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.Execute(w, data); err != nil {
		http.Error(w, "Template render error: "+err.Error(), http.StatusInternalServerError)
	}
}

// TokenEndpoint mocks the OIDC token endpoint.
// POST /token
func (s *OIDCSimulator) TokenEndpoint(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	code := r.FormValue("code")

	// Resolve the code to a citizen using the MockCodeMap.
	// Falls back to Abebe if an unknown/legacy code is supplied.
	sub, ok := MockCodeMap[code]
	if !ok {
		sub = "fayda_8822_9911" // Default: Abebe Bikila
	}

	citizen, exists := MockCitizens[sub]
	if !exists {
		http.Error(w, "Unknown citizen sub", http.StatusBadRequest)
		return
	}

	idToken, err := s.GenerateIDToken(citizen, r.FormValue("client_id"))
	if err != nil {
		http.Error(w, "Failed to generate ID token", http.StatusInternalServerError)
		return
	}

	// The access token is an opaque UUID; the ID token is the signed JWT.
	resp := map[string]interface{}{
		"access_token": uuid.New().String(),
		"token_type":   "Bearer",
		"expires_in":   3600,
		"id_token":     idToken,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// UserInfoEndpoint mocks the OIDC userinfo endpoint.
// GET /userinfo  (Authorization: Bearer <access_token>)
//
// A production implementation would look up the access token to find the user.
// The simulator returns Abebe by default since the access token is opaque/random.
//
// NOTE: For proper multi-citizen testing, store a token→sub mapping in the
// TokenEndpoint and look it up here. Tracked for Phase 2 enhancement.
func (s *OIDCSimulator) UserInfoEndpoint(w http.ResponseWriter, r *http.Request) {
	// Default to Abebe for now; see NOTE above for the improvement path.
	citizen := MockCitizens["fayda_8822_9911"]

	resp := map[string]interface{}{
		"sub":       citizen.Sub,
		"name":      citizen.Name,
		"birthdate": citizen.BirthDate,
		"gender":    citizen.Gender,
		"picture":   "https://via.placeholder.com/150", // Replace with real Fayda photo endpoint
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// WellKnownConfig serves the OIDC discovery document.
// GET /.well-known/openid-configuration
// This allows FlutterAppAuth to auto-discover endpoints without hardcoding URLs.
func (s *OIDCSimulator) WellKnownConfig(w http.ResponseWriter, r *http.Request) {
	config := map[string]interface{}{
		"issuer":                                s.Issuer,
		"authorization_endpoint":                s.Issuer + "/authorize",
		"token_endpoint":                        s.Issuer + "/token",
		"userinfo_endpoint":                     s.Issuer + "/userinfo",
		"jwks_uri":                              s.Issuer + "/jwks",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code"},
		"subject_types_supported":               []string{"pairwise"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid", "profile", "email", "address"},
		"token_endpoint_auth_methods_supported": []string{"private_key_jwt"},
		"claims_supported":                      []string{"sub", "name", "gender", "birthdate", "picture", "role"},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(config)
}
