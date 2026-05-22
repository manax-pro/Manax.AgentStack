# Manax.AgentStack

`Manax.AgentStack` is a self-hosted MANAX deployment layer for running Hermes Agent, Hermes WebUI, and optional GBrain on an Ubuntu 24.04 server behind nginx at `https://agent.manax.pro`.

The repository is intentionally small. The Go binary is the operational control plane; upstream Hermes Agent, Hermes WebUI, and GBrain remain upstream projects that are cloned and installed on the target host at deployment time.

## What this project installs and runs

| Component | Role | Default local bind/path |
|---|---|---|
| Hermes Agent | Agent runtime, tools, skills, memory, model/provider configuration, terminal execution, scheduled work | `/home/manax_agent/.hermes` |
| Hermes WebUI | Browser interface for chat, sessions, workspace browsing, settings, memory, tasks, skills, profiles, and uploads | `127.0.0.1:8787` |
| GBrain | Optional personal knowledge graph, hybrid retrieval layer, brain pages, skillpack, MCP/HTTP serving | `127.0.0.1:8788` |
| Go supervisor | Starts WebUI and optional GBrain as foreground child processes; owns readiness checks and child shutdown | PM2 process `manax-agent-stack` |
| Audit proxy | Local reverse proxy that keeps nginx on `127.0.0.1:8787`, moves actual WebUI to an internal port, and writes redacted JSONL interaction/operational telemetry | `127.0.0.1:8787` -> `127.0.0.1:18787`; `${runtime.logDir}/audit-events.jsonl` |
| Interaction profile store | Consent-bounded local aggregate of explicit conversation signals, recurring topics, task intents, support needs, and operator preferences | `${runtime.logDir}/interaction-profile.json` |
| nginx | Public HTTPS reverse proxy | `https://agent.manax.pro` -> `127.0.0.1:8787` |

The deploy scripts only package, upload, build, and start this Go project. Dependency installation, upstream checkout, WebUI virtualenv creation, Hermes identity seeding, Bun/GBrain installation, runtime manifest generation, and service startup validation are performed by the Go application.

## Current upstream assumptions

The stack is aligned with the current documented behavior of the upstream projects:

- Hermes Agent is installed through its official shell installer and uses `HERMES_HOME` for agent identity, memory, skills, sessions, and configuration.
- Hermes WebUI supports `HERMES_WEBUI_HOST`, `HERMES_WEBUI_PORT`, `HERMES_WEBUI_STATE_DIR`, `HERMES_WEBUI_DEFAULT_WORKSPACE`, `HERMES_WEBUI_AGENT_DIR`, `HERMES_WEBUI_PASSWORD`, `HERMES_SKIP_CHMOD`, and `/health`.
- Hermes WebUI exposes browser-facing API endpoints such as `/api/session/new`, `/api/chat/start`, `/api/chat/stream`, `/api/sessions`, `/api/list`, `/api/file`, `/api/upload`, `/api/crons`, `/api/skills`, and `/api/memory`. These are upstream WebUI application endpoints, not a stable Manax-owned API contract.
- GBrain is installed by Bun, initialized with PGLite by default, and can be served through `gbrain serve --http` when the optional HTTP/MCP endpoint is enabled.

## Production topology

```text
Internet browser
  -> https://agent.manax.pro
  -> nginx HTTPS vhost
  -> http://127.0.0.1:8787
  -> Hermes WebUI
  -> Hermes Agent runtime under HERMES_HOME
  -> optional GBrain CLI / HTTP MCP layer
```

Optional GBrain admin/MCP route:

```text
https://agent.manax.pro/admin/
  -> nginx
  -> http://127.0.0.1:8788/admin/
  -> gbrain serve --http
```

The default security stance is loopback-first. WebUI and GBrain bind to `127.0.0.1`; nginx is the only public listener. PM2 runs the Go supervisor under the unprivileged `manax_agent` service account. Root is used only during deployment for system package installation, service user creation, ownership repair, build, and PM2/systemd setup.

## Repository layout

```text
cmd/manax-agent-stack/                 CLI entry point and command parser
internal/audit/                        reverse proxy, redaction, analysis, JSONL audit, interaction profile
internal/config/                       JSON config model, validation, normalization
internal/install/                      Ubuntu, repo, Hermes, WebUI, Bun, GBrain installer
internal/shell/                        shell quoting, command runner, env merge helpers
internal/supervisor/                   foreground process supervisor and health checks
internal/templates/                    generated Hermes identity/config/runtime templates
examples/go-client/                    Go client example for WebUI health/chat endpoints
config/manax-agent-stack.example.json  public config template
config/manax-agent-stack-private.json  ignored host-specific config template
Scripts/deployment/                    public and private deploy scripts
Scripts/deployment/nginx/              public and private nginx vhost templates
production.config.js                   PM2 process definition
```

## Technical plan implemented by this snapshot

### Layer 102: live-adapter contract and tax-lot governance

1. Add deployment-specific live adapter contracts for payment providers, exchanges, wallet signers, and smart-contract bridges.
2. Represent KYC, region, sanctions, merchant-category, custody, fee, withdrawal, external-signer, fixture, sandbox-probe, and liability controls as explicit no-secret contract fields.
3. Add live-capable external handoff envelopes for payment checkout, remittance, exchange order, withdrawal, staking transaction, and smart-contract call workflows.
4. Keep raw private keys, seed phrases, provider API secrets, and provider-specific live clients outside the generic repository; the generic layer creates only a gated no-secret envelope for deployment-owned adapters.
5. Allow high-risk merchant categories such as adult, casino, gambling, and betting only when the selected deployment adapter contract explicitly allows the category and supplies the required policy identifiers.
6. Add opening-balance import and jurisdiction-labeled tax-lot export evidence for downstream accounting or tax adapters.
7. Add the `/manax/live` PWA page plus `/manax/api/live/adapter-contracts`, `/manax/api/live/external-handoff`, `/manax/api/crypto/opening-balances`, and `/manax/api/crypto/tax-lot-export`.
8. Upgrade the crypto workspace schema to version 10 and update UI coverage and the PWA shell cache marker to `manax-shell-v103`.


### Layer 1: deployment baseline

1. Provide a Go CLI that can be run from a single console command.
2. Keep deployment scripts focused on packaging and remote execution only.
3. Make the Go app responsible for installing host/runtime dependencies.
4. Use an unprivileged service account for PM2 runtime.
5. Place WebUI behind nginx at `https://agent.manax.pro`.
6. Generate MANAX-specific Hermes `SOUL.md`, `MEMORY.md`, `config.yaml`, and a research skill note.
7. Keep credentials out of git through ignored private scripts/configs.

### Layer 2: critical runtime hardening

1. Fix `init-config` so it can create a missing config file.
2. Split privileged installation from non-privileged PM2 runtime.
3. Make PM2 run `serve --config`, not `run --system`.
4. Require `MANAX_WEBUI_PASSWORD` for public deployment.
5. Repair ownership of WebUI `.env` after root writes it.
6. Add TCP bind probes and WebUI `/health` readiness checks.
7. Validate ports, paths, service-user names, and password env names.
8. Make environment merging deterministic.

### Layer 3: production deployment hardening

1. Generate private JSON config on the server via `manax-agent-stack init-config`, not shell-authored JSON.
2. Add config override flags for domain, service user, site root, Hermes home, workspace, WebUI port, and GBrain port.
3. Reject common placeholder passwords at installer, supervisor, and doctor boundaries.
4. Add `sudo` to default apt packages.
5. Start Hermes WebUI from its own checkout directory.
6. Refuse clone into non-empty non-git directories.
7. Use release directories and preserve previous source trees during deployment.
8. Wait for `/health` after PM2 reload before declaring deployment success.

### Layer 4: current hardening and documentation layer

1. Repair stale default-derived paths when a partial JSON config overrides `security.domain` or `security.serviceUser`.
2. Validate `security.domain` as a bare hostname rather than accepting URL-like or path-containing values.
3. Make `shell.NewRunner(nil, nil, dryRun)` safe for tests and library-style callers by using `io.Discard` for nil writers.
4. Make supervisor child logs private by default (`0600`) because agent/tool logs may contain sensitive command output.
5. Run `go test -p 1 -timeout 180s ./...` during server-side publishing unless `MANAX_SKIP_GO_TESTS=1` is explicitly set.
6. Harden shell/PowerShell deployment validation for unsafe placeholder secrets and malformed identifiers.
7. Fix nginx `.well-known` matching to avoid a broad regex that can match unintended paths.
8. Add a standard-library Go client example showing health, login, session creation, chat start, and SSE stream reading.
9. Expand this README with WebUI-user workflows, CLI flags, deployment parameters, API endpoint notes, and Go caller examples.

### Layer 5: current production and secret-hardening layer

1. Preserve `HERMES_HOME` and `HERMES_CONFIG_PATH` inside `sudo -H -u <service-user>` commands instead of relying on sudo to keep root-shell environment variables.
2. Support the standard `<SECRET>_FILE` pattern for WebUI secrets, so PM2 can persist a password file path instead of the raw WebUI password.
3. Store the deployment WebUI password in `${SITE_ROOT}/secrets/webui-password` with `0700` parent directory and `0600` file permissions.
4. Keep direct PM2 password persistence disabled by default; set `MANAX_AGENT_ALLOW_PM2_PASSWORD_ENV=1` only for temporary debugging.
5. Reject short WebUI passwords and common unsafe placeholders consistently in Go, Bash, PowerShell, and BAT paths.
6. Quote every generated WebUI `.env` value, not only the password, so nonstandard paths remain parseable.
7. Switch PM2 `args` from a shell-like string to an argument array to avoid path splitting and quoting errors.
8. Add rollback-aware source-tree publishing to the Bash and PowerShell deployment paths.
9. Exclude `secrets/` from source transfer archives and git.
10. Run installer shell fragments with fail-fast and pipefail semantics so failed download/install pipelines do not get masked by a trailing shell command.
11. Add regression tests for file-backed secrets, sudo environment preservation, dotenv quoting, and password validation.

### Layer 6: secret transport, permission, and shutdown hardening

1. Move Bash, PowerShell, and BAT deployment password transfer away from remote command-line environment variables. The local deploy script now writes the WebUI password to a temporary local file, uploads it with `scp`, and passes only `MANAX_WEBUI_PASSWORD_SOURCE_FILE` to the remote publish script.
2. Delete the uploaded password source file on the remote host on both success and failure paths.
3. Keep the final server-side password at `${SITE_ROOT}/secrets/webui-password` with a `0700` parent directory and `0600` file mode.
4. Reject file-backed secrets whose source file grants group or other permissions before the Go supervisor or installer accepts the password.
5. Reject multi-line WebUI secrets in deploy scripts, because shell, dotenv, and HTTP authentication paths all become harder to reason about when a password spans records.
6. Avoid sending `SIGKILL` to a child process group after a managed child has already exited normally during supervisor shutdown.
7. Add baseline nginx hardening headers that do not impose a brittle Content-Security-Policy on the upstream WebUI.
8. Preserve the documented WebUI API boundary: `/health` is the launcher readiness contract; `/api/...` remains an upstream WebUI contract.

### Layer 7: atomic publish, Windows deployment consolidation, and API-example regression tests

1. Stage the compiled Go binary and PM2 config before activation so a failed build, config generation, or install no longer overwrites the currently deployed binary.
2. Keep the previous deployed binary and PM2 config as local rollback artifacts and restore them automatically when publish fails after activation.
3. Make the Windows BAT deployment path a thin wrapper around the PowerShell deployment path, so Windows deployments share the same source rollback, secret transport, tarball cleanup, and validation code instead of maintaining a second fragile remote shell script.
4. Delete the uploaded remote tarball together with the temporary password source file on both successful and failed publish paths.
5. Reject multiline WebUI secrets in the Go validation layer, not only in deployment scripts.
6. Reject non-regular secret files before reading file-backed secrets.
7. Add regression tests for the standard-library Go WebUI client example, including SSE final-event flushing and `stream_id` query preservation.
8. Avoid recursive ownership repair of the workspace during PM2 startup; the workspace root is owned by the service account, but large user corpora are not recursively touched on every deploy.

### Layer 8: atomic file writes, machine-readable diagnostics, and deploy supply-chain guardrails

1. Add atomic replacement for generated JSON, dotenv, and manifest files so interrupted writes do not leave truncated runtime configuration.
2. Keep first-install seed files such as `SOUL.md`, `MEMORY.md`, and MANAX skill notes in create-if-missing mode so operator edits remain authoritative.
3. Add `doctor --json`, which emits deterministic machine-readable checks for secrets, runtime paths, upstream checkouts, and base commands.
4. Add optional `MANAX_GO_SHA256` verification for the downloaded Go toolchain tarball when the server needs to bootstrap Go.
5. Replace broad recursive deployment ownership sweeps with targeted ownership repair for directories and generated artifacts. This avoids expensive `chown -R` passes over large workspaces or corpora.
6. Write the final WebUI password file through a same-directory temporary file and atomic rename.
7. Add `internal/fileops` regression tests for atomic replacement and create-if-missing semantics.
8. Add tests for JSON doctor output wiring and non-recursive runtime ownership repair.

### Layer 9: audited WebUI transport and consent-bounded interaction telemetry

1. Add a Go-owned audit reverse proxy in front of Hermes WebUI. The public local bind remains `webUI.host:webUI.port`, while the actual upstream WebUI process binds to `audit.upstreamHost:audit.upstreamPort`.
2. Log supervisor lifecycle events, WebUI HTTP requests, WebUI HTTP responses, proxy errors, child process start/exit events, and agent-service runtime errors as append-only JSONL records.
3. Mirror audit events to stdout when `audit.logToConsole=true`, so PM2 logs and local console output contain the same event trail.
4. Capture redacted request bodies only for routes likely to contain user commands or agent-facing text: `/api/chat`, `/api/session`, `/api/tasks`, `/api/crons`, `/api/skills`, and `/api/memory`.
5. Preserve streaming and WebSocket behavior by not buffering response bodies by default and by forwarding `Flush`/`Hijack` support through the response wrapper.
6. Add conservative redaction for bearer tokens, JSON/dotenv/query-style secrets, OpenAI-style keys, JWT-like tokens, cookies, authorization values, and email addresses.
7. Add coarse linguistic support-signal analysis for captured user text. The analysis can identify signals such as urgency, frustration, confusion, fatigue/overload language, and positive feedback. It does not label user "weaknesses", infer personality traits, or produce psychological diagnoses.
8. Add regression tests proving that the proxy forwards the full upstream request body, logs redacted text, emits analysis signals, writes private audit logs, and does not persist obvious secrets.

### Layer 10: interaction profile, safer redaction, and richer conversation diagnostics

1. Add `interactionMemory`, a private local profile store that aggregates only redacted, explicit, heuristic interaction signals from audited WebUI requests.
2. Persist recurring estimated tone, support signals, topic signals, task intents, and operator preference signals to `${runtime.logDir}/interaction-profile.json` with `0600` permissions.
3. Keep a bounded recent-observation tail for explainability and debugging; the default retains 200 redacted observations and truncates each text preview to 512 runes.
4. Add explicit topic detection for politics, economics, AI, blockchain, electricity/energy, agricultural biotech, software engineering, and documentation.
5. Add task-intent detection for code generation, deployment, research, documentation, artifact packaging, and quality audits.
6. Add explicit preference-signal detection for complete code, low hallucination tolerance, detailed README requirements, risk assessment, and direct production-grade technical style.
7. Strengthen redaction so quoted JSON secret values containing spaces are redacted as complete values instead of only the first token.
8. Add `profile_update` audit events so console logs and JSONL logs show when the local profile changed.
9. Keep the safety boundary explicit: the system records support needs and stated preferences, not exploitable "weakness" labels or psychological diagnoses.
10. Add regression tests for redaction, topic/intent/preference extraction, profile aggregation, private profile file permissions, and stale derived profile paths.

### Layer 11: authenticated gateway, Web UI observability console, and installable PWA shell

1. Add a Manax-owned authentication gateway in the Go audit proxy before traffic reaches upstream Hermes WebUI.
2. Keep `/health`, `/manifest.webmanifest`, `/sw.js`, `/manax/app.js`, `/manax/icon.svg`, `/manax/offline`, and `/manax/sign-in` public; require authentication for all other browser and API traffic.
3. Accept browser sign-in with username `manax` and one configured Manax API token as the password. Tokens are supplied through private runtime material, not committed source code.
4. Require programmatic callers to send the configured API-key header, default `X-Api-Key`, for `/api/...` calls. The proxy strips the accepted key before forwarding traffic to upstream Hermes WebUI.
5. Support `auth.apiKeyHashes`, `MANAX_API_KEYS`, and `MANAX_API_KEYS_FILE`. Raw keys belong in private env/files only; committed JSON should use SHA-256 digests or empty placeholders.
6. Add Manax-owned Web UI pages: `/manax/logs` for audit JSONL review and `/manax/profile` for the redacted interaction profile.
7. Add Manax-owned JSON APIs: `/manax/api/logs` and `/manax/api/profile`, protected by either signed browser session cookie or `X-Api-Key`.
8. Add PWA support through `/manifest.webmanifest`, `/sw.js`, `/manax/app.js`, and `/manax/offline`. The service worker caches the shell, provides an offline fallback, cleans old caches, claims clients, and supports update activation with a visible Update button.
9. Keep session continuity during service-worker updates by using an HTTP-only signed cookie and reloading clients after activation instead of clearing storage. Browsers do not allow a service worker to literally close installed app windows; the safe portable behavior is client reload/update.
10. Extend Bash, PowerShell, BAT, PM2, and remote publish paths to transport API keys via private temporary files and final `${SITE_ROOT}/secrets/api-keys` storage.
11. Add regression tests for API-key auth, signed sessions, header stripping, log API authorization, manifest content type, unauthenticated API rejection, PWA injection, and Go client `X-Api-Key` usage.

## Authentication gateway

The public HTTPS endpoint is protected by the Manax Go proxy before requests reach Hermes WebUI. The upstream WebUI password still exists because Hermes WebUI expects it internally, but external users and programmatic callers should use the Manax gateway authentication model.

Default browser login:

| Field | Value |
|---|---|
| Sign-in URL | `/manax/sign-in` |
| Username | `manax` |
| Password | one configured Manax token |
| Session storage | HTTP-only, Secure, SameSite=Lax signed cookie |
| Logout URL | `/manax/sign-out` |

Default API authentication:

```http
X-Api-Key: <one-configured-manax-token>
```

The accepted key is validated by the Go proxy and removed from the forwarded upstream request when `auth.stripApiKeyHeader=true`. This avoids leaking the Manax gateway secret to upstream application code. `/health` remains public so nginx, PM2, deployment scripts, and monitoring checks can verify readiness without holding a user token.

Authentication configuration fields:

| JSON field | Type | Default | Description |
|---|---:|---:|---|
| `auth.enabled` | bool | `true` | Enables the Manax gateway. Disable only for isolated local debugging. |
| `auth.username` | string | `manax` | Fixed browser sign-in username. |
| `auth.headerName` | string | `X-Api-Key` | Header required for programmatic API access. |
| `auth.apiKeyHashes` | string[] | `[]` | Lowercase SHA-256 hex digests or `sha256:` entries for accepted tokens. Prefer this for committed config. |
| `auth.apiKeysEnv` | string | `MANAX_API_KEYS` | Env var containing raw keys or `sha256:` digests separated by newlines, commas, or semicolons. |
| `auth.apiKeysFileEnv` | string | `MANAX_API_KEYS_FILE` | Env var pointing to a private `0600` file containing raw keys or `sha256:` digests. Production PM2 uses this path. |
| `auth.cookieName` | string | `manax_session` | Signed session cookie name. |
| `auth.sessionTtlHours` | int | `336` | Browser session lifetime. |
| `auth.loginPath` | string | `/manax/sign-in` | Public sign-in route. |
| `auth.logsPath` | string | `/manax/logs` | Authenticated logs viewer route. |
| `auth.maxLogEvents` | int | `500` | Maximum JSONL audit events returned from `/manax/api/logs`. |
| `auth.stripApiKeyHeader` | bool | `true` | Removes accepted API-key header before forwarding upstream. |

Production deploy scripts expect:

```bash
export MANAX_WEBUI_PASSWORD='strong-private-webui-password'
export MANAX_API_KEYS='one-or-more-private-manax-tokens-separated-by-newlines-commas-or-semicolons'
Scripts/deployment/redeploy.sh
```

Server-side PM2 stores only paths:

```bash
MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password
MANAX_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys
```

Do not commit raw tokens. If a static config entry is needed, store only SHA-256 digests:

```bash
printf '%s' 'token-value' | sha256sum
```

Then put the digest in `auth.apiKeyHashes`.

## Manax Web UI additions

The project does not fork Hermes WebUI. Instead, the Go proxy adds a Manax-owned control-plane shell around it.

| Route | Purpose | Auth required |
|---|---|---:|
| `/manax/sign-in` | Login form. Shows username `manax` and accepts a configured token as password. | no |
| `/manax/sign-out` | Clears the Manax browser session. | yes |
| `/manax/logs` | Human-readable audit log viewer. | yes |
| `/manax/profile` | Human-readable interaction-profile viewer. | yes |
| `/manax/api/logs?limit=300` | JSON tail of redacted audit events. | yes |
| `/manax/api/profile` | Current redacted interaction profile JSON. | yes |
| `/manifest.webmanifest` | PWA manifest. | no |
| `/sw.js` | PWA service worker. | no |
| `/manax/app.js` | Browser helper that registers the service worker and shows update prompts. | no |
| `/manax/offline` | Cached offline fallback page. | no |

Use cases for the logs page:

- verify that a browser or API client is authenticated;
- inspect redacted user commands sent to chat/session/task/skill routes;
- correlate `http_request` and `http_response` through `request_id`;
- see `profile_update` events when support/topic/intent counters change;
- investigate upstream errors through `proxy_error` and `http_response.status >= 400`;
- monitor child process lifecycle through supervisor events mirrored to PM2 logs.

The log viewer intentionally displays structured JSON rather than decorative cards. That is more useful for operator diagnostics because every event field remains inspectable and copyable.

## Progressive Web App behavior

The Manax proxy injects PWA metadata into upstream HTML pages and serves the app shell assets itself. On HTTPS-capable browsers, the Web UI can be installed as an app on iOS, Android, ChromeOS, Windows, macOS, and Linux desktops where the browser supports installation.

Service-worker responsibilities:

- cache `/manax`, `/manax/sign-in`, `/manax/logs`, `/manax/profile`, `/manax/offline`, `/manifest.webmanifest`, `/manax/app.js`, and `/manax/icon.svg`;
- provide `/manax/offline` as a navigation fallback when the server is unreachable;
- bypass cache for `/api/...` and `/manax/api/...`, because agent state and audit logs must be live;
- update cached shell assets opportunistically for static GET requests;
- delete old shell caches during activation;
- notify open clients when a new worker activates;
- show a browser-side Update prompt when a waiting worker is available;
- activate the new worker and reload clients after the user clicks Update.

A service worker cannot forcibly close a PWA window on iOS, Android, Windows, macOS, or ChromeOS. The implemented safe behavior is to activate the new worker and reload the client. The signed session cookie remains valid, so the user is not logged out solely because the shell updated.

## Audit proxy and interaction telemetry

Layer 9 introduces a local audit proxy. This is the only MANAX-owned way to observe WebUI requests without forking Hermes WebUI. nginx still points to `webUI.host:webUI.port`; the Go supervisor binds that address and forwards traffic to the actual WebUI process on `audit.upstreamHost:audit.upstreamPort`.

Default local routing:

| Path | Default value | Meaning |
|---|---:|---|
| `webUI.host` | `127.0.0.1` | Public local interface reached by nginx |
| `webUI.port` | `8787` | Public local port reached by nginx and users through HTTPS |
| `audit.upstreamHost` | `127.0.0.1` | Internal interface used by the real Hermes WebUI child process |
| `audit.upstreamPort` | `18787` | Internal WebUI port used behind the audit proxy |
| `audit.logFile` | `${runtime.logDir}/audit-events.jsonl` | Private append-only JSONL audit log |

Audit configuration fields:

| JSON field | Type | Default | Description |
|---|---:|---:|---|
| `audit.enabled` | bool | `true` | Enables the local reverse proxy and structured audit logging. Set to `false` only when you intentionally want nginx to talk directly to Hermes WebUI. |
| `audit.upstreamHost` | string | `127.0.0.1` | Host where the real Hermes WebUI process binds when audit is enabled. |
| `audit.upstreamPort` | int | `18787` | Port where the real Hermes WebUI process binds when audit is enabled. Must not collide with `webUI.port` or `gbrain.port`. |
| `audit.logFile` | string | `${runtime.logDir}/audit-events.jsonl` | JSONL file receiving structured events. Created with `0600` permissions. |
| `audit.logToConsole` | bool | `true` | Mirrors audit events to stdout for PM2 logs. |
| `audit.captureRequestBodies` | bool | `true` | Captures redacted request snippets for selected API routes that contain user commands or agent instructions. |
| `audit.captureResponseBodies` | bool | `false` | Reserved for future non-streaming response capture. It is false by default because buffering SSE/chat streams can break real-time behavior. |
| `audit.redactSecrets` | bool | `true` | Applies conservative credential and email redaction before persistence. |
| `audit.analysisEnabled` | bool | `true` | Enables coarse support-signal extraction from captured user text. |
| `audit.maxBodyBytes` | int | `65536` | Maximum request body size eligible for capture. Larger or unknown-size bodies are proxied but not captured. |
| `audit.maxLogFileBytes` | int64 | `52428800` | Maximum active JSONL audit file size before rotation. Set `0` only when external log rotation is guaranteed. |
| `audit.maxLogBackups` | int | `5` | Number of rotated audit files retained as `audit-events.jsonl.1`, `.2`, and so on. Set `0` to discard the previous active file on rotation. |

Interaction memory configuration fields:

| JSON field | Type | Default | Description |
|---|---:|---:|---|
| `interactionMemory.enabled` | bool | `true` | Enables the local redacted interaction profile. Disable it when audit logs are sufficient and no aggregate personalization diagnostics are wanted. |
| `interactionMemory.profileFile` | string | `${runtime.logDir}/interaction-profile.json` | Private JSON profile file written with `0600` permissions. |
| `interactionMemory.captureTextPreview` | bool | `true` | Stores a short redacted text preview in recent observations. Set to `false` when only aggregate counters should be retained. |
| `interactionMemory.maxObservations` | int | `200` | Maximum number of recent observations retained in the profile file. Valid range: `10..10000`. |
| `interactionMemory.minConfidence` | float | `0.15` | Minimum heuristic confidence required before an observation updates aggregate counters. Valid range: `0..1`. |
| `interactionMemory.logProfileUpdates` | bool | `true` | Emits compact `profile_update` audit events to JSONL and console after successful profile updates. |

Audit event examples:

```json
{"timestamp":"2026-05-19T10:20:30Z","type":"http_request","request_id":"req-42","method":"POST","path":"/api/chat/start","bytes_in":812,"body":"{\"message\":\"urgent bug with password=[REDACTED]\"}","analysis":{"estimated_tone":"urgent_frustrated","confidence":0.44,"sentiment_score":-2,"support_signals":["frustration_or_failure_friction","urgency_or_time_pressure"],"caveat":"Heuristic language-signal estimate only; not a psychological diagnosis and not a basis for exploitation."}}
{"timestamp":"2026-05-19T10:20:31Z","type":"http_response","request_id":"req-42","method":"POST","path":"/api/chat/start","status":200,"duration_ms":916,"bytes_out":1024}
{"timestamp":"2026-05-19T10:20:31Z","type":"profile_update","request_id":"req-42","path":"/api/chat/start","profile_update":{"total_observations":18,"estimated_tone":"urgent_frustrated","support_signals":["frustration_or_failure_friction","urgency_or_time_pressure"],"topic_signals":["software_engineering"],"interaction_intents":["deployment"]}}
```

Interaction profile example:

```json
{
  "version": 1,
  "total_observations": 18,
  "tone_counts": {"urgent_frustrated": 4, "neutral": 9, "positive": 2},
  "support_signal_counts": {"confusion_or_need_for_explanation": 3},
  "topic_counts": {"software_engineering": 12, "artificial_intelligence": 5},
  "interaction_intent_counts": {"deployment": 7, "quality_audit": 9},
  "operator_preference_counts": {"prefers_complete_code": 10, "prefers_low_hallucination": 8},
  "caveat": "Local heuristic interaction profile for consent-bounded assistance only; not a psychological diagnosis, not a weakness dossier, and not a basis for manipulation."
}
```

The audit analysis is intentionally bounded. It may help the agent respond with clearer debugging, more structured explanations, or less verbose answers when the user appears overloaded. It must not be used to exploit the user, pressure the user, infer protected or sensitive traits from weak evidence, or construct manipulative psychological profiles.

Operational commands:

```bash
# Follow structured audit events in production.
sudo -H -u manax_agent tail -f /home/manax_agent/htdocs/agent.manax.pro/runtime/logs/audit-events.jsonl

# Extract failed HTTP events.
jq 'select(.type == "http_response" and .status >= 400)' /home/manax_agent/htdocs/agent.manax.pro/runtime/logs/audit-events.jsonl

# Inspect urgency/frustration support signals.
jq 'select(.analysis.support_signals != null) | {time:.timestamp,path:.path,tone:.analysis.estimated_tone,signals:.analysis.support_signals}' /home/manax_agent/htdocs/agent.manax.pro/runtime/logs/audit-events.jsonl

# Inspect aggregate interaction profile counters.
jq '{tones:.tone_counts, topics:.topic_counts, intents:.interaction_intent_counts, preferences:.operator_preference_counts}' /home/manax_agent/htdocs/agent.manax.pro/runtime/logs/interaction-profile.json

# Disable text previews while keeping aggregate profile counters.
python3 - <<'PY'
import json
p = '/home/manax_agent/htdocs/agent.manax.pro/src/Manax.AgentStack/config/manax-agent-stack-private.json'
with open(p, 'r', encoding='utf-8') as f:
    cfg = json.load(f)
cfg['interactionMemory']['captureTextPreview'] = False
with open(p, 'w', encoding='utf-8') as f:
    json.dump(cfg, f, indent=2)
    f.write('\n')
PY
```

## Conversation, habits, and emotional-state diagnostics

The stack now has two independent local records:

1. `audit-events.jsonl`: append-only event stream containing request metadata, redacted selected request bodies, response status, errors, supervisor lifecycle, and profile-update summaries.
2. `interaction-profile.json`: compact aggregate profile containing counters and a bounded recent tail.

The profile can help the operator or downstream tooling adapt assistance style in narrow, observable ways:

- recurring topics: politics, economics, AI, blockchain, energy, agricultural biotech, software engineering, documentation;
- recurring task forms: code generation, deployment, research, documentation, artifact packaging, quality audits;
- support signals: urgency, frustration/failure friction, confusion/explanation need, fatigue/overload language;
- explicit preferences: complete code, risk assessment, low hallucination tolerance, detailed README, production-grade technical style.

The profile deliberately does not infer hidden motives, protected attributes, mental-health status, manipulative vulnerabilities, or durable personality diagnoses. It stores support needs and explicit working preferences. Any stronger psychological interpretation would be unsupported by the collected evidence and unsafe for a personal-agent system.

## Security and privacy model

This stack is designed as a private, consent-gated personal intelligence system. It is not designed for covert profiling.

Generated Hermes identity files instruct the agent to:

- store durable personal memory only with explicit consent or within an authorized workspace scope;
- record provenance when possible;
- remove or stale-mark facts when the user asks to forget something;
- avoid sensitive inferences from weak behavioral signals;
- separate facts, inferences, predictions, and opinions;
- use GBrain for authorized long-term memory and entity/timeline retrieval.

The stack can become useful as a personal dossier/brain only when the operator intentionally grants access to notes, meetings, emails, documents, feeds, or conversations. That boundary matters: an accurate memory graph requires provenance, update policy, deletion policy, and a distinction between observed facts and speculative psychological inference.

## Prerequisites

Local deployment machine:

- Windows 10/11 with PowerShell, OpenSSH, and `tar`; Linux; or macOS. WSL2 is optional and no longer required by the BAT wrapper.
- SSH access to the Ubuntu server.
- A private SSH key accepted by the server.
- `tar`, `ssh`, and `scp` available locally. Windows deployments use the same PowerShell path whether launched directly from `.ps1` or through the `.bat` wrapper.

Target server:

- Ubuntu 24.04 or a close Debian/Ubuntu derivative.
- Root or sudo-capable deployment user.
- nginx/CloudPanel vhost support if exposing `https://agent.manax.pro`.
- Outbound internet access for Go, apt packages, upstream GitHub repos, Hermes installer, Bun installer, Python packages, and npm/PM2.

WSL2 smoke-test hosts that run `install` without `--system` must preinstall the userland tools that `install --system` would otherwise install for them:

```bash
sudo apt update
sudo apt install -y ca-certificates curl coreutils git jq bash build-essential pkg-config unzip tar python3 python3-venv python3-pip nodejs npm golang-go ffmpeg ripgrep
```

`unzip` is required by the Bun installer used for optional GBrain. If GBrain is not part of the local smoke test, set both `gbrain.enabled=false` and `gbrain.httpEnabled=false` in the generated JSON config before running `install` and `serve`.

## One-line local run on Ubuntu

From the repository root:

```bash
sudo MANAX_WEBUI_PASSWORD='use-a-real-strong-password' \
  MANAX_API_KEYS='use-one-or-more-manax-api-tokens' \
  go run ./cmd/manax-agent-stack run \
  --system \
  --config config/manax-agent-stack-private.json
```

This command installs dependencies and then starts WebUI/GBrain in the foreground. Production PM2 deployment does not use `run`; it uses `install --system` once and `serve --config ...` under PM2.

Health check:

```bash
curl http://127.0.0.1:8787/health
```

## CLI reference

### `init-config`

Creates a JSON config file.

```bash
manax-agent-stack init-config \
  --config config/manax-agent-stack-private.json \
  --domain agent.manax.pro \
  --service-user manax_agent \
  --site-root /home/manax_agent/htdocs/agent.manax.pro \
  --hermes-home /home/manax_agent/.hermes \
  --workspace-dir /home/manax_agent/workspace \
  --webui-port 8787 \
  --gbrain-port 8788
```

Flags:

| Flag | Meaning | Default |
|---|---|---|
| `--config` | JSON config path | `config/manax-agent-stack.example.json` |
| `--overwrite` | Replace existing config | `false` |
| `--domain` | External HTTPS hostname | `agent.manax.pro` |
| `--service-user` | Linux account that owns runtime state | `manax_agent` |
| `--site-root` | Source/app/runtime root under the web host | `/home/<service-user>/htdocs/<domain>` |
| `--hermes-home` | Hermes state directory | `/home/<service-user>/.hermes` |
| `--workspace-dir` | Default WebUI workspace | `/home/<service-user>/workspace` |
| `--webui-port` | Local WebUI port | `8787` |
| `--gbrain-port` | Local GBrain HTTP/MCP port | `8788` |

### `install`

Installs system/runtime dependencies and prepares upstream components.

```bash
sudo MANAX_WEBUI_PASSWORD='use-a-real-strong-password' \
  MANAX_API_KEYS='use-one-or-more-manax-api-tokens' \
  manax-agent-stack install \
  --system \
  --config config/manax-agent-stack-private.json
```

For unattended production, the launcher also accepts a file-backed secret:

```bash
sudo install -d -m 700 -o manax_agent -g manax_agent /home/manax_agent/htdocs/agent.manax.pro/secrets
printf '%s\n' 'use-a-real-strong-password' | sudo tee /home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password >/dev/null
sudo chmod 600 /home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password
sudo MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password \
  MANAX_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys \
  manax-agent-stack install \
  --system \
  --config config/manax-agent-stack-private.json
```

