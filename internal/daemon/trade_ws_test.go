package daemon

import (
	"bytes"
	"encoding/json"
	"log"
	"testing"

	"github.com/QFEX-org/cli/internal/config"
)

func TestBuildAuthMessageWithJWTIncludesAccountIDWhenSelectedSubaccountSet(t *testing.T) {
	tws := &TradeWS{
		cfg: &config.Config{
			AccessToken:        "jwt-token",
			SelectedSubaccount: "sub-123",
		},
	}

	msg, err := tws.buildAuthMessage()
	if err != nil {
		t.Fatalf("buildAuthMessage() error = %v", err)
	}

	params, ok := msg["params"].(map[string]any)
	if !ok {
		t.Fatalf("params has type %T, want map[string]any", msg["params"])
	}

	if got := params["account_id"]; got != "sub-123" {
		t.Fatalf("account_id = %v, want %q", got, "sub-123")
	}
}

func TestBuildAuthMessageWithoutSelectionOmitsAccountID(t *testing.T) {
	tws := &TradeWS{
		cfg: &config.Config{
			AccessToken: "jwt-token",
		},
	}

	msg, err := tws.buildAuthMessage()
	if err != nil {
		t.Fatalf("buildAuthMessage() error = %v", err)
	}

	params, ok := msg["params"].(map[string]any)
	if !ok {
		t.Fatalf("params has type %T, want map[string]any", msg["params"])
	}

	if _, ok := params["account_id"]; ok {
		t.Fatalf("account_id unexpectedly present: %#v", params["account_id"])
	}
}

func TestBuildAuthMessageWithHMACIncludesAccountIDWhenSelectedSubaccountSet(t *testing.T) {
	tws := &TradeWS{
		cfg: &config.Config{
			PublicKey:          "public-key",
			SecretKey:          "secret-key",
			SelectedSubaccount: "sub-123",
		},
	}

	msg, err := tws.buildAuthMessage()
	if err != nil {
		t.Fatalf("buildAuthMessage() error = %v", err)
	}

	params, ok := msg["params"].(map[string]any)
	if !ok {
		t.Fatalf("params has type %T, want map[string]any", msg["params"])
	}

	if got := params["account_id"]; got != "sub-123" {
		t.Fatalf("account_id = %v, want %q", got, "sub-123")
	}

	if _, ok := params["hmac"]; !ok {
		t.Fatalf("hmac auth payload missing")
	}
}

func TestAuthErrorFrameNeverLogged(t *testing.T) {
	var logOutput bytes.Buffer
	trade := newTradeWS("", &config.Config{}, newState(), log.New(&logOutput, "", 0))
	trade.dispatch(nil, []byte(`{"err":{"incoming_message":{"type":"auth","params":{"jwt":"sensitive"}}}}`))
	authed, rejected := trade.authStatus()
	if authed || !rejected || bytes.Contains(logOutput.Bytes(), []byte("sensitive")) {
		t.Fatal("incorrect auth rejection handling")
	}
}

func TestOrderWaitAndWatchReceiveTerminalEvents(t *testing.T) {
	for _, immediate := range []bool{false, true} {
		state := newState()
		w := &Watcher{stream: "orders", ch: make(chan json.RawMessage, 3)}
		state.addWatcher(w)
		trade := newTradeWS("", &config.Config{}, state, log.Default())
		final := trade.PreRegisterFinal("client")
		initial := &pendingRequest{responseKey: "order_response", clientOrderID: "client", ch: make(chan json.RawMessage, 1)}
		trade.pending = append(trade.pending, initial)
		if !immediate {
			trade.dispatch(nil, []byte(`{"order_response":{"client_order_id":"client","status":"ACK"}}`))
			if len(final) != 0 || len(initial.ch) != 1 || len(w.ch) != 1 {
				t.Fatal("ACK misrouted")
			}
			<-w.ch
		}
		trade.dispatch(nil, []byte(`{"order_response":{"client_order_id":"client","status":"REJECTED","dark":true}}`))
		if len(initial.ch) != 1 || len(final) != 1 || len(w.ch) != 1 || !bytes.Contains(<-w.ch, []byte("dark")) || len(trade.pending) != 0 {
			t.Error("terminal response lost")
		}
	}
}

func TestWatchIntervalAndOpenInterest(t *testing.T) {
	state := newState()
	candle := &Watcher{stream: "candle", interval: "1MIN", ch: make(chan json.RawMessage, 2)}
	oi := &Watcher{stream: "open_interest", symbol: "AAPL-USD", ch: make(chan json.RawMessage, 2)}
	state.addWatcher(candle)
	state.addWatcher(oi)
	state.setCandle(&Candle{Resolution: "1MIN"})
	state.setCandle(&Candle{Resolution: "1DAY"})
	state.setOpenInterest(&OpenInterest{Symbol: "AAPL-USD", OpenInterest: "123"})
	if len(candle.ch) != 1 || len(oi.ch) != 1 {
		t.Fatal("incorrect filtered stream counts")
	}
}
