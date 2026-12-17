package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	callbackPath = "/callback"

	// CallbackPort is the fixed local port for the OAuth redirect.
	// http://localhost:57423/callback must be registered as an allowed redirect URI.
	CallbackPort = 57423

	ProdAuthURL = "https://verify.qfex.com"
	UATAuthURL  = "https://verify.qfex.io"

	ProdClientID = "885ac1cf-8cc1-4878-8ece-5d7c379ea4d7"
	UATClientID  = "6557526d-5249-44f0-992e-791942c0b3d4"
)

// Config holds the OAuth parameters for a browser login flow.
type Config struct {
	AuthURL  string
	ClientID string
	// Scopes is optional; leave nil for default scopes.
	Scopes    []string
	NoBrowser bool
	Output    io.Writer
}

// Tokens holds the credentials returned after a successful browser login.
type Tokens struct {
	AccessToken  string
	RefreshToken string
	// ExpiresIn is the lifetime of AccessToken in seconds.
	ExpiresIn int
}

// RunBrowserFlow performs a PKCE authorization-code flow.
//
// It:
//  1. Generates a PKCE state + code verifier/challenge.
//  2. Starts a local HTTP server on CallbackPort.
//  3. Prints the authorization URL and tries to open the user's browser.
//  4. Waits up to 5 minutes for the OAuth callback.
//  5. Exchanges the authorization code for access + refresh tokens.
func RunBrowserFlow(ctx context.Context, cfg Config) (Tokens, error) {
	if cfg.AuthURL == "" {
		return Tokens{}, fmt.Errorf("auth URL not configured for this environment")
	}
	if cfg.ClientID == "" {
		return Tokens{}, fmt.Errorf("OAuth client ID not configured")
	}

	state, verifier, challenge, err := generatePKCE()
	if err != nil {
		return Tokens{}, fmt.Errorf("generate PKCE: %w", err)
	}

	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", CallbackPort))
	if err != nil {
		return Tokens{}, fmt.Errorf(
			"cannot listen on port %d (is another login in progress?): %w", CallbackPort, err)
	}

	redirectURI := fmt.Sprintf("http://localhost:%d%s", CallbackPort, callbackPath)
	authURL := buildAuthURL(cfg, state, challenge, redirectURI)

	result := make(chan callbackResult, 1)
	srv := &http.Server{
		Handler:           callbackHandler(state, result),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       5 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			select {
			case result <- callbackResult{err: err}:
			default:
			}
		}
	}()
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if srv.Shutdown(shutdown) != nil {
			srv.Close()
		}
	}()

	if cfg.Output == nil {
		cfg.Output = os.Stderr
	}
	fmt.Fprintf(cfg.Output, "Visit this URL to sign in to QFEX:\n  %s\n", authURL)
	if !cfg.NoBrowser {
		openBrowser(authURL)
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	select {
	case r := <-result:
		if r.err != nil {
			return Tokens{}, r.err
		}
		return exchangeCode(ctx, cfg, r.code, verifier, redirectURI)
	case <-ctx.Done():
		return Tokens{}, fmt.Errorf("waiting for login callback: %w", ctx.Err())
	}
}

type callbackResult struct {
	code string
	err  error
}

func callbackHandler(state string, result chan<- callbackResult) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+callbackPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		q := r.URL.Query()
		// Ignore unrelated requests, including error callbacks with the wrong state.
		if q.Get("state") != state {
			renderFailPage(w, "This link does not match the pending login.")
			return
		}
		res := callbackResult{code: q.Get("code")}
		if q.Get("error") != "" {
			res.err = fmt.Errorf("authorization denied or cancelled")
		} else if res.code == "" {
			res.err = fmt.Errorf("no authorization code in callback")
		}
		select {
		case result <- res:
		default:
			renderFailPage(w, "A login response has already been received.")
			return
		}
		if res.err != nil {
			renderFailPage(w, res.err.Error())
			return
		}
		renderPage(w, http.StatusOK, pageData{
			PageTitle:   "QFEX CLI sign-in",
			Title:       "Authorization received",
			Description: "Return to your terminal to finish signing in.",
			Footer:      "You can close this tab.",
		})
	})
	return mux
}

func generatePKCE() (state, verifier, challenge string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return
	}
	state = base64.RawURLEncoding.EncodeToString(buf)

	if _, err = rand.Read(buf); err != nil {
		return
	}
	verifier = base64.RawURLEncoding.EncodeToString(buf)

	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return
}

