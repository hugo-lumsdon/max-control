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

**122 Go test functions**, one fuzz target, **25 JavaScript tests**, and **41 browser scenarios across Chromium, Firefox and WebKit** (123 executions).

| Area | Checks |
| --- | --- |
| Cube | Independent packet fixtures, malformed frames, room addressing, short/long schedules, transport failures, pairing/room links, bounded cancellation, journal recovery and readback |
| Planner | Groups, presets, copy ownership, exceptions, overlap, persistence and failed-restore rollback |
| History | Disk cap, chunk eviction, restart, checksums, partial tails, gaps, aggregation and I/O failures |
| API | Validation, CRUD, backup/restore, exports, storage errors and Host/Origin protections |
| Browser | Graph editing/undo, day/weekly presets, point names and wire isolation, named-week room ticks, drag ordering/floors, inline controls, conflicts, downloads, tabs, scrolling and automatic temperature/age updates and immediate weekly-name entry |

Use the coverage commands above for current statement coverage. Browser subprocess execution is not included in unit coverage.

Desktop fit is checked at 1280×800, 1024×768 and 854×759; narrow layouts at 390×844. Long logs, tables and activity scroll within their panes.

## Isolation and limits

Each browser test starts a fresh real Go server in `--demo`, with its own port and temporary data. The fixture strips inherited `MAX_*` settings and refuses non-demo state. Synthetic failure/observation tests intercept only the required API response. Normal actions exercise the actual backend.

CI runs native Go tests on Linux, macOS and Windows, and browser tests on Linux. Cross-compilation does not prove native ARM execution. Radio delivery, physical heating response and every firmware variant still need hardware validation.

To fuzz the decoder:

```sh
go test ./internal/cube -run '^$' -fuzz FuzzWireDecoders -fuzztime 30s
```

Check the target name in `internal/cube/fuzz_test.go` if it changes. Never send speculative protocol bytes to a live heating system from automated tests. Keep personal data out of fixtures and bug reports.

Regression coverage includes Resume with an incorrect Auto target, both valves in a room, absent/stale Cube clocks, native weekday boundaries, simulated Auto transitions and override expiry, repeated history packets and partial multi-room delivery. Browser tests verify that target mismatches remain visible without substituting the scheduled value.

Room profile delivery also checks independent packets for both valves, native individual-address flags and repair of only the member whose programme differs. Live acceptance remains distinct from complete room readback.

Recorded-error regressions cover the failed command byte, cleared/unknown records, affected-room scope, no-op isolation, error-clear-before-write ordering, rejected/missing acknowledgements, a second-member recovery failure that blocks heating writes, malformed destinations, backup failure/evidence and restart recovery. Browser checks distinguish command warnings from physical faults while keeping compact valve details visible.

Empty-metadata regressions cover startup, loss of an existing device list, continued configuration reads, malformed/partial replacements and recovery on later polls without configuration writes. Browser checks keep the warning visible and pairing available, then restore rooms automatically when their list returns.

Persistent-session regressions cover connection reuse, dropped sockets, changed-inventory greeting probes, clock extrapolation/DST and stale-read rejection. Recovery tests cover bounded backup rotation, legacy import, identity/room checks, missing links, durable intent failures, lost acknowledgements, restart replay prevention, wrong-device rejection and native guided programme restoration. API tests reject cross-site/invalid recovery requests and exercise successful selected-device pairing. Browser tests cover saved-valve progress, automatic updates and visible recovery failures.
