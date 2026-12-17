package daemon

import (
	"encoding/json"
	"sync"
	"time"
)

// ---- Market data types ----

type BBO struct {
	Symbol string     `json:"symbol"`
	Time   time.Time  `json:"time"`
	Bid    [][]string `json:"bid"`
	Ask    [][]string `json:"ask"`
}

type OrderBook struct {
	Symbol  string     `json:"symbol"`
	Time    time.Time  `json:"time"`
	Bid     [][]string `json:"bid"`
	Ask     [][]string `json:"ask"`
	SigFigs int        `json:"sig_figs"`
}

type PublicTrade struct {
	TradeID       string    `json:"trade_id"`
	Time          time.Time `json:"time"`
	Symbol        string    `json:"symbol"`
	Size          string    `json:"size"`
	Price         string    `json:"price"`
	Side          string    `json:"side"`
	ExecutionType string    `json:"execution_type,omitempty"`
}

type Candle struct {
	Start      time.Time `json:"start"`
	Symbol     string    `json:"symbol"`
	Resolution string    `json:"resolution"`
	Open       string    `json:"open"`
	High       string    `json:"high"`
	Low        string    `json:"low"`
	Close      string    `json:"close"`
	USDVolume  int64     `json:"usdVolume"`
	Trades     int       `json:"trades"`
}

type MarkPrice struct {
	Symbol string    `json:"symbol"`
	Price  string    `json:"price"`
	Time   time.Time `json:"time"`
}

type FundingRate struct {
	Symbol        string    `json:"symbol"`
	Rate          string    `json:"funding_rate"`
	TimeRemaining int       `json:"time_remaining"`
	Time          time.Time `json:"time"`
}

type OpenInterest struct {
	Symbol       string    `json:"symbol"`
	OpenInterest string    `json:"open_interest"`
	Time         time.Time `json:"time"`
}

type UnderlierPrice struct {
	Symbol string    `json:"symbol"`
	Price  string    `json:"price"`
	Time   time.Time `json:"time"`
	Source string    `json:"source,omitempty"`
}

// ---- Account types ----

type Balance struct {
	ID                  string   `json:"id,omitempty"`
	UserID              string   `json:"user_id,omitempty"`
	Deposit             float64  `json:"deposit"`
	RealisedPnl         float64  `json:"realised_pnl"`
	UnrealisedPnl       float64  `json:"unrealised_pnl"`
	OrderMargin         float64  `json:"order_margin"`
	PositionMargin      float64  `json:"position_margin"`
	AvailableBalance    float64  `json:"available_balance"`
	NetFunding          float64  `json:"net_funding"`
	Fees                float64  `json:"fees,omitempty"`
	NetDeposits         float64  `json:"net_deposits"`
	ReferralRewards     float64  `json:"referral_rewards"`
	BuilderRewards      float64  `json:"builder_rewards"`
	IsolatedEquity      *float64 `json:"isolated_equity,omitempty"`
	WithdrawableBalance *float64 `json:"withdrawable_balance,omitempty"`
	Timestamp           *float64 `json:"timestamp,omitempty"`
}

type Position struct {
	ID                 string   `json:"id,omitempty"`
	Symbol             string   `json:"symbol"`
	Position           float64  `json:"position"`
	AveragePrice       float64  `json:"average_price"`
	RealisedPnl        float64  `json:"realised_pnl"`
	UnrealisedPnl      float64  `json:"unrealised_pnl"`
	NetFunding         float64  `json:"net_funding"`
	Leverage           float64  `json:"leverage"`
	InitialMargin      float64  `json:"initial_margin,omitempty"`
	Margin             float64  `json:"margin"`
	MarginMode         string   `json:"margin_mode,omitempty"`
	IsolatedAvailable  *float64 `json:"isolated_available,omitempty"`
	IsolatedCollateral *float64 `json:"isolated_collateral,omitempty"`
	MaintenanceMargin  float64  `json:"maintenance_margin"`
	OpenOrders         float64  `json:"open_orders"`
	OpenQuantity       float64  `json:"open_quantity"`
	MarginAlloc        float64  `json:"margin_alloc"`
}

