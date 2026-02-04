package auth

import (
	"crypto/rsa"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type FaydaConfig struct {
	ClientID      string
	TokenEndpoint string // e.g., https://id.gov.et/token
	PrivateKey    *rsa.PrivateKey
}

// GenerateClientAssertion creates the signed JWT needed to talk to Fayda
func GenerateClientAssertion(cfg FaydaConfig) (string, error) {
	now := time.Now()
	
	// These are the "Claims" Fayda expects per RFC 7523
	claims := jwt.MapClaims{
		"iss": cfg.ClientID,             // You (The Issuer)
		"sub": cfg.ClientID,             // You (The Subject)
		"aud": cfg.TokenEndpoint,        // Fayda (The Audience)
		"jti": uuid.New().String(),      // Unique ID to prevent "Replay Attacks"
		"exp": now.Add(5 * time.Minute).Unix(),
		"iat": now.Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	
	// Sign with your Private Key
	return token.SignedString(cfg.PrivateKey)
}