# MAX Control user manual

MAX Control runs locally and controls an original-firmware eQ-3 MAX! Cube. The Cube coordinates the thermostats and keeps their native weekly programmes. You use a browser to view rooms, edit programmes and diagnose problems.

[Quick start](#start-the-application) · [Rooms](#rooms-and-valves) · [Schedules](#edit-a-weekly-programme) · [History](#temperature-history) · [Groups](#room-groups) · [Exceptions](#temporary-exceptions) · [Settings](#connection-and-clock-settings) · [Troubleshooting](#diagnose-a-problem)

Room/control screenshots show a real home installation, published with the maintainer's permission. The History example uses clearly labelled synthetic simulator observations. Room names, readings and warnings are examples from that installation, not defaults or promises about your hardware. Capturing these screens did not change its heating settings.

## Start the application

1. Download the executable matching your operating system and processor from [Releases](https://github.com/hugo-lumsdon/max-control/releases).
2. On Linux or macOS, give it executable permission with `chmod +x FILENAME`, then run `./FILENAME`. On Windows, run the `.exe`.
3. Keep the process running and open **http://127.0.0.1:8080**. The terminal shows the listening address and data directory.
4. Allow local-network access if your OS asks. In **Settings**, use discovery or enter the Cube's IP address.

The executable contains the GUI. It needs no installer, Java, Go, Node or Docker at runtime. The files are currently unsigned; signing/notarization is not provided. Quit with Ctrl+C in the terminal. Quitting leaves native weekly programmes running, but prevents the application from starting future exceptions.

| Download suffix | Use it for |
| --- | --- |
| `windows-amd64.exe` | Windows on Intel/AMD x64 |
| `windows-arm64.exe` | Windows on ARM64 |
| `macos-amd64` | Intel Mac |
| `macos-arm64` | Apple Silicon Mac |
| `linux-amd64` | Linux on Intel/AMD x64 |
| `linux-arm64` | Linux on ARM64, including 64-bit Raspberry Pi OS |
| `linux-armv7` | Linux ARMv7, including supported 32-bit Raspberry Pi systems |

## Rooms and valves

Choose **Rooms** for temperatures, targets, mode, battery warnings and radio allowance. Open **Valve details** on a room card for the hardware observations, or **Control room** for its target, mode and programme.

![Room overview showing five rooms and separate details for the Extension's two valves](images/rooms.png)

A room has **one programme, target and mode**. Two valves in the Extension are controlled together. Their individual measured temperatures, opening percentages, battery states and error flags remain separate.

![One room programme with two valve-detail rows](images/room-valves.png)

A wall thermostat is the preferred temperature source. Otherwise the room summary uses available valve readings and labels the source. If only one of two valves provides a temperature, it says so. A missing temperature field does not prove that a valve stopped responding. The Cube can return cached values; a recent Cube poll does not prove a fresh radio measurement.

If native valve targets or programmes disagree, the application shows a warning. Inspect the readings, then explicitly apply the intended room programme or target to synchronize them. Different opening percentages alone are normal.

### Change a target or mode

1. Open a room and adjust **Target °C**, or use the plus/minus buttons.
2. Select **Heating mode**: Auto, Manual or Boost.
3. Click **Apply target to room**. Review Activity for the result.

Manual holds the requested target. Auto uses the weekly programme; an explicit Auto target lasts until its next scheduled change. Boost invokes the thermostat's native Boost behavior. A mode-only Manual/Boost change preserves the current common room target; if targets disagree, choose an explicit temperature.

**Resume programme now** sends native Auto without reusing a stale target. Use it to end a manual hold or an already-started exception. If the Cube changes the room while you are editing, **Use latest values** resolves the conflict before another write.

## Edit a weekly programme

Choose **Schedules → Weekly schedule**, then a room in **Room programme**. All seven days appear on one graph. Different colours represent distinct programmes; matching days share a colour. The tiles use the same colours as the graph.

![Weekly graph with matching day colours, selected points and destination rooms](images/weekly-schedule.png)

### Select days

- Click a day tile to select only that day.
- Check other day tiles to include them in the edit. Read **Editing …** above the graph before changing values.
- Click a coloured graph layer to select the days using that programme.
- Selecting several different programmes does not merge them. Graph editing stays disabled until you explicitly copy a programme into the selected days.

Matching colours are a visual grouping, not a permanent link. Editing Monday alone makes it different from the other days. No separate unlink/link operation is required.

### Change time and temperature

Drag a point to change its start time and temperature. Use the selected-point controls for exact values. The first period starts at midnight and the final period ends at 24:00.

Keyboard users can focus a point and use the arrow keys: up/down changes temperature by 0.5°C; left/right moves a boundary by five minutes. Shift changes horizontal movement to thirty minutes. Delete/Backspace removes a selected point where allowed. **Add point** or double-clicking the graph adds a period. **Period values** exposes the tabular editor.

Each day allows up to thirteen periods, five-minute boundaries and temperatures from 5–30°C in 0.5°C steps. Draft changes do not write to the Cube.

### Make Wednesday match Monday again

1. Click Wednesday so **Editing Wed** is shown.
2. Under **Use programme from**, select Monday.
3. Click **Replace Wed**.

Only Wednesday changes. To replace several days, select those days first and check the names on the replacement button. To edit differing days together, use the same explicit replacement before editing their shared graph.

### Undo, revert and apply

**Undo** restores the previous whole-week draft. **Revert Wed edits** (or the other selected-day names) restores only those days to the last loaded/confirmed programme. Reverting Wednesday leaves a separate Tuesday edit intact.

Select destination rooms in **Apply to rooms**, then click **Apply week to …**. A room containing two valves is a single destination. Activity distinguishes queueing, acceptance and readback verification. The revert baseline advances only after confirmed readback, or successful simulation in demo mode.

A multi-command programme update is not atomic: some commands can succeed before another fails. After an uncertain/partial result, inspect Activity and reload current Cube state before deciding what to resend. A pre-write backup is saved locally.

## Temperature history

Choose **History** in the sidebar. Each room has one graph with a solid blue measured-temperature line and a dashed orange reported-target line. Use **Both**, **Measured only** or **Target only** to compare either series. The target is what the Cube reports, not a reconstruction from the current schedule.

![Temperature history with measured and target overlays; synthetic simulator example](images/temperature-history.png)

Select **Last hour**, **24 hours**, **7 days**, **30 days** or **90 days**. Hover to inspect a reading, or expand **Recent samples** for a table. Short views use minute samples; long views show their averaging interval. Missing data and long recording interruptions leave gaps. Cached Cube observations remain explicitly labelled.

History starts while the app is running, even with the browser closed. It does not backfill past temperatures. It uses compact flat files capped at 16 MiB by default; the toolbar shows usage, cap and oldest observation. Start with `--history-mib 64` (or `MAX_HISTORY_MIB=64`) to change the cap to 64 MiB. Accepted values are 1–256 MiB; oldest chunks are automatically removed as needed. Five rooms use about 112.5 KiB per day, so the default cap holds roughly 145 days.

For two valves, the graph follows the same room measurement rules as the live controls; different valve targets are not averaged. History never sends commands. See [the history guide](HISTORY.md) for the exact file format and recovery behavior. Copy the `history/` folder with the stopped application's data-directory backup: JSON exports do not contain the binary history.

## Room groups

Open **Schedules → Room groups**. Enter a group name, select its rooms and click **Save group**. **Plan this group** selects those rooms in the weekly editor. You can also choose a saved group in the destination selector and exception form.

Groups are application shortcuts. They do not pair devices, change native Cube room assignments or permanently link room programmes. **Remove group** removes the shortcut, not the rooms or their schedules.

## Temporary exceptions

Open **Schedules → Exceptions** for a temporary target in selected rooms.

![Exception form with temperature, start/end time and destination rooms](images/exceptions.png)

1. Give the exception a name and temporary temperature.
2. Keep **Start now** selected, or clear it and choose a future start.
3. Set an end time on a :00 or :30 boundary.
4. Select rooms or a group, then **Save exception**.

Inputs use the browser's timezone. The application converts the expiry to the configured Cube clock. Keep the app running for a future start; native Holiday mode handles expiry after delivery. Overlapping exceptions in the same room are rejected.

Cancel a future exception with **Cancel exception**. Once submitted, use the room's **Resume programme now** control to end it early. “Active” means its command was confirmed; “completed” means a confirmed override reached its planned end. A missed or unverified delivery is not reported as successful. Holiday expiry itself is not independently verified by the application.

## Connection and clock settings

![Manual Cube connection, reported clock and native timezone selection](images/settings.png)

### Find the Cube

In **Settings → Connection**, choose **Automatic discovery** or **Manual IP or hostname**. **Find Cubes** searches the LAN; select a candidate when needed and **Save connection**. Manual addresses accept a hostname/IP and optional port (default 62910).

Automatic mode remembers the Cube's physical serial number and last known address. This prevents it silently selecting a different Cube after DHCP changes. Discovery usually cannot cross routed subnets, guest Wi-Fi isolation or Docker bridge networks; use a manual address when necessary. Connection changes are blocked while commands are pending.

These settings control how the application reaches the Cube. **Changing the Cube's own DHCP/static-address configuration is not implemented.** Use a router DHCP reservation for a stable IP.

### Set the Cube clock

The header shows the Cube's reported local time, minute precision and read age. **Timezone on the Cube → Save Cube clock** writes current time and the selected UK, Central European or UTC DST rules. No clock changes are made automatically. Weekly programme times remain local clock times.

The advanced **App timezone override** is different: it changes the application's interpretation and does not write the Cube. Prefer the detected native timezone unless you have a specific reason to override it.

## Diagnose a problem

Open **Logs** from the sidebar or header. The top panel shows connection state, address, poll timing, queue and radio allowance. The device table separates valid/invalid records, missing/retained measurements, battery warnings, raw flags and device errors.

![Diagnostics with per-valve status, measurement provenance and warning logs](images/diagnostics.png)

Use **Level** and **Filter logs** to find a device address, operation ID or message. **Download logs** exports JSON lines. **Poll Cube** requests another read; normal polling is every twenty seconds. Frequent polling does not force every thermostat to send a fresh measurement.

| Symptom | What to check |
| --- | --- |
| Cube disconnected | Power/network, manual IP/port, firewall and another app holding the Cube connection |
| Discovery finds nothing | Same LAN/subnet; use a manual address across routed or Docker networks |
| Temperature missing | Device table: omitted field versus invalid record/device error; do not infer radio failure from omission alone |
| Old reading after a recent poll | Cube cache; inspect whether the value was included or retained and when it changed |
| Low battery | Identify the exact valve in details and replace its batteries |
| Different valve programmes/targets | Inspect room warning and explicitly apply the intended shared room settings |
| Write blocked at high radio allowance | Wait for allowance to recover; writes are blocked at 90% or above |
| Partial/rejected/uncertain command | Inspect Activity, logs and current Cube state before retrying |
| Journal/settings/log file error | Check data-directory ownership, permissions and free disk space; inspect the displayed error |
| Future exception did not start | Was the app running, Cube connected and queue healthy before its end time? |

### Activity states

| State | Meaning |
| --- | --- |
| Queued / sending | Durably queued or being processed |
| Accepted | Cube acknowledged commands; readback is still pending |
| Confirmed | Current cached Cube configuration matches the request |
| Simulated | Applied only to demo devices |
| Partial | Commands were stopped/rejected; some changes may have reached hardware |
| Uncertain | Connection/acknowledgement failed after a possible write |
| Unverified | Accepted but no matching readback within two minutes |
| Interrupted | Restart prevented safe replay or verification |
| Superseded | A newer write replaced an older expectation |
| Failed | Operation could not complete; read the detail for whether dispatch occurred |

## Data, backup and upgrades

The executable is replaceable; configuration lives separately:

| OS | Default directory |
| --- | --- |
| Linux | `$XDG_CONFIG_HOME/max-control`, normally `~/.config/max-control` |
| macOS | `~/Library/Application Support/max-control` |
| Windows | `%AppData%\max-control` |

Stop the process before replacing its executable. Keep the same data directory to retain settings, groups, exceptions and command history. **Download backup** exports the current Cube/planner snapshot for inspection. For a complete application backup, copy the stopped application's data directory, including settings, journal, planner, logs and pre-write backups. Automatic restore is not implemented.

Definitely unsent queued commands may recover after restart when tied to the same Cube identity. Anything that might already have been sent is not blindly replayed. Review interrupted work before retrying. Do not run two processes against the same data directory, or reuse one directory for different physical Cubes.

## Useful command-line options

```sh
./max-control-linux-amd64 --cube 192.0.2.10:62910
./max-control-linux-amd64 --data ./my-heating-data
./max-control-linux-amd64 --listen 127.0.0.1:8082
./max-control-linux-amd64 --demo
./max-control-linux-amd64 --version
./max-control-linux-amd64 --licenses
```

Saved connection settings override the initial `--cube` value on later starts. `MAX_CUBE`, `MAX_DATA`, `MAX_LISTEN`, `MAX_CUBE_TIMEZONE`, `MAX_HISTORY_MIB` and `MAX_ALLOWED_HOST` provide environment defaults. `--allowed-host` permits named reverse-proxy hosts; it does not add authentication.

Demo mode never connects to heating hardware. It defaults to a separate `demo` data subdirectory. An explicit `--data` path is used as-is, so keep it separate from your live data. Demo temperatures are synthetic.

## Optional Docker

The Docker builder uses Node 26 LTS to build the frontend and embeds it in the Go executable in temporary build stages. The final image contains the executable and writable `/data`; it does not run Node or Go toolchains. Compose stores application data in a volume and exposes the UI on host loopback. Supply `MAX_CUBE=192.0.2.10:62910` if discovery cannot cross the container network.

## Access and limitations

Keep the default loopback listener for local use. There are no accounts or built-in TLS. Remote access needs an authenticated reverse proxy; do not expose the app or Cube directly to the public internet.

This version does not pair/unpair devices, write hardware DHCP/static settings, provide advanced valve calibration, automatically restore backups. It is independent of eQ-3/ELV and was generated using OpenAI Codex under maintainer direction. See [architecture](ARCHITECTURE.md), [testing](TESTING.md) and [security](../SECURITY.md).