type Order struct {
	OrderID           string  `json:"order_id"`
	Symbol            string  `json:"symbol"`
	Status            string  `json:"status"`
	Quantity          float64 `json:"quantity"`
	Price             float64 `json:"price"`
	TakeProfit        float64 `json:"take_profit,omitempty"`
	StopLoss          float64 `json:"stop_loss,omitempty"`
	Side              string  `json:"side"`
	Type              string  `json:"type"`
	TimeInForce       string  `json:"time_in_force"`
	ClientOrderID     string  `json:"client_order_id,omitempty"`
	QuantityRemaining float64 `json:"quantity_remaining"`
	UpdateTime        float64 `json:"update_time"`
	TradeID           string  `json:"trade_id,omitempty"`
	UserID            string  `json:"user_id,omitempty"`
}

type Fill struct {
	TradeID           string  `json:"trade_id"`
	UserID            string  `json:"user_id,omitempty"`
	Symbol            string  `json:"symbol"`
	Price             float64 `json:"price"`
	Quantity          float64 `json:"quantity"`
	Side              string  `json:"side"`
	AggressorSide     string  `json:"aggressor_side,omitempty"`
	OrderID           string  `json:"order_id"`
	Fee               float64 `json:"fee"`
	OrderType         string  `json:"order_type"`
	TIF               string  `json:"tif,omitempty"`
	OrderPrice        float64 `json:"order_price"`
	ClientOrderID     string  `json:"client_order_id,omitempty"`
	RemainingQuantity float64 `json:"remaining_quantity"`
	RealisedPnl       float64 `json:"realised_pnl"`
	Timestamp         float64 `json:"timestamp"`
	ExecutionType     string  `json:"execution_type,omitempty"`
	OrderOrigin       string  `json:"order_origin,omitempty"`
	TakeProfit        float64 `json:"take_profit,omitempty"`
	StopLoss          float64 `json:"stop_loss,omitempty"`
}

// ---- Watcher ----

type Watcher struct {
	stream   string
	symbol   string
	interval string
	ch       chan json.RawMessage
}

// ---- State ----

const maxRecentTrades = 200
const maxRecentFills = 200

type State struct {
	mu sync.RWMutex

	// MDS
	orderBooks      map[string]*OrderBook
	bbos            map[string]*BBO
	recentTrades    map[string][]*PublicTrade
	candles         map[string]map[string]*Candle // symbol → interval → candle
	markPrices      map[string]*MarkPrice
	fundingRates    map[string]*FundingRate
	openInterests   map[string]*OpenInterest
	underlierPrices map[string]*UnderlierPrice

	// Trade WS
	positions map[string]*Position
	balance   *Balance
	fills     []*Fill

	// Watchers
	watcherMu sync.Mutex
	watchers  []*Watcher
}

func newState() *State {
	return &State{
		orderBooks:      make(map[string]*OrderBook),
		bbos:            make(map[string]*BBO),
		recentTrades:    make(map[string][]*PublicTrade),
		candles:         make(map[string]map[string]*Candle),
		markPrices:      make(map[string]*MarkPrice),
		fundingRates:    make(map[string]*FundingRate),
		openInterests:   make(map[string]*OpenInterest),
		underlierPrices: make(map[string]*UnderlierPrice),
		positions:       make(map[string]*Position),
	}
}

func (s *State) setBBO(b *BBO) {
	s.mu.Lock()
	s.bbos[b.Symbol] = b
	s.mu.Unlock()
	s.notify("bbo", b.Symbol, mustMarshal(b))
}

func (s *State) getBBO(symbol string) *BBO {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.bbos[symbol]
}

func (s *State) setOrderBook(ob *OrderBook) {
	s.mu.Lock()
	s.orderBooks[ob.Symbol] = ob
	s.mu.Unlock()
	s.notify("orderbook", ob.Symbol, mustMarshal(ob))
}

func (s *State) getOrderBook(symbol string) *OrderBook {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.orderBooks[symbol]
}

func (s *State) addPublicTrade(t *PublicTrade) {
	s.mu.Lock()
	trades := append(s.recentTrades[t.Symbol], t)
	if len(trades) > maxRecentTrades {
		trades = trades[len(trades)-maxRecentTrades:]
	}
	s.recentTrades[t.Symbol] = trades
	s.mu.Unlock()
	s.notify("trades", t.Symbol, mustMarshal(t))
}

func (s *State) getRecentTrades(symbol string, limit int) []*PublicTrade {
	s.mu.RLock()
	defer s.mu.RUnlock()
	trades := s.recentTrades[symbol]
	if limit > 0 && len(trades) > limit {
		trades = trades[len(trades)-limit:]
	}
	return trades
}

