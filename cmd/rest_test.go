package cmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/QFEX-org/cli/internal/config"
)

func TestSetAuthHeadersAddsRequestedAccountIDWhenSelectedSubaccountPresent(t *testing.T) {
	cfg = &config.Config{
		AccessToken:        testJWT(t, time.Now().Add(time.Hour).Unix()),
		SelectedSubaccount: "sub-123",
	}

	req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}

	if err := setAuthHeaders(cfg, req, true); err != nil {
		t.Fatal(err)
	}

	if got := req.Header.Get("x-qfex-requested-account-id"); got != "sub-123" {
		t.Fatalf("requested account header = %q, want %q", got, "sub-123")
	}
}

func TestSetAuthHeadersOmitsRequestedAccountIDWhenNoSelection(t *testing.T) {
	cfg = &config.Config{
		AccessToken: testJWT(t, time.Now().Add(time.Hour).Unix()),
	}

	req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}

	if err := setAuthHeaders(cfg, req, true); err != nil {
		t.Fatal(err)
	}

	if got := req.Header.Get("x-qfex-requested-account-id"); got != "" {
		t.Fatalf("requested account header = %q, want empty", got)
	}
}

func TestSetAuthHeadersOmitsRequestedAccountIDWhenSelectionDisabled(t *testing.T) {
	cfg = &config.Config{
		AccessToken:        testJWT(t, time.Now().Add(time.Hour).Unix()),
		SelectedSubaccount: "sub-123",
	}

	req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}

	if err := setAuthHeaders(cfg, req, false); err != nil {
		t.Fatal(err)
	}

	if got := req.Header.Get("x-qfex-requested-account-id"); got != "" {
		t.Fatalf("requested account header = %q, want empty", got)
	}
}

func testJWT(t *testing.T, exp int64) string {
	t.Helper()

	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payloadBytes, err := json.Marshal(map[string]any{"exp": exp})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	return header + "." + payload + ".signature"
}

func TestReadOnlyCommands(t *testing.T) {
	for _, tt := range []struct {
		command, flags []string
		path, account  string
		private        bool
	}{
		{[]string{"market", "metrics"}, []string{"--symbol", "AAPL-USD"}, "/md/contracts?symbol=AAPL-USD", "", false},
		{[]string{"market", "leverage"}, []string{"--symbol", "AAPL-USD"}, "/leverage?ticker=AAPL-USD", "", false},
		{[]string{"market", "funding-schedules"}, []string{"--symbol", "AAPL-USD"}, "/funding-schedules?ticker=AAPL-USD", "", false},
		{[]string{"account", "snapshot"}, nil, "/user/positions", "child", true},
		{[]string{"account", "equity"}, []string{"--duration", "1m"}, "/user/account-equity?duration=1m", "child", true},
		{[]string{"account", "volume"}, []string{"--range", "all", "--symbol", "AAPL-USD,TSLA-USD"}, "/user/volume?range=all&symbol=AAPL-USD%2CTSLA-USD", "", true},
		{[]string{"account", "subaccounts", "balances"}, nil, "/user/subaccounts/balance", "", true},
	} {
		t.Run(tt.path, func(t *testing.T) {
			setupSession(t, config.Config{Env: "uat", SelectedSubaccount: "child", SecretKey: "secret", PublicKey: "public"}, func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "api.qfex.io" || r.Method != "GET" || r.URL.RequestURI() != tt.path || r.Header.Get("x-qfex-requested-account-id") != tt.account || (r.Header.Get("x-qfex-hmac-signature") != "") != tt.private {
					t.Error("incorrect request or authorization")
				}
				return testResponse(200, `{"id":9007199254740993}`), nil
			})
			cmd, _, err := rootCmd.Find(tt.command)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			cmd.SetOut(&out)
			defer cmd.SetOut(nil)
			if err := cmd.ParseFlags(tt.flags); err != nil {
				t.Fatal(err)
			}
			if err := cmd.RunE(cmd, nil); err != nil {
				t.Fatal(err)
			}
			if !json.Valid(out.Bytes()) || !bytes.Contains(out.Bytes(), []byte("9007199254740993")) {
				t.Fatal("JSON lost precision")
			}
		})
	}
}

func TestNoEmptyOrRedirectedAuthRequests(t *testing.T) {
	calls := 0
	setupSession(t, config.Config{}, func(r *http.Request) (*http.Response, error) {
		calls++
		resp := testResponse(307, "")
		resp.Header.Set("Location", "https://example.org")
		return resp, nil
	})
	if _, err := fetchSubaccountIDs(cfg); err == nil || calls != 0 {
		t.Fatal("attempted request without credentials")
	}
	cfg.PublicKey, cfg.SecretKey = "public", "secret"
	if _, err := fetchSubaccountIDs(cfg); err == nil || calls != 1 {
		t.Fatal("unexpected credential redirect")
	}
}
