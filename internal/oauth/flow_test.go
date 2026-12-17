package oauth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSubFromTokenReturnsSub(t *testing.T) {
	token := fakeJWT(t, map[string]any{"sub": "user-abc-123", "email": "a@b.com"})
	if got := SubFromToken(token); got != "user-abc-123" {
		t.Fatalf("SubFromToken() = %q, want %q", got, "user-abc-123")
	}
}

func TestEmailFromTokenReturnsEmail(t *testing.T) {
	token := fakeJWT(t, map[string]any{"sub": "user-abc-123", "email": "a@b.com"})
	if got := EmailFromToken(token); got != "a@b.com" {
		t.Fatalf("EmailFromToken() = %q, want %q", got, "a@b.com")
	}
}

func TestSubFromTokenEmptyOnMalformed(t *testing.T) {
	if got := SubFromToken("not-a-jwt"); got != "" {
		t.Fatalf("SubFromToken(malformed) = %q, want empty", got)
	}
}

func TestSubFromTokenEmptyWhenClaimMissing(t *testing.T) {
	token := fakeJWT(t, map[string]any{"email": "a@b.com"})
	if got := SubFromToken(token); got != "" {
		t.Fatalf("SubFromToken(no sub) = %q, want empty", got)
	}
}

func fakeJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func TestCallbackRequiresMatchingStateEvenOnDenial(t *testing.T) {
	result := make(chan callbackResult, 1)
	handler := callbackHandler("right", result)
	for _, q := range []string{"state=wrong&code=x", "error=access_denied", "state=wrong&error=invalid"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/callback?"+q, nil))
		if w.Code != 400 || len(result) != 0 {
			t.Fatal("wrong state ended login")
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/callback?state=right&code=private-code", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private-code") || len(result) != 1 || (<-result).code != "private-code" {
		t.Fatal("invalid login response")
	}
}

func TestOAuthPublicClientExchangesAndRefreshes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RequestURI() != "/auth/v1/oauth/token" || r.PostFormValue("client_id") != "public-client" || r.PostFormValue("client_secret") != "" {
			t.Error("incorrect token request")
		}
		switch r.PostFormValue("grant_type") {
		case "authorization_code":
			if r.PostFormValue("code_verifier") != "verifier" || r.PostFormValue("code") != "code" || r.PostFormValue("redirect_uri") != "http://localhost:57423/callback" {
				t.Error("wrong PKCE data")
			}
			fmt.Fprint(w, `{"access_token":"first","refresh_token":"initial"}`)
		case "refresh_token":
			switch r.PostFormValue("refresh_token") {
			case "initial":
				fmt.Fprint(w, `{"access_token":"second","refresh_token":"new"}`)
			case "new":
				fmt.Fprint(w, `{"access_token":"third"}`)
			default:
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"invalid_grant","error_description":"sensitive","access_token":"not-valid"}`)
			}
		default:
			t.Error("wrong grant")
		}
	}))
	defer server.Close()
	client := Config{AuthURL: server.URL, ClientID: "public-client"}
	tokens, err := exchangeCode(t.Context(), client, "code", "verifier", "http://localhost:57423/callback")
	if err != nil || tokens.AccessToken != "first" {
		t.Fatalf("exchange: %v", err)
	}
	tokens, err = RefreshTokens(t.Context(), client, tokens.RefreshToken)
	if err != nil || tokens.RefreshToken != "new" || tokens.AccessToken != "second" {
		t.Fatal("rotation failed")
	}
	tokens, err = RefreshTokens(t.Context(), client, tokens.RefreshToken)
	if err != nil || tokens.RefreshToken != "new" || tokens.AccessToken != "third" {
		t.Fatal("omitted refresh token was lost")
	}
	if _, err := RefreshTokens(t.Context(), client, "bad"); err == nil || strings.Contains(err.Error(), "sensitive") {
		t.Fatal("unsafe token error")
	}
}
