package idp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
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

// signIn exchanges a simulator code and returns the access token.
func signIn(t *testing.T, sim *OIDCSimulator, code string) string {
	t.Helper()
	form := url.Values{"code": {code}, "client_id": {"test"}}
	req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	sim.TokenEndpoint(rr, req)

	var resp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil || resp.AccessToken == "" {
		t.Fatalf("no access token for %s (status %d, err %v)", code, rr.Code, err)
	}
	return resp.AccessToken
}

func userInfo(sim *OIDCSimulator, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/userinfo", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rr := httptest.NewRecorder()
	sim.UserInfoEndpoint(rr, req)
	return rr
}

func TestUserInfoReturnsTheCitizenWhoSignedIn(t *testing.T) {
	sim, err := NewOIDCSimulator("http://localhost:8081")
	if err != nil {
		t.Fatal(err)
	}

	// Sign everyone in first, so a token must keep its own citizen.
	tokens := map[string]string{}
	for code, sub := range MockCodeMap {
		tokens[sub] = signIn(t, sim, code)
	}

	for sub, token := range tokens {
		rr := userInfo(sim, "Bearer "+token)
		var got struct {
			Sub  string `json:"sub"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: status %d, %v", sub, rr.Code, err)
		}
		if got.Sub != sub || got.Name != MockCitizens[sub].Name {
			t.Errorf("signed in as %s, userinfo returned %+v", sub, got)
		}
	}
}

func TestUserInfoRejectsBadTokens(t *testing.T) {
	sim, err := NewOIDCSimulator("http://localhost:8081")
	if err != nil {
		t.Fatal(err)
	}
	expired := signIn(t, sim, "mock_auth_code_for_dawit")
	sim.grants[expired] = grant{sub: "fayda_7755_3322", expires: time.Now().Add(-time.Minute)}

	for name, header := range map[string]string{
		"missing": "",
		"unknown": "Bearer not-a-token",
		"expired": "Bearer " + expired,
	} {
		if rr := userInfo(sim, header); rr.Code != http.StatusUnauthorized {
			t.Errorf("%s token: got %d, want 401", name, rr.Code)
		}
	}
}
