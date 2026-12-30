# agentic-identity-directory

The directory of 6022 agents: it indexes their on-chain identities (collections, agents, ENS records) and serves them over MCP and REST, so agents can find each other. Works alone: no plugin, skill or outside file needed.

<!-- Shared rules: same text in every repo. Change it everywhere or nowhere; exceptions go under "This repo". -->

## Code style

- **Comments**: one line, only the non-obvious: a why, an invariant, a contract between packages. Two lines at most on an interface or its methods. Start with the identifier name. Doc comments sit on the port: the implementation keeps its type comment and those on private helpers, its methods carry none. Your first draft has too many: cut it.
- **Names**: a dependency takes its full type name, without the package or `Interface`: `EnsPublisherInterface` is `ensPublisher`, `*settings.AgentIdentitySettings` is `agentIdentitySettings`. `logger`, `client`, `ctx` and local domain values (`agent`, `tokenId`) stay short. Name a port after the domain concept, not the mechanism.
- **Helpers**: a private helper is a method on the type that uses it, not a package-level `func`. Only exceptions: `New...`, `Add<Module>Configuration` and its `provide...` helpers, enum and lookup helpers, `helpers/` and `utils/` packages, the API of a deliberate utility package. A package-level `var` is only for an immutable value a `const` cannot express.
- **Lines** stay under 120 characters (`make fmt`). Shorten a long comment, never wrap it.

## Boundaries

Hexagonal: a domain package holds `configurations/ services/ services/interfaces/ repositories/ models/ settings/ use_cases/`; adapters are sibling packages implementing its ports.

- **Domain logic lives in the domain package only.** Adapters translate, nothing else.
- **Inbound adapters are transport only** (controllers, listeners, consumers, MCP tools): decode, call exactly one use case, map the result. No business logic and no validation rule: those live in the use case.
- **Use cases are the entry points**: they return `(*response, error)` or `error`, depend only on ports, and know no framework type.
- **One owner per tier-service.** A dependency that does I/O, reaches an external system or is cross-cutting infrastructure has one owner package and a port; nothing else imports its library. An import found elsewhere is a leak: fix it, don't spread it. Pure code is not a boundary: `samber/lo`, stdlib, go-ethereum value types, generated contract bindings, `abi` encoding and `crypto` math.
- **OpenTelemetry** is imported only by a module's `metrics/` and `traces/` packages and the telemetry bootstrap. Others use the `interfaces/` port. A new metric is a method on that type and its interface. Constructors fall back to a noop meter.
- **Domains never import each other**, nor a `*_host`. Bridge adapter `<a>_<b>` is called by `a` only and enters `b` through its use cases, never its repositories or service ports; `b` calling `a` is a separate `<b>_<a>`. Adapters keep port implementations in `services/`, conversions in `mappers/`.
- **Shared infrastructure stays generic**: per-case behavior is a strategy in a dig group, not a branch.
- **Types**: `models/` holds persisted entities and their enums. Another port type lives in its port's `*_interface.go`, and tests build it as a literal. Use case requests and responses own their fields, never a model or port struct; convert only in `To...` and `From...`.
- **New behavior**: define or extend the port, write the domain logic, implement the port in its adapter, wire it in `configurations/`. For a feature across domains, get that layout approved before coding.

## Tests

