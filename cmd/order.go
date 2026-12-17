package cmd

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"

	"github.com/QFEX-org/cli/internal/protocol"
)

var orderCmd = &cobra.Command{
	Use:   "order",
	Short: "Order management commands",
}

var (
	orderSymbol       string
	orderSide         string
	orderType         string
	orderTIF          string
	orderQty          float64
	orderPrice        float64
	orderTP           float64
	orderSL           float64
	orderClientID     string
	orderID           string
	orderCancelIDType string
	orderLimit        int
	orderOffset       int
	orderReduceOnly   bool
	orderWait         bool
	orderDark         bool
	orderDryRun       bool
)

var placeOrderCmd = &cobra.Command{
	Use:   "place",
	Args:  cobra.NoArgs,
	Short: "Place a new order",
	Long: `Place a new order on QFEX.

Examples:
  # Market buy
  qfex order place --symbol AAPL-USD --side BUY --type MARKET --tif IOC --qty 1

  # Limit sell
  qfex order place --symbol AAPL-USD --side SELL --type LIMIT --tif GTC --qty 1 --price 200

  # Limit with take profit and stop loss
  qfex order place --symbol AAPL-USD --side BUY --type LIMIT --tif GTC --qty 1 --price 150 --tp 180 --sl 140`,
	RunE: func(cmd *cobra.Command, args []string) error {
		params := protocol.PlaceOrderParams{
			Symbol:        orderSymbol,
			Side:          orderSide,
			OrderType:     orderType,
			TimeInForce:   orderTIF,
			Quantity:      orderQty,
			Price:         orderPrice,
			ReduceOnly:    orderReduceOnly,
			TakeProfit:    orderTP,
			StopLoss:      orderSL,
			ClientOrderID: orderClientID,
			WaitForFinal:  orderWait,
			Dark:          orderDark,
		}
		if err := validatePlaceOrder(params); err != nil {
			return err
		}
		if orderDryRun {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{
				"dry_run": true, "env": cfg.Environment(), "account": cfg.Account(), "request": params.AddOrderMessage(),
			})
		}
		requireAuth()
		sendAndPrint(protocol.CmdPlaceOrder, params)
		return nil
	},
}

func validatePlaceOrder(p protocol.PlaceOrderParams) error {
	if strings.TrimSpace(p.Symbol) == "" {
		return fmt.Errorf("--symbol is required")
	}
	if p.Side != "BUY" && p.Side != "SELL" {
		return fmt.Errorf("--side must be BUY or SELL")
	}
	if p.OrderType != "LIMIT" && p.OrderType != "MARKET" && p.OrderType != "ALO" {
		return fmt.Errorf("--type must be LIMIT, MARKET or ALO")
	}
	if p.TimeInForce != "GTC" && p.TimeInForce != "IOC" && p.TimeInForce != "FOK" {
		return fmt.Errorf("--tif must be GTC, IOC or FOK")
	}
	if p.Quantity <= 0 || math.IsNaN(p.Quantity) || math.IsInf(p.Quantity, 0) {
		return fmt.Errorf("--qty must be a positive finite number")
	}
	for _, value := range []float64{p.Price, p.TakeProfit, p.StopLoss} {
		if value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("prices must be finite and non-negative")
		}
	}
	if p.OrderType == "MARKET" {
		if p.Price != 0 {
			return fmt.Errorf("--price must be zero for MARKET orders")
		}
		if p.TimeInForce == "GTC" {
			return fmt.Errorf("MARKET orders require --tif IOC or FOK")
		}
	} else if p.Price == 0 {
		return fmt.Errorf("--price is required for %s orders", p.OrderType)
	}
	if p.OrderType == "ALO" && p.TimeInForce != "GTC" {
		return fmt.Errorf("ALO orders require --tif GTC")
	}
	return nil
}

var cancelOrderCmd = &cobra.Command{
	Use:   "cancel",
	Short: "Cancel an order",
	RunE: func(cmd *cobra.Command, args []string) error {
		requireAuth()

		if orderSymbol == "" || orderID == "" {
			return fmt.Errorf("required: --symbol, --order-id")
		}
		if orderCancelIDType == "" {
			orderCancelIDType = "order_id"
		}
		sendAndPrint(protocol.CmdCancelOrder, protocol.CancelOrderParams{
			Symbol:       orderSymbol,
			OrderID:      orderID,
			CancelIDType: orderCancelIDType,
		})
		return nil
	},
}

var cancelAllCmd = &cobra.Command{
	Use:   "cancel-all",
	Short: "Cancel all open orders",
	Run: func(cmd *cobra.Command, args []string) {
		requireAuth()
		sendAndPrint(protocol.CmdCancelAll, protocol.CancelAllParams{})
	},
}

var modifyOrderCmd = &cobra.Command{
	Use:   "modify",
	Short: "Modify an existing order",
	RunE: func(cmd *cobra.Command, args []string) error {
		requireAuth()

		if orderSymbol == "" || orderID == "" || orderSide == "" || orderType == "" {
			return fmt.Errorf("required: --symbol, --order-id, --side, --type")
		}
		sendAndPrint(protocol.CmdModifyOrder, protocol.ModifyOrderParams{
			Symbol:     orderSymbol,
			OrderID:    orderID,
			Side:       orderSide,
			OrderType:  orderType,
			Price:      orderPrice,
			Quantity:   orderQty,
			TakeProfit: orderTP,
			StopLoss:   orderSL,
			ReduceOnly: orderReduceOnly,
		})
		return nil
	},
}