Effects:

- installs apt packages when `--system` is present;
- creates the service user;
- creates site/runtime/workspace/Hermes directories;
- clones or fast-forwards Hermes Agent, Hermes WebUI, and GBrain;
- invokes the Hermes Agent installer when `hermes` is missing;
- writes initial `SOUL.md`, `MEMORY.md`, Hermes `config.yaml`, and MANAX research skill if missing;
- writes WebUI `.env` with private permissions;
- creates WebUI Python virtualenv and installs requirements;
- installs Bun and GBrain when enabled;
- initializes GBrain with PGLite and installs the GBrain skillpack;
- writes a runtime manifest.

### `serve`

Starts long-running child processes without reinstalling dependencies.

```bash
MANAX_WEBUI_PASSWORD='use-a-real-strong-password' \
  MANAX_API_KEYS='use-one-or-more-manax-api-tokens' \
  manax-agent-stack serve \
  --config config/manax-agent-stack-private.json
```

File-backed production form:

```bash
MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password \
  MANAX_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys \
  manax-agent-stack serve \
  --config config/manax-agent-stack-private.json
```

This is the PM2 production command. The shipped PM2 ecosystem config uses `MANAX_WEBUI_PASSWORD_FILE` by default so `pm2 save` does not need to persist the raw password.

### `run`

Runs `install` followed by `serve`.

```bash
sudo MANAX_WEBUI_PASSWORD='use-a-real-strong-password' \
  MANAX_API_KEYS='use-one-or-more-manax-api-tokens' \
  manax-agent-stack run \
  --system \
  --config config/manax-agent-stack-private.json
```

Use it for manual all-in-one testing, not for PM2 production.

### `doctor`

Checks required files, commands, generated configuration, and WebUI secret availability. Text output is intended for humans. JSON output is intended for deployment automation, monitoring hooks, and CI smoke checks.

```bash
MANAX_WEBUI_PASSWORD='use-a-real-strong-password' \
  MANAX_API_KEYS='use-one-or-more-manax-api-tokens' \
  manax-agent-stack doctor \
  --config config/manax-agent-stack-private.json
```

Machine-readable form:

```bash
MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password \
  MANAX_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys \
  manax-agent-stack doctor \
  --json \
  --config config/manax-agent-stack-private.json
```

Example JSON shape:

```json
{
  "ok": false,
  "checks": [
    {"name": "WebUI secret", "status": "pass", "detail": "MANAX_WEBUI_PASSWORD"},
    {"name": "Manax API keys", "status": "pass", "detail": "X-Api-Key"},
    {"name": "Hermes WebUI server.py", "status": "fail", "detail": "/home/manax_agent/htdocs/agent.manax.pro/runtime/repos/hermes-webui/server.py"}
  ]
}
```

## JSON configuration reference

Main config file:

```text
config/manax-agent-stack-private.json
```

Top-level fields:

| Field | Type | Meaning |
|---|---|---|
| `security` | object | External domain, service account, memory consent defaults |
| `runtime` | object | Site, runtime, Hermes, workspace, and log paths |
| `webUI` | object | Local WebUI bind host/port and password env var name |
| `audit` | object | Reverse proxy, redacted JSONL logging, request analysis, and WebUI upstream bind settings |
| `interactionMemory` | object | Redacted aggregate support/topic/intent profile store |
| `auth` | object | Manax-owned sign-in, API-key header, signed cookie, and log viewer authentication |
| `pwa` | object | Manifest, service worker, theme, and installable shell metadata |
| `gbrain` | object | GBrain enablement, HTTP serving, and command strings |
| `repositories` | object | Upstream Git URLs |
| `aptPackages` | string array | Packages installed during `install --system` |

Security config:

```json
{
  "domain": "agent.manax.pro",
  "serviceUser": "manax_agent",
  "consentRequired": true
}
```

Runtime config:

```json
{
  "siteRoot": "/home/manax_agent/htdocs/agent.manax.pro",
  "runtimeRoot": "/home/manax_agent/htdocs/agent.manax.pro/runtime",
  "hermesHome": "/home/manax_agent/.hermes",
  "workspaceDir": "/home/manax_agent/workspace",
  "logDir": "/home/manax_agent/htdocs/agent.manax.pro/runtime/logs"
}
```

WebUI config:

```json
{
  "host": "127.0.0.1",
  "port": 8787,
  "passwordEnv": "MANAX_WEBUI_PASSWORD"
}
```

GBrain config:

```json
{
  "enabled": true,
  "httpEnabled": true,
  "host": "127.0.0.1",
  "port": 8788,
  "installCommand": "export PATH=\"$HOME/.bun/bin:$PATH\"; bun install -g github:garrytan/gbrain",
  "initCommand": "export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain init --pglite || true",
  "skillpackCommand": "export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain skillpack install || true",
  "serveCommand": "export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain serve --http --host 127.0.0.1 --port 8788"
}
```

## Deployment from Windows BAT

Public template:

```bat
Scripts\deployment\redeploy.bat
```

Private workflow:

1. Copy/edit `Scripts\deployment\redeploy-private.bat`.
2. Set `MANAX_WEBUI_PASSWORD` to a real internal WebUI password.
3. Set `MANAX_API_KEYS` to one or more accepted Manax gateway tokens.
4. Ensure `%USERPROFILE%\.ssh\id_rsa` exists or set `MANAX_SSH_KEY`.
4. Run:

```bat
Scripts\deployment\redeploy-private.bat
```

BAT now delegates to `redeploy.ps1`. Keep it as a convenience entry point for Windows operators who prefer double-clickable or `cmd.exe` workflows; the actual packaging, SSH upload, rollback, and secret transport logic lives in PowerShell.

## Deployment from PowerShell

Public template:

```powershell
$env:MANAX_WEBUI_PASSWORD = '<strong-password>'
$env:MANAX_API_KEYS = '<one-or-more-manax-api-keys>'
Scripts\deployment\redeploy.ps1 `
  -ServerHost '<server-host-or-domain>' `
  -ServerUser '<ssh-user>' `
  -AgentDomain 'agent.manax.pro' `
  -ServiceUser 'manax_agent' `
  -SshKey "$HOME/.ssh/id_rsa"
```

Private workflow:

```powershell
Scripts\deployment\redeploy-private.ps1
```

## Deployment from Linux or macOS

Public template:

```bash
MANAX_SERVER_HOST='<server-host-or-domain>' \
MANAX_SERVER_USER='<ssh-user>' \
MANAX_AGENT_DOMAIN='agent.manax.pro' \
MANAX_AGENT_SERVICE_USER='manax_agent' \
MANAX_SSH_KEY="$HOME/.ssh/id_rsa" \
MANAX_WEBUI_PASSWORD='<strong-password>' \
MANAX_API_KEYS='<one-or-more-manax-api-keys>' \
Scripts/deployment/redeploy.sh
```

Private workflow:

```bash
Scripts/deployment/redeploy-private.sh
```

## Deployment environment variables

| Variable | Used by | Meaning |
|---|---|---|
| `MANAX_SERVER_HOST` | local deploy scripts | SSH target host |
| `MANAX_SERVER_USER` | local deploy scripts | SSH login user, usually `root` for first deploy |
| `MANAX_SSH_KEY` | local deploy scripts | SSH private key path |
| `MANAX_SSH_OPTS` | local deploy scripts | Extra SSH/SCP options |
| `MANAX_AGENT_DOMAIN` | local and remote scripts | Public HTTPS hostname |
| `MANAX_AGENT_SERVICE_USER` | local and remote scripts | Runtime Linux service user |
| `MANAX_AGENT_SITE_ROOT` | local and remote scripts | Site root directory |
| `MANAX_AGENT_SRC_ROOT` | remote publish script | Source checkout location |
| `MANAX_AGENT_APP_ROOT` | remote publish script | Compiled app/PM2 config location |
| `MANAX_AGENT_CONFIG` | remote publish script, PM2 | Private JSON config path |
| `MANAX_AGENT_PM2_NAME` | remote publish script | PM2 app name |
| `MANAX_GO_VERSION` | remote publish script | Go version to install when Go is absent |
| `MANAX_GO_SHA256` | remote publish script | Optional SHA-256 checksum for the downloaded Go tarball; when set, the publish script verifies the archive before extracting it |
| `MANAX_WEBUI_PORT` | remote publish script | Local WebUI port |
| `MANAX_GBRAIN_PORT` | remote publish script | Local GBrain port |
| `MANAX_AUDIT_UPSTREAM_PORT` | remote publish script | Internal Hermes WebUI port used behind the Go audit proxy |
| `MANAX_HEALTH_TIMEOUT_SECONDS` | remote publish script | Post-PM2 readiness timeout |
| `MANAX_SKIP_GO_TESTS` | remote publish script | Set to `1` to skip `go test -p 1 -timeout 180s ./...` before build |
| `MANAX_WEBUI_PASSWORD` | local deploy scripts, manual Go runs | Required WebUI password; must be at least 16 characters and not a placeholder |
| `MANAX_WEBUI_PASSWORD_FILE` | Go app, PM2, remote publish script | Absolute path to the final server-side WebUI password file; used by PM2 so the raw password is not persisted in PM2 ecosystem data |
| `MANAX_WEBUI_PASSWORD_SOURCE_FILE` | remote publish script | Temporary uploaded source file used during deployment; the publish script copies its validated content into `MANAX_WEBUI_PASSWORD_FILE` and the deploy wrapper deletes the upload |
| `MANAX_API_KEYS` | local deploy scripts, manual Go runs | Newline-, comma-, or semicolon-separated raw Manax gateway tokens or `sha256:` digests; required when `auth.enabled=true` unless a file-backed key source is used |
| `MANAX_API_KEYS_FILE` | Go app, PM2, remote publish script | Absolute path to the final server-side API-key file; used by PM2 so raw keys are not persisted in PM2 ecosystem data |
| `MANAX_API_KEYS_SOURCE_FILE` | remote publish script | Temporary uploaded key source used during deployment; the publish script copies validated content into `MANAX_API_KEYS_FILE` and the deploy wrapper deletes the upload |
| `MANAX_AGENT_ALLOW_PM2_PASSWORD_ENV` | PM2 config | Set to `1` only to allow direct `MANAX_WEBUI_PASSWORD` persistence in PM2; default is disabled |

## nginx configuration

Public placeholder:

```text
Scripts/deployment/nginx/agent.manax.pro-public.conf
```

Private ignored vhost:

```text
Scripts/deployment/nginx/agent.manax.pro-private.conf
```

Important locations:

| Path | Target | Purpose |
|---|---|---|
| `/health` | `http://127.0.0.1:8787/health` | WebUI readiness/liveness |
| `/` | `http://127.0.0.1:8787` | WebUI application |
| `/admin/` | `http://127.0.0.1:8788` | Optional GBrain HTTP/admin/MCP surface |
| `/.well-known/` | local nginx/CloudPanel handling | certificate and verification paths |

Security note: if GBrain admin/MCP is not meant to be public, either disable `gbrain.httpEnabled` or restrict `/admin/` in nginx by IP/VPN before exposing the vhost.

## WebUI user guide

Open:

```text
https://agent.manax.pro
```

Open `https://agent.manax.pro`. If no valid Manax session cookie exists, the proxy shows `/manax/sign-in` and no upstream WebUI content. Sign in with username `manax` and one configured Manax token. The upstream `MANAX_WEBUI_PASSWORD` remains an internal WebUI secret, not the external browser login credential.

### Chat

Use chat for normal agent interaction. The WebUI supports streaming responses, queued messages, retry/regenerate, stop/cancel, attachments, code blocks, tool-call cards, subagent cards, approval prompts, Mermaid rendering, and model/provider selection when configured upstream.

Recommended patterns:

- For research: ask for claims, counterclaims, evidence quality, and uncertainty.
- For political/economic debates: ask the agent to build an argument map before concluding.
- For code: keep the workspace scoped and require diffs before broad edits.
- For high-risk tool work: keep approvals enabled and inspect command cards.

### Sessions

Sessions persist conversation history under the WebUI state directory. Typical operations are create, rename, duplicate/fork where supported, delete, search, pin/archive/project grouping where supported, and JSON/Markdown export where supported by the current WebUI version.

### Workspace browser

The workspace browser lets the agent and operator inspect files under the configured workspace. Use it for project notes, source trees, research corpora, task instructions, and outputs. File operations are constrained by the WebUI workspace resolver, but you should still treat an agent with file-write tools as a privileged actor.

### Memory

The Memory panel exposes memory-related Hermes files such as `MEMORY.md`, `USER.md`, and `SOUL.md` where supported by current WebUI. Use it to check what durable memory the agent is using. Do not treat memory as immutable truth; stale facts must be corrected or removed.

### Tasks

The Tasks panel controls scheduled Hermes cron jobs where supported by upstream WebUI. Use it for daily research briefs, weekly project audits, periodic source checks, and reminder-like autonomous runs. Long-running tasks can consume provider credits and may run tools, so keep prompts bounded and auditable.

### Skills

The Skills panel lists and previews available skills. This stack seeds a MANAX research skill and installs GBrain skillpack content when enabled. Skills should encode repeatable procedures, not unverifiable claims.

### Profiles and model providers

Profiles allow switching Hermes configuration, provider credentials, model defaults, and skill/memory context where supported upstream. Configure external model credentials through Hermes/provider-specific secret handling, not by committing secrets to this repository.

### Voice input and mobile usage

Hermes WebUI supports browser microphone input where the browser exposes the Web Speech API. Mobile use is possible through HTTPS. For a stronger security model, expose the WebUI only through Tailscale/WireGuard/VPN rather than the public internet.

## WebUI use cases

### Personal memory and biography graph

Authorized documents, conversations, notes, and summaries can be turned into durable memory and GBrain pages. The agent can track people, organizations, timelines, projects, meetings, decisions, preferences, and contradictions. The correct operating rule is provenance first: every durable fact should ideally trace back to a source.

### Political and geopolitical analysis

The stack is configured for world, Europe, USA, Russia, Austria, and Ukraine analysis. It should compare multiple sources, separate government claims from independent reporting, identify incentives, and mark uncertain forecasts as probabilistic.

### Economic analysis

Use the agent to reason about inflation, monetary policy, sanctions, public debt, industrial policy, supply chains, energy prices, productivity, and technology adoption. A useful answer should distinguish data, model assumptions, and normative preferences.

### Blockchain analysis

Use it for consensus mechanisms, L2 architecture, smart-contract risk, custody models, governance, token economics, regulatory posture, and infrastructure comparisons. Price narratives are not evidence unless tied to data and incentives.

### Electrical energy systems

Use it for generation mix, storage, nuclear, renewables, grid balancing, electricity markets, interconnectors, and policy tradeoffs. Engineering constraints and political narratives must be analyzed separately.

### Agricultural biotech

Use it for crop traits, gene editing, biological inputs, food security, biosafety regulation, breeding pipelines, and commercialization constraints. The agent should separate laboratory efficacy, field efficacy, regulation, and adoption economics.

### AI systems engineering

Use it to design agent memory, retrieval, skill systems, evaluation harnesses, model routing, prompt policies, deployment hardening, and tool safety. For code changes, require exact diffs and tests.

## Programmatic API usage

### API ownership boundary

Programmatic callers must include the configured Manax API-key header on protected routes:

```http
X-Api-Key: <one-configured-manax-token>
```

`Manax.AgentStack` owns the Go launcher, installer, supervisor, templates, deployment scripts, authentication gateway, audit/log/profile control-plane routes, and PWA shell. Runtime chat/session/file/task endpoints are still served by upstream Hermes WebUI, and optional GBrain endpoints are served by upstream GBrain. Therefore:

- `/health` is the only endpoint this stack relies on as an operational readiness contract and it remains unauthenticated for local health checks.
- `/manax`, `/manax/sign-in`, `/manax/sign-out`, `/manax/logs`, `/manax/profile`, `/manax/api/logs`, `/manax/api/profile`, `/manax/api/status`, `/manifest.webmanifest`, `/sw.js`, `/manax/app.js`, `/manax/icon.svg`, and `/manax/offline` are Manax-owned routes.
- `/api/...` routes are Hermes WebUI application routes and can change upstream, but they are protected by the Manax gateway.
- `/admin/...` routes are GBrain HTTP/admin/MCP routes and can change upstream.

For production integration, pin upstream commits or add a Manax-owned compatibility proxy before depending on non-health WebUI endpoints long-term.

### Common Hermes WebUI endpoints

Current upstream architecture documents these WebUI routes. Treat them as current behavior, not as a permanent external API standard.

| Method | Path | Typical purpose |
|---|---|---|
| `GET` | `/health` | Readiness/liveness |
| `POST` | `/api/auth/login` | Upstream WebUI password login when used directly. Normal public access should authenticate through the Manax gateway instead. |
| `GET` | `/api/sessions` | List compact sessions |
| `GET` | `/api/session?session_id=<id>` | Load one session |
| `POST` | `/api/session/new` | Create a session |
| `POST` | `/api/session/update` | Update session metadata/workspace/model |
| `POST` | `/api/session/delete` | Delete a session |
| `POST` | `/api/session/rename` | Rename a session where supported |
| `GET` | `/api/sessions/search?q=<text>` | Search sessions where supported |
| `GET` | `/api/session/export?session_id=<id>` | Export session JSON where supported |
| `POST` | `/api/chat/start` | Start async streaming chat |
| `GET` | `/api/chat/stream?stream_id=<id>` | Read SSE stream |
| `POST` | `/api/chat` | Synchronous fallback chat endpoint |
| `GET` | `/api/approval/pending?session_id=<id>` | Poll pending command approvals |
| `POST` | `/api/approval/respond` | Approve/deny command execution |
| `POST` | `/api/upload` | Upload files for a message |
| `GET` | `/api/list?path=<path>` | List workspace directory |
| `GET` | `/api/file?path=<path>` | Read/preview file |
| `POST` | `/api/file/create` | Create file where supported |
| `POST` | `/api/file/save` | Save file where supported |
| `POST` | `/api/file/delete` | Delete file where supported |
| `GET` | `/api/workspaces` | List workspaces where supported |
| `POST` | `/api/workspaces/add` | Add workspace where supported |
| `POST` | `/api/workspaces/remove` | Remove workspace where supported |
| `POST` | `/api/workspaces/rename` | Rename workspace where supported |
| `GET` | `/api/crons` | List scheduled jobs |
| `POST` | `/api/crons/create` | Create scheduled job where supported |
| `POST` | `/api/crons/run` | Run a scheduled job now |
| `POST` | `/api/crons/pause` | Pause a scheduled job |
| `POST` | `/api/crons/resume` | Resume a scheduled job |
| `GET` | `/api/crons/output?job_id=<id>&limit=<n>` | Read recent cron output |
| `GET` | `/api/skills` | List skills |
| `GET` | `/api/skills/content?name=<skill>` | Read one skill |
| `GET` | `/api/memory` | Read memory files |

### Go client example

A standard-library example is included at:

```text
examples/go-client/main.go
```

Health only:

```bash
go run ./examples/go-client \
  --base https://agent.manax.pro \
  --api-key "$MANAX_API_KEY"
```

Create a session, send one message, and read SSE tokens:

```bash
go run ./examples/go-client \
  --base https://agent.manax.pro \
  --api-key "$MANAX_API_KEY" \
  --message "Summarize the current state of European electricity markets. Separate facts from forecasts."
```

Use an existing session:

```bash
go run ./examples/go-client \
  --base https://agent.manax.pro \
  --api-key "$MANAX_API_KEY" \
  --session '<session-id>' \
  --message "Continue from the previous argument map and add counterarguments."
```

Minimal health check code:

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
client, err := NewClient("https://agent.manax.pro", os.Getenv("MANAX_API_KEY"))
if err != nil {
    return err
}
return client.Health(ctx)
```

Minimal streaming flow:

```go
sid, err := client.NewSession(ctx)
if err != nil {
    return err
}
streamID, err := client.StartChat(ctx, sid, "Write an evidence map about AI regulation in the EU.")
if err != nil {
    return err
}
return client.StreamChat(ctx, streamID, func(event SSEEvent) error {
    if event.Event == "token" {
        fmt.Println(event.Data)
    }
    return nil
})
```

### Approval handling from code

If a streamed event has `event: approval`, the agent is waiting for operator approval. Programmatic callers should not blindly approve commands. A safe workflow is:

1. display the command, description, and pattern keys to a human operator;
2. accept one of the allowed choices: `once`, `session`, `always`, or `deny` where supported upstream;
3. call `POST /api/approval/respond` with the active `session_id` and choice;
4. continue reading the SSE stream.

### GBrain programmatic usage

When `gbrain.httpEnabled` is true, nginx proxies `/admin/` to the GBrain HTTP endpoint on `127.0.0.1:8788`. GBrain also installs CLI/skillpack workflows into the service user's environment. Because GBrain's HTTP/MCP API is upstream-controlled, external callers should read the installed GBrain docs on the server and pin the GBrain version before building durable integrations.

## Operations guide

After deployment:

```bash
ssh root@agent.manax.pro
su - manax_agent
export PATH="$HOME/.npm-global/bin:$PATH"
pm2 status
pm2 logs manax-agent-stack --lines 200
curl http://127.0.0.1:8787/health
MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password \
  /home/manax_agent/htdocs/agent.manax.pro/app/manax-agent-stack doctor --json \
  --config /home/manax_agent/htdocs/agent.manax.pro/src/Manax.AgentStack/config/manax-agent-stack-private.json