func (s *State) setCandle(c *Candle) {
	s.mu.Lock()
	if s.candles[c.Symbol] == nil {
		s.candles[c.Symbol] = make(map[string]*Candle)
	}
	s.candles[c.Symbol][c.Resolution] = c
	data := mustMarshal(c)
	s.mu.Unlock()
	s.notifyInterval("candle", c.Symbol, c.Resolution, data)
}

func (s *State) getCandle(symbol, interval string) *Candle {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if m := s.candles[symbol]; m != nil {
		return m[interval]
	}
	return nil
}

func (s *State) setMarkPrice(mp *MarkPrice) {
	s.mu.Lock()
	s.markPrices[mp.Symbol] = mp
	s.mu.Unlock()
	s.notify("mark_price", mp.Symbol, mustMarshal(mp))
}

func (s *State) getMarkPrice(symbol string) *MarkPrice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.markPrices[symbol]
}

func (s *State) setFundingRate(fr *FundingRate) {
	s.mu.Lock()
	s.fundingRates[fr.Symbol] = fr
	s.mu.Unlock()
	s.notify("funding_rate", fr.Symbol, mustMarshal(fr))
}

func (s *State) getFundingRate(symbol string) *FundingRate {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.fundingRates[symbol]
}

func (s *State) setOpenInterest(oi *OpenInterest) {
	s.mu.Lock()
	s.openInterests[oi.Symbol] = oi
	s.mu.Unlock()
	s.notify("open_interest", oi.Symbol, mustMarshal(oi))
}

func (s *State) getOpenInterest(symbol string) *OpenInterest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.openInterests[symbol]
}

func (s *State) setUnderlierPrice(u *UnderlierPrice) {
	s.mu.Lock()
	s.underlierPrices[u.Symbol] = u
	s.mu.Unlock()
	s.notify("underlier", u.Symbol, mustMarshal(u))
}

func (s *State) getUnderlierPrice(symbol string) *UnderlierPrice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.underlierPrices[symbol]
}

func (s *State) setBalance(b *Balance) {
	s.mu.Lock()
	s.balance = b
	s.mu.Unlock()
	s.notify("balance", "", mustMarshal(b))
}

func (s *State) getBalance() *Balance {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.balance
}

func (s *State) setPosition(p *Position) {
	s.mu.Lock()
	s.positions[p.Symbol] = p
	s.mu.Unlock()
	s.notify("positions", p.Symbol, mustMarshal(p))
}

func (s *State) getAllPositions() []*Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Position, 0, len(s.positions))
	for _, p := range s.positions {
		if p.Position != 0 {
			out = append(out, p)
		}
	}
	return out
}

func (s *State) addFill(f *Fill) {
	s.mu.Lock()
	s.fills = append(s.fills, f)
	if len(s.fills) > maxRecentFills {
		s.fills = s.fills[len(s.fills)-maxRecentFills:]
	}
	s.mu.Unlock()
	s.notify("fills", f.Symbol, mustMarshal(f))
}

func (s *State) getFills(limit int, symbol string) []*Fill {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fills := s.fills
	if symbol != "" {
		filtered := make([]*Fill, 0, len(fills))
		for _, f := range fills {
			if f.Symbol == symbol {
				filtered = append(filtered, f)
			}
		}
		fills = filtered
	}
	if limit > 0 && len(fills) > limit {
		fills = fills[len(fills)-limit:]
	}
	return fills
}

// ---- Watchers ----

func (s *State) addWatcher(w *Watcher) {
	s.watcherMu.Lock()
	defer s.watcherMu.Unlock()
	s.watchers = append(s.watchers, w)
}

func (s *State) removeWatcher(w *Watcher) {
	s.watcherMu.Lock()
	defer s.watcherMu.Unlock()
	next := s.watchers[:0]
	for _, existing := range s.watchers {
		if existing != w {
			next = append(next, existing)
		}
	}
	s.watchers = next
}

func (s *State) notify(stream, symbol string, data json.RawMessage) {
	s.notifyInterval(stream, symbol, "", data)
}

func (s *State) notifyInterval(stream, symbol, interval string, data json.RawMessage) {
	s.watcherMu.Lock()
	defer s.watcherMu.Unlock()
	for _, w := range s.watchers {
		if w.stream != stream || (w.interval != "" && w.interval != interval) {
			continue
		}
		if w.symbol != "" && w.symbol != symbol {
			continue
		}
		select {
		case w.ch <- data:
		default: // drop if slow consumer
		}
	}
}

func mustMarshal(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
