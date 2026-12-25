# Alpaca Account & API Key Setup

This runbook walks through creating an Alpaca account, generating API keys, and wiring credentials into the xstockstrat platform. Alpaca is the sole broker and market data provider for all trading operations.

---

## Overview

Two xstockstrat services integrate directly with Alpaca:

| Service | Language | Alpaca APIs Used | Purpose |
|---|---|---|---|
| `xstockstrat-marketdata` | Go, port 50053/8053 | Data API — REST + WebSocket | Historical bars, real-time quotes, streaming |
| `xstockstrat-trading` | Go, port 50051/8051 | Broker API — REST | Order placement, account info |
| `xstockstrat-ingest` | Python, port 50055/8055 | Data API — REST (read) | Context lookups during backfill |

**Alpaca endpoints:**

| Mode | Broker / Order API | Data API |
|---|---|---|
| Paper | `https://paper-api.alpaca.markets` | `https://data.alpaca.markets` |
| Live | `https://api.alpaca.markets` | `https://data.alpaca.markets` |

The Data API URL is the **same for both paper and live** — only the broker URL changes. `xstockstrat-trading` takes the broker URL from the mode of the broker account an order is routed to, never from the environment.

---

## Step 1 — Create an Alpaca Account

1. Go to **alpaca.markets** and click **Get Started**.
2. Choose **Individual** account (or Business if applicable).
3. Complete email verification.
4. You will land on the **Paper Trading Dashboard** by default — this is safe to use immediately with no funding required.

> **US residency note:** Live trading requires US residency and identity verification. Paper trading is available to everyone worldwide.

---

## Step 2 — Generate Paper Trading API Keys

Paper trading credentials belong to a broker account registered as Paper (Step 5), in any environment. They are completely separate from live trading and carry no financial risk.

1. In the Alpaca dashboard, ensure you are on the **Paper Trading** environment (toggle at the top-right of the dashboard, or navigate to `app.alpaca.markets/paper-trading`)
2. Click **API Keys** in the left sidebar (or **Your API Keys** widget on the dashboard)
3. Click **Regenerate** (or **Generate** if no key exists)
4. Copy both values immediately — the secret is shown **only once**:

```
ALPACA_API_KEY=<Key ID>        # example: PKABCD1234EFGH5678
ALPACA_API_SECRET=<Secret Key> # example: abcd1234efgh5678ijkl9012mnop3456qrst7890
```

5. Store in your local `.env` file and in your password manager.

> If you lose the secret, you must regenerate the key pair. Regenerating invalidates the previous pair.

---

## Step 3 — Generate Live Trading API Keys

Live trading requires a funded account and identity verification. Register these keys only as a Live broker account (Step 6), on a deployment where live trading is turned on.

1. Complete identity verification in the Alpaca dashboard (**Account → Identity Verification**)
2. Fund your account (**Account → Banking → Deposit**)
3. Wait for account approval (usually same day for US residents)
4. Switch to the **Live Trading** environment using the toggle in the top-right
5. Navigate to **API Keys → Generate New Key**
6. Copy both values:

```
ALPACA_API_KEY=<Live Key ID>
ALPACA_API_SECRET=<Live Secret Key>
```

> **Critical:** Live API keys have real money access. Store them in your password manager and treat them like banking credentials. Never commit them to git. Never log them. Enter them only when you register a Live broker account (Step 6); `xstockstrat-trading` stores them encrypted.

---

## Step 4 — Verify Your Data Subscription

The xstockstrat-marketdata service streams real-time data. The subscription tier determines data quality:

| Tier | Data Feed | Latency | Coverage | Requirement |
|---|---|---|---|---|
| **Free** | IEX | ~15 min delayed | Limited symbols | Default for new accounts |
| **Unlimited** | SIP | Real-time | All US exchanges | Subscription required |

- For **paper trading and backtesting**: Free (IEX) is sufficient
- For **live trading**: Upgrade to the **Unlimited** plan for real-time SIP data

Check and upgrade: Alpaca dashboard → **Account → Subscription Plan**

Config keys that govern streaming behavior (set via xstockstrat-config):

```
marketdata.stream.reconnect_delay_ms  = 2000
marketdata.stream.max_reconnects      = 10
marketdata.backfill.batch_size        = 1000
marketdata.backfill.rate_limit_rps    = 200
```

---

## Step 5 — Local Dev Configuration

No Alpaca key and no paper/live setting goes into `.env` or `docker-compose.yml`. With the stack running, enter the keys in the platform.