```

Check generated files:

```bash
ls -la /home/manax_agent/.hermes
cat /home/manax_agent/.hermes/SOUL.md
cat /home/manax_agent/.hermes/MEMORY.md
cat /home/manax_agent/htdocs/agent.manax.pro/runtime/manax-agent-stack.manifest
```

Restart:

```bash
su - manax_agent
export PATH="$HOME/.npm-global/bin:$PATH"
pm2 restart manax-agent-stack --update-env
```

Stop:

```bash
su - manax_agent
export PATH="$HOME/.npm-global/bin:$PATH"
pm2 stop manax-agent-stack
```

Rollback source tree after a failed deploy:

```bash
SITE_ROOT=/home/manax_agent/htdocs/agent.manax.pro
rm -rf "$SITE_ROOT/src/Manax.AgentStack"
mv "$SITE_ROOT/src/Manax.AgentStack.previous" "$SITE_ROOT/src/Manax.AgentStack"
```

Then rerun the remote publish script from the restored tree.

## Security checklist

Before public exposure:

- Set a strong `MANAX_WEBUI_PASSWORD`; the launcher rejects empty, short, and known placeholder values.
- Set `MANAX_API_KEYS` during deployment or maintain a private `MANAX_API_KEYS_FILE`; browser login and API calls require these tokens.
- Do not commit raw Manax API tokens; use private files/env vars or SHA-256 digests in `auth.apiKeyHashes`.
- Do not commit `config/*-private.json`.
- Do not commit `Scripts/deployment/*-private.*`.
- Do not commit `Scripts/deployment/nginx/*-private.conf`.
- Do not commit `.env`, `.env.*`, `secrets/`, SSH keys, certificates, or provider API keys.
- Keep WebUI bound to `127.0.0.1` unless it is behind a private VPN.
- Use HTTPS through nginx.
- Disable or restrict `/admin/` if GBrain HTTP/admin is not meant to be public.
- Keep Hermes command approvals enabled unless the workspace and tools are fully trusted.
- Review PM2 logs after every deploy.
- Verify that PM2 stores `MANAX_WEBUI_PASSWORD_FILE`, not the raw `MANAX_WEBUI_PASSWORD`, unless temporary direct password persistence was explicitly enabled.
- Verify that the password file and any uploaded temporary source file are not group-readable or world-readable.
- Set `MANAX_GO_SHA256` during bootstrap when you want a strict checksum gate for automatic Go tarball installation.
- Review `SOUL.md`, `MEMORY.md`, and generated skills before granting sensitive data access.

## Known limitations

- Upstream Hermes Agent, Hermes WebUI, and GBrain are fast-moving projects; their internal HTTP endpoints and startup behavior can change.
- This project does not ship provider API keys.
- This project does not implement a Manax-owned stable chat API proxy; it documents and demonstrates the current upstream WebUI API behind Manax-owned authentication.
- A browser service worker cannot close installed app windows; the PWA update flow activates the worker and reloads clients while preserving the signed session cookie.
- The Windows BAT deploy path is only a wrapper around PowerShell; troubleshoot the PowerShell script when Windows deployment fails.
- The Bash and PowerShell deployment paths perform automatic source-tree rollback when remote publishing fails after the new tree has been switched into place. The remote publish script also stages the Go binary and PM2 config before activation and restores the previous binary/config when activation has occurred and a later step fails.
- Real runtime correctness still requires deployment on the actual Ubuntu host; local `go test`/`go vet` validate this launcher, not all remote upstream behavior.
- Optional Go tarball checksum verification is operator-supplied through `MANAX_GO_SHA256`; without that value the script logs that checksum verification was skipped rather than pretending to have a verified supply-chain root.

## Verification commands

Run locally before packaging:

```bash
go test -p 1 -timeout 180s ./...
go vet ./...
go build -trimpath ./cmd/manax-agent-stack
bash -n Scripts/deployment/publish_manax_agent_stack.sh
bash -n Scripts/deployment/redeploy.sh
node --check production.config.js
```

### Layer 12: explainable audit UI, server-side `.env` loading, and safer token operations

1. Add `runtime.envFile`, defaulting to `${siteRoot}/.env`, and load it at process startup before WebUI/API secrets are read.
2. Keep exported process environment variables authoritative: `.env` fills missing variables but does not override values already supplied by PM2, systemd, shell, or deployment scripts.
3. Add derived audit fields to every JSONL event: `severity`, `actor`, `category`, `summary`, and `tags`. These fields make logs filterable and explainable without requiring the operator to infer meaning from raw event names.
4. Extend `/manax/logs` from a raw JSON viewer into a structured audit console with severity/category/search filters, a compact table, and a raw JSON detail panel.
5. Add `/manax/api/logs?severity=&category=&type=&actor=&route_group=&q=&limit=` filtering while keeping the underlying append-only JSONL file unchanged.
6. Log Manax-owned control-plane routes such as sign-in, logs, profile, manifest, and service-worker responses through the same audit pipeline as proxied WebUI traffic.
7. Preserve the security boundary: browser WebUI traffic uses the signed HttpOnly session cookie after login; programmatic clients should use `X-Api-Key`. The browser path is intentionally not forced to expose raw tokens to JavaScript storage.
8. Keep PWA behavior portable: the service worker caches the shell, serves the offline fallback for navigations, revalidates cached shell assets, removes old caches, claims clients, and reloads clients after an accepted update. Browsers do not provide a reliable cross-platform API for a service worker to close an installed PWA window.
9. Keep raw Manax tokens out of committed source. Tokens belong in a private server `.env`, a private `secrets/api-keys` file, or committed SHA-256 digests only.


### Layer 13: control-plane dashboard, explainable interaction signals, and PWA UX refinement

1. Add the authenticated `/manax` control-plane dashboard as the PWA start page, with links to Agent UI, Logs, Profile, and a small runtime status document.
2. Add `/manax/api/status` for authenticated browser/API clients that need to verify the gateway configuration without scraping HTML.
3. Extend JSONL audit events with `client_ip`, `principal`, `auth_method`, and `route_group`, so log review can distinguish browser sessions, API-key calls, Manax control-plane routes, upstream Hermes API calls, public health probes, and PWA assets.
4. Emit explicit `auth_success`, `auth_failed`, and `auth_sign_out` events derived from Manax-owned sign-in/sign-out routes.
5. Extend the text analyzer with `metrics`, `evidence`, and `explanation` fields. The evidence lists matched dictionary terms and lightweight punctuation/casing metrics; it does not infer hidden motives, medical states, protected traits, or exploitable weaknesses.
6. Extend `interaction-profile.json` with `current_state`, which summarizes the latest high-confidence non-diagnostic support/tone estimate for Web UI display.
7. Upgrade `/manax/logs` with actor and route-group filters, severity/category/actor aggregate counters, selected-row JSON details, and JSON export for incident review.
8. Upgrade `/manax/profile` from raw JSON only to a card-oriented view showing current tone estimate, support signals, recurring topics, task intents, preferences, and raw JSON.
9. Refine PWA behavior: installed apps now start at `/manax`, cache the dashboard shell, display online/offline notices, expose an install prompt where browsers support `beforeinstallprompt`, and preserve the existing session cookie across service-worker updates.
10. Fix a small duplicated unreachable return in config loading and add regression tests for dashboard auth, manifest start URL, log summaries, explainability evidence, profile current state, and sign-in audit events.

## Private `.env` setup for Manax API tokens

The recommended production layout is to keep the raw tokens in a private file and point `.env` at that file. This avoids a long comma-separated secret line and keeps future token rotation easier. Do not hardcode production tokens in Go source, committed JSON, public deployment scripts, README text, or zip artifacts; use the private server file below or committed SHA-256 digests only.

```bash
sudo install -d -m 700 -o manax_agent -g manax_agent /home/manax_agent/htdocs/agent.manax.pro/secrets
sudo tee /home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys >/dev/null <<'TOKENS'
# paste the accepted Manax tokens here, one token per line; do not commit this file
TOKENS
sudo chown manax_agent:manax_agent /home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys
sudo chmod 600 /home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys

sudo tee /home/manax_agent/htdocs/agent.manax.pro/.env >/dev/null <<'ENV'
MANAX_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys
MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password
ENV
sudo chown manax_agent:manax_agent /home/manax_agent/htdocs/agent.manax.pro/.env
sudo chmod 600 /home/manax_agent/htdocs/agent.manax.pro/.env
```

A direct `.env` form is also supported, but it is less maintainable:

```dotenv
MANAX_API_KEYS=token-one,token-two,token-three
MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password
```

After changing token material, restart the PM2 process so the Go supervisor derives a new authentication manager:

```bash
sudo -H -u manax_agent bash -lc 'export PATH="$HOME/.npm-global/bin:$PATH"; pm2 restart manax-agent-stack --update-env'
```

Programmatic callers must send the configured header:

```bash
curl -fsS https://agent.manax.pro/api/session/new \
  -H 'X-Api-Key: <one-private-manax-token>'
```

Browser users sign in at `/manax/sign-in` with username `manax` and one configured token as the password. After login the browser receives an HttpOnly signed cookie; the raw token is not stored in JavaScript-accessible storage.

## Log viewer usage

Open `/manax/logs` after sign-in. The table shows these derived fields and can filter by severity, category, type, actor, route group, and free-text search:

| Field | Meaning |
|---|---|
| `severity` | `info`, `warn`, or `error`, derived from HTTP status, error fields, and event type. |
| `category` | Operational bucket: `auth`, `http`, `profile`, `supervisor`, or `system`. |
| `actor` | Subsystem that produced the event, for example `auth_gateway`, `hermes_webui_proxy`, or `interaction_memory`. |
| `summary` | Short redacted explanation of what happened. |
| `tags` | Stable filter terms from event type, category, actor, status, and text-analysis signals. |

Useful API queries:

```bash
curl -fsS 'https://agent.manax.pro/manax/api/logs?severity=warn&category=auth&limit=200' \
  -H 'X-Api-Key: <one-private-manax-token>'

curl -fsS 'https://agent.manax.pro/manax/api/logs?q=deployment&limit=500' \
  -H 'X-Api-Key: <one-private-manax-token>'
```

## Web UI / PWA UX notes

The Manax-owned shell adds the following UI/UX capabilities around upstream Hermes WebUI without forking it:

- sign-in gate before any upstream WebUI content is shown;
- installable manifest for iOS, Android, ChromeOS, Windows, macOS, and desktop Chromium-based browsers that support PWA installation;
- service-worker shell cache for `/manax/sign-in`, `/manax/logs`, `/manax/profile`, `/manifest.webmanifest`, `/manax/app.js`, `/manax/icon.svg`, and the offline fallback;
- update prompt that activates a waiting worker and reloads clients without deleting the signed browser session cookie;
- structured logs console with filters and raw JSON detail;
- interaction profile console showing consent-bounded support/topic/task/preference signals.

The upstream Hermes WebUI remains responsible for the main agent chat, sessions, file workspace, skill/memory/task panels, and any upstream-specific API routes.

### Layer 14: authentication hardening, bounded log tailing, and safer PWA caching

1. Add in-memory fixed-window throttling for failed browser sign-in attempts and failed API-key authentication attempts. Defaults: `auth.loginRateLimitWindowSeconds = 300`, `auth.loginRateLimitMaxFailures = 8`.
2. Add a same-origin guard for cookie-authenticated unsafe methods. Programmatic API clients can continue to use `X-Api-Key`; browser sessions must supply normal browser same-origin evidence for `POST`, `PUT`, `PATCH`, and `DELETE` requests.
3. Emit explicit `auth_rate_limited` and `csrf_rejected` audit events with `warn` severity, route grouping, client IP, and request correlation.
4. Replace full-file JSONL scanning in `/manax/api/logs` with byte-bounded tail reading from the end of the audit file. This keeps the log console responsive when `audit-events.jsonl` grows large.
5. Improve `/manax/logs` UI/UX with auto-refresh, pause/resume, selected-event highlighting, copy selected JSON, export, and a clearer "last updated" status line.
6. Refine service-worker caching so live `/api/...` and `/manax/api/...` endpoints are never cached and authenticated runtime navigations are not dynamically stored as page bodies. The worker still caches the installable shell, offline page, manifest, app helper, and icon.
7. Keep the previous token policy unchanged: do not hardcode production Manax tokens in source or artifacts. Use `MANAX_API_KEYS_FILE`, `MANAX_API_KEYS`, or committed SHA-256 digests only.

#### New authentication fields

```json
{
  "auth": {
    "loginRateLimitWindowSeconds": 300,
    "loginRateLimitMaxFailures": 8,
    "requireSameOriginUnsafeMethods": true
  }
}
```

`requireSameOriginUnsafeMethods` protects the browser-cookie path. It does not affect callers that authenticate with the configured `X-Api-Key` header. This split is intentional: browser UI traffic should not expose raw API tokens to JavaScript-accessible storage, while non-browser clients should remain explicit and header-authenticated.

#### Operational log review workflow

1. Open `/manax/logs` after signing in.
2. Set `Severity = warn` to inspect authentication rejects, CSRF rejects, rate limits, and upstream 4xx events.
3. Set `Category = auth` to isolate sign-in, sign-out, rejected, rate-limited, and same-origin events.
4. Use auto-refresh during deployment or incident review; use **Pause live** before inspecting a selected event.
5. Use **Copy selected** to copy one redacted JSON event into an issue or incident note, or **Download JSON** to export the filtered tail.


### Layer 15: Google AI Studio provider gateway, explainable intent profiling, and LLM audit routing

Layer 15 adds an explicit model-provider control plane. The stack can still run in the original OpenRouter mode, but a deployment can now switch the global provider to Google AI Studio / Gemini / Gemma by setting `modelProvider.provider = "google_ai_studio"` or by passing `--model-provider google_ai_studio` during `init-config`.

The implementation deliberately does not expose Google AI Studio keys to Hermes WebUI, browser JavaScript, nginx, or external clients. Instead, Hermes is pointed at a local OpenAI-compatible Manax gateway:

```text
Hermes Agent / Hermes WebUI -> http://127.0.0.1:8787/manax/llm/openai/ -> Google AI Studio OpenAI-compatible endpoint
```

The gateway rotates server-side Google AI Studio keys from a private secret file and strips all inbound `Authorization` and `X-Api-Key` headers before forwarding the provider request. Internet-facing traffic cannot use this route directly because nginx-forwarded requests contain forwarding headers and are rejected by the gateway.

#### Model-provider configuration

OpenRouter-compatible default:

```json
{
  "modelProvider": {
    "provider": "openrouter",
    "defaultModel": "openrouter/auto",
    "baseUrl": "https://openrouter.ai/api/v1",
    "apiKeyEnv": "OPENROUTER_API_KEY",
    "apiKeysFileEnv": "OPENROUTER_API_KEY_FILE",
    "localGatewayEnabled": false,
    "localGatewayPathPrefix": "/manax/llm/openai/",
    "gatewayMaxRequestBytes": 4194304,
    "gatewayMaxAttempts": 3,
    "gatewayRetryBackoffMillis": 250,
    "gatewayMaxRetryAfterMillis": 10000
  }
}
```

Google AI Studio / Gemini / Gemma mode:

```json
{
  "modelProvider": {
    "provider": "google_ai_studio",
    "defaultModel": "gemini-2.5-flash",
    "baseUrl": "https://generativelanguage.googleapis.com/v1beta/openai/",
    "apiKeyEnv": "MANAX_GOOGLE_AI_STUDIO_API_KEYS",
    "apiKeysFileEnv": "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE",
    "localGatewayEnabled": true,
    "localGatewayPathPrefix": "/manax/llm/openai/",
    "gatewayMaxRequestBytes": 4194304,
    "gatewayMaxAttempts": 3,
    "gatewayRetryBackoffMillis": 250,
    "gatewayMaxRetryAfterMillis": 10000
  }
}
```

A ready-to-edit example is included at:

```text
config/manax-agent-stack.google-ai-studio.example.json
```

Equivalent CLI generation:

```bash
./manax-agent-stack init-config \
  --config config/manax-agent-stack-private.json \
  --domain agent.manax.pro \
  --service-user manax_agent \
  --site-root /home/manax_agent/htdocs/agent.manax.pro \
  --hermes-home /home/manax_agent/.hermes \
  --workspace-dir /home/manax_agent/workspace \
  --webui-port 8787 \
  --gbrain-port 8788 \
  --model-provider google_ai_studio \
  --default-model gemini-2.5-flash \
  --gateway-max-attempts 3 \
  --gateway-max-request-bytes 4194304 \
  --gateway-retry-backoff-ms 250 \
  --gateway-max-retry-after-ms 10000 \
  --overwrite
```

#### Where to place Manax and Google AI Studio secrets

The private deployment path remains:

```text
/home/manax_agent/htdocs/agent.manax.pro/secrets/
```

Recommended files:

```text
/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys
/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password
/home/manax_agent/htdocs/agent.manax.pro/secrets/google-ai-studio-api-keys
```

Recommended `.env`:

```bash
sudo tee /home/manax_agent/htdocs/agent.manax.pro/.env >/dev/null <<'ENV'
MANAX_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys
MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password
MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/google-ai-studio-api-keys
ENV
sudo chown manax_agent:manax_agent /home/manax_agent/htdocs/agent.manax.pro/.env
sudo chmod 600 /home/manax_agent/htdocs/agent.manax.pro/.env
```

Google AI Studio keys should be written one per line:

```bash
sudo install -d -m 700 -o manax_agent -g manax_agent /home/manax_agent/htdocs/agent.manax.pro/secrets
sudo tee /home/manax_agent/htdocs/agent.manax.pro/secrets/google-ai-studio-api-keys >/dev/null <<'KEYS'
# paste private Google AI Studio keys here, one key per line
KEYS
sudo chown manax_agent:manax_agent /home/manax_agent/htdocs/agent.manax.pro/secrets/google-ai-studio-api-keys
sudo chmod 600 /home/manax_agent/htdocs/agent.manax.pro/secrets/google-ai-studio-api-keys
```

The same file is also used by deployment scripts when `MANAX_MODEL_PROVIDER=google_ai_studio` and `MANAX_GOOGLE_AI_STUDIO_API_KEYS` is supplied locally.

#### Deployment variables for Google AI Studio

Linux/macOS deployment. Layer 15 deployment templates default to `google_ai_studio`; the variable is shown explicitly to avoid ambiguity:

```bash
export MANAX_MODEL_PROVIDER='google_ai_studio'
export MANAX_DEFAULT_MODEL='gemini-2.5-flash'
export MANAX_GOOGLE_AI_STUDIO_API_KEYS='key-one,key-two,key-three'
./Scripts/deployment/redeploy.sh
```

Windows PowerShell deployment. The public script also defaults to `google_ai_studio`, but setting it explicitly makes the deployment self-documenting:

```powershell
$env:MANAX_MODEL_PROVIDER = 'google_ai_studio'
$env:MANAX_DEFAULT_MODEL = 'gemini-2.5-flash'
$env:MANAX_GOOGLE_AI_STUDIO_API_KEYS = 'key-one,key-two,key-three'
./Scripts/deployment/redeploy.ps1
```

The deployment scripts upload Google AI Studio keys through a temporary server-side file, write the final private secret file with `0600` permissions, and remove the upload file after success or failure.

#### LLM gateway audit events

The audit log now includes these LLM-specific event types:

| Event type | Meaning |
|---|---|
| `llm_gateway_request` | Hermes made a local OpenAI-compatible request to the Manax gateway. |
| `llm_gateway_response` | The provider returned a response through the gateway. |
| `llm_gateway_error` | The provider call, stream copy, or request construction failed. |
| `llm_gateway_rejected` | A non-private or nginx-forwarded request tried to access the local provider gateway. |

Successful `llm_gateway_response` events record `bytes_out`, status, duration, provider, model, and key index. They do not record the provider key, prompt body, or response body.

#### Conversation/profile analysis additions

Layer 15 expands the local interaction profile with explicitly observable, non-diagnostic signals:

- `professional_skill_signals`, such as software engineering, deployment operations, AI-agent engineering, security hardening, UI/UX product design, and documentation engineering;
- `social_context_signals`, such as collaboration context, operator context, or external-audience context;
- `planning_signals`, such as roadmap planning, delivery artifacts, risk management, and production readiness.

These signals are based on explicit text patterns and are stored with evidence/explanation metadata. They are not a psychological diagnosis, not a protected-trait inference, and not a "weakness dossier."

#### Status API provider diagnostics

Authenticated callers can inspect the effective provider setup:

```bash
curl -fsS https://agent.manax.pro/manax/api/status \
  -H 'X-Api-Key: <one-private-manax-token>' | jq '.model_provider'
```

Typical Google AI Studio output:

```json
{
  "provider": "google_ai_studio",
  "hermes_provider": "custom",
  "default_model": "gemini-2.5-flash",
  "base_url": "http://127.0.0.1:8787/manax/llm/openai/",
  "local_gateway_enabled": true,
  "api_key_env": "MANAX_GOOGLE_AI_STUDIO_API_KEYS",
  "api_keys_file_env": "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE",
  "gateway_max_request_bytes": 4194304,
  "gateway_max_attempts": 3,
  "gateway_retry_backoff_millis": 250,
  "gateway_max_retry_after_millis": 10000
}
```

### Layer 16: Google AI Studio key-pool failover and bounded LLM gateway retries

Layer 16 hardens the Google AI Studio provider path. Layer 15 introduced server-side key rotation, but a transient provider failure or per-key quota response could still fail the whole request even when another configured key was available. Layer 16 adds bounded replay and failover inside the private Manax LLM gateway.

The gateway now buffers one OpenAI-compatible JSON request body up to a configured limit, sends it to Google AI Studio with one server-side key, and retries on the next key only when the failure is retryable. Retryable outcomes are:

- HTTP `408 Request Timeout`;
- HTTP `429 Too Many Requests`;
- HTTP `500 Internal Server Error`;
- HTTP `502 Bad Gateway`;
- HTTP `503 Service Unavailable`;
- HTTP `504 Gateway Timeout`;
- network-level provider request failure.

The gateway does not retry non-retryable provider responses such as `400`, `401`, `403`, or ordinary validation errors. Those responses are returned to Hermes unchanged so configuration mistakes remain visible.

New `modelProvider` parameters:

| Parameter | Default | Meaning |
|---|---:|---|
| `gatewayMaxRequestBytes` | `4194304` | Maximum request body size buffered for retry replay. Requests above this limit are rejected with HTTP `413`. |
| `gatewayMaxAttempts` | `3` | Maximum provider-key attempts for one local LLM request. The runtime also clamps this to the number of loaded keys. |
| `gatewayRetryBackoffMillis` | `250` | Fixed fallback delay before retrying a retryable provider failure on the next key when the provider does not send `Retry-After`. |
| `gatewayMaxRetryAfterMillis` | `10000` | Maximum provider `Retry-After` delay honored by the gateway. Larger provider delays are capped so Hermes is not stalled indefinitely. |

Updated Google AI Studio configuration example:

```json
{
  "modelProvider": {
    "provider": "google_ai_studio",
    "defaultModel": "gemini-2.5-flash",
    "baseUrl": "https://generativelanguage.googleapis.com/v1beta/openai/",
    "apiKeyEnv": "MANAX_GOOGLE_AI_STUDIO_API_KEYS",
    "apiKeysFileEnv": "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE",
    "localGatewayEnabled": true,
    "localGatewayPathPrefix": "/manax/llm/openai/",
    "gatewayMaxRequestBytes": 4194304,
    "gatewayMaxAttempts": 3,
    "gatewayRetryBackoffMillis": 250,
    "gatewayMaxRetryAfterMillis": 10000
  }
}
```

`init-config` can set these values directly:

```bash
./manax-agent-stack init-config \
  --config config/manax-agent-stack-private.json \
  --model-provider google_ai_studio \
  --default-model gemini-2.5-flash \
  --gateway-max-request-bytes 4194304 \
  --gateway-max-attempts 3 \
  --gateway-retry-backoff-ms 250 \
  --gateway-max-retry-after-ms 10000 \
  --overwrite
```

The audit log now records retry metadata for LLM events:

| Event field | Meaning |
|---|---|
| `attempt` | One-based attempt number for the current request. |
| `max_attempts` | Maximum attempts allowed for the current request. |
| `retryable` | Whether the observed failure/status was eligible for failover. |
| `detail` | Includes provider, model, key index, attempt count, upstream URL, and retryable marker without exposing secrets. |

`llm_gateway_retry` appears when a retryable provider response was discarded and the gateway moved to the next key. The event intentionally does not contain prompt text, response text, Google key material, or Manax authentication tokens.

Secret placement remains unchanged:

```text
/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys
/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password
/home/manax_agent/htdocs/agent.manax.pro/secrets/google-ai-studio-api-keys
/home/manax_agent/htdocs/agent.manax.pro/.env
```

The `.env` file should point to the secret files:

```bash
MANAX_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/api-keys
MANAX_WEBUI_PASSWORD_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/webui-password
MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/google-ai-studio-api-keys
```

The code still does not embed raw Manax tokens or Google AI Studio keys. They must be provided by private server files or private deployment environment variables.


### Layer 17: deterministic Google key failover and Retry-After-aware LLM retries

Layer 17 fixes a concurrency-sensitive defect in the Google AI Studio LLM gateway. Layer 16 rotated keys with one global atomic counter on every attempt. Under parallel load, a retry sequence could select a key already used by the same request because another request could advance the global counter between attempts. The new logic chooses one request-local starting key index and then walks the configured key pool in order for that request. This guarantees that a single request will not retry the same provider key before trying the other available keys.

New behavior:

- one request obtains a deterministic key attempt sequence: `start`, `start+1`, `start+2`, modulo the key count;
- `gatewayMaxAttempts` is still clamped to the available key count;
- retry events expose only `key_index`, never the key value;
- Google AI Studio `Retry-After` headers are honored when present;
- excessive `Retry-After` values are capped by `gatewayMaxRetryAfterMillis`;
- network errors still use `gatewayRetryBackoffMillis` because there is no response header to inspect.

New `modelProvider` parameter:

| Parameter | Default | Meaning |
|---|---:|---|
| `gatewayMaxRetryAfterMillis` | `10000` | Upper bound for provider-supplied `Retry-After` delays. Set to `0` to disable capping and use the raw provider delay, but this is not recommended for public production deployments. |

CLI generation example:

```bash
./manax-agent-stack init-config \
  --config config/manax-agent-stack-private.json \
  --model-provider google_ai_studio \
  --default-model gemini-2.5-flash \
  --gateway-max-request-bytes 4194304 \
  --gateway-max-attempts 3 \
  --gateway-retry-backoff-ms 250 \
  --gateway-max-retry-after-ms 10000 \
  --overwrite
```

Deployment variable:

```bash
export MANAX_LLM_GATEWAY_MAX_RETRY_AFTER_MS=10000
```

Status API field:

```bash
curl -fsS https://agent.manax.pro/manax/api/status \
  -H 'X-Api-Key: <one-private-manax-token>' | jq '.model_provider.gateway_max_retry_after_millis'
```

Audit events now include `retry_after_ms` in `detail` when the gateway actually waits before a retry. This makes provider quota/backoff behavior visible in the logs without storing prompt text, response text, Manax tokens, or Google AI Studio keys.

#### Layer 17 implementation plan

1. Keep Hermes configured against the local Manax OpenAI-compatible gateway.
2. Keep provider secrets exclusively in private secret files or private environment variables.
3. Replace per-attempt global rotation with request-local key sequencing.
4. Preserve global load distribution by selecting a different starting index for each request.
5. Respect provider `Retry-After` where available, but cap the delay for operational predictability.
6. Keep the fallback fixed backoff for network failures and responses without `Retry-After`.
7. Extend status and README documentation so operators can see the exact retry policy.
8. Add regression tests for request-local key sequencing and capped `Retry-After` handling.
9. Avoid hardcoding Manax tokens or Google AI Studio keys in source, config, docs, tests, or archives.
10. Preserve the safe interaction-profile boundary: skills, social/planning signals, tone, support needs, evidence, and redacted logs are allowed; exploitative weakness profiling is not implemented.


### Layer 18: bounded audit retention and PWA update-handler cleanup

Layer 18 adds a disk-retention boundary to the Manax-owned JSONL audit stream. Earlier layers made the log viewer efficient by tailing the active JSONL file from the end, but the active file itself could still grow indefinitely on a busy public agent. The logger now rotates `audit.logFile` before an append would exceed `audit.maxLogFileBytes` and retains at most `audit.maxLogBackups` private rotated siblings.

New behavior:

- active audit log writes remain append-only JSONL with `0600` permissions;
- rotated files are named `audit-events.jsonl.1`, `audit-events.jsonl.2`, etc.;
- retention is enforced inside the Go logger, so it does not depend on host-level `logrotate` being installed;
- `/manax/api/status` exposes the active retention policy;
- `/manax/api/logs` includes a `retention` object so the log console can explain whether it is showing a bounded active stream;
- `.gitignore` excludes both `*.jsonl` and `*.jsonl.*` so rotated logs do not enter git;
- the PWA service worker no longer contains a duplicate `MANAX_SKIP_WAITING` message handler.

This does not replace external backup or compliance retention. It only prevents the application-owned audit stream from becoming an unbounded disk-consumption risk.

Example audit retention configuration:

```json
{
  "audit": {
    "maxLogFileBytes": 52428800,
    "maxLogBackups": 5
  }
}
```

Operational checks:

```bash
curl -fsS https://agent.manax.pro/manax/api/status   -H 'X-Api-Key: <one-private-manax-token>' | jq '.audit'

curl -fsS https://agent.manax.pro/manax/api/logs?limit=100   -H 'X-Api-Key: <one-private-manax-token>' | jq '.retention'
```

#### Layer 18 implementation plan

1. Add audit-log rotation fields to the canonical config model.
2. Normalize safe defaults for partial configs generated by deployment tools.
3. Reject invalid negative or excessive retention values during validation.
4. Extend the audit logger with serialized rotate-before-append behavior.
5. Keep the JSONL record format unchanged so existing log UI and tooling continue to work.
6. Expose retention metadata through status and logs APIs.
7. Display retention in the logs UI to make the visible event set explainable.
8. Remove the duplicate service-worker update message listener and bump the PWA shell cache version.
9. Add regression tests for rotation, retention metadata, and service-worker handler duplication.
10. Continue not to embed Manax tokens or Google AI Studio keys in source, config, README, or archives.

### Layer 19: assistant plans, explainable forecasts, and localized PWA shell

Layer 19 adds two Manax-owned assistant workspaces to the authenticated PWA shell:

- `/manax/plans` for TODO, backlog, staged, in-progress, and done items;
- `/manax/forecasts` for explicit forecast hypotheses with confidence, optional probability, rationale, sources, signals, and review context.

These sections are intentionally stored in a private local JSON file and audited through the same Manax control-plane logger as authentication, proxy, profile, and LLM gateway events. The implementation does not pretend to fetch live weather, market, war-risk, government-crisis, release-cycle, or technology-news data by itself. It creates a reliable local registry that the user, Hermes Agent, or a future source-ingestion tool can populate with checkable rationale and sources.

Default private assistant workspace path:

```text
/home/manax_agent/htdocs/agent.manax.pro/runtime/logs/assistant-workspace.json
```

Relevant configuration:

```json
{
  "assistant": {
    "enabled": true,
    "workspaceFile": "/home/manax_agent/htdocs/agent.manax.pro/runtime/logs/assistant-workspace.json",
    "maxItems": 1000
  }
}
```

Authenticated API examples:

```bash
curl -fsS https://agent.manax.pro/manax/api/plans \
  -H 'X-Api-Key: <one-private-manax-token>'

curl -fsS https://agent.manax.pro/manax/api/plans \
  -H 'X-Api-Key: <one-private-manax-token>' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Write a deployment summary email","state":"staged","priority":"high","tags":["email","deployment"]}'

curl -fsS https://agent.manax.pro/manax/api/forecasts \
  -H 'X-Api-Key: <one-private-manax-token>' \
  -H 'Content-Type: application/json' \
  -d '{"topic":"Gemini model release window","state":"active","horizon":"this quarter","confidence":0.62,"probability":0.55,"signals":["release_cycle","vendor_activity"],"sources":[{"label":"vendor blog","url":"https://example.invalid","note":"replace with a real source"}],"rationale":"Evidence is incomplete; confidence is moderate only if source cadence remains stable."}'
```

Forecast fields are deliberately explicit:

- `confidence` is a bounded heuristic confidence value in `[0,1]`;
- `probability` is optional and should be used only for genuinely probabilistic event forecasts;
- `rationale` explains why the current confidence/probability is assigned;
- `sources` should contain checkable links or private-source notes;
- forecasts without sources should be treated as weakly grounded hypotheses, not facts.

The Manax PWA shell now includes a lightweight multilingual layer for the Manax-owned pages. Supported shell languages are English, Russian, Ukrainian, German, French, and Arabic. Arabic switches the document to `dir="rtl"`. The browser language is used by default, and manual selection is saved per device through `localStorage`. This localization layer covers the Manax control-plane shell and is independent of upstream Hermes WebUI internals.

#### Layer 19 implementation plan

1. Keep the existing audited reverse-proxy architecture and avoid forking Hermes WebUI.
2. Add a Manax-owned assistant workspace store with atomic private JSON persistence.
3. Represent plans as workflow-lane items: backlog, staged, in-progress, and done.
4. Represent forecasts as explicit hypotheses with confidence, optional probability, rationale, signals, sources, and outcome fields.
5. Expose authenticated JSON APIs for plans and forecasts under `/manax/api/*`.
6. Add PWA pages `/manax/plans` and `/manax/forecasts` with simple forms and board/card views.
7. Emit audit events for plan and forecast mutations without logging API keys or provider secrets.
8. Extend status and manifest metadata so the new sections are discoverable.
9. Add localized shell navigation and RTL behavior for Arabic.
10. Preserve safety boundaries: support-oriented profiling, skill/social/planning signals, and explainable forecasts are allowed; hidden psychological diagnosis or exploitative weakness profiling is not implemented.

### Layer 20: assistant insight diagnostics and safer short-token profiling

Layer 20 hardens the Layer 19 assistant workspace by adding derived, non-persisted diagnostics for plans and forecasts. The persisted workspace remains a small private JSON document, while API responses now include computed insight objects that make the Web UI more useful without changing the storage schema.

New behavior:

- `/manax/api/plans` returns `insights` and `plan_insights` alongside stored plan items;
- `/manax/api/forecasts` returns `insights` and `forecast_insights` alongside stored forecast records;
- plan insights classify unfinished tasks as `overdue`, `due_soon`, or `stale` using explicit `due_at` and `updated_at` data;
- forecast insights classify grounding as `ungrounded`, `weak`, `moderate`, or `strong` from source count, signal count, rationale, and probability fields;
- forecast insights expose review state from `next_review_at` and unresolved forecast age;
- the plans UI now includes editable records, move-to-lane controls, delete controls, overview counters, and raw payload inspection;
- the forecasts UI now includes editable records, resolve/archive/delete controls, evidence grades, confidence bands, source/signal counters, review labels, and raw payload inspection;
- `/manax/api/status` exposes whether the assistant store is actually available and preserves any initialization error for operator diagnosis;
- assistant workspace directories are created with `0700` permissions and workspace files remain `0600`;
- user-supplied plan or forecast IDs that sanitize to an empty string are replaced with generated IDs instead of creating ambiguous blank identifiers;
- the audit analyzer now uses token-boundary matching for short ASCII terms such as `ai` and `go`, reducing false positives inside unrelated words;
- the analyzer dictionaries include explicit planning and forecasting vocabulary so the local profile can classify TODO-board and forecast-review requests more accurately.

This layer still does not implement autonomous live forecasting. It implements a safer and more explainable local registry that a future ingestion subsystem can populate from weather feeds, market data, release notes, government sources, conflict-risk feeds, or other verifiable inputs.

Example plan response shape:

```json
{
  "plans": [],
  "workspace": { "version": 1, "plans": 0, "forecasts": 0 },
  "insights": {
    "plans": {
      "total": 0,
      "by_state": { "backlog": 0, "staged": 0, "in_progress": 0, "done": 0 },
      "overdue": 0,
      "due_soon": 0,
      "stale": 0
    }
  },
  "plan_insights": {}
}
```

Example forecast insight fields:

```json
{
  "evidence_grade": "moderate",
  "confidence_band": "medium",
  "review_due": false,
  "review_label": "ok",
  "source_count": 2,
  "signal_count": 1,
  "has_rationale": true,
  "has_probability": true
}
```

#### Layer 20 implementation plan

1. Keep the assistant workspace file format stable and put all board/forecast diagnostics into derived API fields.
2. Add strongly documented Go structs for plan, forecast, and workspace insight documents.
3. Compute plan urgency from persisted deadlines and update timestamps rather than from UI-only state.
4. Compute forecast grounding from checkable evidence fields and explicitly expose ungrounded records.
5. Make the plans Web UI support edit, lane movement, deletion, overview counters, API errors, and raw JSON inspection.
6. Make the forecasts Web UI support edit, resolve, archive, deletion, evidence cards, confidence bands, review labels, API errors, and raw JSON inspection.
7. Surface assistant store availability through the status API so deployment errors are diagnosable from the authenticated control plane.
8. Harden assistant workspace permissions and blank-ID normalization.
9. Reduce analyzer false positives for short technical keywords with token-boundary matching.
10. Add regression tests for insight classification, assistant API insight payloads, status visibility, private directory permissions, service-worker cache versioning, and short-token analyzer behavior.

### Layer 21: live forecasting source ingestion and provenance tracking

Layer 21 adds the first real autonomous live-forecasting ingestion layer. The implementation does not pretend that a local agent can deterministically predict wars, government crises, crypto prices, or technology releases. Instead, it builds a production-safe evidence pipeline: public sources are polled on a schedule, source payloads are normalized into bounded observations, repeated evidence is deduplicated by stable keys, provenance is persisted, and the assistant forecast board is updated with confidence, probability, rationale, signals, sources, review dates, and live-ingestion metadata.

New behavior:

- `internal/forecasting` contains the source-ingestion engine, public-source adapters, normalized evidence structs, provenance structs, deduplication state, scheduler, and tests;
- Open-Meteo-style weather ingestion monitors configured locations and writes 48-hour weather-watch forecasts;
- CoinGecko-style simple-price ingestion monitors configured crypto assets and writes short-horizon volatility-watch forecasts;
- GitHub latest-release ingestion monitors configured public repositories and writes technology release-cycle forecasts;
- GDELT DOC article-list ingestion monitors configured public-news queries and writes event-risk watch forecasts for conflict, political, economic, or technology topics;
- `forecasting-source-state.json` stores deduplicated source observations with `0600` permissions in a `0700` runtime directory;
- every normalized observation records adapter, endpoint, HTTP status, retrieval time, normalizer version, first-seen time, last-seen time, seen count, deduplication key, and evidence fingerprint;
- live-ingested assistant forecasts now persist `origin`, `source_kind`, `subject`, `dedupe_key`, `evidence_fingerprint`, and `last_observed_at`;
- `/manax/api/forecasting` exposes `GET` status and `POST` manual ingestion runs;
- `/manax/api/status` includes live-forecasting availability and the last in-memory ingestion report;
- `/manax/forecasts` includes a live source-ingestion panel with status, source counts, manual run, and raw run report;
- audit logs classify `forecasting_*` events under the `forecasting` category with the `forecasting_ingestor` actor;
- configuration examples now include the `forecasting` section with default weather, crypto, GitHub release, and GDELT watches;
- the service-worker shell cache is bumped to `manax-shell-v21` so browsers refresh the changed Forecasts UI.

The probability fields in this layer are source-specific monitoring scores:

- weather probability maps provider precipitation probability for the configured 48-hour window;
- crypto probability maps absolute 24-hour change to a bounded volatility score, not a directional price prediction;
- GitHub release probability maps release recency to release-cycle attention, not a claim that another release is imminent;
- GDELT probability maps current public-news volume to a monitoring-priority score, not deterministic geopolitical forecasting.

Example `forecasting` configuration:

```json
{
  "enabled": true,
  "stateFile": "/home/manax_agent/htdocs/agent.manax.pro/runtime/logs/forecasting-source-state.json",
  "refreshIntervalSeconds": 900,
  "httpTimeoutSeconds": 10,
  "maxObservations": 2000,
  "weatherLocations": [
    { "id": "chisinau-md", "name": "Chisinau, Moldova", "latitude": 47.0105, "longitude": 28.8638, "timezone": "UTC" }
  ],
  "cryptoAssets": [
    { "id": "bitcoin", "symbol": "BTC", "vsCurrency": "usd" },
    { "id": "ethereum", "symbol": "ETH", "vsCurrency": "usd" }
  ],
  "githubRepositories": [
    { "owner": "golang", "name": "go" },
    { "owner": "microsoft", "name": "TypeScript" }
  ],
  "gdeltQueries": [
    { "name": "conflict escalation", "query": "war OR missile OR escalation OR border conflict", "horizon": "72h", "maxRecords": 20 },
    { "name": "government crisis", "query": "government crisis OR no confidence vote OR coalition collapse", "horizon": "7d", "maxRecords": 20 },
    { "name": "technology release", "query": "software release OR AI model release OR developer preview", "horizon": "7d", "maxRecords": 20 }
  ]
}
```

#### Layer 21 implementation plan

1. Keep the assistant forecast board as the durable user-facing registry and add a separate ingestion state file for raw normalized source evidence.
2. Make source adapters deterministic, bounded, keyless by default, and testable through injectable base URLs.
3. Normalize every source into a common observation schema before writing assistant forecasts.
4. Use stable deduplication keys and evidence fingerprints so repeated runs update the same records instead of flooding the board.
5. Store provenance explicitly so each forecast can be explained from source, endpoint, retrieval time, HTTP status, and normalizer version.
6. Separate monitoring scores from deterministic predictions and state this in each rationale string.
7. Run ingestion in the audit proxy process, immediately on startup and then at the configured cadence.
8. Expose a manual run endpoint for operator verification and incident debugging.
9. Surface live-ingestion status in Web UI and status APIs without leaking credentials or raw unbounded upstream payloads.
10. Cover source normalization, deduplication, state permissions, manual API execution, config validation, and PWA cache invalidation with regression tests.

Remaining objective next steps after Layer 21:

- add source-specific rate-limit backoff state and `Retry-After` handling for public APIs that provide it;
- add paid/keyed official data providers for markets, weather alerts, and structured geopolitical risk where reliability matters more than keyless operation;
- add calibration datasets so confidence and probability mappings can be fitted empirically instead of using conservative transparent heuristics;
- add source disagreement handling and multi-source event clustering across GDELT, official advisories, release feeds, and market feeds;
- add user-configurable watch presets in the Web UI instead of requiring JSON edits for new locations, assets, repositories, or GDELT queries.


### Layer 22: calibrated live forecasting, source backoff, clustering, and watch presets

Layer 22 implements the remaining production controls identified after Layer 21. The live-forecasting layer now has source-specific retry/backoff behavior, optional keyed-provider authentication, empirical calibration hooks, persisted source-health diagnostics, cross-source disagreement clustering, and an authenticated Web UI editor for runtime watch presets.

New behavior:

- source-specific policies configure minimum request intervals, retry attempts, exponential backoff, and maximum cooldowns for `weather`, `crypto`, `github_release`, and `gdelt_news`;
- `Retry-After`, `X-RateLimit-Remaining`, and `X-RateLimit-Reset` are parsed and persisted in `forecasting-source-state.json` under `source_health`;
- transient HTTP failures (`429`, `403`, request timeouts, and `5xx`) are retried with bounded backoff instead of immediately failing a source run;
- optional keyed provider support is available through environment variables: `OPEN_METEO_API_KEY`, `COINGECKO_DEMO_API_KEY`, `COINGECKO_PRO_API_KEY`, and `GITHUB_TOKEN`;
- endpoint provenance is sanitized before persistence so API keys passed as query parameters are not written to state or logs;
- empirical calibration can be enabled with `forecasting.calibration.file`; calibration buckets can shrink raw probabilities toward observed outcome frequencies and scale confidence when enough samples exist;
- live observations are clustered by normalized subject, and clusters with material probability/confidence spread are surfaced as `source_disagreement` diagnostics;
- disagreement clusters can create review-only assistant forecasts with `source_kind=cross_source_cluster`;
- `/manax/api/forecasting/presets` exposes authenticated `GET` and `PUT` operations for runtime watch presets;
- `/manax/forecasts` now includes a JSON preset editor for additional weather locations, crypto assets, GitHub repositories, and GDELT queries without editing the deployment config;
- `/manax/api/forecasting` status includes preset counts, calibration status, source-health records, cluster reports, and disagreement counts;
- audit/profile dictionaries recognize calibration, backoff, cross-source, and source-disagreement forecasting terminology;
- the service-worker shell cache is bumped to `manax-shell-v22` so browsers refresh the changed Forecasts UI.

Example calibration file:

```json
{
  "version": 1,
  "updated_at": "2026-05-19T00:00:00Z",
  "buckets": [
    {
      "source_kind": "crypto",
      "signal": "volatility",
      "sample_count": 250,
      "predicted_mean": 0.42,
      "observed_frequency": 0.57,
      "confidence_multiplier": 0.92
    }
  ]
}
```

Example runtime watch preset file:

```json
{
  "version": 1,
  "weatherLocations": [
    { "id": "bucharest-ro", "name": "Bucharest, Romania", "latitude": 44.4268, "longitude": 26.1025, "timezone": "UTC" }
  ],
  "cryptoAssets": [
    { "id": "solana", "symbol": "SOL", "vsCurrency": "usd" }
  ],
  "githubRepositories": [
    { "owner": "openai", "name": "openai-python" }
  ],
  "gdeltQueries": [
    { "name": "fuel transport pressure", "query": "fuel price OR transport cost OR refinery outage", "horizon": "7d", "maxRecords": 20 }
  ]
}
```

#### Layer 22 implementation plan

1. Keep source ingestion deterministic and explainable; add throttling and retry state without hiding failures.
2. Persist source-health state next to observations so manual and scheduled runs share cooldown context.
3. Support optional official/keyed access paths without making keys mandatory for default local operation.
4. Sanitize every endpoint stored as provenance so secrets cannot leak through forecast evidence.
5. Treat calibration as optional empirical correction; do not fabricate calibration when no outcome dataset exists.
6. Cluster only normalized observations and mark disagreement as a review signal, not as a final prediction.
7. Add a Web UI preset editor that writes a private JSON preset file and merges it with static config at run time.
8. Keep config validation strict and regression-test retry, calibration, preset merge, preset API, and clustering behavior.

Remaining objective next steps after Layer 22:

- add provider-specific structured feeds beyond public/keyless APIs when commercial accuracy requirements are known;
- collect labeled historical outcomes to build real calibration files instead of relying on transparent default heuristics;
- add richer cross-source entity resolution for cases where different sources use different names for the same event or geography;
- add a form-based preset editor on top of the current JSON editor if non-technical operators will edit watch lists frequently.


### Layer 23: commercial feeds, labeled outcomes, entity resolution, and form-based forecast operations

Layer 23 implements the remaining forecasting controls identified after Layer 22. The forecasting subsystem now supports keyed OpenWeather weather-alert ingestion, keyed Alpha Vantage market-symbol ingestion, a generic structured-feed adapter for commercial geopolitical, weather-risk, market-risk, or release-risk JSON providers, operator-labeled historical outcomes, runtime entity-alias canonicalization, and a form-based Web UI for common watch-list edits.

New behavior:

- OpenWeather One Call weather-alert watches can be configured through `forecasting.weatherAlertLocations` and `forecasting.openWeatherApiKeyEnv`;
- Alpha Vantage market-symbol watches can be configured through `forecasting.marketSymbols` and `forecasting.alphaVantageApiKeyEnv`;
- `forecasting.structuredFeeds` can ingest commercial JSON providers without hardcoding one vendor schema, using configurable item, title, summary, subject, URL, probability, confidence, and timestamp paths;
- structured-feed authentication supports provider-specific token headers through `apiKeyEnv`, `authHeader`, and `authScheme`;
- endpoint provenance sanitization continues to prevent `apikey`, `token`, and `access_token` values from entering assistant records, state files, or Web UI JSON;
- `forecasting.calibration.outcomesFile` stores operator-labeled historical outcomes;
- `forecasting.calibration.autoBuildFromOutcomes` can derive empirical calibration buckets from the labeled outcomes file, subject to `outcomeMinSamples` and `minSamples`;
- `/manax/api/forecasting/outcomes` exposes authenticated `GET`, `PUT`/`POST`, and `DELETE` operations for calibration labels;
- `/manax/api/forecasting/entities` exposes authenticated `GET` and `PUT` operations for runtime alias groups;
- entity aliases canonicalize source subjects before deduplication, clustering, calibration, and forecast persistence;
- `/manax/forecasts` now includes form-based editors for weather watches, weather-alert watches, crypto assets, Alpha Vantage market symbols, GitHub release watches, GDELT queries, structured commercial feeds, entity aliases, and outcome labels;
- the Forecasts page still keeps the raw JSON editors for advanced operators and incident debugging;
- service-worker cache is bumped to `manax-shell-v23` so browsers pick up the expanded Forecasts PWA shell.

Example configured commercial structured feed:

```json
{
  "name": "Commercial geopolitical risk feed example",
  "kind": "geopolitical_risk_feed",
  "url": "https://provider.example/api/events",
  "apiKeyEnv": "GEOPOLITICAL_RISK_API_KEY",
  "authHeader": "Authorization",
  "authScheme": "Bearer",
  "subject": "global risk",
  "horizon": "7 days",
  "itemsPath": "data.events",
  "titlePath": "title",
  "summaryPath": "summary",
  "subjectPath": "country",
  "urlPath": "url",
  "probabilityPath": "probability",
  "confidencePath": "confidence",
  "publishedAtPath": "published_at",
  "maxItems": 20,
  "signals": ["commercial_feed", "geopolitical"]
}
```

Example labeled outcome file:

```json
{
  "version": 1,
  "updated_at": "2026-05-19T00:00:00Z",
  "records": [
    {
      "id": "outcome-example",
      "forecast_id": "live-structured-example",
      "dedupe_key": "geopolitical_risk_feed:moldova-cabinet-risk",
      "source_kind": "geopolitical_risk_feed",
      "subject": "Moldova government",
      "signal": "government",
      "predicted_probability": 0.64,
      "predicted_confidence": 0.82,
      "happened": true,
      "observed_at": "2026-05-19T00:00:00Z",
      "labeled_at": "2026-05-19T01:00:00Z",
      "note": "Resolved from official public reporting."
    }
  ]
}
```

Example entity-alias file:

```json
{
  "version": 1,
  "updated_at": "2026-05-19T00:00:00Z",
  "aliases": [
    {
      "canonical": "Moldova government",
      "aliases": ["Republic of Moldova cabinet", "Moldovan government"],
      "tags": ["politics", "country:MD"]
    }
  ]
}
```

#### Layer 23 implementation plan

1. Keep vendor-specific keyed adapters small and auditable; use generic structured feeds for providers whose schema is known only at deployment time.
2. Preserve keyless default operation; require keyed providers only when their watch lists are explicitly configured.
3. Store empirical outcome labels separately from forecast records so calibration can be reviewed, exported, and corrected without rewriting assistant history.
4. Convert outcome labels into calibration buckets only when sample counts are sufficient; do not fabricate calibration from sparse labels.
5. Canonicalize entities before deduplication and cluster analysis so cross-source disagreement compares the same subject rather than provider-specific names.
6. Keep raw JSON editors available, but provide form-based editing paths for non-technical operation of common watch lists.
7. Add local HTTP-server regression tests for keyed adapters and generic structured-feed normalization so CI does not depend on public networks.
8. Add regression tests for outcome-derived calibration and entity-resolution effects on dedupe keys.

Remaining objective next steps after Layer 23:

- select actual commercial providers and encode provider-specific adapters only where a generic JSON mapping is insufficient;
- collect a real labeled-outcome corpus large enough to estimate calibration buckets per source, signal, horizon, and region;
- add probabilistic entity linking for multilingual source text instead of exact/contained alias matching;
- add UI validation widgets for structured-feed dot paths and preview extraction before saving a feed.

### Layer 24: free-tier provider rotation, quota accounting, SSRF hardening, and structured-feed preview

Layer 24 converts the forecasting source layer from a single-key adapter model into a provider-pool model. The intent is to keep the system usable when a free-tier provider is exhausted, temporarily throttled, or replaced by a second account with a separate token. This layer does not change the epistemic contract of forecasts: probability remains an explainable monitoring score calibrated by source evidence and optional outcomes, not an oracle for wars, market moves, or political crises.

Implemented in this layer:

1. Provider credential pools are now part of `forecasting.credentialPools`. A pool can read tokens from explicit environment variables, comma-separated environment lists, or a private token file referenced by an environment variable.
2. Local quota windows are persisted in `forecasting-source-state.json` as redacted credential usage. Minute, hour, day, and month counters can suppress one exhausted credential and rotate to the next configured credential in the same provider pool.
3. Existing keyed adapters now use the pool system where applicable: CoinGecko Demo/Pro, GitHub REST releases, OpenWeather alerts, Alpha Vantage, Open-Meteo customer API, and Finnhub.
4. New forecasting adapters were added for additional free/free-tier coverage:
   - Finnhub market quote watch via `FINNHUB_API_KEY` or a Finnhub credential pool;
   - Frankfurter keyless foreign-exchange rate watch;
   - CoinCap keyless crypto fallback watch.
5. Structured feeds now pass URL validation before fetch. HTTPS is required by default, an optional host allowlist is supported, and obvious localhost/private IP-literal targets are blocked unless private structured-feed hosts are explicitly enabled.
6. The Forecasts WebUI includes structured-feed preview/validation before saving, plus form controls for CoinCap crypto, Finnhub quote, and Frankfurter FX watch presets.
7. Entity resolution now includes conservative token-overlap linking after exact and contained alias matching. This helps merge provider text such as `Moldova cabinet` with aliases such as `Republic of Moldova cabinet` without pretending to solve full multilingual named-entity linking.
8. Service-worker cache is bumped to `manax-shell-v24` so browsers refresh the changed Forecasts PWA shell.
9. Regression tests cover credential rotation, private token-file parsing, structured-feed validation, host allowlists, token-overlap entity linking, CoinCap/Frankfurter normalization, and Finnhub credential sanitization.

#### Forecasting credentials and quota pools

Do not write provider tokens into JSON configuration or commit them into the repository. Store provider secrets in the runtime environment file configured by `runtime.envFile`, or in private token files whose paths are referenced by environment variables. A recommended layout is:

```bash
/home/manax_agent/htdocs/agent.manax.pro/.env
/home/manax_agent/htdocs/agent.manax.pro/secrets/coingecko-demo.keys
/home/manax_agent/htdocs/agent.manax.pro/secrets/alphavantage.keys
/home/manax_agent/htdocs/agent.manax.pro/secrets/finnhub.keys
```

Recommended permissions:

```bash
chmod 700 /home/manax_agent/htdocs/agent.manax.pro/secrets
chmod 600 /home/manax_agent/htdocs/agent.manax.pro/.env
chmod 600 /home/manax_agent/htdocs/agent.manax.pro/secrets/*.keys
```

Single-key environment variables supported by default:

```bash
OPEN_METEO_API_KEY=...
COINGECKO_DEMO_API_KEY=...
COINGECKO_PRO_API_KEY=...
GITHUB_TOKEN=...
OPENWEATHER_API_KEY=...
ALPHA_VANTAGE_API_KEY=...
FINNHUB_API_KEY=...
BLS_API_KEY=...
FRED_API_KEY=...
NVD_API_KEY=...
```

Multiple keys can be configured with suffixed variables, comma-separated list variables, or token-file variables:

```bash
COINGECKO_DEMO_API_KEY_2=...
COINGECKO_DEMO_API_KEYS=key_a,key_b,key_c
COINGECKO_DEMO_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/coingecko-demo.keys

ALPHA_VANTAGE_API_KEY_2=...
ALPHA_VANTAGE_API_KEYS=key_a,key_b
ALPHA_VANTAGE_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/alphavantage.keys

FINNHUB_API_KEY_2=...
FINNHUB_API_KEYS=key_a,key_b
FINNHUB_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/finnhub.keys

BLS_API_KEY_2=...
BLS_API_KEYS=key_a,key_b
BLS_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/bls.keys

FRED_API_KEY_2=...
FRED_API_KEYS=key_a,key_b
FRED_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/fred.keys

NVD_API_KEY_2=...
NVD_API_KEYS=key_a,key_b
NVD_API_KEYS_FILE=/home/manax_agent/htdocs/agent.manax.pro/secrets/nvd.keys
```

A token file accepts raw tokens or named tokens:

```text
# comments are ignored
primary=first-token-value
secondary=second-token-value
third-token-value
```

The default pools are intentionally conservative for free-tier use. Operators should adjust `minuteQuota`, `hourQuota`, `dayQuota`, and `monthQuota` to the current plan terms of each provider. A quota value of `0` means that Manax does not enforce that window locally; upstream HTTP 429/403 responses are still processed by source health and retry/backoff logic.

#### Structured-feed SSRF hardening

For production structured feeds, set `forecasting.structuredFeedAllowedHosts` and keep `forecasting.allowPrivateStructuredFeedHosts` as `false` unless the feed is explicitly served by a trusted internal service. Example:

```json
{
  "structuredFeedAllowedHosts": ["risk-api.example.com", ".trusted-provider.example"],
  "allowPrivateStructuredFeedHosts": false
}
```

The validator blocks non-HTTPS URLs by default, rejects obvious localhost/private IP-literal hosts, performs bounded DNS resolution for arbitrary hostnames, and rejects DNS answers that resolve to localhost, link-local, private, or unspecified addresses. DNS failures are surfaced as warnings so an operator can still save a host-allowlisted feed during transient resolver outages; production deployments should still prefer a positive host allowlist.

#### Additional free/free-tier watch examples

CoinCap crypto fallback preset:

```json
{
  "coinCapCryptoAssets": [
    { "id": "bitcoin", "symbol": "BTC", "vsCurrency": "usd" },
    { "id": "ethereum", "symbol": "ETH", "vsCurrency": "usd" }
  ]
}
```

Finnhub market quote preset:

```json
{
  "finnhubMarketSymbols": [
    { "symbol": "AAPL", "name": "Apple Inc.", "horizon": "24h" },
    { "symbol": "MSFT", "name": "Microsoft Corporation", "horizon": "24h" }
  ]
}
```

Frankfurter FX preset:

```json
{
  "currencyPairs": [
    { "base": "USD", "quote": "EUR", "name": "USD/EUR", "horizon": "24h" },
    { "base": "EUR", "quote": "MDL", "name": "EUR/MDL", "horizon": "24h" }
  ]
}
```

#### Layer 24 implementation plan

1. Keep keyless sources enabled by default only when their watch lists are explicitly configured, so a fresh installation does not create unnecessary public API traffic.
2. Model every keyed provider as a credential pool and never persist raw credentials in state, audit events, forecasts, or provenance.
3. Rotate credentials locally before issuing a request when a configured quota window is exhausted.
4. Keep upstream backoff separate from local credential quota accounting: a source can be globally cooled down even if a credential still has local quota.
5. Add provider-specific adapters only for providers with stable API semantics; keep generic structured feeds for deployment-specific commercial feeds.
6. Validate generic structured-feed URLs before saving and before fetching, because a browser-side preview alone is not a security boundary.
7. Add conservative entity-linking improvement without introducing opaque neural matching or unsupported language claims.
8. Cover new providers and security controls with local tests that do not require external network access.

Remaining objective next steps after Layer 24:

- add DNS-resolution-based SSRF protection with safe resolver policy if structured feeds are allowed to use arbitrary external hosts;
- add provider-specific adapters for whichever commercial feeds are actually selected and contracted;
- collect a sufficiently large labeled-outcome corpus per source/signal/horizon/region and use it to tune `forecasting-calibration.json`;
- replace token-overlap entity linking with a proper multilingual entity-linking backend only after choosing a model, language set, and evaluation corpus;
- add a richer structured-feed preview that fetches a sample payload and validates each configured dot path against actual JSON before saving.


#### Layer 25 public/free-source expansion

Layer 25 adds provider-specific adapters for a broader set of free or free-registration sources:

- `usgs_earthquake`: keyless USGS GeoJSON earthquake feeds for incident monitoring.
- `nws_alerts`: keyless National Weather Service active alerts, requiring a responsible `User-Agent`.
- `worldbank_indicator`: keyless World Bank Indicators API for macroeconomic and development series.
- `bls_labor`: Bureau of Labor Statistics public data API; optional `BLS_API_KEY` pool increases usable quota under the operator's plan.
- `fred_economic`: FRED economic series; requires a free `FRED_API_KEY` pool.
- `nvd_cve`: NVD CVE API; works without a key at lower quota and rotates optional `NVD_API_KEY` pool entries.
- `reliefweb_reports`: keyless ReliefWeb report search for humanitarian and crisis signals.
- `arxiv_research`: keyless arXiv Atom search for research and technology-trend signals.

All added keyed sources use the same credential-pool model as the market providers. Raw keys remain in environment variables, comma-separated environment lists, or private token files. State, forecasts, provenance, audit logs, and UI diagnostics store only non-secret credential IDs and quota counters.

Runtime preset examples:

```json
{
  "usgsEarthquakeFeeds": [
    { "name": "M4.5+ global earthquakes", "feedPath": "/earthquakes/feed/v1.0/summary/4.5_day.geojson", "minMagnitude": 4.5, "horizon": "24h", "maxItems": 20 }
  ],
  "nwsAlertRegions": [
    { "area": "CA", "name": "California active alerts", "userAgent": "Manax-AgentStack-LiveForecasting/1.1", "horizon": "24h", "maxItems": 20 }
  ],
  "worldBankIndicators": [
    { "country": "US", "indicator": "NY.GDP.MKTP.KD.ZG", "name": "US GDP growth", "horizon": "1y" }
  ],
  "blsSeries": [
    { "seriesId": "LNS14000000", "name": "US unemployment rate", "horizon": "1m" }
  ],
  "fredSeries": [
    { "seriesId": "UNRATE", "name": "US unemployment rate", "horizon": "1m" }
  ],
  "nvdQueries": [
    { "name": "OpenSSL CVEs", "keyword": "OpenSSL", "cvssMin": 7.0, "horizon": "7d", "maxResults": 20 }
  ],
  "reliefWebQueries": [
    { "name": "humanitarian conflict reports", "query": "conflict displacement humanitarian", "country": "", "horizon": "72h", "limit": 20 }
  ],
  "arxivQueries": [
    { "name": "LLM agents research", "searchQuery": "all:\"LLM agents\"", "horizon": "7d", "maxResults": 10 }
  ]
}
```

#### Layer 25 implementation plan

1. Keep the forecasting layer provider-neutral: source adapters normalize observations and never claim deterministic prediction for war, crisis, market, or technology outcomes.
2. Add high-value public institutional feeds before low-quality web feeds: weather alerts, earthquake incidents, macroeconomic indicators, labor-market series, CVE disclosures, humanitarian reports, and research metadata.
3. Keep quota rotation at the credential-pool layer so the same logic handles commercial keys, free-registration keys, and multiple accounts.
4. Add DNS-resolution SSRF checks for generic structured feeds while preserving explicit allowlists as the primary production boundary.
5. Expose new watch categories in the WebUI preset forms so operators do not need to hand-edit JSON for common public-source watches.
6. Keep all source-specific confidence/probability calculations explainable in the forecast rationale and provenance.
7. Cover the new source normalizers, DNS guard, secret redaction, and live structured-feed preview with network-free regression tests.

Remaining objective next steps after Layer 25:

- implement provider-specific adapters for the exact paid geopolitical, labor, weather-warning, and market feeds chosen for deployment contracts;
- collect a real labeled-outcome corpus by source/signal/horizon/region and use it to tune score calibration instead of relying on generic heuristics;
- add a production resolver with DNS rebinding protection at fetch time, not only at validation time, if arbitrary structured-feed hosts are allowed;
- add a real multilingual entity-linking backend only after choosing a model and building an evaluation corpus;
- add richer structured-feed preview UX, including payload history, schema diffing, and operator-friendly path suggestions for deeply nested commercial JSON feeds.

#### Layer 26 crypto-source expansion and fetch-time SSRF pinning

Layer 26 adds a larger set of free or free-tier crypto-market sources and moves structured-feed SSRF protection from validation-only checks to fetch-time DNS pinning.

New crypto-market adapters:

- `binance_crypto`: keyless Binance Spot 24-hour ticker samples for configured pairs such as `BTCUSDT` and `ETHUSDT`.
- `coinbase_crypto`: keyless Coinbase Exchange product statistics such as `BTC-USD` and `ETH-USD`.
- `kraken_crypto`: keyless Kraken public ticker samples such as `XBTUSD` and `ETHUSD`.
- `coinpaprika_crypto`: keyless CoinPaprika ticker samples by provider asset ID such as `btc-bitcoin`.
- `coinlore_crypto`: keyless CoinLore ticker samples by numeric asset ID such as `90` for Bitcoin.
- `defillama_crypto`: keyless DefiLlama current-price samples by coin ID such as `coingecko:bitcoin`.
- `cryptocompare_crypto`: optional keyed CryptoCompare full-price samples using the existing credential-pool and local quota accounting model.

These adapters do not predict pumps as guaranteed events. They emit explainable volatility, high-volume, high-trade-count, trend, and `pump_or_dump_watch` signals. The probability attached to these forecasts is a bounded market-watch score derived from recent price movement, quote volume, and trade count where available. It must be calibrated against real outcome labels before it is treated as a statistically meaningful probability.

CryptoCompare key storage follows the same rules as the earlier keyed providers:

```bash
export CRYPTOCOMPARE_API_KEY="..."
export CRYPTOCOMPARE_API_KEY_2="..."
export CRYPTOCOMPARE_API_KEYS="key-a,key-b,key-c"
export CRYPTOCOMPARE_API_KEYS_FILE="/opt/manax/secrets/cryptocompare.keys"
```

The file pointed to by `CRYPTOCOMPARE_API_KEYS_FILE` must be a private operator-controlled file. Put one key per line. Do not commit it. The application stores only redacted credential IDs and quota counters in its local state.

Runtime preset examples:

```json
{
  "binanceCryptoSymbols": [
    { "symbol": "BTCUSDT", "name": "Bitcoin/USDT", "horizon": "24h" }
  ],
  "coinbaseCryptoProducts": [
    { "symbol": "BTC-USD", "name": "Bitcoin/USD", "horizon": "24h" }
  ],
  "krakenCryptoPairs": [
    { "symbol": "XBTUSD", "name": "Bitcoin/USD", "horizon": "24h" }
  ],
  "coinPaprikaCryptoAssets": [
    { "id": "btc-bitcoin", "symbol": "BTC", "name": "Bitcoin", "quoteCurrency": "USD", "horizon": "24h" }
  ],
  "coinloreCryptoAssets": [
    { "id": "90", "symbol": "BTC", "name": "Bitcoin", "quoteCurrency": "USD", "horizon": "24h" }
  ],
  "defiLlamaCryptoCoins": [
    { "id": "coingecko:bitcoin", "symbol": "BTC", "name": "Bitcoin", "quoteCurrency": "USD", "horizon": "24h" }
  ],
  "cryptoCompareCryptoAssets": [
    { "symbol": "BTC", "name": "Bitcoin", "quoteCurrency": "USD", "horizon": "24h" }
  ]
}
```

Structured-feed fetch-time SSRF protection now uses the following policy when private structured-feed hosts are not explicitly allowed:

1. The URL is still validated before saving by scheme, allowlist, and DNS classification.
2. Each structured-feed HTTP request uses a dedicated transport that performs DNS lookup at dial time.
3. The dialer rejects loopback, private, link-local, multicast, and unspecified DNS answers before opening a socket.
4. The dialer connects to the resolved public IP directly, preventing a host from validating as public and later rebinding to a private address.
5. Environment HTTP proxies are disabled for the pinned structured-feed client so a proxy cannot bypass target-host DNS enforcement.

This protection is intentionally applied to arbitrary `structured_feed` endpoints. Provider-specific adapters still use fixed public provider origins and their own source policies.

#### Layer 26 implementation plan

1. Keep pump detection as a watch signal, not a claim of deterministic price prediction.
2. Add only sources with stable public API semantics or documented free/free-tier access, and keep the generic structured-feed adapter for deployment-specific providers.
3. Use existing quota accounting for keyed crypto sources and keep keyless sources under source-specific backoff policies.
4. Route arbitrary structured-feed fetches through fetch-time DNS pinning, not just validation-time checks.
5. Expose the new crypto watches in the WebUI form editor and runtime presets API.
6. Extend interaction/profile vocabularies so crypto-market, quota, exchange, and pump-watch discussions are logged as forecasting-related work.
7. Add network-free tests for crypto normalizers, CryptoCompare credential redaction, and fetch-time DNS-rebinding rejection.

Remaining objective next steps after Layer 26:

- build a real labeled crypto-outcome corpus for pump/dump/volatility outcomes by source, asset, exchange, horizon, and liquidity bucket;
- add order-book, funding-rate, liquidation, on-chain flow, and social-volume adapters only for specific providers with stable documented schemas;
- add a formal calibration report that shows Brier score, reliability curves, and bucket-level sample counts for crypto watch scores;
- add payload-history and schema-diff UX for structured-feed preview;
- add a multilingual entity-linking model only after there is an evaluation corpus and a measured false-merge budget.

#### Layer 27 exchange-source expansion and CoinMarketCap quota rotation

Layer 27 extends crypto-market forecasting ingestion with additional exchange and aggregator sources while keeping the existing safety boundary: the application emits explainable market-watch signals and does not claim deterministic pump prediction.

New source adapters:

- `okx_crypto`: keyless OKX public spot ticker samples by instrument ID such as `BTC-USDT`.
- `kucoin_crypto`: keyless KuCoin public 24-hour stats by spot symbol such as `BTC-USDT`.
- `bybit_crypto`: keyless Bybit V5 spot ticker snapshots by symbol such as `BTCUSDT`.
- `bitfinex_crypto`: keyless Bitfinex V2 public ticker arrays by symbol such as `tBTCUSD`.
- `bitstamp_crypto`: keyless Bitstamp public ticker samples by market symbol such as `btcusd`.
- `gateio_crypto`: keyless Gate.io public spot ticker samples by currency pair such as `BTC_USDT`.
- `mexc_crypto`: keyless MEXC public 24-hour ticker samples by spot pair such as `BTCUSDT`.
- `coinmarketcap_crypto`: optional keyed CoinMarketCap latest quote samples with credential-pool rotation and local quota accounting.

CoinMarketCap key storage follows the existing credential-pool model:

```bash
export COINMARKETCAP_API_KEY="..."
export COINMARKETCAP_API_KEY_2="..."
export COINMARKETCAP_API_KEYS="key-a,key-b,key-c"
export COINMARKETCAP_API_KEYS_FILE="/opt/manax/secrets/coinmarketcap.keys"
```

The file pointed to by `COINMARKETCAP_API_KEYS_FILE` must be private and must not be committed. Put one API key per line. The application persists only redacted credential IDs and quota counters.

Runtime preset examples:

```json
{
  "okxCryptoSymbols": [
    { "symbol": "BTC-USDT", "name": "Bitcoin/USDT", "horizon": "24h" }
  ],
  "kuCoinCryptoSymbols": [
    { "symbol": "BTC-USDT", "name": "Bitcoin/USDT", "horizon": "24h" }
  ],
  "bybitCryptoSymbols": [
    { "symbol": "BTCUSDT", "name": "Bitcoin/USDT", "horizon": "24h" }
  ],
  "bitfinexCryptoSymbols": [
    { "symbol": "tBTCUSD", "name": "Bitcoin/USD", "horizon": "24h" }
  ],
  "bitstampCryptoSymbols": [
    { "symbol": "btcusd", "name": "Bitcoin/USD", "horizon": "24h" }
  ],
  "gateIOCryptoSymbols": [
    { "symbol": "BTC_USDT", "name": "Bitcoin/USDT", "horizon": "24h" }
  ],
  "mexcCryptoSymbols": [
    { "symbol": "BTCUSDT", "name": "Bitcoin/USDT", "horizon": "24h" }
  ],
  "coinMarketCapCryptoAssets": [
    { "symbol": "BTC", "name": "Bitcoin", "quoteCurrency": "USD", "horizon": "24h" }
  ]
}
```

All Layer 27 crypto adapters use the same normalized output model: source-specific provenance, dedupe keys, forecast review intervals, confidence score, and volatility/pump-watch signals. The confidence and probability values remain operational monitoring scores until calibrated with a real labeled crypto-outcome corpus.

#### Layer 27 implementation plan

1. Add only public or documented free/free-tier market-data sources with clear ticker semantics.
2. Keep source-specific adapters small and deterministic so each provider payload is normalized without provider leakage into the rest of the forecasting pipeline.
3. Reuse existing credential pools and quota accounting for keyed sources instead of adding special-case token code.
4. Keep secrets out of provenance, logs, state, and forecast payloads.
5. Expose every new watch type through the WebUI runtime preset form layer and through the JSON preset API.
6. Cover each new normalizer and the CoinMarketCap keyed request path with network-free tests.
7. Keep pump/dump detection as an explainable watch signal, not as a guaranteed price forecast.

Remaining objective next steps after Layer 27:

- build a real labeled crypto-outcome corpus for pump/dump/volatility outcomes by source, asset, exchange, horizon, liquidity bucket, and market regime;
- add order-book imbalance, funding-rate, open-interest, liquidation, on-chain flow, stablecoin-flow, and social-volume adapters for specific providers with stable documented schemas;
- add formal calibration reports with Brier score, reliability curves, expected calibration error, and bucket-level sample counts for every source/signal/horizon group;
- add payload-history and schema-diff UX for structured-feed preview and automatic suggestions for dot paths;
- add multilingual entity-linking only after there is an evaluation corpus and a measured false-merge budget.

#### Layer 28 derivatives, stablecoin-flow, TVL, and calibration reporting

Layer 28 extends crypto forecasting ingestion beyond spot tickers. The application still does not claim deterministic pump prediction. It now collects additional market-structure signals that are relevant for explainable pump, dump, volatility, liquidity, and depeg watch records.

New source adapters:

- `binance_futures`: keyless Binance USD-M Futures market-structure samples using order-book depth, open interest, premium/funding metadata, and recent public force-order data when available.
- `bybit_derivatives`: keyless Bybit V5 derivatives ticker and order-book samples for USDT/USDC/inverse perpetual markets.
- `okx_derivatives`: keyless OKX public-data and market-data samples for funding rate, open interest, and order-book imbalance by instrument ID.
- `defillama_stablecoin`: keyless DefiLlama stablecoin supply, price, peg, and chain-flow watches.
- `defillama_tvl`: keyless DefiLlama protocol TVL watches for liquidity-flow and market-regime monitoring.

These adapters emit additional normalized signals:

- `derivatives_watch` for instruments with funding, open interest, order-book, or liquidation context;
- `order_book_bid_imbalance` and `order_book_ask_imbalance` when top-of-book liquidity is visibly skewed;
- `elevated_open_interest` when open interest is high enough to warrant manual review;
- `high_abs_funding` when absolute funding is elevated and may indicate crowded positioning;
- `liquidation_pressure` when recent force-order notional is material;
- `stablecoin_depeg_watch` when a stablecoin price deviates from the peg;
- `stablecoin_supply_watch` and `stablecoin_chain_flow_watch` for supply and chain-distribution monitoring;
- `defi_tvl_watch`, `tvl_growth_watch`, and `tvl_drawdown_watch` for protocol-liquidity monitoring.

Runtime preset examples:

```json
{
  "binanceFuturesSymbols": [
    { "symbol": "BTCUSDT", "name": "Bitcoin USD-M perpetual", "category": "", "horizon": "8h" }
  ],
  "bybitDerivativesSymbols": [
    { "symbol": "BTCUSDT", "name": "Bitcoin USDT perpetual", "category": "linear", "horizon": "8h" }
  ],
  "okxDerivativesInstruments": [
    { "symbol": "BTC-USDT-SWAP", "name": "Bitcoin USDT swap", "category": "SWAP", "horizon": "8h" }
  ],
  "defiLlamaStablecoins": [
    { "id": "1", "symbol": "USDT", "name": "Tether", "chain": "", "horizon": "24h" }
  ],
  "defiLlamaProtocols": [
    { "slug": "aave", "name": "Aave", "horizon": "24h" }
  ]
}
```

The Layer 28 adapters are keyless by default. Quota accounting and credential rotation still apply to keyed providers from earlier layers, including CoinGecko, CryptoCompare, CoinMarketCap, Finnhub, FRED, NVD, BLS, GitHub, OpenWeather, and Alpha Vantage. Keyless providers are controlled through source-specific retry, backoff, cooldown, and min-interval policies.

Layer 28 also adds a formal calibration report to the labeled-outcome API. `GET /manax/api/forecasting/outcomes` now returns:

- `summary`: the existing source/signal/horizon outcome summary;
- `calibration_report.total`: the number of labeled probabilistic records used in the report;
- `calibration_report.brier_score`: mean squared probability error;
- `calibration_report.expected_calibration_error`: weighted absolute calibration error across buckets;
- `calibration_report.buckets`: reliability buckets with sample count, mean probability, and observed event rate;
- `calibration_report.by_source`: per-source calibration reports.

The report intentionally skips unlabeled records and records without probability estimates. It is only meaningful after the operator has collected a real outcome corpus.

Layer 28 also fixes a WebUI/API timeout sizing issue: manual live-forecasting runs now count all source families, including public-source, exchange-source, derivatives, stablecoin, TVL, and structured-feed watches. Earlier layers counted only the original source subset, which could under-size manual-run timeouts after source expansion.

#### Layer 28 implementation plan

1. Keep spot tickers as one signal family and add derivatives, stablecoin-flow, protocol-liquidity, and liquidation-context signals as separate families.
2. Keep all new source adapters deterministic, network-timeout bounded, and keyless unless the provider explicitly requires a credential.
3. Reuse the existing provenance, dedupe, entity-resolution, source-health, and review-calendar pipeline instead of introducing parallel crypto-only state.
4. Emit conservative pump/dump watch scores from multiple weak signals rather than claiming an exact future market move.
5. Add formal calibration reporting so future labeled outcomes can expose overconfidence, underconfidence, and source-specific reliability.
6. Keep runtime presets compatible with both form-based WebUI editing and raw JSON editing.
7. Increase manual-run timeout sizing to reflect the full effective source count.

Remaining objective next steps after Layer 28:

- build a real labeled crypto-outcome corpus for pump/dump/volatility outcomes by source, asset, exchange, horizon, liquidity bucket, and market regime;
- add social-volume and developer-activity adapters only for providers with stable schemas and acceptable terms;
- add payload-history and schema-diff UX for structured-feed preview and automatic suggestions for dot paths;
- add multilingual entity-linking only after there is an evaluation corpus and measured false-merge budget.

#### Layer 29 crypto social, sentiment, DEX, and developer-activity intelligence

Layer 29 adds additional free and free-tier crypto intelligence sources and a dedicated `/manax/crypto` WebUI/PWA section. The feature is an explainable market-monitoring and forecast-scoring layer. It does not claim guaranteed pump prediction or trading advice.

New crypto source families:

- `coingecko_global`: CoinGecko `/global` aggregate market-cap, volume, and market-regime watch.
- `coingecko_trending`: CoinGecko `/search/trending` watch for coins that are attracting short-term attention.
- `dexscreener_boosts`: DEX Screener latest/top boosted-token watches.
- `geckoterminal_pool`: GeckoTerminal DEX pool liquidity, volume, reserve, and transaction watch.
- `alternative_fng`: Alternative.me Crypto Fear and Greed Index market-sentiment watch.
- `hackernews_social`: Hacker News Algolia query-volume watch for public developer and investor discussion.
- `github_activity`: GitHub repository metadata and recent commits as developer-activity context for protocols and infrastructure projects.

Runtime preset examples:

```json
{
  "coinGeckoGlobalWatches": [
    { "name": "Global crypto market", "quoteCurrency": "usd", "horizon": "24h" }
  ],
  "coinGeckoTrendingWatches": [
    { "name": "CoinGecko trending coins", "quoteCurrency": "usd", "horizon": "24h", "maxItems": 10 }
  ],
  "dexScreenerBoostWatches": [
    { "name": "DEX Screener latest boosts", "mode": "latest", "horizon": "24h", "maxItems": 10 },
    { "name": "DEX Screener top boosts", "mode": "top", "horizon": "24h", "maxItems": 10 }
  ],
  "geckoTerminalPools": [
    { "name": "Example DEX pool", "network": "eth", "poolAddress": "0x...", "horizon": "24h" }
  ],
  "alternativeFearGreedWatches": [
    { "name": "Crypto fear and greed", "horizon": "24h" }
  ],
  "hackerNewsQueries": [
    { "name": "Crypto developer discussion", "query": "bitcoin OR ethereum OR solana", "horizon": "24h", "maxHits": 20 }
  ],
  "githubActivityRepositories": [
    { "owner": "bitcoin", "name": "bitcoin", "displayName": "Bitcoin Core", "horizon": "7d" },
    { "owner": "ethereum", "name": "go-ethereum", "displayName": "Go Ethereum", "horizon": "7d" }
  ]
}
```

Credential and quota behavior:

- CoinGecko global and trending watches reuse the existing CoinGecko credential pools. Store keys in `COINGECKO_DEMO_API_KEY`, `COINGECKO_DEMO_API_KEY_2`, `COINGECKO_DEMO_API_KEY_3`, `COINGECKO_DEMO_API_KEYS`, `COINGECKO_DEMO_API_KEYS_FILE`, and the matching `COINGECKO_PRO_*` variables when a paid key is available.
- GitHub activity watches reuse `GITHUB_TOKEN`, `GITHUB_TOKEN_2`, `GITHUB_TOKEN_3`, `GITHUB_TOKENS`, and `GITHUB_TOKENS_FILE`.
- DEX Screener, GeckoTerminal, Alternative.me, and Hacker News Algolia are keyless in this layer. They are controlled through source-specific `sourcePolicies`, local cooldown, retry/backoff, and source-health state rather than credential rotation.
- The persisted quota state stores provider IDs, key indexes, windows, and counters. It does not write raw API keys or bearer tokens.

The dedicated `/manax/crypto` page filters the main forecast registry to crypto, derivatives, stablecoin, liquidity, DEX, sentiment, social-volume, and developer-activity forecasts. It shows aggregate source counts, active/review-due counts, per-forecast confidence, probability, evidence grade, rationale, source list, and provenance diagnostics. The page can also trigger a manual live-ingestion run through the existing authenticated forecasting API.

#### Layer 29 implementation plan

1. Keep crypto price prediction as an evidence aggregation problem rather than a deterministic prediction problem.
2. Add free/free-tier crypto signals that cover different weak evidence families: global market regime, trending attention, DEX promotion, DEX pool liquidity, market sentiment, developer discussion, and developer activity.
3. Reuse the existing source-health, quota, retry, backoff, provenance, deduplication, confidence, calibration, and review-calendar pipeline.
4. Route CoinGecko and GitHub activity through existing credential pools so free-tier keys can rotate when local quota windows are exhausted.
5. Keep keyless sources behind min-interval and cooldown policies, because they cannot rotate credentials when upstream rate limits are reached.
6. Add a dedicated WebUI/PWA section without duplicating the persisted data model. The crypto page is a filtered, explainable view over the authoritative forecast registry.
7. Keep tests network-free by validating normalizers, source counts, service-worker shell coverage, authenticated route behavior, and crypto dashboard filtering.

Remaining objective next steps after Layer 29:

- collect a real labeled crypto-outcome corpus by asset, exchange, horizon, liquidity bucket, and market regime;
- add optional paid order-flow/on-chain/social providers only after selecting concrete providers, schemas, authentication models, and rate-limit policies;
- add payload-history and schema-diff UX for structured-feed preview;
- add multilingual entity linking only after evaluation data and a measured false-merge budget exist.

#### Layer 30 crypto microstructure, network-pressure, and quota-aware market-history intelligence

Layer 30 expands the dedicated `/manax/crypto` forecasting view with additional free and free-tier crypto-market evidence. It still treats crypto price and pump detection as an explainable risk-monitoring problem, not as guaranteed prediction or trading advice.

New crypto source families:

- `binance_depth`: Binance Spot order-book depth snapshots for bid/ask notional imbalance, immediate liquidity skew, and short-horizon pressure scoring.
- `binance_klines`: Binance Spot kline windows for intraday momentum, volume expansion, and pump-or-dump watch signals.
- `kraken_ohlc`: Kraken public OHLC windows as an independent centralized-exchange momentum source.
- `okx_candles`: OKX public candle windows as an additional exchange-regime source.
- `coingecko_market_chart`: CoinGecko historical market chart samples for price, market-cap, and volume-window diagnostics. This source reuses the existing CoinGecko Demo/Pro credential pools and quota accounting.
- `mempool_bitcoin`: mempool.space Bitcoin fee-pressure watch for network congestion and short-term settlement stress.
- `etherscan_gas`: Etherscan gas-oracle watch for Ethereum gas pressure, base-fee stress, and execution-cost risk. This source supports API-key rotation through an Etherscan credential pool.

Runtime preset examples:

```json
{
  "binanceDepthSymbols": [
    { "symbol": "BTCUSDT", "name": "Bitcoin/USDT order book", "horizon": "1h" }
  ],
  "binanceKlineSymbols": [
    { "symbol": "BTCUSDT", "name": "Bitcoin/USDT candles", "horizon": "24h" }
  ],
  "krakenOHLCPairs": [
    { "symbol": "XBTUSD", "name": "Bitcoin/USD OHLC", "horizon": "24h" }
  ],
  "okxCandleSymbols": [
    { "symbol": "BTC-USDT", "name": "Bitcoin/USDT OKX candles", "horizon": "24h" }
  ],
  "coinGeckoMarketChartAssets": [
    { "id": "bitcoin", "symbol": "BTC", "name": "Bitcoin market chart", "quoteCurrency": "usd", "horizon": "24h" }
  ],
  "mempoolBitcoinWatches": [
    { "name": "Bitcoin fee pressure", "horizon": "6h" }
  ],
  "etherscanGasWatches": [
    { "name": "Ethereum gas pressure", "chainID": "1", "horizon": "6h" }
  ]
}
```

Credential and quota behavior:

- Binance Spot, Kraken, OKX, and mempool.space sources are keyless in this layer and are governed by `sourcePolicies`, retry/backoff, local source-health cooldown, and persisted request counters.
- CoinGecko market-chart watches reuse `COINGECKO_DEMO_API_KEY`, `COINGECKO_DEMO_API_KEY_2`, `COINGECKO_DEMO_API_KEY_3`, `COINGECKO_DEMO_API_KEYS`, `COINGECKO_DEMO_API_KEYS_FILE`, and matching `COINGECKO_PRO_*` variables when available.
- Etherscan gas watches use `ETHERSCAN_API_KEY`, `ETHERSCAN_API_KEY_2`, `ETHERSCAN_API_KEY_3`, `ETHERSCAN_API_KEYS`, and `ETHERSCAN_API_KEYS_FILE`. The selected key is sent as a query parameter to Etherscan but is redacted from provenance, logs, and persisted source-health state.
- The example configuration includes conservative default policy entries for all new sources and an `etherscan_gas` credential pool. Operators should keep secret values in process environment variables or private key-list files referenced by `*_KEYS_FILE`, not in public JSON config.

The `/manax/crypto` page now includes these microstructure and network-pressure sources through the same crypto forecast API. Each forecast exposes confidence, probability, evidence grade, source list, rationale, signals, and provenance so the UI can explain whether a score came from order-book imbalance, candle momentum, historical market-chart movement, Bitcoin fee pressure, or Ethereum gas pressure.

#### Layer 30 implementation plan

1. Add crypto evidence types that are closer to market microstructure than simple price ticks: order-book imbalance, candle momentum, market-history windows, Bitcoin fee pressure, and Ethereum gas pressure.
2. Keep keyless public sources under source-specific pacing because they cannot rotate credentials; route keyed CoinGecko and Etherscan calls through existing quota-aware credential selection.
3. Normalize all providers into the existing observation and forecast model so calibration, deduplication, review scheduling, WebUI explainability, and provenance tracking remain uniform.
4. Redact query-string secrets before writing provenance or logs.
5. Extend runtime presets, status diagnostics, config examples, README guidance, and regression tests without introducing live-network tests.

Remaining objective next steps after Layer 30:

- collect a real labeled crypto-outcome corpus by asset, exchange, horizon, liquidity bucket, microstructure regime, funding regime, network-fee regime, and market-cap bucket;
- add optional paid order-flow, on-chain, wallet-flow, liquidation-feed, and social-firehose providers only after concrete API contracts and rate-limit policies are selected;
- add payload-history and schema-diff UX for structured-feed preview;
- add formal crypto calibration reports in WebUI with Brier score, ECE, reliability curves, and bucket sample counts;
- add multilingual entity linking only after an evaluation corpus and false-merge budget exist.

#### Layer 31 crypto trade-flow, free-source candle coverage, and calibration UI

Layer 31 adds four additional no-key public crypto market-data families to the forecasting pipeline:

- `binanceAggTradeSymbols` uses Binance aggregate trades for recent taker-flow pressure and burst-watch evidence.
- `okxTradeSymbols` uses OKX recent public trades for cross-exchange trade-flow pressure.
- `kuCoinCandleSymbols` uses KuCoin public spot candles for momentum and volume-window evidence.
- `bybitKlineSymbols` uses Bybit V5 public klines for spot or derivatives candle evidence, with `category` defaulting to `spot`.

These sources are not treated as a price oracle. They emit bounded watch scores with explicit rationale, source provenance, and confidence/probability diagnostics. Free-source quotas remain controlled by the existing `sourcePolicies` and persisted `source_health` state. Keyed providers continue to use `credentialPools`; if a pool has multiple keys from direct environment variables, comma-separated list variables, or token files, the ingestor rotates to a locally available credential when one key is exhausted or cooling down.

Example runtime preset fragment:

```json
{
  "binanceAggTradeSymbols": [
    { "symbol": "BTCUSDT", "name": "BTC/USDT aggregate trades", "horizon": "2h" }
  ],
  "okxTradeSymbols": [
    { "symbol": "BTC-USDT", "name": "BTC/USDT OKX trades", "horizon": "2h" }
  ],
  "kuCoinCandleSymbols": [
    { "symbol": "BTC-USDT", "name": "BTC/USDT KuCoin candles", "horizon": "24h" }
  ],
  "bybitKlineSymbols": [
    { "symbol": "BTCUSDT", "name": "BTC/USDT Bybit klines", "category": "spot", "horizon": "24h" }
  ]
}
```

The dedicated `/manax/crypto` PWA section now also renders formal calibration diagnostics from labeled outcomes: Brier score, expected calibration error, reliability buckets, and raw calibration payload. These metrics are only meaningful after the operator has collected a real labeled outcome corpus; Manax does not fabricate outcomes.

Structured-feed preview now returns a redacted sample fingerprint, bounded schema paths, and suggested dot paths for title, summary, subject, URL, probability, confidence, and publication time. This improves payload inspection without saving upstream secrets or unbounded payloads.

Remaining objective next steps after Layer 31:

| Improvement | Benefit | Risk |
|---|---:|---:|
| Real labeled crypto-outcome corpus by asset/exchange/horizon/liquidity/regime/network-fee-regime | high | medium |
| Paid order-flow, wallet-flow, liquidation, and social-firehose adapters after specific provider selection | high | medium |
| Persistent payload-history and schema-diff storage for structured-feed previews | medium | medium |
| Multilingual entity linking only after an evaluation corpus and a defined false-merge budget | high | high |

#### Layer 32 structured-feed history, conservative entity-linking evaluation, and tickets PWA

Layer 32 adds durable diagnostics for structured-feed preview, a conservative multilingual entity-linking safety harness, and a dedicated `/manax/tickets` PWA section for travel, cinema, theatre, museum, exhibition, and public-event ticket workflows.

Structured-feed preview persistence:

- `forecasting.structuredFeedPreviewHistoryFile` stores bounded preview entries in a private JSON file with `0600` permissions under a `0700` directory.
- Each entry stores the feed name, source kind, sanitized endpoint, HTTP status, validation result, item count, normalized-count estimate, redacted sample fingerprint, bounded schema paths, suggested dot paths, path checks, and live error text.
- The ingestor computes `schemaDiff` against the previous preview for the same feed key, including added and removed schema paths. This lets operators detect upstream JSON shape drift before a production mapping silently stops extracting the intended fields.
- The authenticated API route `/manax/api/forecasting/structured-feed/history` returns the current history document for WebUI inspection and debugging.

Multilingual entity-linking safety:

- `forecasting.entityLinking.enabled` enables a deterministic high-precision multilingual alias layer for stable entities such as major crypto assets and frequently watched regions.
- `forecasting.entityLinking.evaluationFile` stores the latest entity-linking report.
- `forecasting.entityLinking.falseMergeBudget` defines the maximum accepted false-merge rate. The default is intentionally low because false merges corrupt deduplication, clustering, calibration, and provenance.
- `forecasting.entityLinking.minScore` is reserved for future model-backed linking. Layer 32 does not load a neural linker because a model without an evaluation corpus and false-merge budget would be less safe than conservative aliases.
- The resolver now preserves Unicode letters and digits during entity normalization, so Cyrillic, Han, Arabic, Japanese, and diacritic-bearing Latin aliases are no longer destroyed by ASCII-only tokenization.

Ticketing and booking handoff:

- `ticketing.enabled` serves the dedicated `/manax/tickets` page and `/manax/api/tickets` endpoint.
- `ticketing.workspaceFile` stores user ticket and travel search intents in a private local JSON workspace.
- `ticketing.maxItems` bounds accidental workspace growth.
- The tickets page supports flight, train, bus, cinema, theatre, museum, and generic event categories. It stores origin, destination, location, dates, attendee/passenger count, budget, currency, and notes.
- Provider links are generated as explicit user-confirmed handoff links. The application does not automate payment, seat reservation, CAPTCHA bypass, account login, or scraping of providers whose terms do not allow automated access.
- Flight handoff includes Amadeus documentation and common flight-search surfaces. Train and bus handoff includes major European/Russian search surfaces where the user must complete checkout directly. Event and venue handoff includes Ticketmaster/Eventbrite/Yandex Afisha/OpenTripMap-style discovery paths where relevant.

Example ticketing configuration:

```json
{
  "ticketing": {
    "enabled": true,
    "workspaceFile": "/home/manax_agent/htdocs/agent.manax.pro/runtime/logs/ticketing-workspace.json",
    "maxItems": 1000
  }
}
```

Example forecasting diagnostics configuration:

```json
{
  "forecasting": {
    "structuredFeedPreviewHistoryFile": "/home/manax_agent/htdocs/agent.manax.pro/runtime/logs/forecasting-structured-preview-history.json",
    "maxStructuredFeedPreviewHistory": 200,
    "entityLinking": {
      "enabled": true,
      "evaluationFile": "/home/manax_agent/htdocs/agent.manax.pro/runtime/logs/forecasting-entity-linking-evaluation.json",
      "falseMergeBudget": 0.02,
      "minScore": 0.82
    }
  }
}
```

Layer 32 implementation plan:

1. Persist structured-feed preview diagnostics without storing unbounded payloads or secrets.
2. Diff schema paths between consecutive previews for the same feed so upstream contract drift becomes visible in the WebUI/API.
3. Add conservative multilingual aliases only where false-merge risk is low and create an evaluation report instead of pretending that an unvalidated model is production-safe.
4. Keep ticket purchase workflows as explicit handoffs because payment and booking actions require user confirmation, provider agreements, and compliance with each provider's terms.
5. Add a dedicated tickets PWA section that can be used as a personal secretary workspace for planned trips, cinema visits, theatre events, museums, and exhibitions.
6. Preserve the existing audit, authentication, PWA shell, local-file privacy, and quota-aware forecasting behavior.

Remaining objective next steps after Layer 32:

| Improvement | Benefit | Risk |
|---|---:|---:|
| Provider-specific live ticket adapters after selecting exact APIs, commercial terms, and credentials | high | medium |
| Legal review before any scraping-based ticket availability or price collector | high | high |
| Real multilingual entity-linking corpus with measured false-merge budget per language and domain | high | high |
| Model-backed entity linking only after the corpus above exists | high | high |
| Tickets price-watch alerts integrated with the assistant plan/reminder board | medium | medium |

### Layer 46 ontology dossier, weighted claim graph, no-code graph search, and test runner

Layer 46 extends the local People Memory and Knowledge Graph pipeline with review-first ontology claims, a high-density entity dossier API/UI section, claim projection into the weighted private graph, beginner-friendly graph search fallback behavior, and one-command test runners.

Implemented changes:

- `people.OntologyClaim` stores generic typed properties that do not justify another first-class struct: identity, relationship, lifecycle, organization, communication, preference, capability, governance, risk, and plan claims.
- `people.BuildExpandedOntologySchema` returns a versioned ontology schema for persons, companies, organizations, institutions, communities, and government bodies, including field specifications and graph relation specifications.
- `people.ExtractOntologyCandidates` adds deterministic, conservative extraction for explicitly labeled age, role, importance, state, messenger, affiliation, skill, and follow-up statements. These values remain `needs_review` unless the operator verifies them.
- `people.BuildEntityDossierReport` produces WebUI-ready registry summaries with entity-kind counters, verification counters, claim-domain counters, field coverage, completeness ratios, missing high-value fields, review warnings, and bounded claim previews.
- `/manax/api/people/dossier` exposes the structured dossier with GET query parameters or a POST JSON query. The route is authenticated and emits an audit event.
- The People PWA page now exposes an `Entity ontology dossier` section and includes ontology claim counts and previews in entity cards.
- The Knowledge Graph now projects ontology claims as `ontology_claim` nodes connected by weighted `has_claim` edges. This preserves a reviewable multigraph representation instead of flattening all properties into one opaque note field.
- Natural graph-search hints now include skill, risk/success, and follow-up queries. If a beginner phrase such as `find skills` does not match literal labels, the search falls back to typed browsing for the inferred node/edge type instead of returning an empty result.
- The audit summary layer includes a dedicated `people_entity_dossier` explanation string for log viewers.
- The PWA service-worker cache was bumped to `manax-shell-v46` so browsers fetch the changed People UI shell.
- Additional unit and integration tests cover ontology extraction, dossier reporting, expanded schema, graph claim projection, no-code graph search fallback, and the authenticated dossier endpoint.

Run the full test/build gate with one command:

```bash
./Scripts/test_all.sh
```

On Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -p 1 -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Layer 46 risk boundaries:

- Claims extracted from conversations are candidates, not verified facts. Contact, reminder, provider, and calendar automation must continue to require explicit confirmation.
- The regex extractors are intentionally conservative and label-driven; expanding them into free-form inference would increase false positives.
- The graph remains local/private and deterministic. A future neural/entity-linking layer still requires a measured corpus, false-merge budget, and adjudication workflow before production use.

### Layer 47 automation readiness, guided graph search planning, log forensics, and profile insights

Layer 47 hardens the Layer 46 ontology/dossier work by adding preflight safety gates, richer label-driven ontology extraction, guided knowledge-graph search plans, log forensics, and profile-insight summaries. The changes are intentionally deterministic and local: they do not infer private facts from free-form text, do not send messages, do not write external calendars, and do not treat heuristic profile labels as psychological conclusions.

Implemented changes:

- `people.ExtractAdvancedOntologyCandidates` adds review-pending extraction for explicitly labeled preferred contact channels, ISO birthdays, social/profile references, entity-specific jurisdiction, market, entity type, and activity summary labels.
- `people.BuildEntityReadinessReport` computes action-level preflight gates for message sending, birthday reminders, calendar sync, graph projection, and reviewer queue triage.
- `/manax/api/people/dossier/readiness` exposes authenticated entity-readiness diagnostics for the People PWA.
- The People PWA now includes an `Automation readiness gates` panel so the operator can see why an entity is blocked before any contact, calendar, reminder, or export workflow uses it.
- `knowledgegraph.BuildGuidedSearchPlan` and `Store.GuidedSearch` turn beginner phrases such as `who can I contact`, `find birthdays`, `find risk signals`, or `find markets` into explicit graph search payloads with immediate results, facets, next-step buttons, and explanations.
- `/manax/api/knowledge/search-plan` exposes the guided graph plan; the Knowledge PWA has a `Guided search` action that applies the inferred node kind and predicate to the existing graph canvas.
- `manaxui.SummarizeLogForensics` adds deterministic diagnostics for errors, warning-dominant windows, route hotspots, and event-type hotspots over the currently loaded local audit-log window.
- `/manax/api/logs` now includes a `forensics` section, and the Logs PWA surfaces those issues in the summary header.
- `/manax/api/profile/insights` returns aggregate profile recommendations derived only from retained counters such as support friction, artifact-packaging intent, risk-management planning, and UI/UX skill labels.
- The Profile PWA now shows explainable recommendations separately from the raw profile JSON.
- The service-worker cache was bumped to `manax-shell-v47` so browsers refresh the People, Knowledge, Logs, and Profile shell changes.
- Regression tests cover advanced ontology extraction, readiness gates, guided graph search planning, log forensics, profile recommendations, authenticated readiness/search-plan routes, and the new log-forensics payload.

Run the complete local test/build gate with one command:

```bash
./Scripts/test_all.sh
```

On Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -p 1 -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Layer 47 risk boundaries:

- Readiness reports are preflight diagnostics, not authorization. Final outbound message sending, calendar writes, exports, and reminder creation still require an explicit operator action.
- Advanced extraction remains label-driven. It intentionally skips unnamed organization labels instead of creating placeholder entities that could pollute the graph or review queue.
- Guided graph search is deterministic phrase mapping plus existing graph search. It is not a general natural-language graph query engine and does not execute arbitrary Cypher.
- Log forensics are computed only over the retained, loaded local JSONL window. Absence of an issue is not proof that a failure did not occur outside that window.
- Profile insights are aggregate assistant-operation hints, not emotional profiling or medical/psychological inference.

### Layer 48 ontology-quality gates, graph-quality linting, and deterministic test runner hardening

Layer 48 adds local data-quality diagnostics above the ontology dossier and knowledge graph. The checks are deterministic and conservative: they identify inconsistencies, stale fields, privacy/export conflicts, graph-shape defects, and label-hygiene risks, but they do not verify external facts and do not authorize external actions.

Implemented changes:

- `people.BuildEntityQualityReport` checks selected entity dossier rows for sensitive export conflicts, rejected records with remaining permissions, stale age fields, unverified contact points, conflicting ontology claims, duplicate claim values, sparse non-person profiles, invalid imported email values, and invalid imported dates.
- `/manax/api/people/dossier/quality` exposes the entity-quality report through authenticated GET or POST queries, using the same kind/status/search filters as the dossier and readiness endpoints.
- The People PWA now includes an `Ontology data quality` panel and a one-click `Ontology quality` action beside the dossier/readiness controls.
- `knowledgegraph.BuildGraphQualityReport` validates graph projections for dangling endpoints, duplicate IDs, orphan nodes, raw contact-label leaks, incomplete ontology-claim nodes, missing weight components, out-of-range scores, and multigraph edges without context labels.
- `/manax/api/knowledge/quality` exposes the graph-quality report; the Knowledge PWA includes a `Graph quality` panel and `Quality report` button.
- The service-worker cache was bumped to `manax-shell-v48` so browsers refresh the People and Knowledge shell changes.
- `Scripts/test_all.sh` and `Scripts/test_all.ps1` run the full test suite before `go build ./cmd/manax-agent-stack`.
- Regression tests cover entity-quality blockers, sparse organization detection, graph label/endpoint linting, multigraph context linting, authenticated quality API routes, and the PWA quality controls.

Run the complete local test/build gate with one command:

```bash
./Scripts/test_all.sh
```

On Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -p 1 -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Layer 48 risk boundaries:

- Entity quality reports are review queues, not truth assertions. External verification and operator confirmation are still required for contacts, birthdays, legal identity, calendar sync, and message sending.
- Graph quality reports validate the local projection, not the real-world correctness of relationships.
- Invalid contact/date checks are mainly useful for imported or hand-edited snapshots. Normal store writes already discard invalid email/date values during normalization.
- The serialized test runner is slower than parallel `go test`, but it reduces nondeterministic resource contention for broad local gates.


### Layer 49 claim-level ontology adjudication and versioned people-workspace migration

Layer 49 closes the most important remaining gap in the ontology dossier: entity records could be reviewed as a whole, but individual extracted ontology claims still lacked a first-class approve/reject/edit workflow. The new layer adds claim-level adjudication, a bounded review queue, safe promotion of approved high-value claims into structured fields, and a versioned people-workspace migration report. The changes remain local and deterministic; they do not contact external providers and do not authorize outbound communication by themselves.

Implemented changes:

- `people.BuildClaimReviewQueue` returns a deterministic queue of review-pending, conflicting, automation-sensitive, verified, or rejected ontology claims with stable claim keys, reasons, and recommended next actions.
- `people.Store.ReviewOntologyClaim` applies claim-level `approve`, `reject`, and `edit` decisions atomically, appends an entity verification-history note, and can promote approved deterministic claims into first-class structured fields such as `age`, `important_dates.birthday`, `position`, `ontology_facets.skill`, `importance_to_user`, `current_state`, and organization profile fields.
- Duplicate ontology-claim normalization now preserves the strongest review status and highest confidence when the same claim value is observed more than once. This prevents a later review-pending duplicate from hiding an already verified claim.
- The people workspace schema is now versioned through `CurrentPeopleWorkspaceVersion`. Version 1 snapshots are migrated in memory to version 2 by backfilling claim review metadata such as timestamps, evidence counts, and default statuses.
- `people.BuildWorkspaceMigrationReport` exposes a dry-run migration explanation for operator review and tests.
- `/manax/api/people/dossier/claim-review` exposes authenticated GET queue retrieval and POST/PATCH claim adjudication.
- `/manax/api/people/migration` exposes the current people-workspace migration report.
- The People PWA now includes `Claim-level ontology review`, `Claim review queue`, and `Workspace migration` controls. Claim rows can be approved, rejected, or edited from the UI; approved rows can be promoted to structured fields while external actions remain separately gated.
- The service-worker cache was bumped to `manax-shell-v49` so browsers refresh the claim-review shell.
- `Scripts/test_all.sh` and `Scripts/test_all.ps1` now enumerate packages with `go list ./...`, run each package test with an explicit timeout, print the package currently under test, and then build `./cmd/manax-agent-stack`. This makes failures easier to localize than a single opaque `go test ./...` invocation.
- Regression tests cover claim-review queue prioritization, claim approval and structured promotion, duplicate-status preservation, migration planning, authenticated claim-review/migration routes, and People PWA controls.

Run the complete local test/build gate with one command:

```bash
./Scripts/test_all.sh
```

On Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
for package in $(go list ./...); do go test -timeout 180s "$package" || exit 1; done && go build ./cmd/manax-agent-stack
```

Layer 49 risk boundaries:

- Claim approval is a local trust decision, not proof that the claim is externally true.
- Promotion writes only deterministic, bounded, first-class fields and never sends messages, writes calendars, or contacts external providers.
- Claim keys are stable for normalized claim content. If an operator edits a claim, the resulting claim receives a new key by design.
- Workspace migration backfills review metadata but does not approve, reject, enrich, or delete factual content.

### Layer 50: visual claim editor, bulk adjudication, CI quality artifacts, and graph backend contingency

1. Replaced the claim-editing `prompt()` flow with a structured visual claim editor in the People PWA section. The editor exposes domain, field, value, sensitivity, and review status, then submits the same authenticated claim-review API used by automated tests.
2. Added bounded bulk claim adjudication through `/manax/api/people/dossier/claim-review/bulk`. Bulk operations support dry-run preview, explicit decision lists, queue-expanded approve/reject batches, row-level failures, promotion into safe structured fields, and verification-history audit notes.
3. Added CI-oriented quality artifacts through `/manax/api/quality/export` and the `quality-export` CLI command. The artifact can include People ontology quality and Knowledge Graph quality diagnostics in JSONL or JSON form and returns a non-zero CLI exit code when blocking quality findings are present.
4. Added `Scripts/export_quality_reports.sh` and `Scripts/export_quality_reports.ps1` for one-command generation of `artifacts/manax-quality-report.jsonl` from the configured local workspaces.
5. Added graph backend contingency planning through `/manax/api/knowledge/backend-plan`. The report compares embedded JSON, Kuzu CLI synchronization, GBrain/PGLite bridge usage, and external graph engines without downloading or mutating external systems.
6. Added a Graph Web UI backend-contingency panel and a People Web UI bulk-review preview panel so high-impact operations can be inspected before apply.
7. Added unit and integration tests for bulk claim review, quality artifact generation, backend contingency reports, authenticated API routes, and PWA controls.
8. Bumped the PWA cache to `manax-shell-v50`.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Generate the CI quality artifact with one command:

```bash
./Scripts/export_quality_reports.sh
```

Windows PowerShell:

```powershell
./Scripts/export_quality_reports.ps1
```

Equivalent test command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

### Layer 51: claim diff preview, signed quality artifacts, and graph migration matrix

Layer 51 addresses the remaining safe improvements from Layer 50 without inventing external corpora or unsafe provider writes. It adds operator-visible field-level claim diffs, optional detached HMAC signatures for CI quality artifacts, and a graph backend migration matrix that states required evidence and rollback gates instead of claiming unmeasured benchmark results.

Implemented changes:

1. Added `people.BuildOntologyClaimDiff` and `people.SummarizeOntologyClaimDiff` to produce stable field-level `Before -> After` diffs for ontology claim approval/edit workflows.
2. Extended single-claim and bulk-claim adjudication responses with `diff` rows so the Web UI and CI logs can show exactly which claim fields changed before an operation is applied.
3. Added a People PWA `Visual edited-claim diff` panel and kept the structured claim editor free of `prompt()` usage.
4. Added optional detached HMAC-SHA256 signatures for quality artifacts. The signing key is read from `MANAX_QUALITY_SIGNING_KEY` by scripts and CLI defaults, is never serialized, and produces a separate `.sig.json` metadata file when `--signature-out` or `--out` is supplied.
5. Added `qualitygate.VerifyDetachedSignature` for local verification of signed quality artifacts.
6. Added `knowledgegraph.BuildBackendMigrationMatrix`, which compares embedded JSON, Kuzu CLI snapshots, GBrain/PGLite companion usage, and external backends through acceptance gates, required evidence, and rollback triggers.
7. Added `/manax/api/knowledge/migration-matrix` and the Knowledge PWA `Graph migration matrix` panel.
8. Fixed a duplicated `/manax/api/people/dossier/claim-review/bulk` route dispatch in the Web UI handler.
9. Updated `Scripts/export_quality_reports.sh` and `Scripts/export_quality_reports.ps1` to generate detached signatures automatically when `MANAX_QUALITY_SIGNING_KEY` is set.
10. Bumped the PWA cache to `manax-shell-v51`.
11. Added unit and integration tests for field-level claim diffs, bulk preview diffs, signed artifact verification, graph migration matrix generation, authenticated migration-matrix route exposure, and quality-export signature flags.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Generate unsigned CI quality artifacts:

```bash
./Scripts/export_quality_reports.sh
```

Generate signed CI quality artifacts:

```bash
MANAX_QUALITY_SIGNING_KEY='replace-with-local-secret' ./Scripts/export_quality_reports.sh
```

Windows PowerShell signed export:

```powershell
$env:MANAX_QUALITY_SIGNING_KEY = 'replace-with-local-secret'
./Scripts/export_quality_reports.ps1
```

Layer 51 risk boundaries:

- HMAC signatures prove that a local process with the configured secret produced the artifact bytes. They are not public-key signatures and do not prove external factual correctness.
- The migration matrix is a planning artifact, not a benchmark report. Production migration still requires measured import duration, query latency, memory footprint, graph-quality parity, and rollback drills.
- Claim diffs describe local data mutations. They do not prove that a corrected value is externally true.

### Layer 52: public-key quality signatures, empirical graph benchmark, and side-by-side claim editing

Layer 52 implements the remaining safe improvements from Layer 51 without fabricating a labeled corpus and without enabling unsafe provider-backed writes. The layer adds public-key quality-artifact signatures, a bounded empirical benchmark for the embedded graph-search path, and a deeper side-by-side claim editor in the People PWA.

Implemented changes:

1. Added Ed25519 detached signatures for quality artifacts while preserving the existing HMAC-SHA256 mode for local shared-secret deployments.
2. Added `quality-keygen` to generate base64 Ed25519 key material for CI signing workflows.
3. Extended `quality-export` with `--signature-algorithm`, `--signing-key-env`, and `--public-key-out` support.
4. Updated `Scripts/export_quality_reports.sh` and `Scripts/export_quality_reports.ps1` so `MANAX_QUALITY_ED25519_PRIVATE_KEY` takes precedence over the legacy `MANAX_QUALITY_SIGNING_KEY` HMAC flow.
5. Added Ed25519 verification helpers and regression tests for public-key artifact verification and tamper detection.
6. Added `knowledgegraph.BuildEmpiricalBenchmarkReport` for bounded local measurements of the embedded JSON graph-search path.
7. Added `/manax/api/knowledge/benchmark` and the Knowledge PWA `Empirical graph benchmark` panel.
8. Added planning-only benchmark rows that explicitly mark Kuzu/external backend evidence gaps instead of presenting unmeasured numbers.
9. Replaced the shallow claim-diff preview with a side-by-side claim editor that shows current and edited claim values before apply.
10. Bumped the PWA cache to `manax-shell-v52`.
11. Added regression tests for Ed25519 signatures, graph benchmark reporting, authenticated benchmark routes, updated PWA controls, and new CLI flags.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Generate Ed25519 quality-signing keys:

```bash
./manax-agent-stack quality-keygen --out .secrets/manax-quality-ed25519.private --public-key-out artifacts/manax-quality-ed25519.public
```

Generate signed CI quality artifacts with Ed25519:

```bash
MANAX_QUALITY_ED25519_PRIVATE_KEY="$(cat .secrets/manax-quality-ed25519.private)" ./Scripts/export_quality_reports.sh
```

Generate signed CI quality artifacts with the legacy HMAC mode:

```bash
MANAX_QUALITY_SIGNING_KEY='replace-with-local-secret' ./Scripts/export_quality_reports.sh
```

Layer 52 risk boundaries:

- Ed25519 signatures prove artifact byte provenance for the matching public key. They do not prove that extracted claims are externally true.
- The graph benchmark measures only the embedded JSON path on the current machine and current workspace. Kuzu and external rows are evidence checklists until measured separately.
- The side-by-side claim editor improves operator review but does not replace external verification for sensitive personal data or provider-backed actions.

### Layer 53: claim validation, disposable Kuzu benchmark, and provenance verification

Layer 53 implements the remaining safe improvements from Layer 52 without fabricating a multilingual labeled corpus and without enabling provider-backed writes. The layer adds field-level validation before claim edits are applied, an optional disposable Kuzu benchmark runner, and a public-key provenance verification command for signed quality artifacts.

Implemented changes:

1. Added `people.BuildOntologyClaimValidationReport` for side-by-side claim validation before approve, reject, or edit operations are persisted.
2. Added validation findings for required claim fields, invalid birthday/date values, invalid age values, email-like contact values, weak social-profile references, sensitivity mismatches, and automation-sensitive verified claims without review notes.
3. Extended single and bulk claim-review responses with `validation` reports so Web UI and audit previews can show blockers and warnings before apply.
4. Added `/manax/api/people/dossier/claim-review/validate` and a People PWA `Validate selected edit` control.
5. Added `knowledgegraph.RunDisposableKuzuBenchmark`, which uses a temporary Kuzu snapshot and never replaces the embedded JSON authority graph.
6. Added `/manax/api/knowledge/kuzu/benchmark` and the Knowledge PWA `Disposable Kuzu benchmark` panel.
7. Added `qualitygate.VerifyArtifactSignature`, `TrustRoot`, and `ProvenancePolicy` for Ed25519 trust-root verification, key-rotation windows, digest checks, and explicit blocking findings.
8. Added `quality-verify` CLI support with `--artifact`, `--signature`, `--public-key`, `--trust-roots`, and `--require-trusted-root`.
9. Added `Scripts/verify_quality_reports.sh` and `Scripts/verify_quality_reports.ps1` for one-command signed quality-artifact verification.
10. Bumped the PWA cache to `manax-shell-v53`.
11. Added regression tests for claim validation, store-level validation rejection, trust-root signature verification, digest mismatch detection, disposable Kuzu benchmark skipping, authenticated Web UI routes, and CLI flag parsing.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Generate Ed25519 quality-signing keys:

```bash
./manax-agent-stack quality-keygen --out .secrets/manax-quality-ed25519.private --public-key-out artifacts/manax-quality-ed25519.public
```

Generate signed CI quality artifacts:

```bash
MANAX_QUALITY_ED25519_PRIVATE_KEY="$(cat .secrets/manax-quality-ed25519.private)" ./Scripts/export_quality_reports.sh
```

Verify signed CI quality artifacts with an explicit public key:

```bash
./Scripts/verify_quality_reports.sh
```

Verify signed CI quality artifacts through the raw CLI:

```bash
./manax-agent-stack quality-verify --artifact artifacts/manax-quality-report.jsonl --signature artifacts/manax-quality-report.jsonl.sig.json --public-key artifacts/manax-quality-ed25519.public
```

Verify with trust roots:

```bash
./manax-agent-stack quality-verify --artifact artifacts/manax-quality-report.jsonl --signature artifacts/manax-quality-report.jsonl.sig.json --trust-roots artifacts/manax-quality-trust-roots.json --require-trusted-root
```

Layer 53 risk boundaries:

- Claim validation blocks malformed local edits and warns about automation-sensitive fields. It does not prove that a claim is externally true.
- The disposable Kuzu benchmark is empirical only when a configured Kuzu CLI actually runs. A skipped or failed run is not performance evidence.
- Public-key provenance verification proves artifact-byte integrity and trust-root continuity. It does not validate the factual correctness of the artifact contents.

### Layer 54: editable ontology facts, provider-action policy, trust-root registry, and PWA E2E smoke

Layer 54 implements the next safe production layer around user-editable facts and provider-backed action readiness. It deliberately keeps external writes behind explicit local policy gates: verified local data, granted scopes, accepted deployment terms, an auth reference for external adapters, and an `APPLY` confirmation phrase.

Implemented changes:

1. Added `people.ApplyManualOntologyFact` for add/edit/delete of user-visible ontology facts.
2. Added `/manax/api/people/facts` and a People PWA `Manual fact editor` panel.
3. Added `people.BuildProviderActionResult`, `people.ProviderAction`, and persistent `provider_actions` history in the people workspace.
4. Added provider adapters `local_outbox`, `mailto`, `ics`, and `webhook` behind action/scope/terms/confirmation gates.
5. Added `/manax/api/people/provider-actions` and a People PWA `Provider-backed actions` panel.
6. Added `qualitygate.BuildTrustRootRegistryReport` and `/manax/api/quality/trust-roots` for trust-root hygiene and key-rotation review.
7. Added bounded synthetic-copy support to the disposable Kuzu benchmark request for larger local snapshots without mutating the authority graph.
8. Added browser-level optional Playwright PWA smoke scripts: `Scripts/pwa_e2e_playwright.mjs`, `Scripts/test_pwa_e2e.sh`, and `Scripts/test_pwa_e2e.ps1`.
9. Added golden claim-validation fixtures in `internal/people/testdata/claim_validation_golden.json`.
10. Bumped the PWA cache to `manax-shell-v54`.
11. Added regression tests for manual facts, provider-action gates, provider-action history, trust-root registry hygiene, synthetic Kuzu benchmark sizing, Web UI routes, and PWA controls.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Run the optional browser-level PWA smoke test against a running authenticated deployment:

```bash
MANAX_E2E_BASE_URL='https://your-manax-host.example' MANAX_E2E_PASSWORD='your-webui-password' ./Scripts/test_pwa_e2e.sh
```

Windows PowerShell:

```powershell
$env:MANAX_E2E_BASE_URL = 'https://your-manax-host.example'
$env:MANAX_E2E_PASSWORD = 'your-webui-password'
./Scripts/test_pwa_e2e.ps1
```

Layer 54 risk boundaries:

- `local_outbox`, `mailto`, and `ics` do not transmit data to external providers from the server. They produce auditable local payloads or browser/import handoff payloads.
- `webhook` is policy-gated and requires an endpoint, auth reference, scopes, terms acceptance, and `APPLY` confirmation; it is still a deployment-owned adapter boundary, not a built-in Gmail/Google/Microsoft write client.
- Manual fact edits improve user correction and deletion workflows, but they do not prove external factual truth.
- Synthetic Kuzu benchmark copies are stress-test data derived from the current snapshot; they are not representative of production graph topology unless validated against real workspace snapshots.

### Layer 55: provider-action audit previews, dispatch history, and persistent trust-root registry

Layer 55 hardens the Layer 54 provider-action and provenance workflows. It focuses on concrete defects and operator-visible safety controls rather than speculative integrations.

Implemented changes:

1. Added `people.ProviderActionAuditPreview` with a visual request-to-payload field diff, confirmation checklist, redacted sensitive values, and a normalized payload SHA-256 digest.
2. Added `audit_preview` to every provider-action result so the People PWA can show exactly what will be persisted or dispatched before `APPLY`.
3. Added provider-action dispatch status fields to persisted provider-action history: dispatch status, HTTP status code, endpoint host, bounded error, and dispatch timestamp.
4. Fixed the webhook adapter audit gap: after a webhook dispatch returns, `/manax/api/people/provider-actions` now updates the persisted action history from `prepared` to `sent` or `failed` as appropriate.
5. Added `qualitygate.TrustRootRegistryDocument` plus load/save/delete helpers for a persistent non-secret Ed25519 trust-root registry file.
6. Added `/manax/api/quality/trust-roots/registry` for authenticated load, save, and delete operations against the local registry under the private runtime log directory.
7. Extended the People PWA trust-root panel with editable current key ID, rotation window, and public-root JSON controls.
8. Extended the People PWA provider-action panel with a dedicated visual audit preview block.
9. Added deterministic log triage summaries to `/manax/api/logs` and the Logs PWA summary header, including failing routes, slow routes, auth failures, and direct recommendations.
10. Bumped the PWA cache to `manax-shell-v55`.
11. Added regression tests for provider-action audit preview redaction/digests, webhook dispatch history updates, trust-root registry persistence, authenticated registry routes, log triage, and PWA controls.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Layer 55 risk boundaries:

- The provider-action visual audit preview is a local safety gate. It is not a substitute for a provider OAuth consent screen.
- The webhook adapter remains a deployment-owned integration boundary. Manax validates local scopes, terms, confirmation, target data, and endpoint safety, but the external adapter must enforce provider-specific OAuth and provider terms.
- The persistent trust-root registry stores only public verification metadata. Private signing keys must remain outside the repository and outside the Web UI.

### Layer 56: guarded crypto operations, connector registry, and log-tail hardening

Layer 56 adds a crypto operations control plane without storing raw custody material. The implementation deliberately separates market intelligence from irreversible financial execution: Manax can register non-secret wallet metadata, exchange credential references, and policy-gated action plans, while live trade/wallet submission remains a deployment-owned adapter boundary.

Implemented changes:

1. Added `internal/cryptoops`, a non-secret crypto operations workspace for wallet metadata, exchange connector registrations, and buy/sell/swap/transfer/stake/unstake/smart-contract action records.
2. Added a custody policy that rejects raw seed phrases, mnemonics, private keys, exchange API secrets, and passphrases in WebUI/API request bodies. Use watch-only records, WalletConnect/session references, hardware-wallet references, or `env:NAME` secret references instead.
3. Added exchange connector descriptors for Binance, KuCoin, Upbit, Bybit, Garantex, Bitget, Crypto.com, Bitfinex, Kraken, HTX, btc-trade.com.ua, Qutrade, and Crexsoft. These are policy/adapter manifests, not direct live trading clients.
4. Added crypto operation gates for required scopes, terms acceptance, final confirmation, and the explicit `APPLY` phrase.
5. Added `/manax/api/crypto/policy`, `/manax/api/crypto/wallets`, `/manax/api/crypto/exchanges`, and `/manax/api/crypto/actions`.
6. Extended the Crypto PWA with wallet registry, exchange connector registry, action planner, audit preview, action history, connector matrix, and candlestick-style forecast diagnostics.
7. Added webhook handoff support for crypto action plans through the existing deployment-owned adapter dispatcher. The webhook receives a provider-neutral, non-secret payload only after local policy gates pass.
8. Added crypto operations status to `/manax/api/status`.
9. Fixed a log-tail bug in `TailJSONLines`: single-chunk tails were appended twice, which could duplicate log records in the WebUI.
10. Bumped the PWA cache to `manax-shell-v56`.
11. Added regression tests for raw-secret rejection, crypto policy gates, route authentication, crypto UI controls, and log-tail deduplication.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Layer 56 risk boundaries:

- The generic archive does not include direct live exchange trading or raw wallet signing clients. Direct live execution requires deployment-specific OAuth/API registration, regional compliance review, secret storage policy, withdrawal policy, and provider terms acceptance.
- The WebUI intentionally does not show private keys or seed phrases. It shows which wallet addresses and non-secret secret references are registered, and it allows deletion of local control links.
- Crypto action records are local plans or deployment-adapter handoffs. External adapters must independently verify price limits, nonce, chain ID, gas, ABI, withdrawal allowlists, slippage, sanctions/compliance constraints, and provider-specific terms.

### Layer 57: crypto allowlists, risk limits, and connector implementation contracts

Layer 57 hardens the crypto operations control plane added in Layer 56. It adds explicit non-dry-run safety boundaries that are useful even before deployment-owned live exchange adapters are connected.

Implemented changes:

1. Added recipient, contract, provider, and chain allowlists to the crypto workspace.
2. Added per-action, per-provider, per-chain, and per-asset risk limits with decimal `max_amount` and optional `max_slippage_bps` caps.
3. Added policy enforcement so non-dry-run transfers require an active recipient allowlist, contract-sensitive operations require an active contract allowlist, exchange operations require an active provider allowlist, and amount-bearing operations require a matching active risk limit.
4. Added normalized connector implementation specs for Binance, KuCoin, Upbit, Bybit, Garantex, Bitget, Crypto.com, Bitfinex, Kraken, HTX, btc-trade.com.ua, Qutrade, and Crexsoft. These specs define the adapter contract, credential references, endpoint families, scopes, and safety obligations without storing raw secrets.
5. Added connector readiness checks for registered exchange accounts.
6. Added `/manax/api/crypto/connectors`, `/manax/api/crypto/allowlists`, and `/manax/api/crypto/risk-limits`.
7. Extended the Crypto PWA with a connector implementation matrix, connector readiness JSON, allowlist editor, and risk-limit editor.
8. Fixed a duplicate `/manax/api/profile/insights` dispatch case in the WebUI router.
9. Bumped the PWA cache to `manax-shell-v57`.
10. Added regression tests for risk-limit enforcement, allowlist enforcement, connector specs, authenticated routes, and PWA controls.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Layer 57 risk boundaries:

- Manax still rejects raw seed phrases, private keys, exchange API secrets, and passphrases. Register `env:NAME` references, hardware-wallet/session references, or watch-only addresses instead.
- The connector implementation matrix is a deployment contract, not a universal built-in live trading client. Real submission must be performed by a separately deployed adapter that implements provider-specific signing, symbols, balances, fees, nonces, rate limits, regional eligibility, and terms.
- Non-dry-run actions are now intentionally stricter than Layer 56: they require allowlists and risk limits in addition to scopes, terms, confirmation, and `APPLY`.

### Layer 58: strategy lab, paper applications, and safer crypto automation boundaries

Layer 58 extends the crypto operations console with a strategy-development layer. It does not convert Manax into a custodial wallet or an autonomous live-trading bot. The layer deliberately keeps strategy design, paper application, manual approval, and deployment-adapter handoff separate so that high-risk financial operations stay behind explicit policy gates.

Implemented changes:

1. Added built-in strategy templates for conservative DCA/HODL allocation, guarded staking yield, risk-band rebalancing, and pump-risk watchlist research.
2. Added user-authored strategy storage with non-secret strategy metadata, evidence, readiness findings, progress percentage, confidence, rules, and risk profile.
3. Added strategy application previews for `paper`, `manual_approval`, and `adapter_handoff` modes.
4. Added local policy gates that block pump-risk strategies from live adapter handoff. Those strategies are treated as monitoring and risk-avoidance tools, not market-manipulation automation.
5. Added paper strategy application records with initialized PnL/drawdown/profit/loss counters for later external or simulated reporting.
6. Added `/manax/api/crypto/strategies` and `/manax/api/crypto/strategy-applications`.
7. Extended the Crypto PWA with a Strategy Lab section, strategy draft form, strategy catalog cards, evidence/rules/readiness disclosure, strategy application form, and application history.
8. Extended the crypto workspace schema with `strategies` and `strategy_applications` while preserving backward-compatible loading of older workspaces.
9. Bumped the PWA cache to `manax-shell-v58`.
10. Added regression tests for strategy catalog generation, raw-secret rejection, pump-risk live-handoff blocking, paper application persistence, authenticated routes, and PWA controls.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Layer 58 risk boundaries:

- Manax still rejects raw seed phrases, private keys, exchange API secrets, and passphrases. It stores only non-secret references and public metadata.
- Built-in and user-authored strategies are not profit guarantees. Confidence values are explainability metadata, not predictive certainty.
- `paper` applications are local records; `manual_approval` and `adapter_handoff` modes still require normal crypto action gates, allowlists, risk limits, scopes, terms, and explicit `APPLY` confirmation.
- Pump-risk strategy templates are blocked from live adapter handoff because automating around suspected pump dynamics is high-risk and can facilitate abusive market behavior.

### Layer 59: encrypted crypto vault, managed-custody inventory, and strategy execution ledger

Layer 59 strengthens the crypto operations console without turning the generic Manax archive into an unsafe custodial wallet or a hidden autonomous trading bot. It adds a deliberately narrow encrypted-secret ingress path, a non-secret custody inventory, and a strategy execution ledger for paper/manual/adapter-reported events.

Implemented changes:

1. Added an AES-256-GCM local encrypted crypto vault backed by `*.secrets.vault.json` next to the crypto workspace file.
2. Added `vault:secret_id` references in addition to `env:NAME` references for wallet and exchange connector records.
3. Added explicit secret import gates: `allow_secret_import=true`, `confirmed=true`, and confirmation phrase `STORE`.
4. Added `/manax/api/crypto/secrets` for authenticated secret inventory, encrypted import, and vault-entry deletion.
5. Added a Crypto PWA section named `Encrypted secret vault and managed custody inventory`. The UI accepts a secret value only in a password field, clears it after submission, and receives only a `vault:` reference plus non-secret fingerprints.
6. Added a non-secret inventory showing which wallets, exchanges, and adapter actions are bound to `env:` or `vault:` references. The inventory never returns plaintext secret values, ciphertext, or master keys.
7. Added strategy execution events and reports for paper-trading fills, manual approvals, adapter callbacks, and PnL deltas.
8. Added `/manax/api/crypto/strategy-events` for authenticated execution-event recording and PnL summary retrieval.
9. Extended the Crypto PWA with a `Strategy execution journal and PnL` section.
10. Bumped the PWA cache to `manax-shell-v59`.
11. Added regression tests for encrypted vault import, vault-backed wallet and exchange references, explicit STORE gates, strategy execution reports, authenticated routes, and UI controls.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Encrypted crypto vault usage:

```bash
export MANAX_CRYPTO_VAULT_MASTER_KEY='replace-with-a-long-local-random-secret-at-least-32-bytes'
./manax-agent-stack
```

Then open `/manax/crypto`, use `Encrypted secret vault and managed custody inventory`, type `STORE`, and use the returned `vault:secret_id` reference in wallet or exchange connector records.

Layer 59 risk boundaries:

- Normal wallet, exchange, action, strategy, and event APIs still reject accidental raw seed phrases, private keys, API secrets, and passphrases.
- The only plaintext ingress is the explicit encrypted-vault import path. The API never returns plaintext secrets after import.
- The master key is deployment-owned and provided by environment variable. If it is lost, vault contents cannot be decrypted by Manax.
- Direct live trading remains behind deployment-owned adapters. This layer improves custody inventory and strategy execution reporting; it does not implement provider-specific order signing inside the generic WebUI process.

### Layer 60: custody hygiene, live-exchange preflight, strategy governance, and wellness insights

Layer 60 adds safety-oriented controls around the crypto and wellbeing requests without pretending that a generic WebUI can safely become an unrestricted custodial exchange client. The direct-live path is implemented as a deterministic preflight gate, not as an automatic order sender. Provider-specific order submission still belongs in a hardened deployment adapter with provider documentation, regional compliance, nonce/rate-limit handling, symbol mapping, price controls, and monitored balances.

Implemented changes:

1. Added `internal/wellness`, a non-diagnostic insight engine that summarizes local activity rhythm, late-night activity, quiet gaps, and language-stress labels from audit metadata.
2. Added `/manax/wellness` and `/manax/api/wellness/insights` for a dedicated PWA wellbeing dashboard.
3. Added `Store.BuildSecretHygieneReport`, exposed through `/manax/api/crypto/secret-hygiene`, to find missing `env:` references, unresolved `vault:` bindings, duplicate vault fingerprints, and managed wallet/exchange counts without exposing plaintext or ciphertext.
4. Added `Store.BuildLiveExchangePreflight`, exposed through `/manax/api/crypto/live-preflight`, to validate direct live order intent before any deployment adapter is allowed to submit it.
5. Added a process kill switch for direct live exchange preflight: `MANAX_CRYPTO_ENABLE_DIRECT_LIVE=I_ACCEPT_DIRECT_LIVE_TRADING_RISK`.
6. Added local gates for live exchange preflight: active exchange account, provider allowlist, matching risk limit, scopes, terms, `APPLY`, positive amount, symbol, and limit-price validation for limit-like orders.
7. Added `BuildStrategyGovernanceReport`, exposed through `/manax/api/crypto/strategy-governance`, to summarize strategy modes, execution statuses, failed events, negative PnL events, and forbidden pump-risk live handoff attempts.
8. Added Crypto PWA sections for custody hygiene, live-exchange preflight, and strategy governance.
9. Bumped the PWA cache to `manax-shell-v60` and added `/manax/wellness` to the offline shell.
10. Added regression tests for wellness insights, secret hygiene, live preflight, strategy governance, authenticated routes, and PWA controls.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Direct live preflight kill switch:

```bash
export MANAX_CRYPTO_ENABLE_DIRECT_LIVE='I_ACCEPT_DIRECT_LIVE_TRADING_RISK'
./manax-agent-stack
```

Layer 60 risk boundaries:

- The wellness dashboard is non-diagnostic. It does not infer medical conditions, substance use, psychiatric status, or prescribe treatment.
- The crypto vault still never returns plaintext seed phrases, private keys, API secrets, passphrases, or ciphertext through the WebUI.
- Direct-live exchange support is a preflight and policy gate. It does not sign or submit orders by itself.
- Real exchange submission should be implemented in a deployment-owned adapter that can keep provider SDKs, regional policy, symbol metadata, balances, fees, nonce handling, rate limits, and order-state reconciliation current.

### Layer 61: exchange order-intent staging and adapter-governance boundary

Layer 61 adds a safer intermediate layer between the Crypto PWA and deployment-owned exchange adapters. It does not turn the generic archive into a universal exchange robot. Instead, it creates a provider-neutral, no-secret order-intent record that can be reviewed, audited, and handed to a hardened server-side adapter only after local gates pass.

Implemented changes:

1. Added `ProviderExecutionProfile` records for Binance, KuCoin, Upbit, Bybit, Garantex, Bitget, Crypto.com, Bitfinex, Kraken, HTX, BTC Trade UA, Qutrade, and Crexsoft.
2. Added provider-specific execution-profile metadata: signing family, nonce/timestamp policy, symbol-mapping policy, required credential references, required scopes, sandbox availability, and adapter-side operational checks.
3. Added `ExchangeOrderIntentRequest`, `ExchangeOrderIntentReport`, and `ExchangeOrderIntentRecord` to persist deterministic, no-secret order-intent reviews.
4. Added `Store.PlanExchangeOrderIntent`, which validates and optionally persists buy/sell intents without signing or submitting anything externally.
5. Reused the Layer 60 live-preflight gates inside order-intent staging: active exchange account, provider allowlist, matching risk limit, scopes, terms, confirmation phrase, amount, symbol, slippage, and limit-price checks.
6. Added raw-secret rejection for order-intent requests so seed phrases, private keys, API secrets, passphrases, and bearer-token-like payloads cannot be stored accidentally in the intent ledger.
7. Added `/manax/api/crypto/order-intents` for authenticated listing, preview, and prepared-intent persistence.
8. Added the Crypto PWA section `Exchange order intent staging`, with preview and record controls plus provider execution-profile inspection.
9. Extended the crypto workspace summary with `exchange_order_intents` and persisted prepared intents in the local workspace file.
10. Bumped the PWA cache to `manax-shell-v61` so browsers refresh the changed Crypto shell.
11. Added regression tests for provider profile coverage, order-intent persistence gates, raw-secret rejection, dry-run behavior, authenticated route mounting, and UI markers.

Run all tests and the production build with one command:

```bash
./Scripts/test_all.sh
```

Windows PowerShell:

```powershell
./Scripts/test_all.ps1
```

Equivalent raw command:

```bash
go test -timeout 180s ./... && go build ./cmd/manax-agent-stack
```

Layer 61 risk boundaries:

- The new API records only a local intent and a policy report. It does not sign, submit, cancel, amend, or broadcast orders.
- Browser JavaScript still never owns API secrets, seed phrases, private keys, passphrases, nonce state, balance checks, or exchange rate-limit state.
- Provider-specific live clients must remain deployment-owned server-side adapters because they require current exchange contracts, KYC/region policy, symbol metadata, fees, balances, nonce serialization, rate limits, and order reconciliation.
- Prepared intents are not trading recommendations, not profit guarantees, and not authorization to bypass provider terms or local laws.

## Layer 62: order-intent lifecycle governance

Layer 62 adds an explicit lifecycle boundary for persisted exchange order intents. Layer 61 could prepare and persist an intent, but the local ledger had no first-class way to disable, reject, expire, mark externally executed, delete, or summarize those records after operator review. That made stale prepared orders harder to detect and made deployment-adapter reconciliation less auditable.

Implemented changes:

1. Added order-intent lifecycle statuses: `disabled`, `rejected`, `expired`, and `externally_executed`.
2. Added `ExchangeOrderIntentStatusUpdate` with `confirmed=true` and `confirmation_phrase=APPLY` requirements.
3. Added non-secret lifecycle fields to `ExchangeOrderIntentRecord`: `external_reference`, `status_reason`, `status_actor`, and `status_changed_at`.
4. Added `BuildExchangeOrderIntentGovernanceReport` to count records by status, provider, and symbol, detect stale prepared intents, and detect duplicate payload digests.
5. Extended `/manax/api/crypto/order-intents`:
   - `GET` now returns `exchange_order_intent_governance`.
   - `PATCH` updates lifecycle status after APPLY confirmation.
   - `DELETE` removes a local intent record by ID.
6. Extended the Crypto PWA with order-intent lifecycle controls and a governance panel.

This layer still does not sign, submit, cancel, amend, or broadcast exchange orders. Live submission remains a deployment-owned adapter responsibility because exchange-specific signing, nonce serialization, rate limits, balances, fee schedules, KYC/region policy, withdrawal policy, and reconciliation cannot be safely collapsed into a generic browser or local-template client.

Validation run:

```bash
go test ./...
go build -o /tmp/manax-agent-stack-layer62-build ./cmd/manax-agent-stack
```

## Layer 63: graph correction overlay and import-safety hardening

Layer 63 adds rebuild-safe Knowledge Graph corrections and fixes a concrete import-path mutex defect in the graph store. The goal is to let the operator correct graph presentation without losing edits during automatic people-memory rebuilds, while still preserving the people workspace as the source-of-truth for factual corrections.

Implemented changes:

1. Fixed `Store.ImportSnapshot` in `internal/knowledgegraph/store.go` by removing the duplicate `defer s.mu.Unlock()` path that could trigger `fatal error: sync: unlock of unlocked mutex` after successful imports.
2. Added `GraphCorrection` and `GraphCorrectionReport` in `internal/knowledgegraph/layer63.go`.
3. Added rebuild-safe correction operations for node/edge `upsert` and node/edge `delete` tombstones.
4. Added confirmation gating for graph edits: corrections require `confirmed=true` and `confirmation_phrase=APPLY`.
5. Added credential-like text rejection for correction labels, reasons, attributes, and edge metadata.
6. Extended `knowledgegraph.Workspace` with `corrections` and included correction governance in `Workspace.Summary()`.
7. Preserved correction overlays across `RebuildFromPeople` and applied overlays during trusted graph snapshot imports.
8. Added `/manax/api/knowledge/corrections` with authenticated `GET`, `POST`/`PUT`, and `DELETE` support.
9. Extended the Knowledge Graph PWA with a `Graph correction overlay` panel, correction apply/delete controls, and correction governance JSON.
10. Added regression tests for correction persistence across rebuilds, confirmation enforcement, secret-hygiene rejection, delete tombstone behavior, import safety, API routing, and UI markers.

The correction overlay is intentionally not a hidden inference layer. It is an operator-owned review layer for explicit graph presentation fixes. If a fact itself is wrong, edit the underlying people-memory record instead so future projections, exports, and quality gates converge on the corrected source data.

Validation run:

```bash
go test -timeout 60s ./...
go build -o /tmp/manax-agent-stack-layer63-build ./cmd/manax-agent-stack
```

## Layer 64: Knowledge Graph effective-view diff and provenance review

Layer 64 adds the review panel identified as the next objective layer after the correction overlay. Layer 63 made corrections rebuild-safe, but the UI still mostly showed a form and raw JSON. This layer adds a deterministic review chain so an operator can inspect how each correction changes the graph before Kuzu sync, export, or downstream use.

Implemented changes:

1. Added `EffectiveGraphReview` and `EffectiveGraphReviewStep` in `internal/knowledgegraph/layer64.go`.
2. Added deterministic change kinds for graph correction impact: `node_added`, `node_replaced`, `node_deleted`, `edge_added`, `edge_replaced`, `edge_deleted`, and `unresolved`.
3. Extended `GraphCorrection` with `previous_node` and `previous_edge` snapshots so new corrections preserve the generated-projection object observed before the overlay is applied.
4. Added `Store.EffectiveViewReview` and `BuildEffectiveGraphReview` to show the chain `generated graph projection -> user correction -> effective graph result` without mutating the workspace.
5. Added `/manax/api/knowledge/effective-view` for authenticated effective-view review retrieval.
6. Extended the Knowledge Graph PWA with `Effective-view diff review`, summary cards, per-correction review rows, and raw JSON inspection.
7. Bumped the service-worker cache to `manax-shell-v64` and updated UI tests accordingly.
8. Added regression tests for node replacement diffs, tombstone diffs, API routing, and PWA markers.

The effective-view report is intentionally an audit/review surface, not a second hidden inference layer. Rows marked `unresolved` usually come from older imported corrections that predate preservation of the original projection object. Reapplying those corrections, or rebuilding after source-record review, improves diff fidelity.

Validation run:

```bash
go test ./...
go build -o /tmp/manax-agent-stack-layer64-build ./cmd/manax-agent-stack
```

## Layer 65: Knowledge Graph source-fact backlinks

Layer 65 adds the next objective provenance layer after effective-view diff review. Layer 64 shows `projection -> correction -> effective result`; this layer completes the operator path from an effective graph object back to the source people-memory record, the exact editable field or ontology claim, retained evidence snippets, and review history.

Implemented changes:

1. Added `SourceFactBacklinkQuery`, `SourceFactBacklinkReport`, `SourceFactBacklinkItem`, `SourcePeopleRecordLink`, and `EditableSourceFact` in `internal/knowledgegraph/layer65.go`.
2. Added `Store.SourceFactBacklinkReview` and `BuildSourceFactBacklinkReport` to map effective graph nodes and edges to source people-memory records through `source_ids`.
3. Added deterministic editable-fact matching for display names, professions, organizations, relationship labels, jurisdictions, markets, contacts, important dates, preferences, affiliations, ontology facets, and ontology claims.
4. Linked ontology-claim facts to `/manax/api/people/facts` and `/manax/api/people/dossier/claim-review` through stable claim keys.
5. Added missing-source detection for graph objects that reference people-memory records no longer present in the source workspace.
6. Added graph-correction-only detection for manual overlay objects that do not have a people-memory source fact.
7. Added `/manax/api/knowledge/source-backlinks` for authenticated graph-to-people provenance review.
8. Extended the Knowledge Graph PWA with a `Source-fact backlinks` panel, node/edge `Source facts` buttons, summary cards, backlink rows, editable fact paths, evidence counts, review-history counts, and raw JSON inspection.
9. Bumped the service-worker cache to `manax-shell-v65` and updated UI tests accordingly.
10. Fixed a concrete duplicate `Retry-After` header assignment in the sign-in rate-limit path.
11. Added regression tests for profession backlinks, ontology-claim backlinks, missing/manual source findings, API routing, and UI markers.

This layer does not make graph corrections the factual source of truth. The intended review order is:

```text
effective graph object -> source people-memory record -> exact editable fact -> review history
```

If the underlying fact is wrong, edit the people-memory source record or ontology claim and rebuild the graph. Use graph corrections only for graph presentation, tombstones, or manual relationship visualization that cannot yet be represented as a source fact.

Validation run:

```bash
go test -timeout 120s ./...
go build -o /tmp/manax-agent-stack-layer65-build ./cmd/manax-agent-stack
```

## Layer 66: Knowledge Graph source-fact edit handoff

Layer 66 closes the Knowledge Graph provenance loop introduced by the source-fact backlink panel. The Knowledge Graph UI can now hand a selected effective graph object to the exact editable people-memory fact, validate the proposed edit, apply it only after explicit `APPLY` confirmation, rebuild the graph, and return a bounded before/after graph impact report.

The new `/manax/api/knowledge/source-edit-handoff` endpoint supports:

- `GET` for a prefilled no-write edit handoff from `object_id`, `record_id`, and `fact_path`.
- `POST` and `PATCH` for dry-run validation or confirmed persistence.
- Stale-browser protection through `expected_previous_value`.
- Secret-like payload rejection for seed phrases, private keys, API secrets, and bearer tokens.
- Graph rebuild plus `graph_impact` after a persisted change.
- Backlink retracing after apply so operators can verify the new effective graph provenance path.

The people-memory store now exposes `ApplySourceFactEdit`, which supports scalar and indexed source-fact paths returned by the backlink panel, including record fields, contacts, dates, preferences, affiliations, ontology facets, and ontology claims.

## Layer 67: Knowledge Graph source-fact edit impact queue

Layer 67 adds the review queue identified as the next objective layer after source-fact edit handoff. Layer 66 could validate an exact people-memory source-fact edit, apply it, rebuild the Knowledge Graph, and return a before/after graph impact report. The missing production control was persistence of that impact as a reviewable task with explicit acceptance, follow-up, or rollback status.

Implemented changes:

1. Added `SourceFactEditImpactTask`, `SourceFactEditImpactQueueReport`, `SourceFactEditRollbackPlan`, and review-status types in `internal/knowledgegraph/layer67.go`.
2. Extended the graph workspace with `source_fact_edit_impact_tasks` so graph-impact review survives process restart and graph rebuilds.
3. Preserved source-fact edit impact tasks across `RebuildFromPeople`, alongside saved views and correction overlays.
4. Added `Store.RecordSourceFactEditImpactTask`, `Store.SourceFactEditImpactQueue`, `Store.UpdateSourceFactEditImpactTaskStatus`, and `Store.FindSourceFactEditImpactTask`.
5. Extended `/manax/api/knowledge/source-edit-handoff` so persisted source-fact edits automatically enqueue their graph impact.
6. Added `/manax/api/knowledge/source-edit-impact-queue` with `GET` for queue review, `PATCH` for confirmed status transitions, and `POST` for rollback through a reverse source-fact edit.
7. Added the Knowledge Graph PWA section `Source-fact edit impact queue` with queue summary, task selection, accept/follow-up/revert controls, and rollback action.
8. Bumped the service-worker cache to `manax-shell-v67` and updated UI tests accordingly.
9. Added regression tests for queue persistence across rebuild, confirmed status transitions, API queue retrieval, rollback, and UI markers.

The queue deliberately distinguishes review status from execution. A task can be marked `accepted`, `needs_followup`, or `reverted`. Rollback is available only when the source-fact editor can safely apply a scalar reverse edit with stale-value protection. Indexed deletes that require array reinsertion are marked as rollback-unavailable and should be reconstructed through the People editor.

The intended closed-loop review path is now:

```text
Source facts -> Open editable fact -> Validate edit -> Apply -> Rebuild graph -> Queue impact review -> Accept / follow up / rollback -> Recheck graph diff
```

Validation run:

```bash
go test -timeout 120s ./...
go build -o /tmp/manax-agent-stack-layer67-verify ./cmd/manax-agent-stack
```

## Layer 68: Knowledge Graph source-fact edit review dashboard

Layer 68 adds a dedicated Knowledge Graph review dashboard for source-fact edit impact tasks.

The dashboard turns the Layer 67 durable queue into a review workflow:

```text
pending impact tasks
-> grouped by record / exact fact path / review severity
-> side-by-side before/after graph impact
-> batch accept low-risk reversible edits
-> require manual review for destructive or high-impact changes
```

Implemented components:

1. `internal/knowledgegraph/layer68.go` classifies queued source-fact edit impact tasks as `low`, `moderate`, `high`, or `destructive` using deterministic graph-diff breadth, removal detection, edit action, and rollback availability.
2. `BuildSourceFactEditReviewDashboard` aggregates the queue by status, severity, record id, and exact fact path, exposing batch-accept candidates separately from manual-review tasks.
3. `BatchAcceptLowRiskSourceFactEditReviewTasks` accepts only pending low-risk reversible scalar edits after explicit `confirmed=true` and `confirmation_phrase=APPLY` confirmation.
4. `internal/manaxui/layer68.go` exposes `/manax/api/knowledge/source-edit-review-dashboard` for filtered dashboard reads and confirmed low-risk batch acceptance.
5. `/manax/knowledge` now includes a `Source-fact edit review dashboard` panel with filters, grouped task review, task rows, raw JSON inspection, and a batch-accept control.
6. The PWA service-worker cache was bumped to `manax-shell-v68` because the Knowledge Graph shell changed.

The dashboard does not weaken the crypto or wellness boundaries. Live exchange execution remains behind deployment-owned adapters, and wellness remains non-diagnostic.

## Layer 69: Knowledge Graph source-fact review evidence drilldown

Layer 69 adds a one-screen review drilldown for Knowledge Graph source-fact edit impact tasks. The drilldown starts from a dashboard task and brings together the exact editable people-memory fact, retained evidence snippets, verification history, captured before/after graph impact, source backlinks, and confirmed accept / needs_followup / rollback decisions.

New API surface:

- `GET /manax/api/knowledge/source-edit-review-drilldown?task_id=<id>` returns the evidence-focused drilldown for one review-dashboard task.
- `POST /manax/api/knowledge/source-edit-review-drilldown` applies one confirmed drilldown decision: `accept`, `needs_followup`, or `rollback`.

The write actions keep the same safety boundary used by the impact queue: they require `confirmed=true` and `confirmation_phrase=APPLY`. Rollback still uses a reverse source-fact edit followed by Knowledge Graph rebuild; it does not directly mutate graph projection rows.

Layer 69 also removes two small implementation defects found during review: a duplicate normalization call in source-fact impact status updates and a duplicate ontology-claim editable-fact append in node backlink matching.

## Layer 70: Knowledge Graph review decision audit export

Layer 70 adds the audit-export layer identified after the Layer 69 evidence drilldown. Layer 69 made high-impact review decisions possible in one screen; the remaining production gap was reproducible export of those decisions, their evidence, and compact regression fixtures for later Knowledge Graph rebuild checks.

Implemented components:

1. `internal/knowledgegraph/layer70.go` adds `SourceFactReviewDecisionAuditBundle`, task-level audit rows, local SHA-256 row chaining, bundle digests, and compact regression fixtures derived from source-fact review tasks.
2. `EncodeSourceFactReviewDecisionAuditExport` renders the same bundle as full JSON, newline-delimited JSON, or spreadsheet-friendly CSV.
3. `internal/manaxui/layer70.go` exposes `/manax/api/knowledge/source-edit-review-audit-export` with GET/POST filters and optional `download=1` file responses.
4. `/manax/knowledge` now includes a `Source-fact review audit export` panel with status, severity, record, fact-path, task-id, format, limit, preview, and download controls.
5. The export includes exact source-fact before/after values, evidence and verification-history digests, graph-impact counters, decision reasons, review history, row hashes, and a bundle digest.
6. The PWA service-worker cache was bumped to `manax-shell-v70`.
7. Tests cover bundle sealing, JSONL/CSV export, authenticated API access, download headers, UI markers, and the final build path.

The bundle digest is local tamper evidence, not an external notarization or legal signature. It is intended for reproducible KG review audits and regression fixtures, not for delegating financial, medical, or legal responsibility to the WebUI.

## Layer 71: Knowledge Graph review audit replay and drift checker

Layer 71 adds the replay mechanism identified after the Layer 70 review-decision audit export. Layer 70 could export evidence-backed KG review decisions and compact regression fixtures; Layer 71 can now load those fixtures or a full audit bundle and compare them against the current people-memory and graph workspaces.

Replay path:

```text
audit bundle / regression fixtures
-> load current people + graph workspaces
-> recompute source-fact drilldown, backlinks, and graph-impact counters
-> compare with exported fixtures
-> report stable / drifted / missing_source / changed_evidence / missing_task
```

Implemented components:

1. `internal/knowledgegraph/layer71.go` adds `SourceFactReviewAuditReplayRequest`, `SourceFactReviewAuditReplayReport`, per-fixture replay rows, local bundle integrity validation, and JSON/JSONL audit export decoding.
2. `ValidateSourceFactReviewDecisionAuditBundle` verifies Layer 70 row hashes, previous-row hash chaining, fixture-to-row linkage, manifest row count, chain tip, and bundle digest.
3. `BuildSourceFactReviewAuditReplayReport` compares exported fixtures against the current queue task, current source fact, evidence digest, verification-history digest, full audit-row hash, graph-impact counters, and current source backlinks.
4. `internal/manaxui/layer71.go` exposes `/manax/api/knowledge/source-edit-review-audit-replay` with `GET` for current-bundle replay and `POST` for supplied JSON/JSONL exports, full bundles, or compact fixture arrays.
5. `/manax/knowledge` now includes a `Source-fact review audit replay and drift checker` panel with status, severity, record, fact-path, task-id, limit, pasted-export replay, and current-bundle replay controls.
6. The PWA service-worker cache was bumped to `manax-shell-v71`.
7. Layer 71 also removes a duplicate `normalizeSourceFactEditImpactStatusUpdate` call that remained in the source-fact impact status-update path.

The replay checker is diagnostic and deterministic. It does not mutate people-memory records, graph projection rows, correction overlays, or review queues. Blocking outcomes such as `missing_task`, `missing_source`, and `drifted` should be reviewed before Kuzu export, external synchronization, or downstream use of accepted KG review decisions.

## Layer 72: Knowledge Graph replay baseline registry

Layer 72 turns the Layer 71 replay checker from an ad-hoc diagnostic into a persistent regression-control workflow for Knowledge Graph review decisions.

Baseline path:

```text
audit replay report
-> save named baseline
-> compare future replay against selected baseline
-> show drift timeline
-> export baseline + replay delta
```

Implemented components:

1. `internal/knowledgegraph/layer72.go` adds named replay baselines, persisted compact fixtures, initial replay snapshots, comparison deltas, timeline entries, and JSON/JSONL/CSV comparison export.
2. `Workspace.SourceFactReviewReplayBaselines` stores baselines inside the graph workspace and preserves them across graph rebuilds and imports.
3. `SaveSourceFactReviewReplayBaseline` creates or replaces a baseline only after explicit `confirmed=true` and `confirmation_phrase=APPLY` confirmation.
4. `CompareSourceFactReviewReplayBaseline` replays the saved baseline fixtures against the current people and graph workspaces, classifies the aggregate result as `stable`, `changed`, `improved`, or `regressed`, and can append a saved timeline point after confirmation.
5. `internal/manaxui/layer72.go` exposes `/manax/api/knowledge/source-edit-review-baselines` for registry listing, baseline creation, comparison, deletion, and comparison export downloads.
6. `/manax/knowledge` now includes a `KG replay baseline registry` panel with baseline name, filters inherited from replay controls, tags, timeline saving, comparison, download, and deletion controls.
7. The PWA service-worker cache was bumped to `manax-shell-v72`.

The baseline registry is local regression-control infrastructure. It does not change crypto execution boundaries, does not request wallet seed phrases, and does not turn non-diagnostic wellness signals into medical diagnosis.

## Layer 73: Knowledge Graph replay baseline promotion and retention policy

Layer 73 adds governance controls on top of the Layer 72 replay baseline registry. Layer 72 could save and compare baselines, but it did not distinguish disposable candidates from protected regression authorities. Layer 73 introduces a retention policy workflow for long-running Knowledge Graph review regression control.

Policy path:

```text
baseline registry
-> mark baseline as protected / candidate / archived
-> enforce max retained baselines per status and tag
-> prevent accidental deletion of protected baselines
-> compare candidate baseline against protected baseline before promotion
-> export retention report
```

Implemented components:

1. `internal/knowledgegraph/layer73.go` adds baseline status normalization, protected promotion checks, non-protected retention pruning, retention reports, and JSON/JSONL/CSV retention exports.
2. `SourceFactReviewReplayBaseline.Status` classifies saved baselines as `candidate`, `protected`, or `archived`. Existing baselines normalize to `candidate`.
3. `DeleteSourceFactReviewReplayBaseline` now rejects protected-baseline deletion unless an explicit policy-level override is supplied by code. The WebUI does not expose that override.
4. `UpdateSourceFactReviewReplayBaselinePolicy` promotes or archives baselines only after explicit `confirmed=true` and `confirmation_phrase=APPLY` confirmation. Candidate promotion to `protected` compares against the selected or latest protected baseline and blocks regressions unless `allow_regression=true` is explicitly supplied.
5. `EnforceSourceFactReviewReplayBaselineRetention` prunes only non-protected baselines according to candidate, archived, and per-tag limits. Protected baselines are retained regardless of limits.
6. `internal/manaxui/layer73.go` exposes `/manax/api/knowledge/source-edit-review-baseline-policy` for policy reports, status updates, retention dry-runs, retention enforcement, and retention report downloads.
7. `/manax/knowledge` now includes a `KG replay baseline promotion and retention policy` panel with status promotion, protected-baseline comparison, retention limits, dry-run, enforcement, and export controls.
8. The PWA service-worker cache was bumped to `manax-shell-v73`.

This layer turns the baseline registry into a controlled long-term regression authority store. It still does not change the finance/live-trading boundary, wallet secret policy, or non-diagnostic wellness boundary.

## Layer 74: Knowledge Graph protected baseline CI gate

Layer 74 turns protected replay baselines from a WebUI-only governance mechanism into an automated quality gate that can be executed in CI, deployment scripts, or the WebUI before graph export and release.

Gate path:

```text
protected baseline
-> replay current KG state during test or CI
-> fail quality gate on unapproved drifted / missing_source / missing_task / invalid_fixture items
-> emit machine-readable JSON / JSONL / CSV report
-> allow explicit override file for accepted drift
```

Implemented components:

1. `internal/knowledgegraph/layer74.go` adds `SourceFactReviewProtectedBaselineCIGateRequest`, explicit accepted-drift override files, deterministic blocker rows, report hashing, and JSON/JSONL/CSV report export.
2. `SourceFactReviewProtectedBaselineCIGate` selects the requested protected baseline or the newest protected baseline when no id is supplied, replays it against the current people and graph workspaces, and returns a pass/fail CI decision.
3. Blocking outcomes are `drifted`, `missing_source`, `missing_task`, and `invalid_fixture`. `changed_evidence` remains a warning by default and can be upgraded to a blocker with `fail_on_changed_evidence`.
4. Override files accept only explicit task-level drift entries with a reason, optional outcome, optional row hash, optional field match, optional baseline id, and optional expiration.
5. `internal/manaxui/layer74.go` exposes `/manax/api/knowledge/source-edit-review-ci-gate` for WebUI and authenticated API gate runs, including report downloads.
6. `/manax/knowledge` now includes a `KG protected baseline CI gate` panel with protected-baseline selection, optional override JSON, changed-evidence policy, report preview, blocker rows, and report download.
7. `cmd/manax-agent-stack` now supports `kg-baseline-gate` for CI and deployment scripts:

```bash
manax-agent-stack kg-baseline-gate \
  --config config/manax-agent-stack-private.json \
  --baseline-id protected-baseline-id \
  --format json \
  --out artifacts/kg-baseline-gate.json
```

The command exits with status `0` only when the protected-baseline gate passes. It exits non-zero on unapproved drift, missing source facts, missing impact tasks, invalid fixtures, disabled people/KG stores, malformed override files, or report write failures.

The PWA service-worker cache was bumped to `manax-shell-v74`.

## Layer 75: Knowledge Graph protected baseline GitHub Actions workflow and artifact policy

Layer 75 connects the Layer 74 `kg-baseline-gate` CLI to repository automation while keeping the workflow safe for repositories that do not commit private people-memory and graph workspaces.

CI path:

```text
kg-baseline-gate CLI
-> GitHub Actions workflow
-> upload JSON / JSONL / CSV / Markdown CI artifacts
-> fail PR or deploy on unapproved regression when enabled
-> require explicit override artifact for accepted drift
-> retain historical gate reports
```

Implemented components:

1. `.github/workflows/kg-protected-baseline-gate.yml` adds a disabled-by-default GitHub Actions workflow for protected KG baseline checking. It runs the Go test suite, optionally runs `kg-baseline-gate`, and uploads gate reports with a configurable retention window.
2. `Scripts/kg_baseline_gate_ci.sh` builds the CLI, runs JSON, JSONL, and CSV gate exports, writes a Markdown summary, and returns a non-zero exit code when the protected-baseline gate fails.
3. `Scripts/kg_baseline_gate_ci.ps1` provides the same local/CI parity path for Windows PowerShell runners.
4. `.github/manax/kg-baseline-gate.override.example.json` documents the accepted-drift override artifact shape. The gate accepts only task-level overrides with explicit reasons; broad wildcard overrides are not supported.
5. `docs/kg-protected-baseline-gate.md` documents activation, required repository variables, artifact retention, override policy, and local parity commands.
6. Layer 75 tests verify that the workflow, scripts, override example, and CLI flags needed for CI policy are present.

The GitHub workflow is intentionally not active by default. A CI runner needs a config whose people-memory and graph workspace paths are readable and whose graph workspace contains a protected replay baseline. Enable the workflow with:

```text
MANAX_KG_BASELINE_GATE_ENABLED=1
```

The workflow uses `actions/setup-go@v5` and `actions/upload-artifact@v4`; uploaded artifacts include JSON, JSONL, CSV, Markdown summary, and the accepted-drift override file when present.

## Layer 76: Knowledge Graph baseline gate SARIF/check annotations

Layer 76 makes the protected KG baseline gate visible in pull-request checks instead of only in retained JSON/CSV artifacts. The `kg-baseline-gate` command now supports `--format sarif` and `--format github-annotations`. The GitHub Actions wrapper writes `kg-baseline-gate.sarif`, uploads it to code scanning when enabled, prints GitHub workflow command annotations for blockers, and retains the annotation text as an artifact.

The workflow uses `security-events: write` for SARIF upload and keeps the upload step `continue-on-error`, so permission differences in forks or enterprise repositories do not mask the gate's own pass/fail decision.


### Layer 77: Knowledge Graph baseline gate PR summary and blocker deep links

Layer 77 extends the protected-baseline CI gate with PR-facing review artifacts:

- `--format github-step-summary` renders grouped blockers, WebUI evidence-drilldown links, and copy-paste override entries for `GITHUB_STEP_SUMMARY`.
- `--format override-template` writes a draft accepted-drift override JSON file that must be manually reviewed and edited before use.
- `MANAX_KG_BASELINE_WEBUI_URL` / `--webui-base-url` prefixes direct links into `/manax/knowledge?kg_panel=source-fact-review-drilldown&kg_drill_task=...`.
- The GitHub Actions wrapper appends the summary to the PR check page and uploads the override template as a retained artifact.

### Layer 78: Knowledge Graph accepted-drift override review workflow

Layer 78 closes the loop between PR-generated override templates and the protected-baseline CI gate. A generated template is no longer treated as CI-ready until it passes an explicit accepted-drift override review.

Review path:

```text
override template
-> WebUI / CLI validation
-> require non-TODO file and entry reasons
-> verify task_id / outcome / row_hash against current blockers
-> save reviewed override artifact
-> reject stale, expired, duplicate, or overbroad entries
```

Implemented components:

1. `internal/knowledgegraph/layer78.go` adds `SourceFactReviewProtectedBaselineOverrideReviewRequest`, `SourceFactReviewProtectedBaselineOverrideReviewReport`, reviewed-override export, and deterministic validation rows for each accepted drift entry.
2. `kg-baseline-override-review` validates an override JSON file before CI uses it and can write a sanitized `reviewed-override` artifact.
3. The protected-baseline gate now ignores template-like accepted-drift reasons such as `TODO`, `TBD`, and generic placeholder text.
4. `internal/manaxui/layer78.go` exposes `/manax/api/knowledge/source-edit-review-override-review` for WebUI/API validation and downloads.
5. `/manax/knowledge` now includes a `KG accepted-drift override review workflow` panel that validates pasted override JSON and downloads a reviewed override artifact.
6. `Scripts/kg_baseline_gate_ci.sh` and `Scripts/kg_baseline_gate_ci.ps1` review any configured override file first, then pass the sanitized reviewed override file to `kg-baseline-gate`.
7. GitHub Actions artifacts now include `kg-baseline-gate.override-review.json` and `kg-baseline-gate.reviewed-override.json` when an override file is supplied.

The CLI path is:

```bash
manax-agent-stack kg-baseline-override-review \
  --config config/manax-agent-stack-private.json \
  --baseline-id protected-baseline-id \
  --override-file .github/manax/kg-baseline-gate.override.json \
  --format reviewed-override \
  --out artifacts/kg-baseline-gate/kg-baseline-gate.reviewed-override.json
```

### Layer 79: Server-side direct live exchange order execution boundary

Layer 79 adds an explicit, server-side direct live exchange order execution path for the providers whose public REST signing contracts are implemented in-process: Binance Spot, Kraken Spot, KuCoin Spot, and Bybit Spot. The implementation does not move secrets into browser state. It resolves `env:` and `vault:` credential references inside the Go process, constructs provider-specific signed requests, submits them only after direct-live policy gates pass, and writes a no-secret execution ledger containing request digests, provider response digests, HTTP status, and extracted external order references.

Execution path:

```text
prepared order intent or manual live request
-> direct live preflight
-> allowlist + risk limit + scope + terms + APPLY gates
-> server-side secret resolution from env:/vault:
-> provider-specific signing
-> optional sandbox/production submission
-> no-secret execution ledger
-> order-intent reconciliation
```

Implemented provider clients:

- Binance Spot `POST /api/v3/order` with HMAC-SHA256 query signing and `X-MBX-APIKEY`.
- Kraken Spot `POST /0/private/AddOrder` with nonce and `API-Sign` HMAC-SHA512 authentication.
- KuCoin Spot `POST /api/v1/orders` with `KC-API-SIGN`, API version 2 passphrase signing, and JSON body prehashing.
- Bybit Spot `POST /v5/order/create` with V5 `X-BAPI-*` signing headers.

Safety gates:

- `MANAX_CRYPTO_ENABLE_DIRECT_LIVE=I_ACCEPT_DIRECT_LIVE_TRADING_RISK` is required before any direct live submission.
- Production endpoint mode additionally requires `MANAX_CRYPTO_ENABLE_PRODUCTION_LIVE=I_ACCEPT_PRODUCTION_CRYPTO_ORDER_RISK`.
- Non-dry-run live orders require active provider allowlists, matching risk limits, `exchange.trade` and `risk.manage` scopes, terms acceptance, `confirmed=true`, and `confirmation_phrase=APPLY`.
- Unsupported providers remain in the adapter-owned boundary instead of being routed through a fake universal client.

Web/API additions:

- `GET /manax/api/crypto/live-orders` returns the no-secret direct live execution ledger and direct-live policy metadata.
- `POST /manax/api/crypto/live-orders` validates and optionally submits a live spot order.
- `/manax/crypto` includes a `Direct live exchange order execution` panel for sandbox/production execution, prepared-intent handoff, and execution-ledger review.

Layer 79 tests use a fake HTTP transport, so the suite verifies request construction, signing headers, ledger persistence, production kill-switch blocking, and prepared-intent reconciliation without contacting real exchanges.

### Layer 80: Extended server-side direct live exchange clients

Layer 80 extends the direct live exchange execution boundary beyond the initial Binance/Kraken/KuCoin/Bybit set. The new adapters still run only on the server side, still resolve credentials exclusively through `env:` or `vault:` references, and still write no-secret execution ledger entries rather than exposing raw provider credentials to the browser.

Additional implemented provider clients:

- Upbit Exchange `POST /v1/orders` with JWT bearer authentication and query-hash binding.
- Bitget Spot V2 `POST /api/v2/spot/trade/place-order` with `ACCESS-*` HMAC-SHA256 headers and passphrase support.
- Crypto.com Exchange `private/create-order` with sorted-parameter HMAC-SHA256 request signing.
- Bitfinex REST v2 `POST /v2/auth/w/order/submit` with `bfx-*` HMAC-SHA384 authentication headers.
- HTX/Huobi Spot `POST /v1/order/orders/place` with signed canonical query parameters and a required `provider_account_id` spot account identifier.
- BTC-Trade UA `POST /api/{buy|sell}/{market}` with `public_key` and `api_sign` headers.
- Qutrade `POST /api/v1/new_order/` with `API-Key` and `API-Sign` headers.
- Garantex `POST /api/v2/orders` using an already issued bearer token stored as a secret reference.

Operational constraints:

- Providers without a stable configured sandbox endpoint reject `endpoint_mode=sandbox` rather than silently falling back to production.
- Upbit market buys are rejected by this adapter because they use quote-price semantics, while the normalized direct-live request currently carries base-quantity `amount`.
- BTC-Trade UA and Qutrade direct clients accept only limit orders because their documented order placement contracts require explicit price fields.
- HTX/Huobi requires `provider_account_id`; the Crypto WebUI exposes this field next to the live order controls.
- Crexsoft is implemented in Layer 81 via the documented `/tapi/` `Trade` RPC method with `Key` and `Sign` headers.

Layer 80 keeps the same live-order kill switches introduced by Layer 79:

```text
MANAX_CRYPTO_ENABLE_DIRECT_LIVE=I_ACCEPT_DIRECT_LIVE_TRADING_RISK
MANAX_CRYPTO_ENABLE_PRODUCTION_LIVE=I_ACCEPT_PRODUCTION_CRYPTO_ORDER_RISK
```

Layer 80 tests verify request construction, provider-specific signing headers, body/query digests, endpoint metadata, and UI surfacing without contacting real exchange endpoints.


### Layer 81: Live execution integrity hardening and Crexsoft direct client

Layer 81 closes the remaining Crexsoft direct-live gap and hardens the provider response and duplicate-submission boundary. Crexsoft uses the documented trading API endpoint `https://crexsoft.com/tapi/`, method `Trade`, form fields `pair`, `type`, `rate`, and `amount`, and HMAC-SHA512 signing over the form body with `Key` and `Sign` headers.

Additional direct-live controls:

- Submitted live orders are checked against the no-secret execution ledger before provider transport. A matching submitted client order id or identical live payload digest blocks resubmission.
- Provider HTTP 2xx is no longer treated as sufficient by itself. Exchange-specific success envelopes are validated for Kraken, KuCoin, Bybit, Bitget, Crypto.com, HTX/Huobi, BTC-Trade UA, and Crexsoft. Logical error payloads are recorded as failed submissions even when the provider responds with HTTP 200.
- Crexsoft supports only limit buy/sell orders in this adapter because the documented `Trade` method requires a price field. Sandbox mode is rejected because no separate test endpoint is configured.
- The Crypto WebUI direct-live panel now lists Crexsoft with the other server-side in-process live providers.

The direct-live safety envelope remains unchanged:

```text
prepared intent / manual request
-> direct-live preflight
-> allowlist + risk + scopes + terms + APPLY
-> duplicate-submission guard
-> server-side env:/vault: credential resolution
-> provider-specific signing
-> provider success-envelope validation
-> no-secret execution ledger
```

### Layer 82: Live execution reservation hardening

Layer 82 makes direct-live order submission concurrency-safe at the local ledger boundary. Layer 81 already blocked duplicate submissions after an order had been recorded as submitted, but two concurrent calls with the same client order id or normalized payload could still pass the initial duplicate scan before either provider response was persisted. Layer 82 closes that race by inserting a no-secret `submitting` reservation before provider HTTP I/O starts.

Submission flow:

```text
preflight
-> provider request construction
-> atomic no-secret submitting reservation
-> provider HTTP transport
-> provider success-envelope validation
-> reservation finalized as submitted or failed
```

The duplicate guard now blocks both `submitting` and `submitted` ledger records. A second concurrent request with the same provider/account/endpoint/client-order-id or normalized payload digest is rejected before it reaches provider transport. Failed provider responses finalize the reservation as `failed` instead of leaking a permanent `submitting` record.

Layer 82 tests verify that:

- a concurrent duplicate request does not reach the fake provider transport;
- the first request finalizes from `submitting` to `submitted`;
- provider HTTP failures finalize the reservation as `failed`;
- the Crypto WebUI documents the duplicate-submission reservation boundary;
- the PWA cache marker is bumped to `manax-shell-v82`.

## Layer 83: Live order reconciliation and cancel/replace controls

Layer 83 adds a no-secret lifecycle reconciliation layer for submitted direct-live exchange orders.

Flow:

```text
submitted live order
-> provider order-status polling
-> fill / partial-fill / rejected / canceled state normalization
-> cancel request with provider-specific signing
-> local reconciliation ledger
-> WebUI cancel/replace controls
```

The layer introduces `/manax/api/crypto/live-order-reconciliation` and the `LiveExchangeOrderReconciliationRecord` ledger. Status polling and cancel controls use server-side credential resolution through existing `env:` / `vault:` references and return only request previews, response digests, bounded excerpts, and normalized order-state snapshots. Replace is implemented as an explicit cancel-then-submit workflow: the replacement order reuses the Layer 79-82 direct-live gates, duplicate-submission reservation, provider success-envelope validation, allowlists, risk limits, terms, and `APPLY` confirmation.

## Layer 84: Portfolio state, fill reconciliation, and auto-trading safety kernel

Layer 84 adds a bounded auto-trading state machine over the existing direct-live and reconciliation layers:

```text
live executions + reconciliation records
-> provider balances / local portfolio snapshot
-> fill and fee attribution hints
-> exchange precision and min-notional filters
-> latency and rate-limit budget model
-> max drawdown kill-switch
-> stale order policy
-> strategy-to-order scheduler in paper/manual/live modes
-> hard stop after reconciliation mismatch
```

The new API endpoint is:

```text
GET  /manax/api/crypto/auto-trading-kernel
POST /manax/api/crypto/auto-trading-kernel
```

Supported scheduler modes are `paper`, `manual`, and `live`. `paper` records local decisions only. `manual` prepares reviewable exchange order intents. `live` can call the direct-live execution clients, but only when all normal direct-live gates pass and the additional process kill switch is set:

```text
MANAX_CRYPTO_ENABLE_AUTOTRADING_LIVE=I_ACCEPT_AUTOTRADING_LOOP_RISK
```

The kernel is intentionally state-machine based rather than a blind loop. It blocks or halts when drawdown exceeds the configured limit, submitted orders are not reconciled, precision/min-notional rules fail, local rate-limit budget is exhausted, or portfolio state is insufficient for a sell decision.

## Layer 85: Auto-trading run reservation and idempotency governance

Layer 85 hardens the auto-trading safety kernel against duplicate scheduler passes. Layer 84 already routed paper, manual, and live decisions through portfolio, precision, fee, drawdown, reconciliation, and direct-live gates, but repeated browser clicks, retrying PWA requests, or parallel automation calls could still generate different decision identifiers because the decision id included wall-clock nanoseconds.

Layer 85 adds a deterministic reservation boundary:

```text
auto-trading request
-> normalize or derive idempotency key
-> derive reservation key
-> atomically persist running reservation
-> block duplicate running or cooldown-window requests
-> build stable decision ids
-> prepare manual intent or submit live order
-> finalize the same reservation as planned/completed/blocked/halted
```

New request fields:

- `idempotency_key`: optional operator key for one scheduler pass window.
- `run_cooldown_seconds`: duplicate-suppression cooldown after a finished reservation.
- `reservation_timeout_seconds`: stale-running timeout after a crashed scheduler pass.
- `allow_concurrent`: explicit bypass for controlled parallel experiments.

If `idempotency_key` is omitted, the kernel derives a bounded time-window key from strategy application, exchange account, mode, endpoint mode, quote asset, and cooldown window. Manual order intents and live order submissions now use stable decision ids inside that scheduler window, so downstream client-order-id duplicate guards remain effective.

## Layer 86: Cross-decision exposure and live-readiness hardening

Layer 86 adds run-level checks that Layer 84 did not enforce across all generated decisions:

```text
portfolio snapshot freshness
-> cumulative run notional cap
-> quote-balance reservation for buy/swap decisions plus fees
-> mandatory live precision/min-notional model
-> mandatory live fee model
-> mandatory live latency/rate-limit model
-> stable WebUI/PWA controls for the added gates
```

New request fields:

- `max_run_notional`: caps the sum of generated decision notionals for one scheduler pass.
- `max_portfolio_age_seconds`: blocks non-paper runs when portfolio snapshots are stale.
- `require_live_readiness_models`: converts missing precision, fee, and rate-limit models into blockers. This is automatically enforced for `live` mode when `execute_live=true`.

The Crypto PWA now exposes idempotency, cooldown, reservation-timeout, concurrent-experiment, max-run-notional, portfolio-age, and live-readiness controls. The service-worker cache marker is bumped to `manax-shell-v86`.

## Layer 87: Freshness, quantity, and provider-budget hardening

Layer 87 fixes four concrete auto-trading defects found during the Layer 86 review:

```text
manual/live portfolio input
-> explicit balance/position timestamps required
-> max_order_notional remains a quote cap, never a fallback base quantity
-> live rate-limit budget uses the selected provider/account, not an empty request portfolio provider
-> precision-filter selection prefers active provider-specific models over stale generic rows
```

The stricter timestamp rule is intentional. The scheduler no longer manufactures `updated_at=now` for balances or positions that arrived without observation time. Paper mode can still use untimestamped examples, but manual and live modes require explicit freshness evidence so stale copied balances are not treated as current account state.

The Crypto PWA adds a `Stamp portfolio timestamps` helper and an `updated_at` example in the auto-trading portfolio box. This is an operator action, not an implicit backend bypass. The service-worker cache marker is bumped to `manax-shell-v87` while retaining earlier cache markers for regression tests.

Knowledge Graph guided search also recognizes additional beginner phrases for social connections, relationships, categories, and belonging/facet queries. These phrases map to existing weighted multigraph predicates instead of requiring users to know internal node and edge names.

## Layer 88: Notional completeness and model-specificity hardening

Layer 88 closes two safety gaps that remained after the freshness and exposure work:

```text
planned exchange decision
-> explicit base quantity
-> mark price or limit price for manual/live buy and swap decisions
-> notional estimate
-> min-notional, quote-balance, fee, max-order, and max-run checks
-> provider-specific fee and rate-limit model selection
```

Manual and live buy/swap scheduling now blocks when no local quote-notional estimate can be built. This prevents a market buy from reaching manual intent creation or live submission while bypassing `max_order_notional`, `max_run_notional`, min-notional, fee, and quote-balance reservation checks. Operators must supply either a decision limit price or a `mark_prices` entry such as `{"BTC":"65000","BTCUSDT":"65000"}`.

Fee and rate-limit model lookup now uses specificity scoring. Provider+symbol fee rows override generic rows, and endpoint-specific rate-limit rows override provider-wide rows. This prevents stale generic assumptions from masking stricter production exchange settings.

The Crypto PWA now displays the notional-completeness requirement directly next to the auto-trading portfolio controls. The service-worker cache marker is bumped to `manax-shell-v88` while retaining previous markers for regression tests.

## Layer 89: Reconciliation recency and open-order cap hardening

Layer 89 fixes two concrete auto-trading safety issues found during the Layer 88 review:

1. The open-order counter now uses the newest reconciliation snapshot per live execution. The reconciliation ledger is stored newest-first; using the last seen state could demote a recently canceled or filled order back to an older open state and then distort stale-order, reconciliation-mismatch, and open-order gates.
2. The scheduler now blocks exchange-backed strategy passes when the selected account has already reached `max_open_orders`. The previous `>` comparison allowed a new pass when open orders were exactly equal to the configured cap, which could exceed the operator's own limit after the pass submitted another order.

The Crypto PWA now states the stricter `max_open_orders` semantics near the auto-trading controls. The service-worker cache marker is bumped to `manax-shell-v89` while retaining earlier markers for regression tests.

## Layer 90: Decision-local quote assets and WebUI coverage matrix

Layer 90 fixes a multi-quote auto-trading defect and adds an operator-facing UI parity report:

```text
strategy planned action
-> decision-local quote_asset
-> correct symbol/base parsing for BTCUSDT, BTC/USDT, BTC_USDT, and BTC-USDT styles
-> quote-asset-specific balance reservation
-> quote-asset-specific freshness requirement
-> manual/live intent and live request builders use the same decision quote asset
```

The previous cross-decision reservation logic used the request-level reporting quote asset for every buy/swap decision. That was safe only for single-quote strategies. A strategy containing an ETH/BTC action inside a USDT-reported portfolio run could incorrectly check USDT balance instead of BTC balance. Decisions now persist `quote_asset`, and the scheduler uses that field consistently for notional, fee, freshness, local balance reservation, manual intent creation, and live request construction.

Portfolio freshness is now asset-relevant rather than global. Manual/live runs still require explicit timestamps, but a stale unrelated balance no longer blocks a run when all consumed assets have fresh balance or position observations.

The WebUI/PWA also gains `/manax/coverage` and `/manax/api/ui/coverage`. This page lists which recent backend capabilities are covered by first-class browser controls, which remain partial because they still rely on expert JSON or deployment-specific setup, and which are backend-only by design. The service-worker cache marker is bumped to `manax-shell-v90`.

## Layer 91: Structured metadata, offline conformance, correlation, and dry-run simulation

Layer 91 converts the remaining expert-only trading model inputs into first-class no-secret metadata that the WebUI/PWA can edit and audit:

```text
symbol metadata row
-> precision and min-notional model
-> fee model
-> endpoint rate-limit and latency model
-> optional mark price
-> auto-trading request enrichment without overriding explicit request values
-> offline conformance and audit-correlation reports
-> stored-run dry-run simulation
```

The new `SymbolMetadataRecord` workspace rows are designed for operator-maintained exchange metadata. They can populate `precision_filters`, `fee_models`, `latency_rate_limits`, and `mark_prices` before the auto-trading kernel evaluates a run. Expired rows and disabled rows are ignored, and request-level models always take precedence over cached metadata. This makes the metadata cache useful without letting it silently override deliberate one-off safety assumptions.

The Crypto PWA adds structured controls for provider, symbol, base/quote assets, price and quantity precision, min quantity, min notional, fee estimates, endpoint rate budget, latency budget, mark price, and source. The API surface is:

- `/manax/api/crypto/symbol-metadata`: list, upsert, and delete no-secret metadata rows.
- `/manax/api/crypto/conformance`: produce an offline conformance report for configured live exchange clients, sandbox support, reconciliation support, accounts, and metadata coverage.
- `/manax/api/crypto/audit-correlations`: join strategy applications, auto-trading runs, order intents, live executions, and latest reconciliations into an operator audit trail.
- `/manax/api/crypto/auto-trading-simulation`: simulate a stored auto-trading run using local decision notionals, fee estimates, slippage, and latency assumptions without signing or submitting provider requests.
- `/manax/api/crypto/portfolio-reconciliation`: derive local fill-delta reconciliation lines from stored provider lifecycle snapshots without pulling fresh balances or submitting provider requests.

The portfolio-reconciliation preview is also intentionally local-ledger based: it uses already stored lifecycle snapshots and does not claim to be a complete exchange balance pull. The conformance report is intentionally offline. It does not claim that a provider endpoint is production-ready unless deployment-specific credentials, sandbox fixtures, recorded provider responses, and endpoint isolation have been supplied outside the no-secret project snapshot.

The service-worker cache marker is bumped to `manax-shell-v91` while retaining older markers in comments for regression coverage.

## Layer 92: Media uploads, RAG staging, and browser voice mode

Layer 92 adds a separate no-secret media workspace for files and voice controls without changing the existing crypto or knowledge-graph ledgers.

```text
browser upload
-> authenticated /manax/api/media/assets
-> 100 MiB MaxBytesReader and store-level cap
-> private runtime upload root
-> SHA-256 digest and metadata ledger
-> text-like local preview
-> external-required state for audio, images, PDFs, and office files
-> future RAG indexer handoff
```

New WebUI/PWA surface:

- `/manax/media`: file upload, uploaded-asset list, delete controls, text preview, voice-mode settings, ASR/VAD/diarization readiness.
- `/manax/api/media/assets`: list/upload/delete local media assets.
- `/manax/api/media/settings`: read/update browser voice response preferences.
- `/manax/api/media/voice-readiness`: report whether deployment-owned ASR, VAD, and diarization commands are configured.

The upload store defaults to `${runtime.runtimeRoot}/uploads/manax-media`. The service worker intentionally caches only the shell page, not uploaded file bytes and not `/manax/api/*` responses. Text-like files receive a bounded local UTF-8 preview for future RAG staging. Audio, images, PDFs, office files, archives, and opaque binaries are stored and classified, but they remain `external_required` or `stored` until a controlled extractor is configured.

Voice response mode is browser-side by default. The `/manax/media` page uses the browser Web Speech API (`speechSynthesis`) when available and stores no synthesized audio. The default response mode is `voice`; unsupported browsers degrade to text-only behavior.

Deployment-owned ASR/VAD/diarization commands are intentionally not executed by the readiness endpoint. The readiness endpoint only reports whether the following environment variables are configured:

- `MANAX_ASR_COMMAND`
- `MANAX_VAD_COMMAND`
- `MANAX_DIARIZATION_COMMAND`

The target-speaker reduction rule is fixed in the metadata contract as `loudest_average_speech_stem`: after diarization/source separation, the speech stem with the highest average loudness over the complete input is treated as the target user speaker. This rule is intentionally explicit because automatic speaker selection is unsafe when it is implicit.

Optional preparation scripts are provided:

```bash
Scripts/media/prepare_voice_stack.sh
```

```powershell
Scripts/media/prepare_voice_stack.ps1
```

These scripts create a local Python virtual environment and install a Faster-Whisper based ASR helper plus Silero VAD dependencies. They do not alter the Go service automatically. After review, operators can set `MANAX_ASR_COMMAND` to the generated helper and add separate VAD/diarization commands when those deployment-specific tools are available.

The service-worker cache marker is bumped to `manax-shell-v92` while retaining older markers in comments for regression coverage. The UI coverage matrix now includes the Media/Voice layer and marks browser voice controls as covered, while server-side ASR/VAD/diarization execution remains partial until recorded fixtures and an extractor job queue are added.

### Layer 93: media extraction queue and local RAG indexing

Layer 93 extends the media/voice staging layer with a safe extractor queue and a local source-backed RAG index. Browser requests may queue extraction jobs and submit bounded structured output, but they do not execute arbitrary ASR, OCR, diarization, or parser commands directly. This preserves the security boundary introduced in Layer 92 while allowing controlled deployment workers and recorded fixtures to feed transcripts and parsed text back into the workspace.

New authenticated routes:

- `/manax/media/rag` renders the staged workflow: upload, queue extraction, submit controlled output, build index, search.
- `/manax/api/media/extraction-jobs` lists jobs, queues extractor work, and accepts structured output from deployment-owned workers or regression fixtures.
- `/manax/api/media/rag-index` lists or rebuilds lexical RAG chunks with source asset and extraction-job provenance.
- `/manax/api/media/rag-search` performs deterministic lexical search over local chunks.

The media workspace schema is now version 2 and stores assets, extraction jobs, and RAG chunks in one no-secret JSON ledger. Text-like uploads can be indexed immediately. Audio, image, PDF, office, and other externally parsed formats remain `waiting_external` until an isolated worker submits validated output. The target speaker policy remains `loudest_average_speech_stem`: after diarization, the selected user speech stem is the one with the highest average speech loudness across the whole uploaded audio.

The `/manax/media` page also has a browser `MediaRecorder` dictation control. Recorded microphone audio is uploaded as an ordinary audio asset tagged `voice,audio,dictation`; ASR remains a separate queued extraction stage so microphone capture, transcription, and RAG approval are auditable independently.

### Layer 94: gated backend extractor worker for media RAG

1. Added a backend-only media extractor worker path for queued ASR, VAD, diarization, OCR, and document-parser jobs.
2. The worker is disabled unless `MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER=I_ACCEPT_MEDIA_EXTRACTOR_RISK` is present in the Go service environment.
3. Extractor commands are deployment-owned environment variables, not browser-supplied inputs. Prefer JSON argv syntax such as `["/opt/manax/voice/.venv/bin/python","/opt/manax/voice/asr_transcribe.py","{input}"]`.
4. Supported placeholders are `{input}`, `{asset_path}`, `{asset_id}`, `{asset_name}`, `{job_id}`, `{output}`, and `{extractor_kind}`.
5. Worker execution enforces wall-clock timeout, bounded stdout, bounded stderr retention, command digesting, JSON stdout schema validation, and no-secret job-ledger diagnostics.
6. Worker stdout must be a JSON object matching the `ExtractionJobOutput` contract: `job_id`, `text`, optional `language`, optional `speaker_policy`, optional `mean_loudness_dbfs`, optional `external_reference`, and optional `findings`.
7. The `/manax/media/rag` page now exposes a controlled "Run backend worker once" action that claims one waiting job and runs only configured server-side commands.
8. The voice readiness endpoint reports OCR/document-parser command configuration and backend worker opt-in state.
9. The PWA coverage matrix now marks media extraction as covered by queue, fixture ingestion, and gated backend worker execution.
10. Strict per-process RAM/cgroup isolation is not implemented portably in the Go process; deployments that need hard memory limits should wrap extractors in systemd, Docker, Firejail, nsjail, or an equivalent sandbox and expose that wrapper as the configured command.

### Layer 95: RAG vector fallback, extractor isolation readiness, and golden fixtures

Layer 95 adds the next media/RAG hardening layer on top of the backend extractor worker introduced in Layer 94.

Implemented controls:

- `RAGVectorRecord` and `/manax/api/media/rag-vectors` provide a deterministic local sparse-vector fallback index over approved `RAGChunk` records. This is not a neural semantic embedding model; it is a bounded, dependency-free local vector index that makes the UI and API ready for a future real embedding backend while preserving lexical fallback behavior.
- `ExtractionSourceSpan` adds page, slide, sheet, cell, audio-time, speaker-label, and loudness provenance to extractor output. `RAGChunk` now retains coarse source locators so OCR/PDF/Office/audio-derived chunks can be traced back to their source region.
- `/manax/api/media/extraction-fixtures` validates golden ASR/OCR/document-parser fixtures without executing model processes. This is the safe regression-test path for extractor output schemas, expected transcript snippets, source spans, and the `loudest_average_speech_stem` speaker policy.
- `/manax/api/media/isolation-readiness` reports whether backend extractor commands are configured to run directly or through documented Linux wrapper templates.
- `Scripts/media/run_extractor_systemd.sh`, `run_extractor_firejail.sh`, and `run_extractor_nsjail.sh` provide deployment-owned wrapper templates for hard process boundaries. These scripts should be used inside `MANAX_ASR_COMMAND`, `MANAX_OCR_COMMAND`, and `MANAX_DOCUMENT_PARSER_COMMAND` rather than accepting browser-supplied commands.

Example ASR command with a systemd wrapper:

```bash
export MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER=I_ACCEPT_MEDIA_EXTRACTOR_RISK
export MANAX_EXTRACTOR_ISOLATION_MODE=systemd-run
export MANAX_ASR_COMMAND='["Scripts/media/run_extractor_systemd.sh","--memory-mb","2048","--timeout-seconds","180","--","/opt/manax/voice/.venv/bin/python","/opt/manax/voice/asr_transcribe.py","{input}"]'
```

The wrapper templates are intentionally conservative and must be reviewed per deployment. They do not remove the need for model-specific fixture corpora, recorded stdout JSON, and operator review before enabling live ASR/OCR/document parsing on untrusted uploads.


### Layer 96: audio/document golden fixtures and command-backed dense RAG embeddings

Layer 96 extends the media/RAG stack introduced in Layers 92-95 with three production hardening surfaces.

1. Real audio fixture validation is now separate from the generic extractor-output fixture path. `/manax/api/media/audio-fixtures` validates ASR/VAD/diarization output against known transcript snippets, language expectations, diarization segment timing, and the `loudest_average_speech_stem` policy. This catches regressions where the worker returns plausible text but selects the wrong speaker stem or drops segment provenance.
2. Document parser provenance validation is now first-class. `/manax/api/media/document-fixtures` validates OCR/PDF/Office outputs against expected page numbers, slide numbers, sheet names, and cell ranges. This prevents untraceable parser text from being treated as reliable RAG context.
3. Dense embedding generation is exposed through a gated server-side adapter. `/manax/api/media/rag-embeddings` runs only when `MANAX_ENABLE_RAG_EMBEDDING_WORKER=I_ACCEPT_RAG_EMBEDDING_WORKER_RISK` and `MANAX_RAG_EMBEDDING_COMMAND` are configured by the deployment. The browser never supplies an executable command. The worker receives a bounded JSON payload for one `RAGChunk` and must return strict JSON containing `chunk_id`, `text_sha256`, and finite numeric `weights`. Vectors are stored as `external_dense_embedding_v1` records next to the deterministic sparse fallback.

The packaged helper `Scripts/media/rag_embedding_worker.py` uses `sentence-transformers` when available. It has an explicit hash fallback only when `MANAX_ALLOW_HASH_EMBEDDING_FALLBACK=1`, so deployments do not silently confuse lexical hashes with neural embeddings. `Scripts/media/extract_document_text.py` provides a deployment-owned document parser adapter for text, CSV, and optional PDF/DOCX/XLSX/PPTX extraction with coarse page, slide, and cell provenance.

Example dense embedding configuration:

```bash
export MANAX_ENABLE_RAG_EMBEDDING_WORKER=I_ACCEPT_RAG_EMBEDDING_WORKER_RISK
export MANAX_RAG_EMBEDDING_MODEL=sentence-transformers/all-MiniLM-L6-v2
export MANAX_RAG_EMBEDDING_COMMAND='["/opt/manax/voice/.venv/bin/python","Scripts/media/rag_embedding_worker.py","{input}"]'
```

The `/manax/media/rag` page now exposes advanced fixture validation and command-backed dense embedding controls. `/manax/coverage` is updated to `layer96_audio_document_embedding_fixtures_ui` and records these surfaces explicitly.

### Layer 97: provider snapshot reconciliation and portfolio-state pull boundary

Layer 97 adds a read-only provider balance/fill reconciliation boundary for exchange accounts. The feature is deliberately no-secret: it stores normalized balances, fills, provider identifiers, timestamps, digests, and findings, but never stores API keys, signatures, passphrases, private keys, seed phrases, or raw provider responses.

New authenticated routes:

- `/manax/crypto/reconciliation` renders the provider snapshot workspace.
- `/manax/api/crypto/provider-snapshots` lists persisted snapshots and accepts recorded no-secret fixtures.
- `/manax/api/crypto/provider-snapshots/pull` reports readiness or runs a deployment-owned read-only provider snapshot command.

Command-backed pulls are disabled unless both environment variables are configured:

```bash
export MANAX_ENABLE_PROVIDER_SNAPSHOT_WORKER=I_ACCEPT_PROVIDER_SNAPSHOT_WORKER_RISK
export MANAX_PROVIDER_BALANCE_FILL_COMMAND='["Scripts/exchange/pull_provider_snapshot.py","--provider","{provider}","--account","{exchange_account_id}","--endpoint","{endpoint_mode}","--quote","{quote_asset}"]'
```

The command must emit one `ProviderAccountSnapshot` JSON object on stdout. Supported placeholders are `{provider}`, `{exchange_account_id}`, `{endpoint_mode}`, `{quote_asset}`, and `{actor}`. Commands are selected only from server-side environment variables; the browser cannot submit shell strings or credentials. Use read-only exchange API keys with withdrawal permissions disabled.

The ingestion layer performs duplicate-fill detection using provider, exchange-account, symbol, side, fill id, external reference, client order id, execution id, trade time, amount, and price. Snapshots can optionally update the local `PortfolioState` using reported balances. This gives the auto-trading kernel fresher balance evidence while preserving double-counting protection for fill/PnL attribution.

`Scripts/exchange/pull_provider_snapshot.py` is a fixture-compatible adapter scaffold. It can replay a JSON fixture file or emit an empty no-secret fixture. Production deployments should replace its fixture body with provider-specific read-only balance/fill API calls and keep the same stdout schema.

The PWA service-worker marker is now `manax-shell-v97`, and `/manax/coverage` is updated to `layer97_provider_snapshot_reconciliation_ui`.

### Layer 98: provider PnL attribution, recorded fixture gates, and read-only adapter scaffold

Layer 98 completes the first persisted PnL attribution boundary above the provider snapshot schema introduced in Layer 97.

Implemented controls:

1. `ProviderPnLAttributionRecord` stores a no-secret, deduplicated realized cash-flow row derived from provider fills. The row preserves fill key, provider, account, strategy application linkage when traceable, symbol, side, base delta, quote cash delta, fee amount, fee asset, notional, and payload digest.
2. `/manax/api/crypto/provider-pnl-attribution` can preview or persist attribution rows. Re-running the same snapshot import does not double-count fills because persisted rows are keyed by the same provider fill key used by snapshot duplicate detection.
3. `/manax/crypto/pnl` adds a browser workspace for attribution preview, persistence, rebuild-by-scope, fixture validation, and raw ledger inspection.
4. `/manax/api/crypto/provider-fixtures` validates recorded provider snapshot fixtures before read-only adapters are trusted. Fixture gates can require expected provider, balance assets, fill count, fee fields, timestamps, and duplicate-key expectations.
5. `Scripts/exchange/pull_provider_snapshot.py` now supports an optional `--adapter ccxt` read-only mode for common exchanges. Credentials are read only from server-side environment variables such as `MANAX_BINANCE_API_KEY`, `MANAX_BINANCE_API_SECRET`, and `MANAX_KUCOIN_PASSPHRASE`; the browser still cannot supply commands or credentials.
6. The crypto workspace schema is upgraded to version `6` with `provider_pnl_attributions` while preserving backward-compatible JSON migration through `Workspace.ensure`.
7. `/manax/coverage` is updated to `layer98_provider_pnl_fixture_gates_ui`, and the PWA shell cache marker is now `manax-shell-v98`.

Example recorded provider fixture validation payload:

```json
[
  {
    "name": "kraken-btc-fill",
    "expected_provider": "kraken",
    "expected_balance_assets": ["USDT", "BTC"],
    "expected_fill_count": 1,
    "require_fees": true,
    "require_timestamps": true,
    "snapshot": {
      "provider": "kraken",
      "source": "recorded_fixture",
      "observed_at": "2026-05-22T00:00:00Z",
      "balances": [
        {"asset": "USDT", "free": "400", "total": "400"},
        {"asset": "BTC", "free": "0.01", "total": "0.01"}
      ],
      "fills": [
        {
          "trade_time": "2026-05-22T00:00:01Z",
          "symbol": "BTCUSDT",
          "side": "buy",
          "base_asset": "BTC",
          "quote_asset": "USDT",
          "filled_amount": "0.01",
          "average_price": "60000",
          "fee_amount": "0.6",
          "fee_asset": "USDT",
          "fill_id": "fixture-fill-1"
        }
      ]
    }
  }
]
```

Example read-only provider snapshot command using the optional ccxt adapter:

```bash
export MANAX_ENABLE_PROVIDER_SNAPSHOT_WORKER=I_ACCEPT_PROVIDER_SNAPSHOT_WORKER_RISK
export MANAX_PROVIDER_SNAPSHOT_ADAPTER=ccxt
export MANAX_BINANCE_API_KEY='...read-only key...'
export MANAX_BINANCE_API_SECRET='...read-only secret...'
export MANAX_PROVIDER_BALANCE_FILL_COMMAND='["Scripts/exchange/pull_provider_snapshot.py","--adapter","ccxt","--provider","{provider}","--account","{exchange_account_id}","--endpoint","{endpoint_mode}","--quote","{quote_asset}","--symbol","BTC/USDT"]'
```

Use withdrawal-disabled read-only exchange credentials, run the command inside the existing provider worker boundary, and validate recorded fixtures before applying provider-derived balances or PnL rows to auto-trading decisions.

### Layer 99: cost-basis attribution and live-readiness wizard

Layer 99 adds the accounting and readiness gate that sits between recorded provider fills and any automated trading decision.

Implemented controls:

1. `ProviderPnLCostBasisReport` builds deterministic local FIFO, LIFO, or average-cost attribution from persisted `ProviderPnLAttributionRecord` rows or from explicitly supplied rows in a request body. The report separates realized PnL, unrealized PnL, remaining quantity, open cost basis, average cost, and disposition-to-lot matching.
2. `/manax/api/crypto/pnl-cost-basis` exposes the cost-basis report through GET query filters or POST JSON. The endpoint never fetches exchange data and never signs provider requests; mark prices are operator-supplied through `mark_prices`.
3. `ProviderOperationalReadinessReport` builds a provider readiness matrix covering direct-live support, lifecycle support, sandbox support, active accounts, symbol metadata rows, allowlists, risk limits, and policy status.
4. `/manax/api/crypto/live-readiness` exposes the readiness matrix for the WebUI/PWA. `/manax/crypto/readiness` adds the browser wizard for the sequence `metadata -> provider snapshot -> fixture gate -> PnL attribution -> cost basis -> portfolio state -> auto-trading readiness`.
5. Garantex is locally policy-blocked from direct-live order execution and lifecycle reconciliation. The archived request-builder code remains available only for historical fixture-contract tests, but `liveProviderImplemented`, sandbox support, and reconciliation support now return false for the restricted provider.
6. Smaller or less-standardized providers such as BTC-Trade UA, Qutrade, and Crexsoft are marked `manual_review` in the readiness matrix until a deployment pins API contract, liquidity, market-health, signing, nonce, rate-limit, fee, and symbol-mapping controls.
7. `/manax/coverage` is updated to `layer99_cost_basis_readiness_ui`, and the PWA shell cache marker is now `manax-shell-v99`.

Example cost-basis GET request:

```text
/manax/api/crypto/pnl-cost-basis?provider=binance&base_asset=BTC&quote_asset=USDT&mode=fifo&mark_prices=BTC=65000&include_open_lots=true
```

The accounting model is intentionally conservative. If sell quantity exceeds locally known acquisition lots, the report records `cost_basis_short_position` and realizes PnL only against known local lots. If a position remains and no mark price is supplied, unrealized PnL is omitted and `mark_price_missing` is reported.

## Layer 100 - financial ledger, provider probe governance, and readiness wizard

Layer 100 consolidates the finance, crypto-operations, and UI-readiness work into a no-secret control-plane layer. It deliberately records intent, evidence, readiness gates, and reconciled ledger rows, but it does not embed deployment-specific card acquiring, casino/adult/gambling checkout flows, remittance execution, blockchain signing, raw seed phrase storage, or live exchange order placement in the generic project archive.

### Implemented surfaces

- `/manax/finance` exposes the financial operations ledger, payment-service registry, paginated operation table, CSV export, and Excel XML export.
- `/manax/api/finance/payment-services` returns the local payment-provider registry derived from the current project table and marks all providers as `manual_review` until deployment-specific legal, KYC, region, merchant-category, payout, and prohibited-use checks are completed.
- `/manax/api/finance/operations` records dry-run or explicitly confirmed financial-operation rows in the crypto-operations workspace. Every row keeps the related user-command digest and preview, actor, provider, operation type, amount, currency, counterparty, recurrence, due time, outcome, and policy findings.
- `/manax/api/finance/export?format=csv` exports the filtered ledger as CSV.
- `/manax/api/finance/export?format=excel` exports the filtered ledger as SpreadsheetML that Excel can open without adding third-party Go dependencies.
- `/manax/api/crypto/provider-fixture-contracts` validates recorded provider-fill fixtures for partial fills, fee-in-base, fee-in-quote, rebates, and maker/taker evidence.
- `/manax/api/crypto/sandbox-probe` runs only deployment-owned sandbox probes and requires explicit environment opt-in.
- `/manax/api/crypto/readiness-wizard` returns the ordered readiness gates from metadata to provider snapshots, fixture contracts, PnL attribution, cost basis, portfolio reconciliation, risk controls, and auto-trading readiness.

### Sandbox probe opt-in

Provider sandbox probing is disabled unless both environment variables are set by the deployment owner:

```bash
export MANAX_ENABLE_PROVIDER_SANDBOX_PROBE=I_ACCEPT_PROVIDER_SANDBOX_PROBE_RISK
export MANAX_PROVIDER_SANDBOX_PROBE_COMMAND='["/absolute/path/to/sandbox-probe-binary"]'
```

The probe command receives `--provider`, `--endpoint-mode`, and optionally `--symbol`. The runner applies sandbox-only gating, timeout limits, output caps, exit-code capture, command digesting, and redaction before returning output previews to the UI.

### Custody and secret boundary

Layer 100 keeps wallet custody out of the generic code archive. Private keys and seed phrases must not be stored in local JSON workspaces, browser local storage, logs, or fixture files. Production custody integration should use hardware wallets, WalletConnect-style session references, platform keychains, or an external vault/HSM boundary, with explicit transaction simulation and human confirmation before signing.

### Payment and remittance boundary

The finance layer records requested and executed financial-operation metadata, but payment-service execution must be implemented per deployment because provider terms, merchant categories, KYC, sanctions screening, chargeback policy, payout rules, recurring billing rules, and prohibited-use rules differ by provider and jurisdiction. The registry therefore defaults to `manual_review` and the operation API rejects non-dry-run rows unless the request includes explicit scope, terms, and command confirmation.

### Auto-trading boundary

Layer 100 improves fixture-gate and readiness reporting for exchange integration. It does not claim production-safe live trading without recorded provider fixtures, live contract tests, precision-filter coverage, min-notional checks, fee-model validation, withdrawal-policy checks, balance/fill reconciliation, cancel/replace policy validation, latency/rate-limit modeling, and drawdown kill-switch tests for each exchange and account type.

### Test status

The merged layer is covered by package and full-suite tests:

```bash
go test ./internal/cryptoops ./internal/manaxui
go test ./...
```

## Layer 101 - reconciliation, wallet simulation, and payment-governance drill-down

Layer 101 adds the missing bridge between the Layer 100 finance ledger, crypto accounting, wallet/custody policy, and WebUI drill-down surfaces. The layer remains no-secret and non-custodial by design: it records evidence, validates readiness, and simulates transaction intent, but it does not store raw private keys or seed phrases, does not sign blockchain transactions, does not place live exchange orders, and does not submit live payment-provider, casino, adult, gambling, or remittance calls from the generic archive.

### Implemented surfaces

- `/manax/finance/governance` exposes a consolidated governance page for payment-provider adapter plans, financial-operation drill-down, external portfolio cash-flow records, portfolio ledger reconciliation, and WalletConnect-style transaction simulation.
- `/manax/api/crypto/portfolio-cashflows` records or lists no-secret portfolio balance movements such as deposits, withdrawals, transfers, staking rewards, airdrops, rebates, and fee adjustments. Non-dry-run persistence requires explicit terms, confirmation, the `APPLY` confirmation phrase, and the `portfolio.cashflow.record` scope.
- `/manax/api/crypto/portfolio-ledger-reconciliation` compares latest provider snapshots, latest portfolio states, fill-derived PnL deltas, and external cash-flow deltas. The report emits drift rows and keeps cash-flow/PnL source rows when `include_rows=true`.
- `/manax/api/crypto/wallet-simulation` performs deterministic local checks for wallet transactions and smart-contract calls. It reports required scopes, risk score, allowlist gaps, approval-like method risks, spender gaps, and confirmation status without storing raw keys or broadcasting transactions.
- `/manax/api/finance/provider-execution-plan` produces a strict payment-provider adapter-readiness plan. Registry providers remain `manual_review` by default, and high-risk merchant categories such as adult, casino, gambling, betting, and lottery are blocked in the generic plan.
- `/manax/api/finance/operation-drilldown` correlates a financial ledger row to the original command digest/preview, related crypto action, strategy application, strategy events, provider PnL rows, portfolio cash flows, and payment-provider execution plan.

### Workspace schema

The crypto workspace schema is now version 8 and includes `portfolio_cash_flows`. Existing workspaces are upgraded in memory by `ensure()` and continue to load without migration scripts.

### Operational boundary

A production deployment may attach live adapters behind these plans only after it implements provider-specific signing, nonce/rate-limit logic, symbol/fee/min-notional filters, KYC/region policy, sanctions screening, merchant-category rules, chargeback/refund handling, webhook verification, idempotency, reconciliation, kill-switches, and external signer/vault boundaries. The generic project archive intentionally stops at readiness, simulation, and audit evidence.

### Test status

The merged layer is covered by package and full-suite tests:

```bash
go test ./internal/cryptoops ./internal/manaxui
go test ./...
```

### Layer103 direct live adapter gates

Layer103 adds `/manax/live/direct`, `GET /manax/api/live/direct-providers`, and `POST /manax/api/live/direct-dispatch`. The server can build direct provider requests for Stripe Checkout, PayPal Orders v2, Binance Spot orders, Kraken Spot orders, and deployment-owned WalletConnect/Wise/generic bridges. Non-dry-run provider HTTP submission is disabled unless `MANAX_LIVE_DIRECT_EXECUTION=enabled` is set in the deployment environment, the deployment adapter contract is active, required scopes are granted, terms are accepted, and the operator confirms with `APPLY`. Adult, casino, gambling, betting, and lottery categories additionally require `MANAX_LIVE_HIGH_RISK_MERCHANTS=enabled` and explicit category allowlisting in the adapter contract.

Use `.env.example` as the variable manifest. Do not commit a populated `.env`; use a process manager, OS secret store, external vault, hardware-wallet bridge, HSM/MPC signer, or equivalent deployment secret system.

## Layer 104 - communications gateway and expanded direct-live exchange gates

Layer 104 adds `/manax/comms`, `GET /manax/api/comms/gateways`, `POST /manax/api/comms/dispatch`, and `GET /manax/api/comms/archive`. The communications layer supports SMTP outbound e-mail, inbound e-mail through a deployment-owned gateway bridge, and Telegram public search/join/read/send through a deployment-owned MTProto bridge. Non-dry-run communication calls require `MANAX_COMMS_LIVE_EXECUTION=enabled`, explicit scopes, accepted terms, confirmation, and the confirmation phrase `SEND`.

Layer 104 also extends `/manax/live/direct` and `/manax/api/live/direct-providers` with KuCoin, Bybit, Bitget, Crypto.com, Bitfinex, HTX, and Upbit signed exchange-order manifests. These providers use the same deployment contract, scope, terms, `APPLY`, env/vault credential, and `MANAX_LIVE_DIRECT_EXECUTION=enabled` gates as the existing Stripe, PayPal, Binance, Kraken, WalletConnect, Wise, and generic direct-live adapters.

Use `.env.example` as the operator-facing variable manifest. Do not store SMTP passwords, Telegram session files, Telegram API hashes, provider API secrets, OAuth tokens, card data, private keys, or seed phrases in workspace JSON, browser storage, fixtures, or logs. Telegram MTProto session state and mailbox polling credentials should be owned by a deployment bridge or a vault-backed process, not by the WebUI request body.


## Layer 105 - provider evidence, communication sidecar policy, wallet broadcast policy, and tax export profiles

Layer 105 adds `/manax/live/operations`, `GET /manax/api/live/capability-matrix`, `GET/POST /manax/api/live/recorded-fixtures`, `GET/POST /manax/api/live/lifecycle-events`, `GET/POST /manax/api/live/wallet-broadcast-policies`, `GET /manax/api/crypto/tax-lot-export-profile`, `GET/POST /manax/api/comms/telegram-bridge-policy`, and `GET /manax/api/comms/coverage`.

The new page exposes recorded provider fixtures, redacted response capture, webhook/settlement/refund/dispute/reconciliation events, WalletConnect and hardware-wallet simulation/gas/nonce/broadcast policy, Telegram MTProto sidecar flood-wait/session-isolation policy, communication coverage, and jurisdiction-labeled tax-lot exports.

The layer keeps raw secrets out of workspace JSON, browser storage, fixtures, and logs. Provider credentials, webhook secrets, SMTP passwords, Telegram session files, Telegram API hashes, OAuth tokens, WalletConnect sessions, private keys, and seed phrases must remain in environment variables, a process manager, a vault, an HSM/MPC signer, a hardware-wallet bridge, or another deployment-owned bridge.


## Layer 106 - sidecar execution, webhook verification, fixture gaps, and tax profiles

Layer 106 adds `/manax/live/sidecars`, `GET /manax/api/live/fixture-gaps`, `POST /manax/api/live/webhook-verify`, `POST /manax/api/live/wallet-bridge`, `GET /manax/api/crypto/tax-profiles`, and `GET/POST /manax/api/comms/telegram-sidecar`.

The layer implements concrete verification and sidecar boundaries:

- Stripe webhook verification with `Stripe-Signature`, raw payload, and `MANAX_STRIPE_WEBHOOK_SECRET`.
- Shared HMAC-SHA256 webhook verification for providers with simple HMAC callback signatures.
- Deployment-owned webhook verifier bridge fallback for PayPal, Wise, exchanges, and providers that require API or certificate based verification.
- Fixture gap reporting across every direct-live provider manifest and active recorded fixture set.
- WalletConnect / hardware-wallet bridge dispatch controlled by chain-specific simulation, gas, nonce, and broadcast policies.
- Telegram MTProto sidecar execution for send/search/join/read operations with per-user session isolation policy and flood-wait reporting.
- Jurisdiction-oriented tax profile metadata and profile-aware CSV export.

Non-dry-run wallet bridge execution requires `MANAX_WALLET_BRIDGE_EXECUTION=enabled`. Non-dry-run Telegram sidecar execution requires `MANAX_TELEGRAM_SIDECAR_EXECUTION=enabled`. The general payment/exchange direct-live gates from layers 103-105 remain in force.

Raw private keys, seed phrases, provider API secrets, SMTP passwords, Telegram API hashes, Telegram session files, OAuth tokens, card data, and webhook secrets must not be placed in workspace JSON, browser storage, fixtures, or logs. Use `.env.example` as a variable manifest and supply real values through a process manager, vault, HSM/MPC signer, hardware-wallet bridge, or deployment-owned sidecar.


## Layer 107 - deployment fixture capture, verifier bridges, Telegram sidecar wrapper, and tax adapter boundaries

Layer 107 adds `/manax/live/deployment`, `GET/POST /manax/api/live/fixture-capture-runs`, `GET /manax/api/live/webhook-verifier-profiles`, `POST /manax/api/live/webhook-verifier-bridge`, `GET /manax/api/live/walletconnect-chain-policies`, `GET /manax/api/crypto/tax-adapter-profiles`, `GET /manax/api/comms/sidecar-driver`, and `GET /manax/api/comms/capability-audit`.

The layer implements the next deployment-facing step after Layer 106:

- governed fixture capture runs that can execute existing direct-live provider requests and persist redacted request/response fixture evidence;
- provider-specific webhook verifier bridge profiles for Stripe, PayPal, Wise, and exchange callbacks that require account-side verification logic;
- WalletConnect and hardware-wallet chain policy templates for simulation, gas policy, nonce policy, signing UX, and broadcast policy;
- a deployable `cmd/manax-telegram-sidecar` wrapper that exposes `/healthz` and `/execute`, creates per-user session paths under `MANAX_TELEGRAM_SESSION_ROOT`, delegates real MTProto work to `MANAX_TELEGRAM_DRIVER_COMMAND`, and surfaces `FLOOD_WAIT_X` instead of hiding it;
- communication capability audit for SMTP send, inbound e-mail bridge, generic Telegram bridge, Telegram sidecar, message archive, dispatch archive, and subscription archive;
- jurisdiction-specific downstream tax adapter profiles that explicitly separate evidence exports from final country-specific tax calculation.

Provider fixture capture remains disabled for network calls unless `MANAX_FIXTURE_CAPTURE_EXECUTION=enabled` is set and the normal direct-live gates also pass. Webhook verifier bridge calls remain disabled unless `MANAX_WEBHOOK_VERIFIER_BRIDGE_EXECUTION=enabled` is set. The Telegram sidecar wrapper does not embed Telegram session files, API hashes, passwords, or user tokens in the Manax workspace; all such material belongs under the sidecar session root or in the deployment-owned MTProto driver.


## Layer 108 deployment preflight

Layer 108 adds `/manax/deployment` and two APIs:

- `GET /manax/api/deployment/readiness`
- `GET /manax/api/deployment/env-checklist`

The preflight combines live payments, high-risk checkout gates, remittance, exchange orders, withdrawals, staking, smart-contract signing handoff, SMTP, inbound e-mail, Telegram MTProto sidecar execution, media upload storage, ASR/VAD/diarization, RAG indexing, webhook verification, WalletConnect, and tax-adapter readiness into one no-secret matrix.

The CSV checklist reports environment variable names, required/optional status, configured flags, and purpose. It does not export variable values.

The PWA cache marker is now `manax-shell-v108`.

## Layer 109 - deployment execution plan and contract templates

Layer 109 adds `/manax/deployment/plan` and these APIs:

- `GET /manax/api/deployment/execution-plan`
- `GET /manax/api/deployment/contract-templates`
- `GET /manax/api/deployment/execution-plan.md`
- `GET /manax/api/deployment/execution-plan/tasks.csv`

The execution plan converts the cross-domain readiness report into capability assertions and ordered deployment tasks. It explicitly verifies that the project has code surfaces for generic live payments, adult/casino/gambling checkout gates, remittance, live exchange orders, withdrawals, staking transactions, smart-contract signing handoff, e-mail send/receive, Telegram send/search/join/read, uploaded-file storage, voice ASR/VAD/diarization, uploaded-file RAG, webhook verification, WalletConnect/hardware-wallet bridge dispatch, and tax/accounting export.

The contract-template endpoint returns no-secret `needs_review` scaffolds for built-in direct providers, bridges, exchanges, wallet signers, smart-contract bridges, and a separate high-risk checkout template. Templates intentionally contain only `env:` or `vault:` references and placeholder policy IDs. Operators must replace placeholders with reviewed deployment values and capture redacted sandbox/live fixtures before changing a contract to `active`.

The Markdown and CSV exports are operator runbooks. They are designed for deployment review and do not include secret values.

The PWA cache marker is now `manax-shell-v109`.

## Layer 110 - operator implementation dossier

Layer 110 adds `/manax/deployment/dossier`, `GET /manax/api/deployment/operator-dossier`, and `GET /manax/api/deployment/operator-dossier.md`.

The dossier consolidates the readiness and UI parity story for the requested high-impact features: live payments, high-risk checkout gates, remittance, exchange orders, withdrawals, staking, smart-contract handoff, e-mail, Telegram, uploaded files, voice ASR/VAD/diarization, RAG, auto-trading loops, provider webhooks, WalletConnect/hardware-wallet bridges, and tax/accounting export.

The page deliberately distinguishes implemented code surfaces from deployment-ready live execution. A capability can be represented by code and still be `covered_not_live_ready` until active contracts, KYC/region/sanctions/merchant-category/custody/fee/withdrawal/signer/liability policies, redacted fixtures, webhook verification, sidecar configuration, and explicit kill switches are present.

Layer 110 preserves the custody boundary: raw private keys, seed phrases, provider secrets, SMTP passwords, Telegram API hashes, Telegram session files, OAuth tokens, webhook secrets, and card data must not be stored in Manax workspaces, browser storage, fixtures, exported reports, or logs.

## Layer 111 - operator activation gates

Layer 111 adds `/manax/deployment/activation`, `GET /manax/api/deployment/activation-gates`, and `GET /manax/api/deployment/activation-gates.md`.

The activation report is stricter than the Layer 109 execution plan and the Layer 110 dossier. It does not merely state that a capability has code coverage. It evaluates whether each high-impact live operation may be externally dispatched now:

- payment checkout, including restricted adult/casino/gambling checkout categories;
- remittance and person-to-person transfer handoff;
- live exchange order placement;
- withdrawals and payouts;
- staking, unstaking, delegation, and reward-claim transactions;
- smart-contract simulation, signing, and broadcast handoff.

Each operation receives a `pass`, `warn`, or `block` status, an `external_dispatch_allowed` boolean, active contract IDs, fixture IDs, wallet policy IDs, explicit blockers, warnings, and acceptance criteria. This prevents operators from mistaking generic provider manifests or UI pages for production authorization.

Cross-cutting gates cover direct-live execution switches, restricted merchant categories, WalletConnect/hardware-wallet bridge execution, communication execution, Telegram sidecar execution, media extractor workers, provider fixture capture, webhook verifier bridges, deployment contracts, recorded fixtures, external-signer wallet policies, communication archives, media/RAG evidence, and provider reconciliation evidence.

The layer keeps the same no-secret boundary as previous layers. It rejects raw private keys, seed phrases, Telegram session files, SMTP passwords, card data, provider API secrets, OAuth tokens, and webhook secrets in workspaces, browser storage, logs, fixtures, or exported reports. It also keeps exchange-specific signing and provider-specific legal/compliance interpretation outside the generic repository unless deployment-owned contracts, fixtures, policies, and sidecars prove readiness.


## Layer 112 - operator evidence cockpit

Layer 112 adds `/manax/deployment/evidence`, `GET /manax/api/deployment/evidence-cockpit`, and `GET /manax/api/deployment/evidence-cockpit.md`.

The evidence cockpit implements the next operational drill-down after the activation gates. It shows provider-specific fixture packs, forensic auto-trading ledgers, disabled-state reasons for high-impact UI controls, provider webhook verifier fixtures, communication archive drill-downs, strategy evidence drill-downs, UI representation gaps, and a no-secret implementation plan.

The page is designed to answer why an Apply, Send, Join, Place order, Withdraw, Stake, Sign, Webhook accept, or Media/RAG ingest control is enabled, guarded, or disabled. It also links strategy evidence, portfolio state, execution IDs, fills, fees, PnL attribution, reconciliation rows, and kill-switch findings so operators can audit trading behavior without treating local confidence as a profit guarantee.

Layer 112 keeps the previous custody and secret boundary. It does not store raw private keys, seed phrases, provider secrets, SMTP passwords, Telegram API hashes, Telegram session files, OAuth tokens, card data, webhook secrets, or hardware-wallet pairing material. Direct provider execution still requires deployment-owned contracts, policies, fixtures, sidecars, vault references, explicit execution switches, and external signers.


## Layer 113: operator evidence maturity

Layer 113 adds `/manax/deployment/maturity`, `GET /manax/api/deployment/evidence-maturity`, `GET /manax/api/deployment/evidence-maturity.md`, and `POST /manax/api/live/redacted-fixture-upload`.

This layer closes the next operator-readiness gaps after the evidence cockpit:

- redacted provider fixture upload through WebUI/PWA;
- deterministic provider mock-server route contracts;
- hash-chained no-secret evidence packs with an external signature envelope;
- collapsed privacy previews for e-mail and Telegram archives;
- exchange execution registry rows for precision, min-notional, fee, latency, and fixture evidence;
- sidecar integration-test contracts for SMTP, Telegram MTProto, WalletConnect, webhook verification, media extraction, and RAG workers;
- report diff between readiness, dossier, activation, and evidence-cockpit reports.

The fixture upload route stores only bounded redacted previews and digests. It must not be used for raw API keys, API secrets, SMTP passwords, Telegram API hashes, Telegram session files, wallet private keys, seed phrases, card data, OAuth tokens, webhook secrets, or hardware-wallet pairing secrets.

Provider mock servers are local conformance scaffolds. Their success does not prove KYC status, regional eligibility, account permissions, sanctions status, liquidity, settlement, chargeback handling, provider terms, or production latency.


## Layer 114: operator conformance

Layer 114 adds `/manax/deployment/conformance`, `GET /manax/api/deployment/operator-conformance`, `GET /manax/api/deployment/operator-conformance.md`, and `POST /manax/api/deployment/evidence-signature-verification`.

This layer closes the next conformance gaps after the evidence-maturity cockpit:

- provider-specific fixture schema linting for Binance, Kraken, KuCoin, Bybit, Bitget, Crypto.com, Bitfinex, HTX, Upbit, and generic exchange fixtures;
- deterministic mock lifecycle scenarios for partial fills, cancel/replace, fee rebates, and webhook lifecycle tests;
- no-secret external evidence-signature verifier metadata checks;
- optional Playwright smoke coverage for the maturity and conformance operator pages;
- direct drill-down from exchange execution registry rows to the blocking exchange-order activation gate.

The fixture linter validates redacted request/response evidence shape only. A pass result does not prove provider KYC, regional eligibility, account permissions, terms compliance, nonce correctness, liquidity, settlement behavior, or production readiness.

The signature verifier route accepts only content digests, signature digests, non-secret signer references, and deployment-owned external verifier status. It does not store raw detached signatures, private keys, hardware-wallet pairing material, provider API secrets, SMTP passwords, Telegram session files, OAuth tokens, webhook secrets, seed phrases, or card data.


## Layer 115: operator reliability

Layer 115 adds `/manax/deployment/reliability`, `GET /manax/api/deployment/operator-reliability`, `GET /manax/api/deployment/operator-reliability.md`, and `POST /manax/api/deployment/evidence-pack-import-gate`.

This layer closes the next reliability gaps after the operator-conformance cockpit:

- versioned provider schema registry coverage by provider API family and API version;
- deterministic mock replay transcripts with expected, observed, missing, and unexpected lifecycle transitions;
- a signed evidence-pack import gate that separates `review_only` inspection from promotable activation evidence;
- Playwright privacy assertions for collapsed/redacted communication archives;
- deployment-owned provider terms/region packs with KYC, sanctions, restricted merchant-category, custody, expiry, and review-signature evidence.

The schema registry and replay transcript reports are evidence controls, not provider permission. They do not prove account eligibility, region legality, KYC status, sanctions clearance, liquidity, final settlement, withdrawal ability, staking permission, or smart-contract safety.

The evidence-pack import gate permits manual review of unsigned or stale packs, but promotion requires a matching content digest, fresh pack generation time, and accepted external signature-verifier metadata. The route does not store raw signatures, private signing keys, provider credentials, SMTP passwords, Telegram session files, wallet seeds, private keys, card data, or webhook secrets.


