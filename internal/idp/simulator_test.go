package idp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAuthorizeEndpoint(t *testing.T) {
	sim, err := NewOIDCSimulator("http://localhost:8081")
	if err != nil {
		t.Fatalf("Failed to init simulator: %v", err)
	}

	req, _ := http.NewRequest("GET", "/authorize?response_type=code&client_id=test&redirect_uri=http://app&state=xyz", nil)
	rr := httptest.NewRecorder()

	sim.AuthorizeEndpoint(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("Expected redirect 302, got %d", rr.Code)
	}

	loc, _ := rr.Result().Location()
	if !strings.Contains(loc.RawQuery, "code=") {
		t.Errorf("Redirect URL missing code: %s", loc.String())
	}
	if !strings.Contains(loc.RawQuery, "state=xyz") {
		t.Errorf("Redirect URL missing state: %s", loc.String())
	}
}

func TestTokenEndpoint(t *testing.T) {
	sim, err := NewOIDCSimulator("http://localhost:8081")
	if err != nil {
		t.Fatalf("Failed to init simulator: %v", err)
	}

	// 1. Get a code first (mocking the internal map would be easier, but let's flow properly)
	// Actually, Simulator stores codes in memory `authCodes` map. We can manually inject or run auth first.
	// Since `authCodes` is private, we'll run the flow.

	// Step 1: Authorize
	reqAuth, _ := http.NewRequest("GET", "/authorize?response_type=code&client_id=test&redirect_uri=http://app&state=xyz", nil)
	rrAuth := httptest.NewRecorder()
	sim.AuthorizeEndpoint(rrAuth, reqAuth)

	loc, _ := rrAuth.Result().Location()
	code := loc.Query().Get("code")

	// Step 2: Exchange
	form := url.Values{}
	form.Add("grant_type", "authorization_code")
	form.Add("code", code)
	form.Add("client_id", "test")
	form.Add("redirect_uri", "http://app")

	reqToken, _ := http.NewRequest("POST", "/token", strings.NewReader(form.Encode()))
	reqToken.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rrToken := httptest.NewRecorder()

	sim.TokenEndpoint(rrToken, reqToken)

	if rrToken.Code != http.StatusOK {
		t.Errorf("Expected 200 OK, got %d. Body: %s", rrToken.Code, rrToken.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(rrToken.Body.Bytes(), &resp)

	if resp["access_token"] == nil {
		t.Error("Missing access_token")
	}
	if resp["id_token"] == nil {
		t.Error("Missing id_token")
	}
}