**Broker keys (`xstockstrat-trading`)** — one broker account per key pair:

1. Open the trader UI at `http://localhost:3000/trader/accounts` and click **Add account**.
2. Enter a display name, choose **Alpaca**, choose the account mode **Paper** (nothing is preselected) and enter the Key ID and Secret Key from Step 2.
3. Click **Add Account**.

The mode is stored with the account (`RegisterBrokerAccountRequest.trading_mode`, required) and never changes. To change it, remove the account and register it again.

An agent caller registers the same account with the `manage_account` tool (`operation: register`, `broker_type: alpaca`, `mode: paper`, `credentials_json: {"api_key":…,"api_secret":…}`) — see `docs/runbooks/mcp-tools.md`.

`docker-compose.yml` does not set `LIVE_TRADING_ENABLED`, so live trading is off in the local stack: the trading service refuses a Live registration with `live trading is not enabled on this deployment`.

**Market-data keys (`xstockstrat-marketdata`)** are the encrypted config secrets `marketdata.alpaca.api_key` and `marketdata.alpaca.api_secret`. Set them in the config UI (`http://localhost:3000/config-ui`); marketdata resolves them through `GetSecret`.

---

## Step 6 — Live Trading Configuration

A deployment trades live only when the boot variable `LIVE_TRADING_ENABLED` is exactly `true` for `xstockstrat-trading`. The environment name (`APPLICATION_ENV`) does not decide it, and no service reads an Alpaca key from an environment variable.

1. Turn live trading on for the deployment: follow `docs/runbooks/live-paper-accounts-rollout.md` § Turning live trading on. `LIVE_TRADING_ENABLED` is a GitHub *environment* variable (never a repository-level one); `scripts/homelab-release-env.py` writes it into the release `.env`.
2. Register the live key pair from Step 3 as a broker account with the account mode **Live** — in the trader UI (`/trader/accounts` → **Add account**) or with `manage_account` (`mode: live`). This needs the trader or admin role; see the same runbook § Registering a live account.

For `xstockstrat-trading`, the broker URL follows the account's mode:
- Paper account → `https://paper-api.alpaca.markets`
- Live account → `https://api.alpaca.markets`

---

## Step 7 — Runtime Mode via Config Service

The config service (`xstockstrat-config`) governs Alpaca behavior at runtime without requiring restarts. Set these keys via the Config UI (`http://localhost:3002`) or via webhook caller:

| Config Key | Type | Default | Description |
|---|---|---|---|
| `marketdata.stream.reconnect_delay_ms` | int | `2000` | Milliseconds to wait before reconnecting a dropped WebSocket |
| `marketdata.stream.max_reconnects` | int | `10` | Max consecutive reconnect attempts before raising an alert |
| `marketdata.backfill.batch_size` | int | `1000` | Number of bars per Alpaca API request during historical backfill |
| `marketdata.backfill.rate_limit_rps` | int | `200` | Max Alpaca API requests per second during backfill (Alpaca limit: 200 rps) |

> These keys are scoped by `environment` (`staging`/`production`) and, optionally, per user. Config has no paper/live scope: one value serves paper and live accounts alike.

---

## Step 8 — Verify Alpaca Connectivity

### Check market data connectivity

Trigger a small historical backfill via the webhook:

```bash
curl -X POST http://localhost:8053/webhooks/backfill \
  -H "x-webhook-secret: $N8N_WEBHOOK_SECRET" \
  -H "Content-Type: application/json" \
  -d '{
    "symbols": ["AAPL"],
    "timeframe": "15Min",
    "start": "2024-01-02",
    "end": "2024-01-02"
  }'
```

Expected response: `{"job_id": "<uuid>", "status": "started"}`

Check logs:

```bash
docker compose logs -f xstockstrat-marketdata
```

Expected output: lines showing bars fetched from Alpaca and stored in TimescaleDB.

### Check broker (trading) connectivity

Place a paper order via the `TradingService/PlaceOrder` Connect-RPC endpoint:

```bash
curl -X POST http://localhost:8051/xstockstrat.trading.v1.TradingService/PlaceOrder \
  -H "Content-Type: application/json" \
  -d '{
    "symbol": "AAPL",
    "side": "BUY",
    "qty": 1,
    "order_type": "MARKET",
    "strategy_id": "test-strategy",
    "user_id": "test-user"
  }'
```

