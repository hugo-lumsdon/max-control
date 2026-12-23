# Architecture

One Go process serves an embedded Svelte interface and communicates with one original-firmware MAX! Cube. The Cube coordinates its radio devices. There is no database, cloud service or runtime Node server.

```mermaid
flowchart LR
    Browser[Svelte browser UI] --> API[Go HTTP API]
    API --> Client[Cube client and durable queue]
    API --> Planner[Groups and timed exceptions]
    Planner --> Client
    Client -->|TCP 62910 / UDP discovery| Cube[MAX! Cube]
    Cube --> Thermostats
    Client --> Files[Local files]
    Planner --> Files
    Client --> History[Bounded history files]
    API --> History
```

## Source ownership

| Path | Responsibility |
| --- | --- |
| `cmd/server` | Flags, data directory, initialization, workers and listener |
| `internal/httpapi/httpapi.go` | Application routes |
| `internal/httpapi/boundary.go` | Strict JSON decoding, Host/Origin checks, response/error logging |
| `internal/httpapi/configuration.go` | Settings-only export/import |
| `internal/cube/client.go` | State ownership, snapshots and worker lifecycle |
| `internal/cube/transport.go` | TCP sessions, deadlines and polling |
| `internal/cube/ingest.go` | Merge decoded observations into cached state |
| `internal/cube/commands.go` | Submit, journal and execute user intents |
| `internal/cube/command_errors.go` | Recorded-command diagnostics and per-device recovery before explicit writes |
| `internal/cube/reliability.go` | Restart recovery, dispatch validation and readback reconciliation |
| `internal/cube/protocol.go` | Pure frame decoding and native command encoding |
| `internal/cube/settings.go`, `discovery.go` | Cube identity, connection and timezone settings; LAN discovery |
| `internal/cube/pairing*.go` | Bounded inclusion, individual room/link setup, metadata and verification |
| `internal/cube/demo.go` | Isolated simulator |
| `internal/planner` | Saved room selections, reusable weekly presets and timed Holiday overrides |
| `internal/history/store.go`, `query.go`, `recorder.go` | Chunk persistence, aggregation and sampling |
| `internal/storage` | Atomic private JSON replacement and directory synchronization |
| `internal/diagnostics` | Bounded memory log and rotated files |
| `internal/appinfo`, `web/embed.go` | Embedded version/licences and frontend assets |
| `web/src/App.svelte` | Navigation, polling and unsent room/schedule drafts |
| `WeeklyEditor.svelte`, `schedule.js` | Graph interaction, day selection, copying and undo |
| `Diagnostics.svelte`, `CubeSettings.svelte`, `RoomGroups.svelte`, `TemperatureHistory.svelte`, `RoomCard.svelte`, `Exceptions.svelte`, `PresetControls.svelte` | Focused views with in-body sections |
| `rooms.js`, `controls.js`, `history.js`, `tabs.js` | Room semantics, edit conflicts, chart helpers and keyboard tabs |
| `scripts/build.go` | Seven standalone targets and checksum manifests |

## State and concurrency

Startup loads configuration, command recovery state and planner data before starting workers. History initialization can fail independently; heating control remains available and the failure is logged.

The Cube client has two locks: `ioMu` serializes TCP sessions/connection changes; `mu` protects cached state and operations. Snapshots copy mutable collections. A single worker processes the bounded command queue and periodic polls. Refresh requests coalesce instead of blocking HTTP handlers. Discovery is separately bounded and serializes its own requests.

The planner protects its file and exceptions with one mutex. History and diagnostics own independent locks. The browser serializes refreshes; history ignores obsolete requests. Drafts remain separate from observations until explicitly applied, and external changes cannot silently overwrite an edited control.

## Rooms, programmes and time

A native room is the control boundary: one requested programme, target and mode, even with several valves. Target/mode commands use native room addressing. Weekly profiles are sent individually to every changed thermostat using flags/group zero; a single room-broadcast profile does not reliably update every member. Per-valve observations remain separate. A wall thermostat supplies the room measurement when available; otherwise valid valve readings are averaged. Conflicting valve targets/programmes are flagged.

Cube receipt timestamps do not establish fresh radio measurements. `ActualUpdated` records when a different temperature was first observed; repeated identical Cube replies do not reset it. `ReadingAge.svelte` advances the displayed age independently of polling. Room averages use the oldest contributing observation; wall thermostat readings take precedence. Live measurements remain in memory only and are not restored from history or logs at startup. Missing temperature fields and retained observations stay distinct from link-error flags.

