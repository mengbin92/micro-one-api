# micro-one-api

[简体中文](./README.md) | [English](./README.en.md)

![Micro-One-API logo](./docs/assets/micro-one-api-logo-wordmark.svg)

`micro-one-api` gives teams one self-hosted AI API gateway for multiple model
providers and one console to manage routing, access, usage, and billing.

- **OpenAI-compatible API** for Chat Completions, Responses, and Embeddings with existing SDKs.
- **Multi-channel model routing** with channel priorities, load balancing, and model mappings.
- **User and API key management** with user roles and model-level permissions.
- **Wallet and subscription billing** with balance reservations, usage settlement, and renewals.
- **Usage and cost dashboards** showing usage, costs, and gross profit by user, model, and channel.

You provide your own authorized upstream accounts and API keys.

> **Latest release** · v0.49.3 patches three React Router vulnerabilities and a Windows command injection issue in an ESLint dependency. [Release notes](./docs/releases/release-v0.49.3.md) · [GitHub Release](https://github.com/mengbin92/micro-one-api/releases/tag/v0.49.3)

## Features

- Users can view personal model availability, aggregate routing status and announcements. Administrators can target notices to everyone, current default routing groups or selected users, with scheduled publication, expiry and versioned read receipts. Apply Admin migration 148 and runtime grants in new environments. [B4 contract](./docs/design/b4-user-operations-contract-2026-11-02.md) · [Acceptance record](./docs/runbooks/b4-user-operations-acceptance-2026-11-02.md)
- Native Gemini `v1beta` text/function generation over JSON or SSE, using Gemini API-key channels and canonical usage settlement. Media and unsupported features are rejected explicitly; see the [B2 contract](./docs/design/b2-native-gemini-contract-2026-10-30.md) and [deployment acceptance](./docs/runbooks/b2-native-gemini-acceptance-2026-10-30.md). Real supplier/SDK/paid validation remains pending.

- OpenAI-compatible `/v1/chat/completions`, `/v1/models`, `/v1/responses` and raw
  relay routes for embeddings, audio, images and moderations.
- Multiple upstream channels with priorities, weights and model mappings; provider
  adapters include Anthropic, Gemini, Azure and VoyageAI. **Since v0.43.0**
  `model_channel_mapping` / `model_subscription_mapping` are the sole routing candidate
  source: legacy `abilities` tables and the `restrict_models` catch-all switch are gone,
  so unregistered models yield no available channel instead of a fallback. Apply
  migration 151 before upgrading; see the [release notes](./docs/releases/release-v0.43.0.md).
- Users, API tokens, model permissions and role-based administration.
- Wallet reservations and settlement, ledgers, redemption codes, payment orders,
  subscription purchases, renewals and refunds.
- Subscription account pools, quota windows, recovery probes and quota alerts,
  including integrations for GLM, MiniMax and Kimi.
- Usage, upstream costs, revenue and gross-profit reporting, plus reconciliation.
- A React/Vite console with Chinese and English interfaces.
- Health checks, Prometheus metrics, logs, request timing and Jaeger trace views.
- SQLite Lite, MySQL and PostgreSQL deployment configurations, plus Kubernetes manifests.

Individual provider capabilities depend on the adapter and upstream API. Request
timing separates observed stages, incomplete traces and unknown values; it does
not measure the provider's internal inference time or the client's receive time.

## Screenshots

These screenshots use test accounts or redacted data. They show the Chinese UI;
the console also has a language switch.

| User dashboard | API tokens |
|:---:|:---:|
| ![Dashboard](./docs/assets/screenshots/user-dashboard.png) | ![API tokens](./docs/assets/screenshots/token-management.png) |
| Channel health | Cost analysis |
| ![Channel health](./docs/assets/screenshots/channel-health.png) | ![Cost analysis](./docs/assets/screenshots/cost-analysis.png) |

The [Lite walkthrough](./docs/assets/demos/lite-quickstart.mp4) demonstrates login,
channel creation, token creation and the Playground using isolated test data and a local mock upstream.

## Who it is for

- Teams that need one self-hosted entry point for multiple model providers.
- Internal platforms and SaaS teams that need users, wallets, subscriptions and auditable billing.
- Operators comfortable maintaining Redis and a multi-service deployment.

SQLite Lite supports single-host, low-concurrency use. It still runs nine
application services and Redis. A single-binary deployment is not provided.

## Architecture

The project uses [Go Kratos](https://github.com/go-kratos/kratos) to separate request
relay, authentication, channel routing, and billing settlement into independent
services. It draws on [one-api](https://github.com/songquanpeng/one-api) for
multi-channel OpenAI API distribution and [sub2api](https://github.com/Wei-Shaw/sub2api)
for subscription quota windows, account pools, rate limits, and usage management.

```mermaid
flowchart LR
    Client[SDK / application] --> Relay[relay-gateway]
    Console[Web console] --> Admin[admin-api]
    Relay --> Identity[identity-service]
    Relay --> Channel[channel-service]
    Relay --> Billing[billing-service]
    Relay --> Upstream[Model provider]
    Admin --> Identity
    Admin --> Channel
    Admin --> Billing
    Admin --> Log[log-service]
    Monitor[monitor-worker] --> Channel
    Billing --> Notify[notify-worker]
```

`config-service` manages dynamic configuration. Domain libraries live in
`domain/`, shared infrastructure in `platform/`, service implementations in
`app/`, and the Relay entry point in `cmd/relay-gateway/`.

## Quickstart

Follow the **[English SQLite Lite Quickstart](./docs/quickstart-lite.en.md)** for
the complete setup: generate keys, start services, retrieve the initial admin
password, create a channel, fund a wallet, create a token and send a request.

Prerequisites are Git, Docker with Compose, and Python 3. Initial source builds
need at least 4 CPUs, 8 GiB RAM and 20 GiB free disk allocated to Docker; build
time is separate from setup time. SQLite Lite is intended for one host.

Default endpoints:

| Endpoint | Address |
|---|---|
| Console | `http://127.0.0.1:3000` |
| Relay API | `http://127.0.0.1:8080` |
| Health | `http://127.0.0.1:8080/healthz` |

For MySQL, PostgreSQL and production operations, see the
[deployment guide](./docs/deployment.md) (Chinese).

Registration verification and password recovery can reuse the existing
`NOTIFY_SMTP_*` account. Set `IDENTITY_PUBLIC_BASE_URL` to the public console
URL as well; SMTP and shared Redis are required. Configuration and acceptance
status are recorded in the [A1 implementation record](./docs/runbooks/a1-self-service-acceptance-2026-10-27.md) (Chinese).

## API example

After completing the Quickstart, set `API_TOKEN` to your Relay token and `MODEL`
to a model configured on your channel. The upstream provider key belongs in the
channel configuration, not in the client request.

```bash
curl --fail-with-body http://127.0.0.1:8080/v1/models \
  -H "Authorization: Bearer ${API_TOKEN}"

curl --fail-with-body http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer ${API_TOKEN}" \
  -H 'Content-Type: application/json' \
  --data "{\"model\":\"${MODEL}\",\"messages\":[{\"role\":\"user\",\"content\":\"Hello\"}],\"max_tokens\":16,\"stream\":false}"
```

Use `"stream":true` and `curl -N` for SSE. Successful model requests consume
upstream quota and may debit the local wallet according to the configured policy.

## Development and tests

The repository pins Go in `go.mod`; the Web toolchain requires Node.js 24.

```bash
make init proto       # Prepare generation tools and generated sources
make build
make run-all          # Core identity/channel/relay development services
make web-dist
make test             # Unit tests and integration tests without external services
make test-health      # Check that selected tests detect deliberate regressions
make test-e2e         # Docker Compose end-to-end tests
```

See the [testing self-check guide](./docs/runbooks/test-health-self-check.md)
and [repository development rules](./AGENTS.md). Both are currently maintained in Chinese or their original language.

## Releases and upgrades

- [v0.49.3](./docs/releases/release-v0.49.3.md) Updates React Router to 8.5.1 and the ESLint dependency cross-spawn to 7.1.2. Deploy the rebuilt Web assets.
- [v0.49.2](./docs/releases/release-v0.49.2.md) Fixes passkey sign-in and its error message, and authenticates WebSocket pool fingerprints. Apply Identity migration 153 before updating Identity, Relay and Web.
- [v0.49.1](./docs/releases/release-v0.49.1.md) Billing returns the settlement split from the committed transaction. Upgrade Billing only.
- [v0.49.0](./docs/releases/release-v0.49.0.md) Redeem-code lists and exports share server-side filters. Fixes cover concurrent renewals, payment replays and WebSocket retries.
- [v0.48.1](./docs/releases/release-v0.48.1.md) The console explains invalid announcement expiry times and preserves drafts for correction.
- [v0.48.0](./docs/releases/release-v0.48.0.md) Adds voice activity detection, standalone transcription, streaming speech synthesis, device-code account binding and probe usage records.
- [v0.47.0](./docs/releases/release-v0.47.0.md) Adds short-lived API keys restricted to a routing group and fixes reconciliation and usage observation.
- [v0.46.3](./docs/releases/release-v0.46.3.md) Fixes subscription settlement, audio stream shutdown, admin write retries and background jobs.
- [v0.46.2](./docs/releases/release-v0.46.2.md) Restores bidirectional WebSocket connections for realtime voice.
- [v0.46.1](./docs/releases/release-v0.46.1.md) Fixes the security verification prompt when creating a key restricted to a routing group.
- [v0.46.0](./docs/releases/release-v0.46.0.md) Adds speech synthesis, streaming recognition and realtime voice conversations.
- [v0.45.5](./docs/releases/release-v0.45.5.md) Fixes IAM revision handling for user group changes.
- [v0.45.4](./docs/releases/release-v0.45.4.md) Restores model and routing authorization for requests pinned to a channel.
- [v0.45.3](./docs/releases/release-v0.45.3.md) Fixes stale revisions when enabling tested channels and editing subscriptions, models and routing groups.
- [v0.45.2](./docs/releases/release-v0.45.2.md) Fixes revision validation for admin subscription assignments.
- [v0.45.1](./docs/releases/release-v0.45.1.md) Fixes stale revisions on repeat subscription edits and simplifies expiry and quota policy selection.
- [v0.45.0](./docs/releases/release-v0.45.0.md) Adds independent upstream usage records, restricted queries and anomaly alerts.
- [v0.44.1](./docs/releases/release-v0.44.1.md): PATCH fixes for relay/billing recovery
  authorization, stale-route backfill and MySQL replay in migration 151, concurrent
  model creation, and missing or duplicate cross-owner operation audits. Actor-name
  lookups now share one page budget. Upgrade admin and its six audit owners together,
  and keep the account-ops worker on the channel image. No new migration number or
  frontend change; leave an already-applied 151 marker intact.
- [v0.44.0](./docs/releases/release-v0.44.0.md): relay-gateway gains
  `RELAY_ORCHESTRATOR_FULL_ROLLOUT` (effective only with
  `RELAY_ORCHESTRATOR_ENABLED=true`, ignoring the token allowlist while authentication
  stays inside the executor) for Chat Completions / Responses POST / Messages POST;
  failed billing commits now get three bounded retries plus idempotent recovery from
  the persisted reservation state; non-stream finalizers emit the same
  `final_attempt_semantics_missing` anomaly as streamed ones. Default-off with zero
  behaviour change; no migration or public API change. Recovery also needs the billing
  service-identity fix in [v0.44.1](./docs/releases/release-v0.44.1.md).
- [v0.43.1](./docs/releases/release-v0.43.1.md): OpenTelemetry Go v1.46.0 → v1.47.0 across
  the whole module family, fixing `GHSA-q7gw-24fr-5p69` (two medium alerts), plus README
  release-info sync. No new migration or API change; redeploy the service images.
- [v0.43.0](./docs/releases/release-v0.43.0.md): **breaking** — legacy `abilities` /
  `subscription_account_abilities` and the `restrict_models` catch-all retired; registry
  mappings become the sole routing source and unregistered models return
  `ErrChannelNotFound`. Migration 151 (three dialects) backfills legacy routes before
  dropping tables/column, with idempotent MySQL DDL; subscription auto-mappings gain
  per-mapping IAM checks and write audit. Production upgrade uses a no-downtime sequence:
  backup → pre-add the `config` column → deploy same-commit images (including the
  account-ops worker) → apply 151 → verify.
- [v0.42.0](./docs/releases/release-v0.42.0.md): a read-only business operation audit page
  and `GET /api/v1/admin/operation-audits`, filterable by actor, operation prefix,
  resource, result and time range. Actor usernames are resolved best-effort from identity
  with a numeric-id fallback. Adds Admin migration 150 (three dialects, read indexes);
  existing APIs and billing contracts are unchanged. admin-api and identity-service must
  be deployed from the same commit, and `iam.audit.read` must be granted explicitly.
- [v0.41.0](./docs/releases/release-v0.41.0.md): passkey (WebAuthn) login and security-center
  management with anti-enumeration decoys, plus the `/v1/rerank` relay on the embeddings
  metering path. Adds Identity migration 149 (three dialects); passkey stays dark until
  RP ID/origin are configured. Reissued on 2026-11-12 with the CI formatting-gate fix,
  decoy parity fix, admin-smoke E2E locator fix and corrected release facts;
  the same tag/image was overwritten, so older deployments must be redeployed explicitly.
- [v0.37.0](./docs/releases/release-v0.37.0.md): self-service registration and email
  recovery, TOTP and initial step-up routes, service-tier pricing, WeChat Native
  balance recharge, and 12 review fixes. Adds Identity 143, Billing 144 and Log 145;
  enforcement and new charging features remain disabled by default. The complete
  A3 production rollout and real external acceptance are tracked separately.
- [v0.36.3](./docs/releases/release-v0.36.3.md): bounded SQL memory for maximum timing
  summaries, supplier evidence details and Jaeger 768 MiB. No new migrations;
  already deployed, with long-term production acceptance tracked separately.
- [v0.36.2](./docs/releases/release-v0.36.2.md): grouped timing writes, pagination
  fixes, Q3 benchmark recovery and native builds. Adds Log index migration 139;
  upgrade Log before Relay and preserve the production observation window.
- [v0.36.1](./docs/releases/release-v0.36.1.md): ordinary WS sessions, Lite startup
  and timing-alert fixes, with native performance and empty-volume recovery checks.
  No new migrations; the production observation window continues unchanged.
- [v0.36.0](./docs/releases/release-v0.36.0.md): request timing, trace waterfalls,
  ledger links and completeness checks. Adds Log migration 137 and Billing migration 138.
- [v0.35.2](./docs/releases/release-v0.35.2.md): atomic pricing updates,
  concurrency checks and authorization-bound drafts.

Read the target release's migration and rollback steps before upgrading.
Production Compose serves the frontend from a separate host mount; rebuilding
the Admin image does not update it. Lite includes the frontend in the Admin image.

The [changelog](./CHANGELOG.md), [release notes](./docs/README.md#releases--版本发布公告),
advanced deployment guides and internal design/runbooks are currently in Chinese.

## Security and license

Replace deployment secrets, protect upstream credentials and backups, configure
HTTPS and access controls for public deployments, and use providers according to
their terms and your authorization. The project supplies no model accounts,
subscriptions or API keys. See the full [disclaimer](./DISCLAIMER.md) (Chinese).

Licensed under the [MIT License](./LICENSE).
