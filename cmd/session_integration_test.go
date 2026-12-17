package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/spf13/cobra"

	"github.com/QFEX-org/cli/internal/client"
	"github.com/QFEX-org/cli/internal/config"
	"github.com/QFEX-org/cli/internal/protocol"
)

// Exercise shutdown in another process so the test can observe the socket,
// credentials and authenticated connection disappearing together.
func TestSessionDaemon(t *testing.T) {
	if os.Getenv("QFEX_TEST_DAEMON") != "1" {
		return
	}
	initConfig()
	if err := runDaemonForeground(&cobra.Command{}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestAuthenticatedDaemonLogout(t *testing.T) {
	closed := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		if r.URL.Path == "/market" {
			conn.ReadMessage()
			return
		}
		defer func() {
			select {
			case closed <- struct{}{}:
			default:
			}
		}()
		var auth struct {
			Type   string `json:"type"`
			Params struct {
				Account string `json:"account_id"`
			} `json:"params"`
		}
		if err := conn.ReadJSON(&auth); err != nil || auth.Type != "auth" || auth.Params.Account != "child" || r.Header.Get("x-qfex-hmac-signature") == "" {
			t.Error("wrong auth message")
			return
		}
		if err := conn.WriteJSON(map[string]bool{"authenticated": true}); err != nil {
			t.Error(err)
			return
		}
		for {
			var msg struct {
				Type string `json:"type"`
			}
			if conn.ReadJSON(&msg) != nil {
				return
			}
			switch msg.Type {
			case "subscribe":
			case "get_order":
				conn.WriteJSON(map[string]any{"order_response": map[string]any{"order_id": "unrelated", "status": "CANCELLED"}})
				conn.WriteJSON(map[string]any{"get_order_response": map[string]any{"order_id": "wanted", "status": "ACK"}})
			case "get_user_orders":
				conn.WriteJSON(map[string]any{"err": map[string]any{"error_code": "PermissionDenied"}})
			default:
				t.Errorf("unexpected message type %s", msg.Type)
			}
		}
	}))
	defer server.Close()
	base := "ws" + strings.TrimPrefix(server.URL, "http")
	// Keep Unix socket paths short even with a long macOS temporary directory.
	root, err := os.MkdirTemp("", "qc-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	t.Setenv("XDG_RUNTIME_DIR", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_DATA_HOME", root)
	prevCfg, prevCli := cfg, cli
	t.Cleanup(func() { cfg, cli = prevCfg, prevCli })
	cfg = &config.Config{Env: "uat", LoginID: "login", SelectedSubaccount: "child", PublicKey: "test-public", SecretKey: "test-secret", TradeWSURL: base + "/trade", MDSURL: base + "/market"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	cli = client.New(config.SocketPath())
	proc := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSessionDaemon$")
	proc.Env = append(os.Environ(), "QFEX_TEST_DAEMON=1")
	proc.Stderr = os.Stderr
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if proc.ProcessState == nil {
			proc.Process.Kill()
			proc.Wait()
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for !daemonIsRunning() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if err := waitForTrade(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg.SelectedSubaccount = "other"
	if err := waitForTrade(t.Context()); err == nil {
		t.Fatal("accepted daemon for different account")
	}
	cfg.SelectedSubaccount = "child"
	stale := cli.ForSession(protocol.Session{Env: "uat", Account: "other", LoginID: "login"})
	if res, err := stale.Send(t.Context(), protocol.CmdGetPositions, nil); err != nil || res.OK {
		t.Fatal("daemon accepted a request for the wrong account")
	}
	active := cli.ForSession(protocol.Session{Env: "uat", Account: "child", LoginID: "login"})
	res, err := active.Send(t.Context(), protocol.CmdGetOrder, protocol.GetOrderParams{OrderID: "wanted", Symbol: "AAPL-USD"})
	if err != nil || !res.OK || !strings.Contains(string(res.Data), "wanted") {
		t.Fatalf("lookup failed %v %v", res, err)
	}
	res, err = cli.Send(t.Context(), protocol.CmdGetOrders, protocol.GetOrdersParams{})
	if err != nil || res.OK || !strings.Contains(res.Error, "PermissionDenied") {
		t.Fatalf("expected permission error, got %v %v", res, err)
	}

	cmd := newLogoutCmd()
	out, _ := commandIO(cmd, "")
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(out.Bytes()) || daemonIsRunning() {
		t.Fatal("logout left daemon running or printed invalid JSON")
	}
	if err := proc.Wait(); err != nil {
		t.Fatalf("daemon failed: %v", err)
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("trade connection was not closed")
	}
	saved, err := config.Load()
	if err != nil || saved.HasCredentials() || saved.SelectedSubaccount != "" {
		t.Fatal("credentials survived logout")
	}
}
