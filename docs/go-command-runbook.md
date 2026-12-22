# Go Command Runbook

This runbook documents the current `hi` single-binary subcommands. The project is still `scaffold`; this document is an operating checklist, not a production readiness claim.

For Docker Compose operating procedures, backup/restore commands, and release
checklists, see [Production runbook](production-runbook.md).

## Scope

The Docker image runs the same binary with different commands:

| Command | Purpose | Long running | Primary state |
| --- | --- | --- | --- |
| `hi api` | API server and frontend static files | yes | PostgreSQL, HTTP server |
| `hi sync` | market data sync worker and instrument catalog sync | yes | data sync tasks, market candles |
| `hi backtest` | backtest worker | yes | backtest tasks, orders, intents |
| `hi trading` | paper/live task worker; live execution remains guarded | yes | trading tasks, orders, executions, positions |
| `hi notify` | notification outbox worker | yes | notification outbox, notification records |
| `hi migrate` | schema migration job | no | PostgreSQL migrations |
| `hi audit-prune` | audit event retention dry-run / prune | no | audit events, retention anchors |

`--once` is supported by `sync`, `backtest`, `trading`, and `notify` for one claim cycle. It is used by smoke tests and manual repair checks.

## Required Environment

All subcommands that open PostgreSQL require:

```text
DATABASE_URL
```

All subcommands apply PostgreSQL pool limits before opening PostgreSQL:

```text
DB_MAX_CONNS            default 10, allowed 1..1000
DB_MIN_CONNS            default 0, must be <= DB_MAX_CONNS
DB_MAX_CONN_LIFETIME    default 1h
DB_MAX_CONN_IDLE_TIME   default 30m
```

Invalid pool settings fail before PostgreSQL opens, and startup summaries include
the active pool limits without logging `DATABASE_URL`.

All subcommands read logging configuration before opening PostgreSQL:

```text
LOG_LEVEL           debug | info | warn | error
LOG_FORMAT          text | json
LOG_CORRELATION_ID  optional run-level correlation id
LOG_TRACEPARENT     optional run-level W3C traceparent
```

Defaults are `LOG_LEVEL=info` and `LOG_FORMAT=text`. Invalid logging env values
fail before PostgreSQL opens, and errors name only the env key, not the invalid
value. When `LOG_CORRELATION_ID` is empty, the command generates one and attaches
it to all `slog` records as `correlation_id`. When `LOG_TRACEPARENT` is empty,
the command generates a valid W3C v00 traceparent and attaches it to all `slog`
records as `run_traceparent` plus the extracted `run_trace_id`.

`hi api` also reads:

```text
HTTP_ADDR
WEB_FRONTEND_DIST
AUTH_SESSION_TTL
AUTH_COOKIE_SECURE
AUTH_LOGIN_FAILURE_LIMIT
AUTH_LOGIN_FAILURE_WINDOW
AUTH_LOGIN_LOCKOUT
AUTH_PASSWORD_HISTORY_LIMIT
BOOTSTRAP_OPERATOR_USERNAME
BOOTSTRAP_OPERATOR_PASSWORD
```

`AUTH_SESSION_TTL` defaults to 8 hours and is capped there. The API also
expires a session after 30 minutes of inactivity. Only a CSRF-protected
`POST /api/auth/activity` updates that deadline. Read requests, including
market polling, never extend it. Login, session activity and `/api/auth/me`
return the effective deadline in `sessionExpiresAt`. The sessions list
shows the earlier of the idle and absolute deadlines in `expiresAt`.

Logging in with an existing session cookie replaces that browser's session
for the same operator. A fourth browser signs out the least recently used
session. Use `DELETE /api/auth/sessions` with the CSRF header to sign out
all other sessions. Browser tests should POST to `/api/auth/logout` before
discarding their temporary profile. Migration 0056 treats creation as the
last verified activity for existing sessions. Users may need to log in again.

