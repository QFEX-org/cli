package cmd

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/QFEX-org/cli/internal/config"
	"github.com/QFEX-org/cli/internal/protocol"
)

func TestOrderPreviewUsesWireFormatWithoutLogin(t *testing.T) {
	setupSession(t, config.Config{Env: "uat", SelectedSubaccount: "child"}, nil)
	daemonIsRunning = func() bool { t.Fatal("preview reached daemon"); return false }
	oldDry, oldDark, oldWait := orderDryRun, orderDark, orderWait
	oldSymbol, oldType, oldSide, oldTif, oldQty := orderSymbol, orderType, orderSide, orderTIF, orderQty
	t.Cleanup(func() {
		orderDryRun, orderDark, orderWait = oldDry, oldDark, oldWait
		orderSymbol, orderType, orderSide, orderTIF, orderQty = oldSymbol, oldType, oldSide, oldTif, oldQty
	})
	orderDryRun, orderDark, orderWait = true, true, true
	orderSymbol, orderType, orderSide, orderTIF, orderQty = "AAPL-USD", "MARKET", "SELL", "IOC", 1
	cmd, _, err := rootCmd.Find([]string{"order", "place"})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	cmd.SetOut(&out)
	defer cmd.SetOut(nil)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	var result struct {
		DryRun       bool `json:"dry_run"`
		Env, Account string
		Request      struct {
			Type   string
			Params map[string]any
		}
	}
	if err := json.Unmarshal([]byte(out.String()), &result); err != nil {
		t.Fatal(err)
	}
	params := result.Request.Params
	if !result.DryRun || result.Env != "uat" || result.Account != "child" || result.Request.Type != "add_order" || params["price"] != float64(0) || params["dark"] != true || params["wait_for_final"] != nil {
		t.Fatal(out.String())
	}
}

func TestOrderValidation(t *testing.T) {
	valid := protocol.PlaceOrderParams{Symbol: "AAPL-USD", Side: "BUY", OrderType: "LIMIT", TimeInForce: "GTC", Price: 200, Quantity: 1}
	if err := validatePlaceOrder(valid); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*protocol.PlaceOrderParams){
		func(p *protocol.PlaceOrderParams) { p.Side = "x" },
		func(p *protocol.PlaceOrderParams) { p.Quantity = -1 },
		func(p *protocol.PlaceOrderParams) { p.Quantity = math.NaN() },
		func(p *protocol.PlaceOrderParams) { p.TakeProfit = math.Inf(1) },
		func(p *protocol.PlaceOrderParams) { p.OrderType = "MARKET"; p.TimeInForce = "IOC" },
		func(p *protocol.PlaceOrderParams) { p.OrderType = "MARKET"; p.Price = 0 },
		func(p *protocol.PlaceOrderParams) { p.OrderType = "ALO"; p.TimeInForce = "FOK" },
		func(p *protocol.PlaceOrderParams) { p.Price = 0 },
	} {
		p := valid
		change(&p)
		if err := validatePlaceOrder(p); err == nil {
			t.Errorf("unexpected acceptance: %+v", p)
		}
	}
}
