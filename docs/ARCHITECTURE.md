# MAX Control architecture

MAX Control is a local application for original-firmware eQ-3 MAX! Cubes. A Go process serves an embedded Svelte interface and communicates with one physical Cube. The Cube remains the coordinator of its rooms and radio devices; this application does not communicate directly with radiator valves.

## System boundaries

```mermaid
flowchart LR
    Browser[Browser / Svelte] -->|HTTP JSON on loopback| API[Go HTTP API]
    API --> Planner[Groups and exceptions]
    API --> Client[Cube client / durable queue]
    Planner --> Client
    Client -->|TCP 62910| Cube[MAX! Cube]
    Client -->|UDP 23272 discovery| LAN[Local network]
    Cube -->|Native radio| Devices[Room thermostats and valves]
    Client --> Storage[Local JSON / backups]
    Planner --> Storage
    API --> Logs[Diagnostics]
    Client --> Logs
```

The native weekly programme continues to run when this application stops. Future exception start times require the application to be running. Once an exception has been delivered as native Holiday mode, its expiry is handled by the thermostat. Cube acceptance and cached readback do not independently prove fresh radio delivery.

## Source layout and ownership

| Path | Responsibility |
| --- | --- |
| `cmd/server` | Flags, environment defaults, data directory, startup and HTTP listener |
| `internal/httpapi` | JSON routes, input validation, browser protections and embedded asset serving |
| `internal/cube/client.go` | Cached Cube state, command submission, serialized worker and demo mode |
| `internal/cube/protocol.go` | Original-firmware frame decoding and command encoding |
| `internal/cube/reliability.go` | Durable queue recovery, execution-time validation and readback reconciliation |
| `internal/cube/discovery.go` | Bounded LAN discovery and candidate validation |
| `internal/cube/settings.go` | Connection identity, timezone configuration and Cube clock operations |
| `internal/planner` | Saved room groups, multi-room application and timed exceptions |
| `internal/history` | Bounded, checksummed minute observations and room history queries |
| `internal/storage` | Atomic JSON file replacement and platform-specific directory synchronization |
| `internal/diagnostics` | Bounded in-memory log snapshots and rotated JSON log files |
| `internal/appinfo` | Embedded version and licence notices |
| `web/src` | Svelte views and browser-side domain helpers |
| `web/embed.go` | Compile-time embedding of the generated frontend |
| `scripts/build.go` | Native and cross-platform standalone builds and SHA-256 manifests |

The backend owns validation, persistence and hardware writes. Frontend checks improve interaction but are not trusted as the sole validation boundary. There is no database, cloud service, runtime JavaScript server or external frontend directory.

## Startup and runtime

1. Parse flags and environment defaults. `--version` and `--licenses` exit without starting workers.
2. Resolve the data directory and initialize diagnostics.
3. Load connection settings and operation history into the Cube client.
4. Load planner state and locate embedded frontend assets.
5. Start the Cube worker and planner only after required initialization succeeds.
6. Serve the browser application and JSON API, by default on `127.0.0.1:8080`.

The browser periodically fetches snapshots rather than maintaining a WebSocket. A shared request helper rejects unsuccessful HTTP responses. App refreshes are serialized to prevent an older response overwriting newer state. UI drafts remain separate from Cube state until explicitly applied.

## Room and device model

**One Cube room is one control boundary.** A room has one requested target, heating mode and weekly programme, even if it has several valves. Hardware writes use the Cube's native room addressing. The UI offers rooms as programme destinations, not individual valves.

A wall thermostat is preferred as the room controller and measurement source when present; otherwise a valve supplies the programme and available valve measurements supply the room summary. Multiple measurements may be averaged, with the source labelled. Missing readings are omitted from that calculation and disclosed. A missing temperature is not equivalent to a device link error.

Each device retains its own actual temperature, reported target/mode, opening percentage, battery state, flags and timestamps. Conflicting native targets or programmes are shown as a disagreement rather than silently averaged or hidden. Applying the room programme synchronizes the room's requested schedule. Different valve openings and measured temperatures can be legitimate.

Cube snapshot receipt time describes when the app received cached information. It must not be presented as a guaranteed fresh radio observation. Device-level measurement timestamps and last-known values are kept separate from missing fields in a subsequent frame.

## Schedule representation and editor

A week is seven arrays of periods. Each period contains an end boundary in minutes after midnight and a temperature. MAX! wire day numbers start with **Saturday**; the interface orders days Monday through Sunday. Code must use explicit mappings rather than assuming display order equals wire order.

Native programme limits are thirteen periods per day, five-minute boundaries and half-degree temperatures. The editor validates the complete day/week, including the final midnight boundary. Protocol codecs translate this representation to packed native units.

The weekly graph overlays distinct programmes. Matching days share a colour; a colour is a visual grouping, not a permanent scheduling link. The layer tracker retains the colours of unchanged programmes when a day splits off. Selection is explicit and independent of colour:

- Clicking a day selects that day; checkboxes add or remove other days.
- Clicking a graph layer selects the days with that programme.
- Differing selected programmes cannot be silently edited into one. An explicit copy-from-day action replaces the selected destinations first.
- Revert restores only selected days from the loaded baseline; Undo restores the previous whole-week draft.
- Applying submits an operation. Queued acceptance does not immediately replace the editor baseline; confirmation or demo completion does.

`rooms.js`, `schedule.js` and `controls.js` hold testable domain decisions. `WeeklyEditor.svelte` owns graph rendering and pointer/keyboard interactions. `RoomDevices.svelte` displays hardware observations. `CubeSettings.svelte` separates connection settings from Cube clock settings.

## Command lifecycle and failure semantics

```mermaid
sequenceDiagram
    participant UI as Browser
    participant API as HTTP API
    participant Q as Cube worker
    participant Disk as Local files
    participant C as Cube
    UI->>API: Validated intent
    API->>Disk: Persist queued operation
    API-->>UI: Operation identifier
    Q->>C: Read current configuration
    Q->>Q: Validate identity and compile current diff
    Q->>Disk: Save backup and attempted state
    Q->>C: Send paced native commands
    C-->>Q: Acceptance / rejection
    Q->>C: Subsequent readback
    Q->>Disk: Persist outcome
    UI->>API: Poll state and operation history
    API-->>UI: Status and diagnostic detail
```

A schedule operation owns its full intended week. Its packet diff is compiled **at execution time**, after reading current Cube configuration. Precomputed diffs would become invalid if an earlier queued operation changed the same room.

The journal records attempted state before a possible hardware write. On restart, definitely unsent operations may be recovered only when tied to the expected Cube serial. Attempted operations become interrupted rather than being replayed blindly. The complete recovered journal is validated before any work is queued; identifiers are safe for backup filenames.

States distinguish queued/sending work, Cube acceptance, confirmed readback, failure, interrupted recovery, superseded work and unverified results. Accepted work is checked on later polls for up to two minutes. An acknowledgement alone is insufficient to label a programme confirmed. A newer operation can supersede older expectations. Multi-packet writes can partially succeed; there is no transactional rollback across the radio system.

Operation IDs use cryptographic randomness. Backup snapshots precede writes. Users should inspect Activity and Logs after uncertain results instead of blindly retrying.

## Concurrency and transport

`Client.mu` guards state and operation snapshots. `ioMu` serializes TCP sessions and connection changes. `discoveryMu` serializes access to the fixed UDP discovery port. **Never hold `mu` while waiting to acquire `ioMu`.** Snapshots exposed to callers must not permit unsynchronized mutation of shared state.

One paced worker owns command execution. TCP input is bounded by frame size and an overall read deadline, with a quiet-period boundary for a response. Frames and greeting identity are validated before metadata is accepted. Connection changes are rejected while operations are queued, sending or awaiting readback.

LAN discovery uses UDP port 23272 and validates header, serial and source address. It tries local directed broadcast addresses and multicast within a bounded search. Automatic mode remembers the physical Cube serial and last known address; it can retry discovery after connection failure without silently selecting another Cube. Multiple candidates require user selection. Routed subnets and Docker bridge networks commonly require a manual address.

## Clock, groups and exceptions

The Cube reports local date/hour/minute without seconds. The header shows that reported value and its read age. Supported native timezone writes include UK, Central European and UTC clock/DST rules. An optional IANA timezone override affects the application separately. Timezone data is embedded in the binary.

Groups are local lists of room IDs; they do not create new Cube rooms or radio associations. Exceptions are local plans with start/end time, timezone, target rooms, target temperature and per-room operation results. Their delivery uses native Holiday mode, whose expiry has thirty-minute granularity. Planner status follows actual operation results; missed or failed delivery must not be labelled completed. Unchanged waiting/active states do not cause repeated disk writes.

## Persistence and data portability

| Data | Purpose |
| --- | --- |
| `settings.json` | Connection mode/address, physical Cube identity and application settings |
| `operations.json` | Durable command history and restart recovery information |
| `planner.json` | Groups and exceptions |
| `backups/` | Pre-write Cube snapshots |
| JSON log files | Diagnostics, rotated at 1 MiB with one previous file |

JSON writes use unique temporary files, file synchronization, close and atomic rename. Unix implementations additionally synchronize the containing directory; Windows uses a platform-specific no-op for POSIX directory synchronization. A failed persistence step is surfaced rather than silently treating a command as safely saved.

Defaults use `os.UserConfigDir()/max-control`: Linux XDG configuration, macOS Application Support and Windows AppData. `--data` or `MAX_DATA` overrides this. Demo mode defaults to a separate `demo` subdirectory; an explicit directory is used as supplied. Do not run demo and live instances against the same directory, or share a directory between physical Cubes. Exports aid inspection; automatic restore is not implemented.

## Temperature history

A separate recorder reads client snapshots every fifteen seconds and records at most one observation per native room per UTC minute. It never opens another Cube connection or submits a command. Wall-thermostat measurements take precedence, otherwise available valve measurements are averaged. Target disagreements stay missing; cached and offline observations have explicit flags.