Authenticator enrollment is opt-in per operator. Migration 0057 and the
existing ENCRYPTION_KEY must be present. Back up that key separately from
database dumps. Replacing it without re-encrypting stored secrets prevents
verification. Once any operator has enrolled, do not roll back to an API that
does not enforce the second factor.

Use System → Login sessions to start setup. Re-enter the password, scan the QR
code, save the eight recovery codes offline, and confirm with a fresh six-digit
code in the same session within ten minutes. Starting over replaces the pending
setup. Only confirmation enables MFA and signs out other sessions.

For enrolled accounts a password-only login returns HTTP 401 with
`mfa_required` and no new cookies. Repeat the login with `verificationCode`
set to an authenticator code or one unused recovery code. The enrollment code
cannot be reused for login. A recovery login permits disabling the factor with
the current password for five minutes in that session. Otherwise disabling
requires the password plus a fresh code. Disabling revokes the other sessions
and all previous recovery codes. Re-enroll immediately after replacing a phone.
Never log enrollment responses, passwords, setup keys or verification codes.

Live task creation requires `liveConfirmation` and `currentPassword`.
Live start, pause and stop each require `currentPassword` in the JSON body.
These checks do not grant execution permission. Paper commands are unchanged.

`AUTH_PASSWORD_HISTORY_LIMIT` defaults to `5` recent previous passwords. Set it
to `0` only to disable previous-password history checks; changing to the current
password is still rejected.

`hi audit-prune` reads `AUDIT_RETENTION_DAYS` when `--retention-days` is not
passed. The command is dry-run by default and only deletes rows with
`--execute`.

Worker commands read their own worker, lease, poll, retry, and limit settings:

```text
SYNC_WORKER_ID
SYNC_LEASE_TTL
SYNC_HEARTBEAT_INTERVAL
SYNC_POLL_INTERVAL
SYNC_BATCH_LIMIT
SYNC_OVERLAP_CANDLES
SYNC_DEFAULT_LOOKBACK
SYNC_FETCH_RETRIES
SYNC_RETRY_DELAY
SYNC_RETRY_BACKOFF
SYNC_MAX_RETRY_BACKOFF
MARKET_INSTRUMENT_SYNC_ENABLED
MARKET_INSTRUMENT_SYNC_ON_START
MARKET_INSTRUMENT_SYNC_INTERVAL
BACKTEST_WORKER_ID
BACKTEST_LEASE_TTL
BACKTEST_POLL_INTERVAL
BACKTEST_CANDLE_LIMIT
TRADING_WORKER_ID
TRADING_LEASE_TTL
TRADING_POLL_INTERVAL
TRADING_CANDLE_LIMIT
NOTIFY_WORKER_ID
NOTIFY_LEASE_TTL
NOTIFY_POLL_INTERVAL
NOTIFY_RETRY_DELAY
NOTIFY_MAX_RETRY_DELAY
NOTIFY_PROVIDER_MIN_INTERVAL
```

`NOTIFY_PROVIDER_MIN_INTERVAL` defaults to `0` and is a per-process minimum
interval between consecutive notification provider delivery attempts by the same
`hi notify` worker.

`hi sync` first-version realtime mode is REST polling, not WebSocket
subscription. `SYNC_POLL_INTERVAL` defaults to `3s` and controls how often the worker claims
eligible sync / realtime tasks; each claimed realtime task continues from its
persisted candle cursor and fetches exchange K-line REST data with overlap and
upsert semantics.

Long-running worker commands can expose optional HTTP probes:

```text
SYNC_HEALTH_ADDR
BACKTEST_HEALTH_ADDR
TRADING_HEALTH_ADDR
NOTIFY_HEALTH_ADDR
SYNC_READY_MAX_BACKLOG
SYNC_READY_MAX_AGE
SYNC_READY_MAX_STALE_LEASES
SYNC_READY_MAX_EXCHANGE_BACKOFFS
SYNC_READY_MAX_CATALOG_STALENESS
BACKTEST_READY_MAX_BACKLOG
BACKTEST_READY_MAX_AGE
BACKTEST_READY_MAX_STALE_LEASES
TRADING_READY_MAX_BACKLOG
TRADING_READY_MAX_AGE
TRADING_READY_MAX_STALE_LEASES
NOTIFY_READY_MAX_BACKLOG
NOTIFY_READY_MAX_AGE
NOTIFY_READY_MAX_STALE_LEASES
NOTIFY_READY_VALIDATE_PROVIDER_CONFIG
```