func buildAuthURL(cfg Config, state, challenge, redirectURI string) string {
	params := url.Values{
		"client_id":             {cfg.ClientID},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	if len(cfg.Scopes) > 0 {
		params.Set("scope", strings.Join(cfg.Scopes, " "))
	}
	return cfg.AuthURL + "/auth/v1/oauth/authorize?" + params.Encode()
}

func exchangeCode(ctx context.Context, cfg Config, code, verifier, redirectURI string) (Tokens, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {redirectURI},
		"client_id":     {cfg.ClientID},
	}

	return requestTokens(ctx, cfg, form)
}

// RefreshTokens uses the same public OAuth client as the original PKCE exchange.
func RefreshTokens(ctx context.Context, cfg Config, refreshToken string) (Tokens, error) {
	if refreshToken == "" {
		return Tokens{}, fmt.Errorf("missing refresh token")
	}
	tokens, err := requestTokens(ctx, cfg, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {cfg.ClientID},
	})
	if err == nil && tokens.RefreshToken == "" {
		tokens.RefreshToken = refreshToken
	}
	return tokens, err
}

var tokenClient = &http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func requestTokens(ctx context.Context, cfg Config, form url.Values) (Tokens, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		cfg.AuthURL+"/auth/v1/oauth/token",
		strings.NewReader(form.Encode()))
	if err != nil {
		return Tokens{}, fmt.Errorf("create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := tokenClient.Do(req)
	if err != nil {
		return Tokens{}, fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()

	var payload struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return Tokens{}, fmt.Errorf("decode token response (HTTP %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK || payload.Error != "" {
		return Tokens{}, fmt.Errorf("OAuth token request rejected (HTTP %d)", resp.StatusCode)
	}
	if payload.AccessToken == "" {
		return Tokens{}, fmt.Errorf("no access_token in response (HTTP %d)", resp.StatusCode)
	}
	return Tokens{
		AccessToken:  payload.AccessToken,
		RefreshToken: payload.RefreshToken,
		ExpiresIn:    payload.ExpiresIn,
	}, nil
}

type pageData struct {
	PageTitle   string
	Title       string
	Description string
	Footer      string
}

func renderFailPage(w http.ResponseWriter, description string) {
	renderPage(w, http.StatusBadRequest, pageData{
		PageTitle:   "QFEX CLI login failed",
		Title:       "Log in to QFEX CLI failed",
		Description: description,
		Footer:      "You may close this tab and run qfex login again to retry.",
	})
}

func renderPage(w http.ResponseWriter, statusCode int, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	callbackPageTemplate.Execute(w, data) //nolint:errcheck
}

var callbackPageTemplate = template.Must(template.New("callback-page").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.PageTitle}}</title>
  <style>
    body {
      margin: 0;
      min-height: 100vh;
      box-sizing: border-box;
      display: grid;
      place-items: center;
      padding: 24px;
      font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto,sans-serif;
    }
    main {
      width: min(100%, 560px);
      text-align: center;
    }
    h1 {font-weight: 500; }
  </style>
</head>
<body>
  <main>
    <h1>{{.Title}}</h1>
    <p>{{.Description}}</p>
    <p>{{.Footer}}</p>
  </main>
</body>
</html>`))

func ForEnv(env string) Config {
	if env == "uat" {
		return Config{AuthURL: UATAuthURL, ClientID: UATClientID}
	}
	return Config{AuthURL: ProdAuthURL, ClientID: ProdClientID}
}

// EmailFromToken decodes the JWT payload and returns the email claim, or an
// empty string if the token is malformed or the claim is absent.
func EmailFromToken(accessToken string) string {
	return jwtClaim(accessToken, "email")
}

// SubFromToken decodes the JWT payload and returns the sub (user ID) claim,
// or an empty string if the token is malformed or the claim is absent.
func SubFromToken(accessToken string) string {
	return jwtClaim(accessToken, "sub")
}

func jwtClaim(token, key string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims map[string]json.RawMessage
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	raw, ok := claims[key]
	if !ok {
		return ""
	}
	var val string
	if err := json.Unmarshal(raw, &val); err != nil {
		return ""
	}
	return val
}

// TokenExpiry only decodes the expiry hint. The server authenticates the token.
func TokenExpiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err != nil || json.Unmarshal(payload, &claims) != nil || claims.Exp == 0 {
		return time.Time{}
	}
	return time.Unix(claims.Exp, 0).UTC()
}

func IsTokenExpired(token string) bool {
	return !TokenExpiry(token).After(time.Now().Add(time.Minute))
}

func openBrowser(u string) {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		cmd, args = "open", []string{u}
	case "linux":
		cmd, args = "xdg-open", []string{u}
	case "windows":
		cmd, args = "cmd", []string{"/c", "start", u}
	default:
		return
	}
	browser := exec.Command(cmd, args...)
	if browser.Start() == nil {
		go browser.Wait()
	}
}
