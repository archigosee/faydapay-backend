package idp

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type OIDCSimulator struct {
	PrivateKey *rsa.PrivateKey
	Issuer     string
}

func NewOIDCSimulator(issuer string) (*OIDCSimulator, error) {
	// Generate a new RSA key pair for signing tokens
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
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	// We'll sign this using a key stored in HashiCorp Vault in production
	return token.SignedString(s.PrivateKey)
}

// HTTP Handlers

// AuthorizeEndpoint mocks the OIDC authorization endpoint
// GET /authorize?client_id=...&redirect_uri=...&state=...
func (s *OIDCSimulator) AuthorizeEndpoint(w http.ResponseWriter, r *http.Request) {
	clientID := r.URL.Query().Get("client_id")
	redirectURI := r.URL.Query().Get("redirect_uri")
	state := r.URL.Query().Get("state")

	if clientID == "" || redirectURI == "" || state == "" {
		http.Error(w, "Missing required parameters", http.StatusBadRequest)
		return
	}

	// In a real browser, this would show a login screen.
	// For the simulator, we'll auto-select a default citizen ("Abebe Bikila")
	// In the future, we could show a simple HTML page to pick a user.

	// For now, let's just assume success and redirect back with a "code".
	// The code is just the sub for simplicity in this mock, or a random string.
	// Let's use a random code and map it to a user in memory if we wanted to be strict,
	// but for this MVP, we'll encode the sub in the code or just hardcode for the token exchange.

	// Better approach: Redirect to a selection page, OR just pick one for now.
	// Let's pick "fayda_8822_9911" (Abebe) as the default auto-login.

	code := "mock_auth_code_for_abebe"

	// Redirect back to the app
	targetURL := fmt.Sprintf("%s?code=%s&state=%s", redirectURI, code, state)
	http.Redirect(w, r, targetURL, http.StatusFound)
}

// TokenEndpoint mocks the OIDC token endpoint
// POST /token
func (s *OIDCSimulator) TokenEndpoint(w http.ResponseWriter, r *http.Request) {
	// Parse form data
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	// In a real IdP, we'd validate the code, client_assertion, etc.
	// For the simulator, we just return a valid token for our mock user.

	// Map the mock code to a user
	var citizen Citizen
	code := r.FormValue("code")
	if code == "mock_auth_code_for_abebe" {
		citizen = MockCitizens["fayda_8822_9911"]
	} else {
		// Default or random fallback if needed, or error
		// Let's just default to Abebe for any code for now to be robust in demos
		citizen = MockCitizens["fayda_8822_9911"]
	}

	idToken, err := s.GenerateIDToken(citizen, r.FormValue("client_id"))
	if err != nil {
		http.Error(w, "Failed to generate ID token", http.StatusInternalServerError)
		return
	}

	// Create a mock access token (opaque string)
	accessToken := uuid.New().String()

	resp := map[string]interface{}{
		"access_token": accessToken,
		"token_type":   "Bearer",
		"expires_in":   3600,
		"id_token":     idToken,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// UserInfoEndpoint mocks the OIDC userinfo endpoint
// GET /userinfo
func (s *OIDCSimulator) UserInfoEndpoint(w http.ResponseWriter, r *http.Request) {
	// In a real world, we'd look up the user by the Access Token.
	// Here we'll just return using the standard mock user.
	// A more advanced simulator would store the token->user mapping.

	// For the demo "Simulator", we return the default user.
	citizen := MockCitizens["fayda_8822_9911"]

	resp := map[string]interface{}{
		"sub":       citizen.Sub,
		"name":      citizen.Name,
		"birthdate": citizen.BirthDate,
		"gender":    citizen.Gender,
		"picture":   "https://via.placeholder.com/150",
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
