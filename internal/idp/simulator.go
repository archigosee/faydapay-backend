package idp

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"sync"
	"time"

	"crypto/rand"
	"crypto/rsa"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// accessTokenTTL is how long a simulated access token works at /userinfo.
const accessTokenTTL = time.Hour

type OIDCSimulator struct {
	PrivateKey *rsa.PrivateKey
	Issuer     string

	mu     sync.Mutex
	grants map[string]grant // access token -> who signed in
}

type grant struct {
	sub     string
	expires time.Time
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
		grants:     make(map[string]grant),
	}, nil
}

// issueAccessToken returns an opaque token and remembers which citizen it is for.
func (s *OIDCSimulator) issueAccessToken(sub string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for token, g := range s.grants {
		if now.After(g.expires) {
			delete(s.grants, token)
		}
	}

	token := uuid.New().String()
	s.grants[token] = grant{sub: sub, expires: now.Add(accessTokenTTL)}
	return token
}

// citizenForToken looks up the citizen an access token was issued to.
func (s *OIDCSimulator) citizenForToken(token string) (Citizen, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	g, ok := s.grants[token]
	if !ok || time.Now().After(g.expires) {
		return Citizen{}, false
	}
	citizen, ok := MockCitizens[g.sub]
	return citizen, ok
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

// AuthorizeEndpoint renders the demo citizen selection page.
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

	// Render the demo sign-in page.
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
		"access_token": s.issueAccessToken(citizen.Sub),
		"token_type":   "Bearer",
		"expires_in":   int(accessTokenTTL.Seconds()),
		"id_token":     idToken,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// UserInfoEndpoint mocks the OIDC userinfo endpoint.
// GET /userinfo  (Authorization: Bearer <access_token>)
//
// Returns the citizen the access token was issued to, or 401 for a missing,
// unknown or expired token.
func (s *OIDCSimulator) UserInfoEndpoint(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		http.Error(w, "Missing bearer token", http.StatusUnauthorized)
		return
	}
	citizen, ok := s.citizenForToken(token)
	if !ok {
		http.Error(w, "Unknown or expired access token", http.StatusUnauthorized)
		return
	}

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
