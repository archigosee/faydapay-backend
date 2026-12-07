package main

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const adminCookie = "fayda_admin_token"

// adminSessionKey signs the admin console's own session cookie.
//
// The cookie used to hold the IdP's ID token, and the dashboard only decoded it
// (ParseUnverified). Anyone could hand-craft a token with role=FIN_ADMIN and walk
// in. Now the callback checks the role once, on a token it received straight from
// the token endpoint, and the cookie carries a short HS256 token signed with this key.
var adminSessionKey []byte

// loadAdminSessionKey reads ADMIN_SESSION_SECRET (32+ characters). Without it a
// random key is generated, which is fine locally: admin sessions just end on restart.
func loadAdminSessionKey() []byte {
	if s := os.Getenv("ADMIN_SESSION_SECRET"); len(s) >= 32 {
		return []byte(s)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		log.Fatalf("generate admin session key: %v", err)
	}
	log.Println("ADMIN_SESSION_SECRET not set: using a random key, admin sessions end on restart")
	return key
}

// newAdminSession returns a signed, 8-hour session token for a FIN_ADMIN.
func newAdminSession(sub string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":  sub,
		"role": "FIN_ADMIN",
		"iat":  now.Unix(),
		"exp":  now.Add(8 * time.Hour).Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(adminSessionKey)
}

// adminFromRequest checks the admin cookie: signature, algorithm, expiry and role.
func adminFromRequest(r *http.Request) (jwt.MapClaims, error) {
	c, err := r.Cookie(adminCookie)
	if err != nil || c.Value == "" {
		return nil, errors.New("no admin session")
	}
	claims := jwt.MapClaims{}
	_, err = jwt.ParseWithClaims(c.Value, claims,
		func(*jwt.Token) (interface{}, error) { return adminSessionKey, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}
	if role, _ := claims["role"].(string); role != "FIN_ADMIN" {
		return nil, errors.New("session is not FIN_ADMIN")
	}
	return claims, nil
}

// requireAdmin guards the /v1/admin API with the same session as the console.
func requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := adminFromRequest(r); err != nil {
			http.Error(w, "admin session required", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}