var listOrdersCmd = &cobra.Command{
	Use:   "list",
	Short: "List active orders",
	Run: func(cmd *cobra.Command, args []string) {
		requireAuth()
		sendAndPrint(protocol.CmdGetOrders, protocol.GetOrdersParams{
			Symbol: orderSymbol,
			Limit:  orderLimit,
			Offset: orderOffset,
		})
	},
}

var getOrderCmd = &cobra.Command{
	Use:   "get",
	Short: "Get order details",
	RunE: func(cmd *cobra.Command, args []string) error {
		requireAuth()
		if orderID == "" || orderSymbol == "" {
			return fmt.Errorf("required: --order-id, --symbol")
		}
		sendAndPrint(protocol.CmdGetOrder, protocol.GetOrderParams{
			Symbol:  orderSymbol,
			OrderID: orderID,
		})
		return nil
	},
}

func init() {
	rootCmd.AddCommand(orderCmd)
	orderCmd.AddCommand(placeOrderCmd)
	orderCmd.AddCommand(cancelOrderCmd)
	orderCmd.AddCommand(cancelAllCmd)
	orderCmd.AddCommand(modifyOrderCmd)
	orderCmd.AddCommand(listOrdersCmd)
	orderCmd.AddCommand(getOrderCmd)

	// Shared flags on order subcommands
	for _, cmd := range []*cobra.Command{placeOrderCmd, cancelOrderCmd, modifyOrderCmd, listOrdersCmd, getOrderCmd} {
		cmd.Flags().StringVar(&orderSymbol, "symbol", "", "Trading symbol (e.g. AAPL-USD)")
	}

	// Place order flags
	placeOrderCmd.Flags().BoolVar(&orderDryRun, "dry-run", false, "Validate input and preview the request offline without submitting")
	placeOrderCmd.Flags().BoolVar(&orderDark, "dark", false, "Use private resting visibility for GTC or private-only matching for IOC/FOK")
	placeOrderCmd.Flags().StringVar(&orderSide, "side", "", "Order side: BUY or SELL")
	placeOrderCmd.Flags().StringVar(&orderType, "type", "", "Order type: LIMIT, MARKET, ALO")
	placeOrderCmd.Flags().StringVar(&orderTIF, "tif", "GTC", "Time in force: GTC, IOC, FOK")
	placeOrderCmd.Flags().Float64Var(&orderQty, "qty", 0, "Order quantity")
	placeOrderCmd.Flags().Float64Var(&orderPrice, "price", 0, "Limit price")
	placeOrderCmd.Flags().Float64Var(&orderTP, "tp", 0, "Take profit price")
	placeOrderCmd.Flags().Float64Var(&orderSL, "sl", 0, "Stop loss price")
	placeOrderCmd.Flags().BoolVar(&orderReduceOnly, "reduce-only", false, "Place the order in reduce-only mode")
	placeOrderCmd.Flags().StringVar(&orderClientID, "client-order-id", "", "Client-assigned order ID")
	placeOrderCmd.Flags().BoolVar(&orderWait, "wait", false, "Wait for final status after ACK (FILLED, CANCELLED, REJECTED, etc.)")

	// Cancel order flags
	cancelOrderCmd.Flags().StringVar(&orderID, "order-id", "", "Order ID to cancel")
	cancelOrderCmd.Flags().StringVar(&orderCancelIDType, "id-type", "order_id", "ID type: order_id, client_order_id, twap_id, client_twap_id")

	// Modify order flags
	modifyOrderCmd.Flags().StringVar(&orderID, "order-id", "", "Order ID to modify")
	modifyOrderCmd.Flags().StringVar(&orderSide, "side", "", "Current side of the order: BUY or SELL")
	modifyOrderCmd.Flags().StringVar(&orderType, "type", "", "Current type of the order: LIMIT, MARKET, ALO")
	modifyOrderCmd.Flags().Float64Var(&orderQty, "qty", 0, "New quantity")
	modifyOrderCmd.Flags().Float64Var(&orderPrice, "price", 0, "New limit price")
	modifyOrderCmd.Flags().Float64Var(&orderTP, "tp", 0, "New take profit price")
	modifyOrderCmd.Flags().Float64Var(&orderSL, "sl", 0, "New stop loss price")
	modifyOrderCmd.Flags().BoolVar(&orderReduceOnly, "reduce-only", false, "Current reduce-only flag of the order; a modify cannot change it")

	// Get order flags
	getOrderCmd.Flags().StringVar(&orderID, "order-id", "", "Order ID")

	// List orders flags
	listOrdersCmd.Flags().IntVar(&orderLimit, "limit", 50, "Maximum number of orders")
	listOrdersCmd.Flags().IntVar(&orderOffset, "offset", 0, "Offset for pagination")
}
