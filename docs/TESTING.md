# Testing MAX Control

The suite combines protocol/unit tests, real HTTP handlers, fake loopback Cube transports and browser tests against the embedded application. Automated writes never use a real Cube. The live-home screenshots in the manual were captured separately through read-only navigation.

## Run the suite

Builders need Go 1.24+ (use a supported current toolchain), Node 22.12+ or Node 24+ and npm (Node 26 LTS recommended). From the repository root:

```sh
cd web
npm ci
npm run build
npm run check
npm run format:check
npm test
cd ..
go test -race -coverprofile=coverage.out ./...
go vet ./...
go tool cover -func=coverage.out
```

The frontend must be built before Go compilation because `web/dist` is embedded.

### Automated browsers

```sh
cd web
npx playwright install --with-deps chromium firefox webkit
npm run test:e2e
npx playwright show-report
```

Installing browser OS dependencies may require administrator privileges on a Linux workstation. On a host with those dependencies already available, use `npx playwright install chromium firefox webkit`. Browser binaries are development tools, not application runtime dependencies.

`npm run test:e2e` builds the frontend and a dedicated Go test executable. Each test launches a fresh **real Go server with `--demo`**, a unique loopback port and a temporary data directory. The fixture removes inherited `MAX_*` settings, refuses non-demo state and stops the process/removes its directory during teardown. There is no environment variable for redirecting writes to a live deployment. No pre-existing server is reused.

Run a single browser or scenario:

```sh
npm run test:e2e -- --project=chromium
npm run test:e2e -- --grep "unverified operation"
```

There are no automatic retries to hide intermittent failures. The HTML report, failure screenshots and traces are written to ignored directories under `web/`. CI retains them for seven days. A trace can include test inputs and simulated room information; fixtures contain no live-home data.

## Coverage map

| Layer | Main assertions |
| --- | --- |
| Protocol | Known packet words, day order, thirteen periods, flags, truncation, temperatures, Holiday dates and clock/DST encoding |
| Cube transport | Loopback command/readback, lost acknowledgement, rejection, missing measurement preservation, oversized frames and unexpected EOF |
| Command recovery | Durable queue, execution-time schedule diffs, attempted versus unsent restart work, bounded overflow, journal/backup failure, Cube identity, supersession and readback timeout |
| Room semantics | Common target preservation, per-valve readback agreement, invalid member records, snapshot isolation and native room addressing |
| Planner | Group persistence, invalid/overlapping exceptions, cancellation, restart, partial/missing operation results and confirmed versus missed completion |
| HTTP | Read/export routes, controls, group/exception lifecycle, settings, demo discovery, partial multi-room results, body validation, security headers, Host/Origin checks and persistence errors |
| Browser | Actual embedded assets/API, day copy/revert/undo, mixed selection, drag/keyboard graph editing, persistence, manual/resume intent, groups/exceptions, downloads, offline/missing readings, two valves, failed/unverified writes, stale-edit conflict and colour stability |

Route interception in browser tests is limited to synthetic failure/observation scenarios such as offline status, a second valve or an unverified operation. Normal editing, group management, exception saving, control submission and exports exercise the actual Go API. Fake transport tests separately establish native command behavior; the simulator alone cannot prove radio protocol correctness.

## Measured baseline

Measured on Linux with Go 1.27.4 after adding this suite:

| Package | Statement coverage |
| --- | ---: |
| Cube client and protocol | 74.0% |
| HTTP API | 90.8% |
| Temperature history | 84.7% |
| Planner | 75.1% |
| Diagnostics | 76.6% |
| Storage | 78.6% |

The suite has **72 Go test functions**, one fuzz target with normal-test seeds, **16 JavaScript domain tests**, and **18 browser scenarios run in Chromium, Firefox and WebKit** (54 browser executions). Table-driven Go tests include additional cases. Counts and coverage describe this baseline rather than a guarantee for future edits. Main-process startup is exercised by browser fixtures, but subprocess execution is not included in the Go unit coverage percentages.

Coverage is a diagnostic, not proof of correctness. Some OS-specific I/O errors and network discovery paths remain dependent on the environment. Browser tests run on Linux; native Go tests run on Linux, macOS and Windows. Cross-compilation of ARM targets does not establish native execution on those processors. Actual radio reliability, battery behavior, physical heating response and every firmware variant require hardware testing.

History regression tests cover the byte cap, chunk eviction, lower caps on restart, duplicate-minute recovery, partial/corrupt records, room aggregation, missing/mixed/offline observations, downsampling, I/O errors, API boundaries and all three browser engines. History chart helpers also test independent line gaps, stepped targets and exact axis labels.

## Fuzz malformed protocol data

The decoder fuzz target runs its seed corpus in ordinary tests. To explore mutations:

```sh
go test ./internal/cube -run='^$' -fuzz=FuzzWireDecoders -fuzztime=30s
```

It checks bounded, malformed metadata/configuration/live/base64 input for panics. It does not open a network connection. Preserve a minimized failing input as a regression fixture when fixing a defect.

## CI and code scanning

`.github/workflows/checks.yml` runs backend race tests/vet, formatting, Svelte checks, JavaScript tests and native builds on Linux/macOS/Windows. A Linux browser job runs all three engines and uploads diagnostics. Dependency auditing is separate. CodeQL scans Go and JavaScript/TypeScript on PRs and main-branch pushes. Version-tag release builds validate source before publishing executables.

See [dependency compatibility](DEPENDENCIES.md) for the current toolchain and why TypeScript 7 is deferred.

## Adding a regression

Reproduce the user-visible failure with an independent expectation. Use a fake TCP/UDP peer for wire behavior, temporary files for persistence errors and the demo backend for UI writes. Prefer deterministic failure injection (for example replacing an expected file with a directory) over permission changes that behave differently as root or on Windows. Avoid sleeps when an observable condition can be awaited. Never send speculative protocol bytes to a user's heating system from an automated test.

For a hardware check, document the Cube/firmware, starting state, exact operation, resulting readback and remaining uncertainty. Keep personal room names, serials and raw snapshots out of fixtures. Screenshots already approved by the maintainer belong in the manual, not in test data.