Periods contain an end boundary in minutes after midnight and temperature. Wire day order starts **Saturday**; display order starts Monday. Explicit mappings prevent accidental day shifts. Native limits are thirteen periods, five-minute boundaries and 0.5°C increments from 5–30°C.

The editor groups equal programmes into coloured layers. Day selection is temporary, not a permanent link. Replacing differing selected days is explicit; undo restores a whole-week draft, while revert restores selected baseline days. The baseline advances after confirmed readback, not merely queue acceptance.

Holiday overrides use local Cube time and thirty-minute expiry steps. Future exception starts need the app running; delivered expiry runs on the thermostat. Supported hardware clock/DST settings are UK, Central European and UTC. An app-only IANA override is separate.

## Writes and recovery

Normal polling retains one TCP session and requests `l:` every twenty seconds. One `ioMu` owner reads/writes at a time; explicit writes and pairing replace the polling session for a fresh greeting and configuration verification. A changed live inventory triggers one full-greeting probe, rather than reconnecting continuously. Transport failures discard the session; the next worker poll reconnects. RF commands with uncertain acknowledgement are never retried by connection recovery.

`backup.go` keeps two atomic, versioned configuration snapshots under `recovery/`, excluding observations and temporary targets. A complete, serial-bound configuration is required; empty metadata, incomplete fragments, missing members, pending writes and active pairing cannot replace the healthy baseline. Startup can import one of the eight newest complete legacy diagnostic snapshots. Each recovery file is capped at 1 MiB when read.

Automatic metadata repair requires two complete reads, the same Cube serial, matching C-message identities/rooms for every saved device and an exact live-address set. It writes only native `m:` metadata, with a durable attempt marker before the first byte, then verifies a fresh greeting. Uncertain attempts survive restart and block replay. Guided re-pairing is explicit and checks address, serial and type before setup, restores saved room IDs and weekly programmes, links recovered room members, and resumes Auto without restoring transient temperature overrides. Existing pairing journals retain interrupted setup progress.

Persistent sessions advance the last sampled Cube wall clock using elapsed time and its IANA zone while live reads remain recent, including DST transitions. The GUI labels extrapolated clocks; it never substitutes host local time for an unknown Cube clock.

1. Validate intent and Cube identity; persist a queued operation.
2. Revalidate at dispatch, including radio allowance and current room membership.
3. Save a diagnostic Cube snapshot and mark the journal attempted **before** a possible write.
4. Send through the serialized transport, then reconcile later readback for up to two minutes.

Definitely unsent commands can recover after restart. Attempted commands become interrupted and are never blindly replayed. The entire recovered journal is validated before any work is queued. A multi-command programme update can partially succeed; acceptance/cached readback cannot independently prove radio delivery.

The L-message error bit is a recorded Cube command error, with its failed-command byte retained for diagnostics. Explicit room writes acknowledge existing errors with per-device `r:01` commands before RF settings packets; original status is backed up first. Each clear uses the normal journal/acknowledgement path and stops on failure. Polling never clears errors, and a clear is not proof of fresh radio delivery or a repaired valve.

Groups are reusable room selections. Exceptions persist per-room operation results, distinguish missed starts from success and prevent overlapping room overrides.

## Files and configuration restore

| File/directory | Content |
| --- | --- |
| `settings.json` | App connection, bound Cube serial and timezone override |
| `recovery/healthy.json`, `previous.json` | Last two complete healthy Cube configurations, bound to serial |
| `recovery/attempt.json` | Durable metadata-repair attempt marker; prevents uncertain replay |
| `planner.json` | Room groups, day/weekly presets and temporary exceptions |
| `pairing.json` | Explicit inclusion progress; never automatically replayed |
| `operations.json` | Durable command journal |
| `backups/` | Diagnostic Cube snapshots saved before writes |
| `logs/` | JSON-line logs, 1 MiB plus one previous file |
| `history/` | Checksummed minute records, default 16 MiB hard cap |

JSON replacement uses private temporary files, synchronization and rename. Callers serialize writes. Configuration export contains a version, settings, groups and presets only; it excludes exceptions and all observations/operations. Import rejects unknown fields, unsupported versions, foreign Cube identities and invalid groups/rooms. Connection changes wait for pending work.

Configuration restoration holds the planner lock, persists replacement groups and commits settings. If settings fail, groups and presets are rolled back; rollback I/O failures are surfaced. Each file is replaced atomically, but the two-file restore is not a crash-atomic transaction. Import never queues hardware writes. Older diagnostic snapshot exports are not configuration files.