When set to a TCP `host:port`, the corresponding worker serves `GET /livez`,
`GET /readyz`, and `GET /healthz` after the command has opened PostgreSQL and
before the long-running runner loop starts. `/livez` only proves the process is
reachable. `/readyz` and `/healthz` run a PostgreSQL ping and a lightweight
worker queue table read, then return HTTP 503 with `status=unavailable` if
either check fails. These probes are disabled by default and are not started for
`--once`.

Backlog readiness is also disabled by default. Set `<COMMAND>_READY_MAX_BACKLOG`
to a positive integer, `<COMMAND>_READY_MAX_AGE` to a positive duration, or both,
to add a `queue_backlog` check to `/readyz` and `/healthz`. The backlog check
counts claim-ready work only: sync pending tasks that are enabled, due, active in
the instrument catalog, and not exchange-backoff blocked; backtest pending tasks;
trading running tasks that are ready for another claim cycle; and notify
pending/retry deliveries whose `next_attempt_at` is due. Task lease state,
general queue depth, exchange backoff, fetch-lock skips, and full catalog health
remain visible through `hi api` system health.

Stale lease readiness is disabled by default. Set
`<COMMAND>_READY_MAX_STALE_LEASES` to a non-negative integer to add a
`stale_leases` check to `/readyz` and `/healthz`; blank disables the check, and
`0` means any stale lease makes readiness return HTTP 503.

Sync exchange-backoff readiness is disabled by default. Set
`SYNC_READY_MAX_EXCHANGE_BACKOFFS` to a non-negative integer to add an
`exchange_backoff` check to `hi sync` `/readyz` and `/healthz`; blank disables
the check, and `0` means any active persisted exchange backoff makes readiness
return HTTP 503. This check reads PostgreSQL backoff state and does not send
live probes to Binance or OKX.

Sync catalog freshness readiness is disabled by default. Set
`SYNC_READY_MAX_CATALOG_STALENESS` to a positive duration to add a
`catalog_freshness` check to `hi sync` `/readyz` and `/healthz`. The check reads
persisted `market_instrument_sync_statuses` only and fails if there is no catalog
sync status, an exchange has never synced, the latest catalog attempt failed
without a newer success, or the last success is older than the configured
duration. It does not send live probes to Binance or OKX.

Notify provider configuration readiness is disabled by default. Set
`NOTIFY_READY_VALIDATE_PROVIDER_CONFIG=true` to add a `notification_providers`
check to `hi notify` `/readyz` and `/healthz`. The check validates enabled
notification channel provider names, targets, and required environment
references locally; it does not send live Telegram / Feishu / SMTP / webhook
deliveries.

Public market clients read:

```text
BINANCE_BASE_URLS
BINANCE_REQUEST_WEIGHT_LIMIT
BINANCE_REQUEST_WEIGHT_WINDOW
OKX_MARKET_REQUEST_LIMIT
OKX_MARKET_REQUEST_WINDOW
```

`SYNC_FETCH_RETRIES` and `SYNC_RETRY_DELAY` apply to both K-line fetches and the background instrument catalog fetch inside `hi sync`.

Invalid `duration`, `int`, and `bool` values fail before the command opens PostgreSQL. Error messages include the env name.

## Sensitive Values

Do not log these values:

```text
DATABASE_URL
BOOTSTRAP_OPERATOR_PASSWORD
ENCRYPTION_KEY
session secrets
API keys
private keys
provider tokens
provider credentials
DSNs
```

Startup summaries are limited to non-sensitive values such as worker id, poll interval, lease TTL, retry windows, static root, bind address, login rate-limit thresholds, and public market rate limits.

## Local Start

Full stack:

