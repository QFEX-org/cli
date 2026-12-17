package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/QFEX-org/cli/internal/auth"
	"github.com/QFEX-org/cli/internal/build"
	"github.com/QFEX-org/cli/internal/config"
)

var apiClient = &http.Client{
	Timeout: 30 * time.Second,
	// Custom HMAC headers must never follow a redirect to another host.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var errSubaccountPermission = errors.New("listing subaccounts requires the subaccount_ops permission")

func apiGetURL(u string, needsAuth bool) json.RawMessage {
	return mustRequest(http.MethodGet, u, nil, needsAuth, true)
}

func apiGet(path string, params url.Values, needsAuth bool) json.RawMessage {
	return apiGetWithAccountSelection(path, params, needsAuth, true)
}

func apiGetWithAccountSelection(path string, params url.Values, needsAuth, includeAccount bool) json.RawMessage {
	return mustRequest(http.MethodGet, apiURL(path, params), nil, needsAuth, includeAccount)
}

func apiURL(path string, params url.Values) string {
	u := cfg.APIURL() + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	return u
}

func apiPostWithQueryAndAccountSelection(path string, params url.Values, payload any, includeAccount bool) json.RawMessage {
	return mustRequest(http.MethodPost, apiURL(path, params), mustMarshalJSON(payload), true, includeAccount)
}

// printLookup writes a single JSON value and leaves errors to Cobra.
func printLookup(cmd *cobra.Command, path string, params url.Values, needsAuth, includeAccount bool) error {
	data, err := requestJSON(cfg, http.MethodGet, apiURL(path, params), nil, needsAuth, includeAccount)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}

func mustRequest(method, u string, body []byte, needsAuth, includeAccount bool) json.RawMessage {
	data, err := requestJSON(cfg, method, u, body, needsAuth, includeAccount)
	if err != nil {
		exitWithError(err)
	}
	return data
}

func requestJSON(c *config.Config, method, u string, body []byte, needsAuth, includeAccount bool) (json.RawMessage, error) {
	req, err := http.NewRequest(method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := sendRequest(c, req, needsAuth, includeAccount)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 && resp.StatusCode == http.StatusNoContent {
		return json.RawMessage("null"), nil
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("expected JSON from %s (HTTP %d)", req.URL.Path, resp.StatusCode)
	}
	return data, nil
}

func apiStream(path string, params url.Values, needsAuth bool) {
	req, err := http.NewRequest(http.MethodGet, apiURL(path, params), nil)
	if err != nil {
		exitWithError(err)
	}
	req.Header.Set("Accept", "text/csv")
	resp, err := sendRequest(cfg, req, needsAuth, true)
	if err != nil {
		exitWithError(err)
	}
	defer resp.Body.Close()
	if _, err := io.Copy(os.Stdout, resp.Body); err != nil {
		exitWithError(err)
	}
}

func sendRequest(c *config.Config, req *http.Request, needsAuth, includeAccount bool) (*http.Response, error) {
	req.Header.Set("User-Agent", build.UserAgent())
	if needsAuth {
		if err := setAuthHeaders(c, req, includeAccount); err != nil {
			return nil, err
		}
	}
	client := *apiClient
	if req.Header.Get("Accept") == "text/csv" {
		client.Timeout = 5 * time.Minute
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	detail := strings.TrimSpace(string(body))
	if resp.StatusCode == http.StatusUnauthorized && needsAuth {
		return nil, fmt.Errorf("QFEX rejected credentials for %s (HTTP 401), run 'qfex login'", c.Environment())
	}
	if resp.StatusCode == http.StatusForbidden && req.Method == http.MethodGet && req.URL.Path == "/user/subaccounts" && detail == "insufficient API key permissions" {
		return nil, errSubaccountPermission
	}
	return nil, fmt.Errorf("HTTP %d on %s: %s", resp.StatusCode, req.URL.Path, detail)
}

func setAuthHeaders(c *config.Config, req *http.Request, includeAccount bool) error {
	if !c.HasCredentials() {
		return fmt.Errorf("no credentials configured, run 'qfex login'")
	}
	if includeAccount && c.HasSelectedSubaccount() {
		req.Header.Set("x-qfex-requested-account-id", c.SelectedSubaccount)
	}
	if c.HasJWT() {
		if err := auth.EnsureFresh(req.Context(), c); err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.AccessToken)
		return nil
	}
	headers, err := auth.RESTHeaders(c.PublicKey, c.SecretKey)
	if err != nil {
		return fmt.Errorf("generating auth headers: %w", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return nil
}

// fetchSymbols returns all active symbol names from /refdata.
// Used for shell tab-completion in commands that accept a <symbol> argument.
func fetchSymbols() []string {
	data := apiGet("/refdata", nil, false)
	var resp struct {
		Data []struct {
			Symbol string `json:"symbol"`
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil
	}
	symbols := make([]string, 0, len(resp.Data))
	for _, s := range resp.Data {
		if s.Status == "ACTIVE" {
			symbols = append(symbols, s.Symbol)
		}
	}
	return symbols
}

// symbolCompletion is a Cobra ValidArgsFunction that completes symbol names.
func symbolCompletion(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return fetchSymbols(), cobra.ShellCompDirectiveNoFileComp
}