History uses 16-byte records with CRC32 in chunks up to 64 KiB. It deduplicates per room/minute, truncates partial tails on reopen and evicts oldest chunks before exceeding its cap. Queries bound output size, average measurements and use the last target per bucket while preserving gaps. See [the format](HISTORY.md).

## Interface and HTTP boundary

Sidebar navigation selects the main task. Body tabs separate related views: Rooms/Groups, Logs/Devices, Settings sections and room histories. The schedule retains one graph, an exact-point inspector and separate day/weekly libraries. Room cards own quick-control drafts and filtering; there are no separate room routes. Log and activity panes scroll independently. Smaller screens reflow; graphs retain their own horizontal scroll area.

Read routes: `/api/state`, `/api/planner`, `/api/history`, `/api/logs`, `/api/logs/download`, `/api/backup`. Mutations: `/api/refresh`, `/api/devices/{address}`, `/api/settings`, `/api/groups`, `/api/apply`, `/api/exceptions`, `/api/discovery`, `/api/presets`, and configuration import at `POST /api/backup`.

The listener defaults to loopback. Strict JSON, body limits, security headers, Host validation and Origin checks protect the local browser boundary. There is no account system or TLS; remote access needs an authenticated reverse proxy. See [security](../SECURITY.md).

## Build and validation

The frontend is built once and embedded with timezone data and licence notices. CGO is disabled. The final artifact is a single executable, including in the optional Docker image. Cross-compilation covers Windows/macOS/Linux and common architectures; native CI covers Go on those operating systems and browser tests on Linux.

See [tests](TESTING.md) and [dependencies](DEPENDENCIES.md). Hardware unpairing, DHCP/static writes and advanced calibration are outside the implementation; the network write format has not been verified.

Schedule packets use `0x10 | day` for the upper part, never `0x08 | day` (which can address day groups). Short programmes use one packet. This is guarded by an independent [FHEM frame-format fixture](https://github.com/fhem/fhem-mirror/blob/master/fhem/FHEM/10_MAX.pm). Cube acceptance is followed by programme comparison on every room member.

Pairing reserves `ioMu`, sends a bounded `n:003c` inclusion and stops it with `x:`. The new device receives a direct group-ID command, bidirectional room links and the existing programme where appropriate. Existing room programmes are untouched. Native V2 metadata is written in acknowledged 1900-character base64 blocks. Progress is persisted before mutation; readback is checked for up to two minutes. Cancellation, interruption, incomplete setup and explicit retry are distinct. No inclusion or setup is replayed on restart. See the original [inclusion format](https://github.com/Bouni/max-cube-protocol/blob/master/N-Message.md) and [metadata format](https://github.com/Bouni/max-cube-protocol/blob/master/M-Message.md).

Boost duration writes use native `0x12` packets addressed to individual radiator valves. Only the duration bits change; each valve’s opening, maintenance and calibration bytes come from its latest configuration. Readback verifies every valve in the room. Accepted Boost operations journal the estimated start and each valve’s configured duration. Browser countdowns use this evidence, retain gaps/unknown start times, and never dispatch an automatic stop; the hardware restores its previous mode itself.

Room ticks for a named week are derived from all seven reported days, with redundant adjacent equal periods normalised. Every linked valve must match; missing programmes remain unknown. There are no synthetic groups. Saving a weekly name changes only the library; Apply explicitly sends the draft to checked rooms. Day presets contain one day, weekly presets contain seven. A versioned migration seeds day examples once while preserving existing weekly libraries and explicit empty libraries.

Room ordering and named display sections live in browser storage, scoped to the Cube serial. Cards and table share this layout; table sorting operates within sections. Layout changes never alter native Cube rooms or dispatch heating commands.

Optional point names are stored separately from native period values in preset metadata. Editor drafts decorate points for copying/undo, then strip names at the HTTP hardware boundary. Cube readback maps labels by start time, so redundant points cannot shift a name onto the wrong period. Names are unique per day and may repeat across days/weeks. Configuration import is bounded at 8 MiB, including JSON escaping of the largest valid template library. Restored nested slices are owned by the planner.

Resume verification requires Auto mode and each member’s target to match its current programme using a recent Cube wall clock. Unknown clocks or incomplete programmes cannot confirm Resume. Snapshot-only scheduled targets support discrepancy warnings without overwriting hardware observations. Multi-room programme application tracks all requested operations, including queue rejection and partial failure.