```bash
cp .env.example .env
docker compose up --build -d
curl -fsS http://127.0.0.1:8080/readyz
docker compose ps
```

Individual command examples:

```bash
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi migrate
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi api
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi sync --once
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi backtest --once
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi trading --once
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi notify --once
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi audit-prune --retention-days 90
```

## Audit Retention

`hi audit-prune` is an explicit maintenance command, not a background API side
effect. Run without `--execute` first:

```bash
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi audit-prune --retention-days 90
```

Apply the prune only after exporting or backing up the audit range:

```bash
DATABASE_URL="$DATABASE_URL" go run ./cmd/hi audit-prune --retention-days 90 --execute
```

The command locks the audit hash chain, verifies it, writes a retention anchor
for the last pruned hashed event, deletes only a safe prefix of hashed events
older than the cutoff plus legacy unhashed rows older than the cutoff, verifies
the retained chain again, and then commits. It refuses to prune if the cutoff
would remove every hashed audit event or if the current hash chain is already
invalid.

## Stop

Local Compose:

```bash
docker compose stop api sync backtest trading notify
```

The worker runners handle parent context cancellation and release active leases. Container-level SIGTERM release is covered by:

```bash
scripts/stage8-sigterm-smoke.sh
```

## Config Smoke

Run the command config smoke before changing subcommand startup behavior:

```bash
scripts/stage8-command-config-smoke.sh
```

The smoke builds a local `hi` binary and verifies:

- missing `DATABASE_URL` fails with a clear error;
- invalid `LOG_LEVEL` / `LOG_FORMAT` / `LOG_CORRELATION_ID` / `LOG_TRACEPARENT` fails before the database opens and does not echo the invalid value;
- invalid `DB_MAX_CONNS` / `DB_MIN_CONNS` / DB pool duration settings fail before the database opens;
- invalid duration, int, and bool values name the failing env;
- `SYNC_HEARTBEAT_INTERVAL > SYNC_LEASE_TTL` fails before the database opens;
- worker health probe addresses must be valid `host:port` values;
- public exchange rate-limit config is validated before runtime;
- `hi audit-prune` requires a positive retention day value from
  `AUDIT_RETENTION_DAYS` or `--retention-days`;
- unknown flags are reported without usage noise;
- error output does not leak the test DSN, password, or secret marker.

`scripts/quality-gate.sh` runs this smoke as a hard gate.

## Troubleshooting

If a command exits immediately:

1. Check the first `command failed` log line. Config errors should name the env.
2. Confirm `DATABASE_URL` is set only in the environment and is not copied into logs.
3. Run `scripts/stage8-command-config-smoke.sh` if the failure is config-related.
4. Run `docker compose logs <service>` for container startup summaries.
5. For worker lease or SIGTERM issues, run `scripts/stage8-sigterm-smoke.sh`.

Known remaining gaps:

- structured text / JSON log output, log level config, command run-level correlation IDs, command run-level `LOG_TRACEPARENT` / `run_trace_id` log fields, API `X-Request-ID` and `traceparent` response headers, API access logs with `request_id` / `trace_id`, API-created data sync / backtest / trading / data sync repair task and trading notification `requestId` / `traceparent` fields, data sync / backtest / trading / notify worker task logs with `request_id` / `trace_id`, notification provider outbound `X-Request-ID` / `traceparent` propagation, and data sync Binance / OKX market HTTP request metadata propagation exist, but broader external systems and independently started subcommands still do not carry W3C trace context end to end unless deployment injects the same traceparent;
- worker subcommands have optional health probes with PostgreSQL, queue table, configured claim-ready backlog, stale-lease readiness, sync exchange-backoff readiness, sync catalog freshness readiness, and notify provider config readiness, but no richer readiness model for claim success rate, live exchange probing, or live provider delivery probes;
- backup/restore, shared environment secret management, capacity preflight, and backup timer templates are documented in `docs/production-runbook.md`, but still lack completed production drills, target-host scheduler evidence, external backup storage monitoring, target-environment load tests, and observed sizing records;
- no claim that these commands are production-safe.
