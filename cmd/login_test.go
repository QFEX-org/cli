package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QFEX-org/cli/internal/config"
	"github.com/spf13/cobra"
)

func TestChooseSelectedSubaccount(t *testing.T) {
	for _, tt := range []struct {
		input   string
		ids     []string
		want    string
		wantErr bool
	}{
		{"", nil, "", false},
		{"0\n", []string{"child"}, "", false},
		{"\n", []string{"child"}, "", false},
		{"2\n", []string{"first", "second"}, "second", false},
		{"", []string{"child"}, "", true},
		{"2", []string{"child"}, "", true},
	} {
		got, err := chooseSelectedSubaccount(strings.NewReader(tt.input), io.Discard, tt.ids)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("input %q: %q, %v", tt.input, got, err)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func setupSession(t *testing.T, initial config.Config, handler roundTripFunc) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	original, client, running := cfg, apiClient, daemonIsRunning
	t.Cleanup(func() { cfg, apiClient, daemonIsRunning = original, client, running })
	daemonIsRunning = func() bool { return false }
	cfg = &initial
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	mock := *apiClient
	mock.Transport = handler
	apiClient = &mock
}

func testResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func commandIO(cmd *cobra.Command, input string) (*bytes.Buffer, *bytes.Buffer) {
	out, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	cmd.SetIn(strings.NewReader(input))
	cmd.SetOut(out)
	cmd.SetErr(stderr)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	return out, stderr
}

func TestNonInteractiveLogin(t *testing.T) {
	for _, tt := range []struct {
		name                string
		code                int
		body, account, want string
		wantErr             bool
	}{
		{"primary", 200, `{"account_ids":[]}`, "", "primary", false},
		{"specific", 200, `{"account_ids":["child"]}`, "child", "child", false},
		{"default with children", 200, `{"account_ids":["child"]}`, "", "primary", false},
		{"unknown", 200, `{"account_ids":["child"]}`, "unknown", "", true},
		{"restricted key", 403, "insufficient API key permissions\n", "", "key_default", false},
		{"cannot select restricted", 403, "insufficient API key permissions", "child", "", true},
		{"denied", 403, "account access denied", "", "", true},
		{"invalid key", 401, "bad key", "", "", true},
		{"invalid response", 200, `{"error":"failed"}`, "", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			old := config.Config{AccessToken: "old", RefreshToken: "old-refresh", UserID: "old-user", SelectedSubaccount: "old-child"}
			setupSession(t, old, func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != "https://api.qfex.io/user/subaccounts" || r.Method != "GET" || r.Header.Get("x-qfex-requested-account-id") != "" || r.Header.Get("x-qfex-hmac-signature") == "" {
					t.Error("incorrect discovery request")
				}
				return testResponse(tt.code, tt.body), nil
			})
			cmd := newLoginCmd()
			out, stderr := commandIO(cmd, "synthetic-secret")
			args := []string{"--api-key", "--env", "uat", "--public-key", "synthetic-public", "--secret-stdin", "--no-daemon"}
			if tt.account != "" {
				args = append(args, "--account", tt.account)
			}
			cmd.SetArgs(args)
			err := cmd.Execute()
			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected login result %v", err)
			}
			saved, loadErr := config.Load()
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if strings.Contains(out.String()+stderr.String(), "synthetic-") {
				t.Fatal("leaked credentials")
			}
			if tt.wantErr {
				if *saved != old || *cfg != old || out.Len() != 0 {
					t.Fatal("failed login replaced credentials or reported success")
				}
				return
			}
			if saved.LoginID == "" || saved.HasJWT() || saved.RefreshToken != "" || saved.UserID != "" || !saved.IsUAT() || saved.SecretKey != "synthetic-secret" || saved.Account() != tt.want {
				t.Fatal("incorrect login state")
			}
			var report map[string]any
			if json.Unmarshal(out.Bytes(), &report) != nil || report["configured"] != true || report["method"] != "api_key" || report["account"] != tt.want || report["trade_authed"] != false {
				t.Errorf("unexpected output %s", out)
			}
		})
	}
}

func TestLoginRejectsInvalidOptionsBeforeNetwork(t *testing.T) {
	setupSession(t, config.Config{}, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network request"); return nil, nil })
	for _, args := range [][]string{
		{"--env", "unknown"}, {"--api-key", "--no-browser"}, {"--secret-stdin"},
		{"--api-key", "--secret-stdin", "--env", "prod"}, {"--api-key", "--secret-stdin", "--public-key", "public"},
		{"--api-key", "--secret-stdin", "--env", "uat", "--public-key", "public"},
	} {
		cmd := newLoginCmd()
		commandIO(cmd, "")
		cmd.SetArgs(args)
		if err := cmd.Execute(); err == nil {
			t.Errorf("expected error for %v", args)
		}
	}
}

func TestLogoutPreservesSettingsAndClearsSession(t *testing.T) {
	settings := config.Config{Env: "uat", MDSURL: "ws://localhost", TradeWSURL: "ws://localhost"}
	old := settings
	old.PublicKey, old.SecretKey, old.LoginID, old.SelectedSubaccount = "pub", "secret", "session", "child"
	old.UserID, old.AccessToken, old.RefreshToken = "user", "token", "refresh"
	setupSession(t, old, nil)
	for range 2 {
		cmd := newLogoutCmd()
		out, _ := commandIO(cmd, "")
		cmd.SetArgs([]string{})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		saved, err := config.Load()
		if err != nil || *saved != settings || !json.Valid(out.Bytes()) {
			t.Fatal("logout failed")
		}
	}
}
