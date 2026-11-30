# Temperature history

The **History** screen records and compares each room's measured temperature with the target actually reported by its valves. It is independent of the weekly schedule editor and never sends heating commands.

- Solid blue: measured room temperature.
- Dashed orange: reported target temperature, drawn as a step line.
- **Both**, **Measured only**, **Target only**: select the series to display.
- Time range: last hour, 24 hours, 7 days, 30 days or 90 days.
- Hover a graph to inspect a point. **Recent samples** provides an accessible table of the latest twelve displayed points.

One graph represents one room, including rooms containing several valves. A valid wall thermostat supplies its measurement when available; otherwise available valve measurements are averaged. Consistent valid valve targets supply the room target. Conflicting targets produce a gap and an explicit warning, not an invented average target.

## Observation semantics

The recorder stores at most one observation per room per UTC minute. It runs even when no browser is open. Recording begins after startup; there is no historical import or backfill from the Cube. A change inside a minute can appear in the following sample rather than immediately.

A recent Cube read does not prove a fresh radio measurement. Retained measured values are recorded as cached observations and labelled accordingly. A repeated packet does not reset freshness: a temperature first observed before the sample minute is marked retained, as is an unknown observation age. Earlier files retain their original flags; they cannot retrospectively establish measurement freshness. Even a value present in a packet is still a Cube observation. History does not establish physical RF delivery or actual heating response.

Offline snapshots, or snapshots not refreshed for more than ninety seconds, produce unavailable points. Missing measured/target values break their own series rather than turning into zero. Longer recording gaps also break the lines. The application does not fabricate data for time when it was stopped.

The last hour and 24-hour views retain minute resolution. Longer views return at most approximately 1,440 buckets per room: measured values are means, targets are the last observation in each bucket. A missing measurement or target within a bucket leaves a gap for that series. The screen states the aggregation interval. Short target changes can be hidden at coarse ranges; use a shorter range for detail.

Timestamps are stored in UTC and displayed in the configured Cube/application timezone. Room IDs follow the native Cube room assignments. Renaming a room retains its history; externally deleting/reusing native room IDs can associate retained observations with the reused ID. Use a separate data directory for a different Cube.

## Disk cap and retention

History uses flat binary files under **`<data directory>/history/`**. No database or extra runtime dependency is needed.

The default cap is **16 MiB** for managed history files, including their headers. Override it when starting the app:

```sh
./max-control-linux-amd64 --history-mib 64
```

Or set `MAX_HISTORY_MIB=64`. Accepted values are 1–256 MiB. Docker users can supply that environment variable to their container. The cap controls temperature history, not command backups, logs or other application state.

A room uses **16 bytes per minute**, approximately **22.5 KiB per day**. At 16 MiB, five continuously sampled rooms retain roughly **145 days**; ten rooms retain roughly 72 days. Actual retention depends on room count and uptime. The History toolbar shows actual bytes, cap and oldest retained observation.

Files roll in chunks of at most 64 KiB. The oldest chunks are removed **before** another append would exceed the cap. A smaller cap takes effect on next startup and removes old chunks immediately. Chunk-level eviction makes retention approximate; it never removes native heating programmes.

## Flat-file format, version 1

Each managed filename is a twenty-digit increasing chunk ID followed by `.bin`. Each file starts with the eight ASCII bytes `MAXHIST1`, then fixed sixteen-byte records. All numeric fields use little-endian encoding.

| Record bytes | Value |
| --- | --- |
| 0–3 | UTC Unix minutes, unsigned 32-bit |
| 4–5 | Native room ID, unsigned 16-bit |
| 6–7 | Measured temperature × 100, signed 16-bit |
| 8–9 | Reported target × 100, signed 16-bit |
| 10–11 | Flags: 1 measured present, 2 target present, 4 retained/cached measurement, 8 mixed targets, 16 Cube unavailable |
| 12–15 | IEEE CRC-32 of bytes 0–11 |

Presence flags distinguish unavailable values from real zero degrees. No room names or credentials are stored in records. The cap is a startup option; repeat it in your command, environment or service configuration on later starts.

Each successful append is file-synchronized. A failed append is retried at the last complete boundary. On restart, partial trailing records are truncated; records with a bad checksum are skipped. Unknown/broken file headers are reported instead of overwritten.

Queries scan buffered chunks under a store mutex and bound the returned resolution independently of retained data size. A process restart reconstructs recent room timestamps from complete records and avoids duplicate samples in the same minute. No separate mutable index or unbounded journal is necessary.

## Errors and backup

Read/write errors appear on the History screen and in Logs with the `history` component. A history initialization failure leaves heating control available. Check disk space and ownership of the data directory. Copy the stopped application's history folder as part of a full data-directory backup; the Settings **Download configuration** does not include these binary files.

Do not share one writable data directory between application processes. If a header is damaged, stop the application and preserve a copy before moving the affected history files out of the directory. The application can then start a new history; automatic repair/import of unknown formats is not provided.

See [user manual](USER_MANUAL.md), [architecture](ARCHITECTURE.md) and [tests](TESTING.md).
