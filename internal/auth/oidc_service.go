package auth

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type OIDCService struct {
	ClientID     string
	TokenURL     string
	UserInfoURL  string
	RedirectURI  string
	VaultService VaultProvider // Interface to get our Private Key
}

type VaultProvider interface {
	GetFaydaPrivateKey(ctx context.Context) (string, error)
}

// ExchangeCodeForToken swaps the code from Fayda for an Access Token
func (s *OIDCService) ExchangeCodeForToken(ctx context.Context, code string) (string, error) {
	// 1. Generate the Client Assertion (The signed JWT we built earlier)
	// This proves to Fayda that WE are FaydaPay.
	assertion, err := s.generateClientAssertion(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to generate assertion: %w", err)
	}

	// 2. Prepare the POST request
	data := url.Values{}
	data.Set("grant_type", "authorization_code")
	data.Set("code", code)
	data.Set("redirect_uri", s.RedirectURI)
	data.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	data.Set("client_assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, "POST", s.TokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var errorResp map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&errorResp)
		return "", fmt.Errorf("fayda returned error %d: %v", resp.StatusCode, errorResp)
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	token, ok := result["access_token"].(string)
	if !ok {
		return "", fmt.Errorf("access_token missing in response: %v", result)
	}

	return token, nil
}

// generateClientAssertion creates the signed JWT needed to talk to Fayda
func (s *OIDCService) generateClientAssertion(ctx context.Context) (string, error) {
	// Get PEM from Vault
	pemStr, err := s.VaultService.GetFaydaPrivateKey(ctx)
	if err != nil {
		return "", err
	}

	// Parse PEM block
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return "", fmt.Errorf("failed to parse PEM block containing the key")
	}

	// Parse RSA Private Key
	privateKey, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("failed to parse private key: %w", err)
	}

	now := time.Now()
	// These are the "Claims" Fayda expects per RFC 7523
	claims := jwt.MapClaims{
		"iss": s.ClientID,          // You (The Issuer)
		"sub": s.ClientID,          // You (The Subject)
		"aud": s.TokenURL,          // Fayda (The Audience)
		"jti": uuid.New().String(), // Unique ID to prevent "Replay Attacks"
		"exp": now.Add(5 * time.Minute).Unix(),
		"iat": now.Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)

	// Sign with the Private Key retrieved from Vault
	return token.SignedString(privateKey)
}

// FaydaUser represents the demographic data returned by Fayda
type FaydaUser struct {
	Sub       string `json:"sub"` // Pairwise identifier (Unique ID)
	FullName  string `json:"name"`
	Gender    string `json:"gender"`
	Birthdate string `json:"birthdate"`
	Picture   string `json:"picture"` // Base64 or URL of the National ID photo
}

// GetUserInfo fetches the user's profile using the access token
func (s *OIDCService) GetUserInfo(ctx context.Context, accessToken string) (*FaydaUser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", s.UserInfoURL, nil)
	if err != nil {
		return nil, err
	}

	// Important: The Token is your "Key" to the user's data
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("userinfo request failed with status: %d", resp.StatusCode)
	}

	var user FaydaUser
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return nil, fmt.Errorf("failed to decode userinfo: %w", err)
	}

	return &user, nil
}