Expected response: `{"order_id": "<alpaca-order-id>", "status": "ACCEPTED"}`

This places a real paper order on Alpaca. Confirm in the Alpaca paper trading dashboard under **Orders**.

> Note: The `/webhooks/n8n/place-order` endpoint has been deleted as part of feature-011. Use the Connect-RPC endpoint shown above instead.

### Check real-time stream

Subscribe to a symbol stream:

```bash
curl -X POST http://localhost:8053/webhooks/subscribe \
  -H "x-webhook-secret: $N8N_WEBHOOK_SECRET" \
  -H "Content-Type: application/json" \
  -d '{"symbols": ["AAPL", "TSLA"], "timeframe": "15Min"}'
```

Check xstockstrat-marketdata logs for `"alpaca stream connected"` and incoming bar events.

---

## Step 9 — Historical Backfill

To populate the TimescaleDB OHLCV hypertable with historical data for backtesting, use the backfill trigger. See `docs/runbooks/historical-backfill.md` for full guidance.

Quick start:

```bash
curl -X POST http://localhost:8053/webhooks/backfill \
  -H "x-webhook-secret: $N8N_WEBHOOK_SECRET" \
  -H "Content-Type: application/json" \
  -d '{
    "symbols": ["AAPL", "MSFT", "TSLA", "NVDA", "AMZN"],
    "timeframe": "15Min",
    "start": "2023-01-01",
    "end": "2024-01-01"
  }'
```

**Rate limits:** Alpaca's data API allows up to 200 requests per second. `marketdata.backfill.rate_limit_rps=200` is the configured cap. Backfilling 1 year of 1-minute bars for 5 symbols takes approximately 15–20 minutes.

---

## Step 10 — Paper vs Live Mode Switching

Paper or live is a property of each broker account, chosen at registration and never changed. One deployment can hold paper and live accounts side by side:

| Level | Paper | Live |
|---|---|---|
| Account mode chosen at registration | Paper | Live |
| Alpaca broker URL (follows the account) | `https://paper-api.alpaca.markets` | `https://api.alpaca.markets` |
| `LIVE_TRADING_ENABLED` boot variable (`xstockstrat-trading`) | not needed | must be exactly `true` |
| Trading scope (trader or admin role) to register, update keys, place or change orders | not required | required |
| Positions, P&L and analytics | summed with paper only | summed with live only |

**Register each key pair under the mode it was generated for.** Paper keys work only against the paper URL and live keys only against the live URL.

There is no switch that turns a paper account into a live one. To trade live:

1. Turn live trading on for the deployment and register a live account (Step 6)
2. Operating rules for live accounts (order edits, halts and blocks, turning live off) → `docs/runbooks/live-paper-accounts-rollout.md`

---

## Troubleshooting

### `403 Forbidden` from Alpaca

API key is invalid, expired, or does not have sufficient permissions. Regenerate keys in the Alpaca dashboard. Confirm you are using paper keys against `paper-api.alpaca.markets` and live keys against `api.alpaca.markets` — they are not interchangeable.

### `401 Unauthorized` from Alpaca

The `ALPACA_API_KEY` or `ALPACA_API_SECRET` value is incorrect or contains extra whitespace. Verify by logging the length of each value at service startup (do not log the values themselves).

### WebSocket stream disconnects repeatedly

Check `marketdata.stream.max_reconnects` in the config service. If the reconnect count exceeds this value, xstockstrat-marketdata raises an alert to xstockstrat-notify and stops reconnecting. Reset by:

1. Setting `marketdata.stream.max_reconnects` to a higher value temporarily via Config UI
2. Restarting the marketdata service: `docker compose restart xstockstrat-marketdata`

Also check Alpaca's status page: **status.alpaca.markets** for ongoing incidents.

### Backfill rate limit exceeded

Reduce `marketdata.backfill.rate_limit_rps` below 200 (e.g., to 100) in the config service. Alpaca returns `429 Too Many Requests` when the rate limit is exceeded; the backfill job will retry with exponential backoff.

### No bars in TimescaleDB after backfill

1. Confirm the backfill job completed: check xstockstrat-marketdata logs for `"backfill complete"` or query xstockstrat-ledger for a `backfill.complete` event
2. Confirm the date range falls within market hours (Alpaca does not return bars for weekends or holidays)
3. Confirm the symbol is valid: check Alpaca's asset list endpoint
4. With a free (IEX) subscription, some symbols may have incomplete data — upgrade to Unlimited for full coverage