`internal/history` appends sixteen-byte CRC-protected records to bounded 64 KiB chunks under the data directory. It evicts oldest chunks before exceeding the configured cap (16 MiB default, 1–256 MiB at startup). Restart recovery reconstructs minute deduplication from complete records, truncates partial tails and skips bad checksums. Buffered queries downsample to a bounded number of points per room without creating an unbounded in-memory archive. History I/O failures are independent of heating control.

`TemperatureHistory.svelte` renders measured lines and stepped observed targets on one graph per room. Ranges, series toggles, point inspection, provenance labels and a recent-samples table expose the data. See [HISTORY.md](HISTORY.md) for byte layout, aggregation and retention semantics.

## HTTP boundary

The API serves state, planner data, operation submission, settings, discovery, logs and exports. Routes are defined centrally in `internal/httpapi/httpapi.go`:

| Route | Purpose |
| --- | --- |
| `GET /api/history?hours=24` | Bounded room observations and storage status |
| `GET /api/state` | Cube state, devices and operation snapshots |
| `POST /api/refresh` | Request a poll |
| `POST /api/devices/{address}` | Submit a control or programme operation |
| `GET /api/planner` | Groups and exceptions |
| `POST /api/apply` | Apply intent to destination rooms |
| `POST /api/groups`, `DELETE /api/groups/{id}` | Manage local groups |
| `POST /api/exceptions`, `DELETE /api/exceptions/{id}` | Manage timed exceptions |
| `POST /api/settings` | Connection, app timezone or queued Cube clock changes |
| `POST /api/discovery` | Search for Cube candidates |
| `GET /api/logs`, `GET /api/logs/download` | Inspect/export diagnostics |
| `GET /api/backup` | Export current Cube and planner snapshot |

Mutating JSON requests require an appropriate content type, bounded body, known fields and exactly one JSON value. Host validation reduces DNS-rebinding exposure; Origin validation and browser security headers protect local access. State responses are not cached. Hostnames used by a reverse proxy must be explicitly allowed.

There is no user account system or built-in TLS. Loopback is the default trust boundary. External access requires an authenticated reverse proxy; this application and the Cube must not be exposed directly to the public internet. See [SECURITY.md](../SECURITY.md).

## Build and release design

Vite 8 with Svelte Vite plugin 7 builds Svelte into `web/dist`. CI and Docker use Node 26 LTS. TypeScript remains on 6 because the stable Svelte checker does not yet accept 7; see [dependency compatibility](DEPENDENCIES.md). Go embeds those assets and timezone/licence data into one executable. `scripts/build.go`, called by `build.sh` or `build.ps1`, installs locked frontend dependencies, builds assets, cross-compiles with CGO disabled and produces SHA-256 checksums. `--skip-web` is for deliberately reusing an existing frontend build.

The standard release matrix is Windows amd64/arm64, macOS amd64/arm64 and Linux amd64/arm64/ARMv7 (`GOARM=7`). Binaries are unsigned. Cross-compilation is not native hardware validation. CI runs backend tests on Linux, macOS and Windows; additional architecture targets are compile-checked by distribution builds.

The checks workflow runs formatting, frontend checks/tests, Go race tests/vet, builds and dependency checks. The distribution workflow publishes downloadable build artifacts. Version tags trigger the release workflow, which attaches the executable matrix and checksum manifest to a GitHub release. Runtime data, local binaries, frontend dependencies and generated assets are excluded from source control.

## Validation and extension rules

Protocol fixtures and fake TCP transports test parsing, commands, clock operations and readback. Backend tests exercise restart recovery, stale state, HTTP protections, discovery and storage. JavaScript tests cover shared-room decisions, stale controls, day copying/revert and colour stability. Automated Playwright scenarios run the embedded GUI and a fresh Go demo process per test in Chromium, Firefox and WebKit. Failed runs retain traces/screenshots. See [TESTING.md](TESTING.md). Browser smoke checks should use demo mode for writes; real hardware validation should use explicit, reversible changes with before/after snapshots.

When extending the app:

1. Keep native protocol codecs independent of UI decisions.
2. Validate intent on the backend and preserve physical Cube identity.
3. Persist before dispatching potentially irreversible hardware work.
4. Preserve room-level control while exposing per-device evidence.
5. Distinguish missing data, cached observations, Cube acceptance and verified readback.
6. Add tests for failure/restart semantics rather than mirroring implementation details.

## Known limits

Hardware DHCP/static-address **writes are not implemented**: a verified original-firmware write format is still needed. App automatic/manual discovery settings do not change hardware DHCP behavior. Pairing/unpairing, advanced valve calibration, automatic backup restoration are also outside this version. No amount of app-side caching can establish radio freshness that the Cube protocol does not report.

See [NETWORKING.md](NETWORKING.md) for protocol evidence and [REVIEW.md](REVIEW.md) for review findings and validation limits.