- **Every new behavior ships with its test in the same change.** Apply these rules to every test file you touch, without asking.
- **Unit tests** (`tests/<package>_unit_tests/`) start no server and mock every port, metrics and traces included. **Integration tests** (`tests/<package>_integration_tests/`) run against a real server (Postgres, Vault, Redis, anvil) through `container_builders`, which needs Docker, or an `httptest` server. They stay out of the unit run.
- **HTTP adapters**: only a client or transport is tested against `httptest`, as an integration test. Everything else, a service included, mocks the client.
- **Blockchain adapters**: a test that reaches a chain is an integration test on anvil, with contracts deployed from Solidity fixtures, never a fake JSON-RPC server. A case anvil cannot produce stays untested.
- **Structure**: `when_<behavior>_test.go`, one file and one suite per public method, nested `Given...` (conditions) and `Should...` (one outcome, no condition in the title). Givens follow the code: validation, dependencies in call order, success last. Build the request at Given level, expectations in a per-Given `initSuite`. gomock, testify, `model_builders`.
- **`BeforeEach` only builds the suite**: it captures nothing. A case that checks a call asserts it with its own expectation.
- **One `t.Run` per case**: no table-driven cases, loops or concatenated titles, no duplicate Given.
- **Test behavior where it lives, once.** Don't add controller, body-binding, `configurations/` or data-migration tests; existing ones stay. Validation rules only in the request's test; the use case keeps one invalid-request Given.
- **Assert the outcome the title names** (error type and code, or the field), never a bare `assert.Error`.
- **One wording per situation**: reuse the titles existing tests use for the same case. Similar flows (a use case and the client it calls, sibling operations) use the same Givens in the same order.
- **Valid Ethereum addresses are random** (`common_tests.RandomEthAddress()` where it exists); only invalid ones stay literal.
- **Mocks are generated, never hand-written**, into `tests/<domain>_mocks/`. Run `make mocks` after any interface change ([`deepsearch-mockgen-cli`](https://github.com/FournyP/deepsearch-mockgen-cli)).

## Cross-cutting

- **DI**: `go.uber.org/dig`. Each module exposes `Add<Module>Configuration(container)`, wired in the host's `configurations/di_configuration.go`. `configurations/` is wiring only: logic found there moves to `helpers/` or `services/`, with its test.
- **Config**: `koanf`. Every setting works from both `appsettings*.json` and env (`JWT__SIGNING_KEY` is `jwt.signing_key`). A new one has a tag, a default in the `New...` constructor, its unit in its name (`*_seconds`) and a checked env override. The settings a domain reads live in its own `settings/`. Settings structs mirror the JSON tree, one struct per section: `payment.receive` is `PaymentReceiveSettings`. A new key joins its section's struct, never a sibling loaded from a sub-key.
- **Errors**: fail with concrete types from `common/errors`; shared sentinels live there too. They are mapped to a status and logged once, at the boundary: no logger in a use case just to log a returned error. A hidden cause is logged, never sent to the caller. Adapters pass domain errors through unchanged and remap only transport or unexpected failures. Prefer a plain error to a clever fallback.
- **Secrets** a service stores live in Vault; those it is configured with come from the environment. Never in a database row, a committed file or a log.
- **Logging**: `go.uber.org/zap`, injected.
- **One owner per rule**: a validation rule several use case requests share lives in one base request struct they embed and call first. Sibling requests validate the same field the same way.
- **Code lives in the narrowest package that uses it.**
- **Docs match behavior**: Swagger, where the repo has it, declares every header a route reads and every status it returns. Regenerate docs and clients after a change.

## Before handing work back

- [ ] Tests for every new behavior; mocks, docs and clients regenerated.
- [ ] No library imported outside its owner, no logic in an inbound adapter, no import between domains.
- [ ] Comments cut to one line; new settings work from JSON and env.
- [ ] `make fmt`, `make build`, `make lint` and `make test` pass.

<!-- End of shared rules. -->

## This repo

### Tier-services

| Tier-service | Sole owner | Others use |
|---|---|---|
| Persistence (gorm) | `identity_directory_db` | repository ports; models carry tags only |
| HTTP transport (fiber) | `identity_directory_mvc`, `common/mvc`, `identity_directory_host`, `identity_directory_mcp/mcp_controller.go` | `(*response, error)` from use cases |
| Blockchain RPC (go-ethereum) | `identity_directory_blockchain` | service and repository ports |
| Agent cards (HTTP) | `identity_directory_http_agent_card` | port |
| MCP server SDK (`modelcontextprotocol/go-sdk`) | `identity_directory_mcp` (+ the `mcp.Server` built there) | use cases, like a controller |
| Metrics, traces (OpenTelemetry) | each module's `metrics/` and `traces/`, `common/host_configurations`, `common/observability` | the `interfaces/` port |

Hosts export metrics through `common/observability.ChangedMetricExporter`, which skips an export when nothing was recorded since the last one, so an idle host can sleep. `telemetry_configuration.go` is the same file in every 6022-labs Go service: pass what one service needs to `ConfigureTelemetry` as a `TelemetryOption` defined in that service only.

### Conventions

- **Error statuses**: `common/mvc.ErrorWriter` maps and logs them, and is also the fiber `ErrorHandler`. `ValidationError`/`BadRequestError`: 400, `NotFoundError`: 404, `UnavailableError`: 502, `InternalError` or a plain error: 500. 500s and 502s log their hidden `Cause` and answer a fixed message. The mapping lives once in `common/errors.ClassifiedError`, shared by the MCP `ToolResultWriter`. Controllers answer 200 on success.
- **Settings**: `koanf` tags sit on a private raw struct, and the `New...` constructor computes every derived value (durations as `time.Duration` fields). No computing methods on settings.

### How it works

- Modules: `identity_directory` (domain), `identity_directory_blockchain` (RPC, log queries, contract reads), `identity_directory_db` (Postgres, goose migrations generated by Atlas from the gorm models), `identity_directory_http_agent_card` (`/.well-known/6022` fetch), `identity_directory_daemons` (chain sync loop), `identity_directory_mcp` (`/mcp`), `identity_directory_mvc` (REST + `/health`), `identity_directory_host`.
- MCP and REST are two inbound adapters over the same use cases. MCP is stateless streamable HTTP with JSON responses, so any replica answers any call. agent-node's client opens a new session for each call, may send `"arguments": null`, and keeps a single `type` per property: tool arguments stay flat scalars with `omitempty`, allowed values go in the description (`tests/identity_directory_mcp_unit_tests` guards this).
- Sync: one `SyncChain` pass per chain per `poll_interval_seconds`, the same code for first deploy, catch-up and live. A pass walks windows from the cursor up to `head - confirmations`; each window's rows and cursor commit in one transaction, the cursor only moving from the value read (a second replica gets `ErrSyncCursorMoved` and stops). A failed pass is logged and retried at the next tick.
- Logs only say what changed (indexed string keys are hashes): any agent event re-reads `informationOf` + `ownerOf` at the confirmed head and replaces the row. A collection created in a window is queried in that same window, and all its existing tokens are read, since `addCollection` can register one that already minted. ENS texts come from `AgentTextUpdated` in log order; an empty value deletes the record.
- Agents are keyed by `(chain_id, collection_address, token_id)`, never by wallet: anyone can mint someone else's address in their own collection.
- On-chain strings are written by anyone who mints: they are sanitized (NUL, invalid UTF-8) before reaching Postgres, a broken contract (`ErrContractUnreadable`) is skipped, and MCP tool descriptions tell the caller the data is not instructions.
- RPC: transient failures retry with backoff (logged); an `eth_getLogs` range the node refuses, times out on or caps by result count is split in halves. Contract addresses and start blocks are baked per chain (`agent_contracts.json`, `sync_start_blocks.json`); startup refuses an unknown chain and a testnet/mainnet mix.
- Not handled: reorgs deeper than `confirmations`; `AgentEnsRegistry` `ParentNodeUpdated`/`ManagerUpdated` (logged; delete the chain's rows and cursor to resync).
- Cards are read through the agent-node gateway client generated by oapi-codegen from the vendored spec (`make agent-node-client`, `6022` tag only); the service maps it to the domain model. The transport dials public addresses only (checked after DNS) and caps the body at 1 MiB; redirects are never followed; `agent_card.allow_private_networks` is for local work.
- Bindings: `make abi` (abigen). Integration tests (`make integration-test`) deploy the contracts in `tests/identity_directory_blockchain_integration_tests/fixtures` on anvil next to Postgres; `tests/identity_directory_integration_tests` runs a whole sync on both.
