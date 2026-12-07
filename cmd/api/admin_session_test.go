package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func requestWithCookie(value string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	r.AddCookie(&http.Cookie{Name: adminCookie, Value: value})
	return r
}

func TestAdminSession(t *testing.T) {
	adminSessionKey = []byte("test-key-test-key-test-key-test-key")

	good, err := newAdminSession("fayda_admin_001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := adminFromRequest(requestWithCookie(good)); err != nil {
		t.Fatalf("valid session rejected: %v", err)
	}

	// A token anyone can make: right claims, unsigned. This used to get in.
	forged, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"role": "FIN_ADMIN", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)

	// Signed with someone else's key.
	otherKey, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role": "FIN_ADMIN", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte("not-the-server-key-not-the-server-key"))

	expired, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role": "FIN_ADMIN", "exp": time.Now().Add(-time.Minute).Unix(),
	}).SignedString(adminSessionKey)

	citizen, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role": "CITIZEN", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(adminSessionKey)

	noExpiry, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role": "FIN_ADMIN",
	}).SignedString(adminSessionKey)

	// Flip a character in the signature of a good token.
	tampered := good[:len(good)-2] + map[bool]string{true: "A", false: "B"}[!strings.HasSuffix(good[:len(good)-1], "A")] + good[len(good)-1:]

	for name, token := range map[string]string{
		"unsigned": forged, "other key": otherKey, "expired": expired,
		"citizen role": citizen, "no expiry": noExpiry, "tampered": tampered, "garbage": "abc",
	} {
		if _, err := adminFromRequest(requestWithCookie(token)); err == nil {
			t.Errorf("%s: accepted, want rejected", name)
		}
	}

	if _, err := adminFromRequest(httptest.NewRequest(http.MethodGet, "/", nil)); err == nil {
		t.Error("no cookie: accepted, want rejected")
	}
}

func TestRequireAdmin(t *testing.T) {
	adminSessionKey = []byte("test-key-test-key-test-key-test-key")
	h := requireAdmin(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, "/v1/admin/risk-matrix", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("without session: got %d, want 401", w.Code)
	}

	good, _ := newAdminSession("fayda_admin_001")
	w = httptest.NewRecorder()
	h(w, requestWithCookie(good))
	if w.Code != http.StatusOK {
		t.Fatalf("with session: got %d, want 200", w.Code)
	}
}
