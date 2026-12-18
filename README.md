# qfex CLI

[![CI](https://github.com/QFEX-org/cli/actions/workflows/ci.yml/badge.svg)](https://github.com/QFEX-org/cli/actions/workflows/ci.yml)
[![Release](https://github.com/QFEX-org/cli/actions/workflows/release.yml/badge.svg)](https://github.com/QFEX-org/cli/actions/workflows/release.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/QFEX-org/cli.svg)](https://pkg.go.dev/github.com/QFEX-org/cli)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE.md)
[![Discord](https://img.shields.io/badge/Discord-Join-5865F2?logo=discord&logoColor=white)](https://discord.qfex.com/)

A command-line interface for the [QFEX](https://qfex.com) perpetual futures exchange. Built for both humans and AI agents.

Market and account queries return JSON. Watch commands stream one JSON value per line. CSV exports and text utilities such as `market symbols` keep their native formats. The CLI sends prompts and diagnostics to stderr.

A background daemon manages WebSocket connections. REST commands and order previews work without it.

**Docs:** [CLI reference](https://docs.qfex.com/api-reference/cli) · [API key setup](https://docs.qfex.com/api-reference/introduction) · [Trading strategies](STRATEGIES.md)

---

## Installation

```sh
curl -fsSL https://raw.githubusercontent.com/QFEX-org/cli/main/install.sh | sh
```

The script detects your OS and CPU architecture and picks the right release — Homebrew on macOS,
the `.deb` package on Debian/Ubuntu (which also installs shell completions), a tarball everywhere
else — and verifies the SHA-256 checksum before installing.

Options, passed after `sh -s --`:

```sh
# install a specific version
curl -fsSL https://raw.githubusercontent.com/QFEX-org/cli/main/install.sh | sh -s -- --version v1.2.3

# install without sudo, into a directory you own
curl -fsSL https://raw.githubusercontent.com/QFEX-org/cli/main/install.sh | sh -s -- --bin-dir ~/.local/bin

# force a method: auto (default), brew, deb or tarball
curl -fsSL https://raw.githubusercontent.com/QFEX-org/cli/main/install.sh | sh -s -- --method tarball
```

`QFEX_VERSION`, `QFEX_BIN_DIR` and `QFEX_METHOD` work as environment variables too.

<details>
<summary>Manual installation</summary>

**macOS** — Homebrew:

```sh
brew install QFEX-org/tap/qfex
```

**Debian / Ubuntu** — `.deb` package (amd64 and arm64):

```sh
VERSION=$(curl -fsSL https://api.github.com/repos/QFEX-org/cli/releases/latest | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p')
ARCH=$(dpkg --print-architecture)
curl -fsSLO "https://github.com/QFEX-org/cli/releases/download/v${VERSION}/qfex_${VERSION}_linux_${ARCH}.deb"
sudo dpkg -i "qfex_${VERSION}_linux_${ARCH}.deb"
```

The package installs `qfex` to `/usr/bin` along with bash, zsh, and fish completions. Upgrade by installing a newer `.deb` the same way; remove with `sudo apt remove qfex`.

**Other Linux** — tarball:

```sh
VERSION=$(curl -fsSL https://api.github.com/repos/QFEX-org/cli/releases/latest | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
curl -fsSL "https://github.com/QFEX-org/cli/releases/download/v${VERSION}/qfex_${VERSION}_linux_${ARCH}.tar.gz" | tar xz qfex
sudo install -m 755 qfex /usr/local/bin/qfex
```

</details>

---

## AI Agent Setup

Run once to configure everything automatically:

```sh
# Global (default): configures ~/.claude/ and ~/.codex/ so qfex does not repeatedly prompt for permission
qfex agents init

# Local: writes CLAUDE.md + AGENTS.md to the current project directory
qfex agents init --local
```

`qfex agents init` writes `~/.claude/CLAUDE.md` (loaded by Claude Code in every session), adds `Bash(qfex*)` to `~/.claude/settings.json`, and updates `~/.codex/config.toml` with both `qfex` permissions and a writable root for `~/.local/share/qfex`. Use `--local` to write `CLAUDE.md` and `AGENTS.md` to the current directory instead — useful for project-specific context or for Codex, which discovers `AGENTS.md` by directory traversal rather than a global path. `qfex agent init` is accepted as an alias.

To configure manually:

**Claude Code** — add to `~/.claude/settings.json`:
```json
{
  "allowedTools": ["Bash(qfex*)"]
}
```

**Codex** — add to `~/.codex/config.toml`:
```toml
[sandbox]
network = "off"
allowed_programs = ["qfex"]

[sandbox_workspace_write]
writable_roots = ["~/.local/share/qfex"]
network_access = true
```

---

## Quick Start

No login required for market data:

```sh
# View market data — no credentials needed, daemon starts automatically
qfex market symbols
qfex market bbo AAPL-USD
qfex market orderbook AAPL-USD
qfex market trades AAPL-USD
```

Preview an order offline, then try the test environment with a UAT account.

```sh
qfex order place --symbol AAPL-USD --side BUY --type MARKET --tif IOC --qty 1 --dry-run
qfex login --env uat
qfex auth status
qfex account snapshot
```

---

## How It Works

```
┌─────────────────────────────────────────────────────────┐
│                    qfex CLI (client)                    │
│  Any command → Unix socket → Daemon → QFEX WebSockets   │
└─────────────────────────────────────────────────────────┘
                           │
              ~/.local/share/qfex/daemon.sock
                           │
┌─────────────────────────────────────────────────────────┐
│                    qfex daemon                          │
│                                                         │
│  MDS WebSocket (wss://mds.qfex.com/)                   │
│    → order books, BBO, trades, candles, funding rates   │
│                                                         │
│  Trade WebSocket (wss://trade.qfex.com/)               │
│    → orders, positions, fills, balance (requires auth)  │
│                                                         │
│  In-memory cache → instant responses to CLI queries     │
└─────────────────────────────────────────────────────────┘
```

The daemon maintains persistent WebSocket connections and caches state. The CLI sends a JSON request over a Unix socket and prints the JSON response. No WebSocket code in your scripts.

---

## Authentication

### Browser login

```sh
qfex login
qfex login --env uat --account primary
qfex login --env prod --no-browser
```

The environment prompt defaults to your current environment, initially production. Choose `uat` for testing. With `--no-browser`, open the displayed link yourself. The browser needs access to the CLI's local callback at `http://localhost:57423/callback`. For a remote machine, forward that port over SSH or use an API key.

The CLI checks the credentials and lists available subaccounts. Choose an account at the prompt or pass `--account primary` or `--account <id>`. A failed credential check or cancelled selection leaves the previous login intact. After saving credentials, the CLI restarts the daemon and waits for trade authentication. If that step fails, the error explains that the credentials were saved.

The CLI and daemon coordinate automatic browser-token refresh. If your authorization expires or is revoked, run `qfex login` again.

### API key login

Generate the key pair in QFEX Developer Settings. See [API keys](https://docs.qfex.com/api-reference/api-keys). The interactive prompt hides your secret.

```sh
qfex login --api-key

# Read one line from a protected file or pipe a secret manager's output.
qfex login --env uat --api-key --public-key "$QFEX_PUBLIC_KEY" --secret-stdin --no-daemon < /path/to/secret
```

`--secret-stdin` requires an explicit environment and public key. It uses the default account unless you supply `--account`. A restricted key that cannot list subaccounts uses its own default scope, shown as `key_default`. Omit `--account` for these keys.

`--no-daemon` works with both login methods. It stops any existing daemon after login and leaves it off until you request a WebSocket command. REST commands such as `account snapshot` can run immediately.

### Session status and logout

```sh
qfex auth status
qfex account subaccounts current
qfex account subaccounts list
qfex account subaccounts select <account-id>
qfex account subaccounts select primary
qfex logout
```

`auth status` reads local settings and queries a running daemon. It never starts the daemon or refreshes credentials. `configured` reports whether credentials are stored. `trade_authed` requires an authenticated daemon for the same login, environment and account. Browser sessions also show token expiry and whether a refresh is due.

Login, status and logout each write one JSON object to stdout. `qfex auth login` and `qfex auth logout` are also supported. Logout clears local credentials and the selected account and stops the daemon. It preserves your environment. Revoke keys separately in QFEX Developer Settings.

---

## Configuration

Credentials are stored in plaintext at `~/.config/qfex/config.yaml` with owner-only permissions (`0600`). Keep the file private. The CLI also saves a local login identifier and any account selection. A browser login includes these fields.

```yaml
access_token: eyJhbGci...   # JWT — set by browser login
refresh_token: ...
env: prod                   # "prod" (default) or "uat"
```

An API key login includes these fields.

```yaml
public_key: qfex_pub_xxxxx
secret_key: qfex_secret_xxxxx
env: prod
```

Market data commands work without any credentials. Trading commands (orders, positions, balance) require login.

### Environments

QFEX runs two environments:

- **Production** — [qfex.com](https://qfex.com). Real funds.
- **UAT** — [qfex.io](https://qfex.io). Identical API and behaviour, separate exchange instance with no real funds. Use this for testing strategies, integrations, and order flow before going live.

The CLI connects to production by default. Select the environment during `qfex login`.

| `env` | Trade WebSocket | MDS WebSocket |
|-------|----------------|---------------|
| `prod` (default) | `wss://trade.qfex.com/` | `wss://mds.qfex.com/` |
| `uat` | `wss://trade.qfex.io/` | `wss://mds.qfex.io/` |

To switch environments, run `qfex login --env uat` or `qfex login --env prod`. When signed out, use `qfex env uat --restart` or `qfex env prod --restart`.

**Paths used:**

| Path | Purpose |
|------|---------|
| `~/.config/qfex/config.yaml` | API credentials and environment |
| `~/.local/share/qfex/daemon.sock` | IPC socket |
| `~/.local/share/qfex/daemon.pid` | Daemon PID |
| `~/.local/share/qfex/daemon.log` | Daemon logs |

The paths follow XDG conventions. Set `$XDG_CONFIG_HOME`, `$XDG_DATA_HOME`, or `$XDG_RUNTIME_DIR` to override.

---

## Commands

### Daemon

```sh
qfex daemon start     # Start daemon in background
qfex daemon stop      # Stop daemon
qfex daemon status    # Check if running and connected
qfex daemon restart   # Stop then start
```

**Status output:**
```json
{
  "running": true,
  "env": "prod",
  "mds_url": "wss://mds.qfex.com/",
  "trade_url": "wss://trade.qfex.com/",
  "mds_connected": true,
  "trade_authed": true
}
```

---

### Market Data

No credentials required for any of these.

```sh
# Best bid and offer
qfex market bbo AAPL-USD

# Order book (optional depth limit)
qfex market orderbook AAPL-USD
qfex market orderbook AAPL-USD --depth 5

# Recent public trades
qfex market trades AAPL-USD
qfex market trades AAPL-USD --limit 50

# Candles (live, latest candle per interval)
qfex market candles AAPL-USD --interval 1MIN

# Derivatives data
qfex market mark-price AAPL-USD
qfex market funding-rate AAPL-USD
qfex market open-interest AAPL-USD

# REST endpoints (no daemon required)
qfex market refdata                         # All symbol reference data
qfex market refdata --ticker AAPL-USD
qfex market metrics                         # Contract data for all symbols
qfex market metrics --symbol AAPL-USD       # Last/index prices, funding, volume and open interest
qfex market leverage --symbol AAPL-USD      # Public leverage tiers and position limits
qfex market funding-schedules --symbol AAPL-USD
qfex market candles-history AAPL-USD --resolution 1MIN --from 2024-01-01T00:00:00Z --to 2024-01-02T00:00:00Z
qfex market funding-history AAPL-USD --interval 60 --from 2024-01-01T00:00:00Z --to 2024-01-02T00:00:00Z
qfex market oi-history AAPL-USD --interval 60 --from 2024-01-01T00:00:00Z --to 2024-01-02T00:00:00Z
qfex market long-short AAPL-USD --interval 1h --from 2024-01-01T00:00:00Z --to 2024-01-02T00:00:00Z
qfex market taker-volume AAPL-USD --interval 60 --from 2024-01-01T00:00:00Z --to 2024-01-02T00:00:00Z
qfex market underlier-history AAPL-USD --interval 1h --from 2024-01-01T00:00:00Z --to 2024-01-02T00:00:00Z
qfex market settlement-calendar
qfex market settlement-prices
```

**Example BBO output:**
```json
{
  "symbol": "AAPL-USD",
  "time": "2026-03-17T20:42:15.719Z",
  "bid": [["254.04", "7.877"]],
  "ask": [["254.16", "7.873"]]
}
```

---

### Orders

Use `--dry-run` to validate order fields and inspect the request offline. It skips exchange checks such as tick size, available margin and market hours. Live commands require credentials.

For a private order, add `--dark`. On GTC orders any resting quantity is private. IOC and FOK orders with this flag match only private liquidity. See [order entry](https://docs.qfex.com/websocket/channels/trade/add_order).

```sh
# Preview a private limit order without placing it
qfex order place --symbol AAPL-USD --side BUY --type LIMIT --tif GTC --qty 1 --price 200 --dark --dry-run

# Place a limit order
qfex order place --symbol AAPL-USD --side BUY --type LIMIT --tif GTC --qty 1 --price 200

# Place a market order
qfex order place --symbol AAPL-USD --side BUY --type MARKET --tif IOC --qty 1

# Place with take profit and stop loss
qfex order place --symbol AAPL-USD --side BUY --type LIMIT --tif GTC --qty 1 --price 200 --tp 230 --sl 180

# Place with a client-assigned ID (useful for tracking)
qfex order place --symbol AAPL-USD --side BUY --type LIMIT --tif GTC --qty 1 --price 200 --client-order-id my-order-001

# List active orders
qfex order list
qfex order list --symbol AAPL-USD

# Get a specific order
qfex order get --symbol AAPL-USD --order-id 5b309929-206f-40ec-804d-cbe46e81afc1

# Cancel an order
qfex order cancel --symbol AAPL-USD --order-id 5b309929-206f-40ec-804d-cbe46e81afc1
qfex order cancel --symbol AAPL-USD --order-id my-order-001 --id-type client_order_id

# Cancel all orders
qfex order cancel-all

# Modify an order
qfex order modify --symbol AAPL-USD --order-id 5b309929-... --side BUY --type LIMIT --price 205 --qty 2
```

**Order place/response fields:**

| Field | Values |
|-------|--------|
| `--side` | `BUY`, `SELL` |
| `--type` | `LIMIT`, `MARKET`, `ALO` |
| `--tif` | `GTC`, `IOC`, `FOK` |
| `--id-type` | `order_id`, `client_order_id`, `twap_id`, `client_twap_id` |

#### Order response lifecycle

Every order command returns JSON describing the outcome. Understanding the response flow matters when scripting or building agents.

**Placing an order — two-phase response:**

The exchange always sends an `ACK` first to confirm receipt, then may immediately send a second terminal response. By default `order place` returns after the ACK. Use `--wait` to block until the terminal response arrives.

```
add_order sent
    │
    ▼
ACK  ← returned immediately (default)
    │
    ▼ (may follow within milliseconds)
FILLED / CANCELLED / REJECTED / ...  ← returned with --wait
```

```sh
# Default: returns ACK immediately, order may still be open
qfex order place --symbol AAPL-USD --side BUY --type MARKET --tif IOC --qty 1

# --wait: blocks until FILLED, CANCELLED, REJECTED, etc.
qfex order place --symbol AAPL-USD --side BUY --type MARKET --tif IOC --qty 1 --wait
```

When to use `--wait`:

| Order type | Without `--wait` | With `--wait` |
|-----------|-----------------|--------------|
| `MARKET` | Returns ACK; fill happens async | Returns `FILLED` or `REJECTED` |
| `IOC` | Returns ACK; fill/cancel happens async | Returns `FILLED` (partial or full) or `CANCELLED` (no fill at all) |
| `FOK` | Returns ACK; fill or full cancel happens async | Returns `FILLED` (full only) or `CANCELLED` |
| `LIMIT GTC` | Returns ACK; order rests on book | Returns ACK again after 30s timeout (order is live) |

For `LIMIT GTC` with `--wait`, the command waits up to 30 seconds for a fill or cancellation. If neither arrives, it returns the original ACK — the order is still live on the book.

**Important — `FILLED` does not mean fully filled.** A partial fill also returns `FILLED`. Always check `quantity_remaining` to determine how much was actually executed:

- `quantity_remaining == 0` → fully filled
- `quantity_remaining > 0` → partially filled (the unfilled portion was cancelled for IOC, or the order is still open for GTC)

For IOC orders specifically, the sequence is: fill what's available → return `FILLED` with `quantity_remaining > 0` if partial, or `CANCELLED` if nothing was filled at all.

**Cancelling an order — single terminal response:**

```
cancel_order sent
    │
    ▼
CANCELLED  or  NO_SUCH_ORDER
```

**Modifying an order — single terminal response:**

```
modify_order sent
    │
    ▼
MODIFIED  or  CANNOT_MODIFY_NO_SUCH_ORDER  or  CANNOT_MODIFY_PARTIAL_FILL
```

**All possible order statuses:**

| Status | Meaning |
|--------|---------|
| `ACK` | Order received and live on the book |
| `FILLED` | Order filled — partially or fully. Check `quantity_remaining` (`0` = full fill, `> 0` = partial fill) |
| `MODIFIED` | Order successfully modified |
| `CANCELLED` | Order cancelled (by user, IOC/FOK expiry, or STP) |
| `CANCELLED_STP` | Cancelled by Self-Trade Prevention |
| `REJECTED` | Generic rejection |
| `NO_SUCH_ORDER` | Order ID not found |
| `CANNOT_MODIFY_NO_SUCH_ORDER` | Modify target not found |
| `CANNOT_MODIFY_PARTIAL_FILL` | Cannot modify a partially filled order |
| `FAILED_MARGIN_CHECK` | Insufficient margin |
| `PRICE_LESS_THAN_MIN_PRICE` | Price below allowed minimum |
| `PRICE_GREATER_THAN_MAX_PRICE` | Price above allowed maximum |
| `QUANTITY_LESS_THAN_MIN_QUANTITY` | Quantity too small |
| `QUANTITY_GREATER_THAN_MAX_QUANTITY` | Quantity too large |
| `REJECTED_WOULD_BREACH_MAX_NOTIONAL` | Order exceeds max notional |
| `REJECTED_MARKET_CLOSED` | Market is not currently open |
| `REJECTED_TOO_MANY_OPEN_ORDERS` | Open order limit reached |
| `REJECTED_OPEN_INTEREST_LIMIT` | Open interest limit reached |
| `INVALID_TAKEPROFIT_PRICE` | Invalid take profit price |
| `INVALID_STOPLOSS_PRICE` | Invalid stop loss price |
| `INVALID_TIME_IN_FORCE` | Invalid TIF for this order type |
| `RATE_LIMITED` | Too many requests |

---

### Positions

Requires credentials.

```sh
# List all open positions
qfex position list

# Close a position
qfex position close --symbol AAPL-USD
qfex position close --symbol AAPL-USD --client-order-id my-close-001
```

---

### Account

Requires credentials.

```sh
# Live balance over the trade WebSocket
qfex account balance

# REST queries work without the daemon
qfex account snapshot                       # Selected account's balance and positions
qfex account equity --duration 1m           # Selected account, 1d/1w/1m/ytd/all
qfex account volume --range 1w --symbol AAPL-USD,TSLA-USD  # Across all accounts
qfex account subaccounts balances           # Equity and available balance by account

# Fee tiers
qfex account fees

# Hourly PnL
qfex account pnl
qfex account pnl --symbol AAPL-USD --limit-hours 48

# Deposit address (USDC on Arbitrum)
qfex account deposit

# Leverage
qfex account leverage get
qfex account leverage available
qfex account leverage set --symbol AAPL-USD --leverage 10

# Enable cancel-on-disconnect (orders cancelled if connection drops)
qfex account cod --enable
qfex account cod --enable=false
```

#### Depositing funds

QFEX accepts USDC on the Arbitrum network. To fund your account:

1. Get your deposit address:
   ```sh
   qfex account deposit
   ```
   ```json
   { "address": "0x9140391891450b139272d1906b0e89dee7016f03" }
   ```
2. Send USDC (Arbitrum) to the returned `address`.

#### Withdrawals

Withdrawals require two-factor authentication (2FA) and cannot be initiated from the CLI. Use the QFEX web app to withdraw funds.

---

### Historic Data

Requires credentials. No daemon required.

```sh
# Filled/closed orders
qfex history orders
qfex history orders --symbol AAPL-USD --limit 50
qfex history orders --side BUY --order-type LIMIT --status CANCELLED
qfex history orders --order-id 5b309929-206f-40ec-804d-cbe46e81afc1

# Historic TWAP orders
qfex history twaps
qfex history twaps --symbol AAPL-USD

# Trade history
qfex history trades
qfex history trades --symbol AAPL-USD --start 2024-01-01T00:00:00Z

# CSV exports
qfex history orders-csv > orders.csv
qfex history twaps-csv > twaps.csv
qfex history trades-csv > trades.csv
```

---

### TWAP Orders

```sh
# Buy 100 units of AAPL-USD, split into 10 orders, one every 30 seconds
qfex twap add --symbol AAPL-USD --side BUY --qty 100 --num-orders 10 --interval 30

# Reduce-only (only reduces an existing position)
qfex twap add --symbol AAPL-USD --side SELL --qty 50 --num-orders 5 --interval 60 --reduce-only

# With a client ID for tracking
qfex twap add --symbol AAPL-USD --side BUY --qty 100 --num-orders 10 --interval 30 --client-twap-id rebalance-001

# Schedule a TWAP using Unix time (fractional seconds are supported)
qfex twap add --symbol AAPL-USD --side BUY --qty 100 --num-orders 10 --interval 30 --start-time 1785499200.25

# Set the worst acceptable execution price (maximum for BUY, minimum for SELL)
qfex twap add --symbol AAPL-USD --side BUY --qty 100 --num-orders 10 --interval 30 --worst-price 250
```

---

### Stop Orders

```sh
# Cancel a stop order
qfex stop cancel --stop-order-id <id>

# Modify a stop order
qfex stop modify --stop-order-id <id> --symbol AAPL-USD --price 190 --qty 1
```

---

### Fills & Trade History

```sh
# Recent fills (daemon caches last 200)
qfex fills list
qfex fills list --limit 20

# User trade history (queries the exchange)
qfex trades list
qfex trades list --limit 50
qfex trades list --order-id <order-id>
```

---

### Live Streaming (watch)

Streams JSON events to stdout, one per line. Press Ctrl+C to stop.

```sh
# Market data streams
qfex watch bbo AAPL-USD
qfex watch orderbook AAPL-USD
qfex watch trades AAPL-USD
qfex watch mark-price AAPL-USD
qfex watch funding-rate AAPL-USD
qfex watch open-interest AAPL-USD

# Candles (all intervals, or a specific one)
qfex watch candles AAPL-USD
qfex watch candles AAPL-USD --interval 1MIN

# Account streams (requires credentials)
qfex watch positions
qfex watch balance
qfex watch fills
qfex watch orders
```

Each line is a JSON object. Pipe to `jq` for filtering:

```sh
qfex watch bbo AAPL-USD | jq '.bid[0][0]'
```

---


---

## For AI Agents

The daemon starts automatically when needed. A minimal agent workflow:

```sh
# 1. Issue commands — daemon starts automatically if not running
# Market data needs no credentials:
qfex market bbo AAPL-USD
# Trading requires credentials (run qfex login once — daemon restarts automatically):
qfex order place --symbol AAPL-USD --side BUY --type LIMIT --tif GTC --qty 1 --price 200

# 2. Check daemon status if needed (trade_authed only required for trading)
qfex daemon status
# Market data only: {"mds_connected": true, "running": true}
# With credentials: {"mds_connected": true, "running": true, "trade_authed": true}

# 4. Parse responses with jq or your language's JSON library
qfex market bbo AAPL-USD | jq '{bid: .bid[0][0], ask: .ask[0][0]}'

# 5. Stream data (runs until you kill it)
qfex watch bbo AAPL-USD &
WATCH_PID=$!
# ... do something with the stream ...
kill $WATCH_PID
```

**Placing orders from an agent:**

Use `--wait` when you need to know the result before proceeding:

```sh
RESULT=$(qfex order place --symbol AAPL-USD --side BUY --type MARKET --tif IOC --qty 1 --wait)
STATUS=$(echo "$RESULT" | jq -r '.status')
REMAINING=$(echo "$RESULT" | jq -r '.quantity_remaining')

if [ "$STATUS" = "FILLED" ] && [ "$REMAINING" = "0" ]; then
  echo "Order fully filled"
elif [ "$STATUS" = "FILLED" ]; then
  echo "Order partially filled, remaining: $REMAINING"
elif [ "$STATUS" = "CANCELLED" ]; then
  echo "Order not filled at all (IOC — no liquidity)"
else
  echo "Order rejected: $STATUS"
fi
```

**Error handling:** When a command fails, the exit code is non-zero and stderr contains a human-readable error.

**IPC protocol:** Connect directly to the Unix socket and send newline-delimited JSON:

```json
{"cmd": "get_bbo", "params": {"symbol": "AAPL-USD"}}
```

Response:
```json
{"ok": true, "data": {"symbol": "AAPL-USD", "bid": [...], "ask": [...]}}
```

---

## Autocomplete

To enable autocomplete, add the following to your `.bashrc` or `.bash_profile`:

```bash
# you can also generate completions for zsh and fish shells by replacing `bash` with `zsh` or `fish`
source <(qfex completion bash)
```
---

## Troubleshooting

**After upgrading** run `qfex daemon restart` to replace an older running daemon. New versions restrict daemon logs to the owner and omit authentication payloads. Older entries in `~/.local/share/qfex/daemon.log` can contain credentials. Keep that file private and review it before sharing diagnostics.

**Trading authentication**

- Use `qfex auth status` to check the active account, environment and daemon session
- Run `qfex login` — the daemon restarts automatically with the new credentials
- Run `qfex daemon status` — `trade_authed` should be `true`

**Stale socket (daemon crashed):**
```sh
rm ~/.local/share/qfex/daemon.sock
qfex daemon start
```

**No data for a symbol:**
The daemon subscribes on first request. Re-run the command — data arrives within a few hundred milliseconds once subscribed.

---

## Developer

### Building from source

```sh
git clone https://github.com/QFEX-org/cli
cd cli
go build -o qfex .
```

### Running tests

```sh
go test ./...
```

### Cutting a release

See [RELEASING.md](RELEASING.md).
