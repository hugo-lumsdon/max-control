# Tests

Tests cover protocol encoding/decoding, recovery, real HTTP handlers, flat-file history and the embedded browser app. Automated writes use a simulator or fake loopback Cube.

## Run

Use Go 1.24+ and a supported Node version (26 LTS recommended).

```sh
cd web
npm ci
npm run build
npm run check
npm run format:check
npm test
npx playwright install --with-deps chromium firefox webkit
npm run test:e2e
cd ..
go test -race -coverprofile=coverage.out ./...
go vet ./...
go tool cover -func=coverage.out
```

Build the frontend before Go compilation: it is embedded in the executable. Installing browser OS dependencies may need administrator access. If they are already installed, omit `--with-deps`.

For one browser: `npm run test:e2e -- --project=chromium`. For the browser report: `npx playwright show-report`. Traces and failure screenshots are saved automatically.

## Coverage

**92 Go test functions**, one fuzz target, **16 JavaScript tests**, and **26 browser scenarios across Chromium, Firefox and WebKit** (78 executions).

| Area | Checks |
| --- | --- |
| Cube | Independent packet fixtures, malformed frames, room addressing, short/long schedules, transport failures, pairing/room links, bounded cancellation, journal recovery and readback |
| Planner | Groups, presets, copy ownership, exceptions, overlap, persistence and failed-restore rollback |
| History | Disk cap, chunk eviction, restart, checksums, partial tails, gaps, aggregation and I/O failures |
| API | Validation, CRUD, backup/restore, exports, storage errors and Host/Origin protections |
| Browser | Graph editing/undo, inline room controls, filters, presets, exceptions, conflicts, downloads, tabs and scrolling |

Measured statement coverage: Cube **72.3%**, API **89.4%**, planner **77.4%**, history **84.7%**, diagnostics **76.6%**, storage **78.6%**. Coverage helps find gaps; it is not proof of correctness. Browser subprocess execution is not included in unit coverage.

Desktop fit is checked at 1280×800, 1024×768 and 854×759; narrow layouts at 390×844. Long logs, tables and activity scroll within their panes.

## Isolation and limits

Each browser test starts a fresh real Go server in `--demo`, with its own port and temporary data. The fixture strips inherited `MAX_*` settings and refuses non-demo state. Synthetic failure/observation tests intercept only the required API response. Normal actions exercise the actual backend.

CI runs native Go tests on Linux, macOS and Windows, and browser tests on Linux. Cross-compilation does not prove native ARM execution. Radio delivery, physical heating response and every firmware variant still need hardware validation.

To fuzz the decoder:

```sh
go test ./internal/cube -run '^$' -fuzz FuzzWireDecoders -fuzztime 30s
```

Check the target name in `internal/cube/fuzz_test.go` if it changes. Never send speculative protocol bytes to a live heating system from automated tests. Keep personal data out of fixtures and bug reports.
