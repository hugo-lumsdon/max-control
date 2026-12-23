# MAX! Control manual

MAX! Control talks to an original-firmware MAX! Cube. The Cube coordinates the thermostats; the app provides local controls in your browser.

## Start and connect

1. Download and run the executable for your machine. Linux/macOS: run `chmod +x` on it first.
2. Open **http://127.0.0.1:8080**.
3. In **Settings → Connection**, choose automatic discovery or enter the Cube’s IP/hostname. Save the connection.

Automatic discovery follows the same Cube’s serial number if its DHCP address changes. Discovery normally stays within one LAN. Close other integrations holding the Cube’s connection. Use a separate `--data` directory for another physical Cube.

Nothing is installed as a service. Stop the app with Ctrl+C in its terminal. Weekly programmes remain on the heating hardware. Future exception starts and history recording require the app to run.

Try `--demo` without connecting to hardware. Demo data uses a separate subdirectory unless you explicitly supply `--data`.

## Rooms

**Rooms** shows measured temperature, reported target and status. A wall thermostat supplies the room measurement when available; otherwise available valve readings are averaged. Missing measurements do not mean a valve has failed. Radio errors are shown only when the Cube reports them. A target-difference warning compares each valve’s reported target with its programme at the current Cube time. It can indicate a temporary override or lagging Cube status; the app never silently replaces the reported value. Valve details show both values.

### Temperature age

Rooms and valve details show the last reported temperature with a small age indicator. New values appear automatically. For an average, the age belongs to the oldest contributing reading. Repeated Cube replies cannot prove a fresh radio measurement, so the age advances until a different temperature is observed. Temperatures are kept only in memory during the current run; startup does not reload old readings from disk. A dash means no temperature has been reported.

A room has one programme, target and mode, including rooms with several valves. Edit the target or the **Auto / Manual** toggle, then choose **Set** (or press Enter). Set appears only for unsent changes. Warnings sit beside the measured temperature. Fixed-size cards never scroll internally; footer tabs show Control or one valve’s details.

**View** switches between Cards and Table. The table has inline room controls; click a room name for valve details. **Columns** selects reported fields, including individual valve values, identifiers, warnings and timestamps. Click headings to sort; drag column edges (or focus an edge and use arrow keys) to resize. View, columns, widths and sorting are remembered in this browser. Unsent edits survive switching views.

**Boost** starts immediately and returns to the previous mode and target automatically. **Settings → Boost** sets every radiator valve in a room to 5, 10, 15, 20, 25, 30 or 60 minutes while preserving each valve’s opening and calibration. Small **≈ m:ss** estimates survive page reloads; the Cube does not report a countdown. Boost started elsewhere has no known start time. Different valve openings are normal; conflicting targets/programmes remain visible.

![Room cards](images/room-cards.jpg)

![Room table](images/rooms.jpg)

![Linked valve details](images/room-valves.jpg)

**Layout** creates named sections such as Ground floor. Drag a card by its grip to reorder it or move it into a section; the same organisation appears in Table. Layout also has section selectors and up/down controls for keyboard use. Table sorting works within sections; **Columns → Use card order** restores manual order. Layout is saved per Cube in this browser, outside configuration exports.

Use the **Groups** tab within Rooms to save reusable selections such as Downstairs. These select destination rooms in the schedule editor; they do not change hardware room assignments.

## Weekly schedules

Choose **Schedules → Weekly schedule** and select a saved name, or a **Custom · Room** programme. The graph overlays the week; matching programmes share a colour, including the day tiles.

- Click a day to edit it, or check several matching days. Click a coloured layer to select its matching days.
- Drag a point or enter its exact start time and temperature below the graph. Give it an optional name such as **Morning** in the same inspector. Arrow keys adjust a focused point; Shift changes time steps from five to thirty minutes.
- Double-click the graph or choose **Add point** to split a period. **Remove point** joins it back.
- For differing selected days, choose **Use programme from**, then **Replace …** before editing them together.
- To make Wednesday match Monday, select Wednesday, choose Monday as the source, then **Replace Wed**.
- **Undo** restores the previous edit. **Revert … edits** restores selected days from the last loaded programme.

Point names are saved with day presets and named weeks, and included in configuration exports. Names must be unique within a day; reuse them on other days or in other schedules. They are app labels and never sent to the Cube.

Each day supports thirteen periods, five-minute boundaries and 0.5°C increments between 5 and 30°C. Editing does not send commands. Select destination rooms, optionally using a saved group, then **Apply week to …**.

![Weekly editor](images/weekly-schedule.jpg)

![Optional point name](images/point-names.jpg)

Check **Activity** for queued, accepted and readback-confirmed results. Several writes may partially succeed. After an uncertain result, inspect the current Cube programme before retrying. Pre-write Cube snapshots are saved locally for diagnosis.

### Presets

**Day presets** build the week from reusable day patterns:

1. Choose **Mon–Fri**, select **Morning & evening**, then **Apply to selected days**.
2. Reopen Day presets, choose **Sat–Sun**, select **Daytime** and apply it.
3. Choose **Save… → Save as new…** and name the finished week, such as **Home routine**.

The shipped day patterns heat to 21°C from 06:00–09:00 and 17:00–22:00 (Morning & evening), or 07:00–22:00 (Daytime), with 16°C otherwise. Away stays at 16°C. Select one day, or matching days, to save a new day preset. Both libraries support updating and deleting saved entries; existing full-week examples are retained.

The **Weekly schedule** selector names the whole week. **Save…** offers **Save changes** for an existing week or **Save as new…** for a copy. **Rooms** opens a checklist: selecting a saved week ticks rooms whose linked valves all report that programme. Change the ticks to choose where **Apply** sends it; unchecked rooms keep their programmes. No automatic schedule groups are created.

![Weekly room checklist](images/schedule-rooms.jpg)

**Day presets** stays beside the graph’s day-editing controls, separate from the weekly selector.

Loading or saving changes only the draft/library. **Apply week to …** sends the finished programme to rooms. Both libraries are included in configuration backups.

![Day presets](images/presets.jpg)

## Temperature history

Choose **History**, then a room tab. Display measured temperature, reported valve target or both; select the time range. Hover for a reading or expand **Recent samples**. Missing data and recording interruptions leave gaps. Repeated last-reported values are labelled; minute samples are not independent valve measurements.

![Temperature history](images/temperature-history.jpg)

Recording starts while the app runs, even with the browser closed. It cannot recover past temperatures. Files are capped at 16 MiB by default, enough for about 145 days for five rooms. Change the cap with `--history-mib 64` (1–256 MiB). Oldest chunks roll off automatically. See [history storage](HISTORY.md) for format and aggregation details.

## Temporary exceptions

**Schedules → Exceptions → New exception** creates a temporary room target using native Holiday mode. Select rooms, temperature, start and end; end times use thirty-minute steps. Future starts require the app to run. Once delivered, the thermostat handles expiry.

**Resume programme now** ends a room override without resending its old target. Cancelling a future exception prevents dispatch; inspect Activity for anything already sent.

![Temporary exception](images/exceptions.jpg)

## Settings

Use the tabs within **Settings**:

- **Connection:** Cube discovery or a manual app connection address. This does not change the Cube’s own network configuration. Hardware DHCP/static writes are not supported; use a router DHCP reservation for a fixed address.
- **Clock & timezone:** write UK, Central European or UTC clock/DST rules. The thin top bar shows reported Cube time and its read age. The advanced app-only IANA override changes interpretation without changing hardware; clear it before writing the Cube clock.
- **Boost:** save the native Boost duration on the selected room’s radiator valves; existing valve opening and calibration settings are preserved. Hardware settings stay on the valves and are not included in the app configuration export.
- **Configuration:** download app connection settings, the timezone override, room groups and presets. Choose a file, review the preview and click **Restore configuration** to replace those settings. Imports must belong to the same Cube and contain valid room IDs. Pending commands must finish before connection changes.

Configuration files exclude Cube snapshots, unsaved drafts, exceptions, operations, logs, readings and history. Saved day and weekly templates are included. Restore never schedules or replays heating commands. Older Cube/planner snapshot exports are diagnostic files and cannot be imported as configuration.

![Connection settings](images/settings.jpg)

![Configuration backup and restore](images/configuration.jpg)

![Boost duration settings](images/boost-settings.jpg)

## Add a device

Choose **Add device** on Rooms, or **Settings → Devices**. Enter a name and select an existing room or create a new one. Click **Start pairing**, then put one device into pairing mode using its Boost/OK button (follow the device manual).

The window lasts sixty seconds and can be cancelled while listening. Existing-room valves receive the room programme and settings; new rooms keep the device’s own programme until you apply one. Room links and metadata are saved on the Cube. Status distinguishes detection, setup and confirmed readback.

Pairing needs radio usage below 80% and no pending commands. Writes pause during setup/verification. Incomplete or interrupted setup is shown explicitly; inspect Logs before **Retry device setup**. Pairing never restarts automatically. **Paired devices** lists valves, wall thermostats and contacts. Cube discovery finds controllers; pairing adds devices.

![Add device](images/pairing.jpg)

## Cube recovery

Open **Settings → Recovery** to see the last healthy backup and any missing valves. The app keeps two configuration versions automatically, bound to the Cube's serial number. Empty or incomplete device lists do not replace the healthy backup. Existing complete pre-write snapshots can supply the first backup after upgrading.

If only room metadata is missing, the app can restore it after two successful reads prove every saved device still has matching configuration and a live record. It writes no heating settings, verifies a new greeting, and blocks automatic retries after an uncertain attempt.

If device links are missing, select **Re-pair valve**, then put that physical valve into pairing mode using its manual. The app checks its address and serial before restoring its room, links to existing room members and saved weekly programme in Auto. Repeat for each missing valve. Wrong devices are rejected before setup. **Retry device setup** handles interrupted setup; **Restore week** handles a known valve whose programme differs. Temporary overrides and measured temperatures are never restored. Other valve parameters are retained by the device, not rewritten by this recovery flow.

Normal twenty-second polls reuse one TCP connection. Explicit writes/pairing and a changed live inventory may obtain a fresh greeting; failed connections reconnect on a later poll. This reduces connection churn but does not guarantee protection against Cube firmware or hardware faults. During long sessions the displayed Cube clock is advanced from its last sample and labelled **Estimated**.

![Guided Cube recovery](images/recovery.png)

## Logs and troubleshooting

Choose **Logs** in the sidebar. **Logs** and **Devices** are separate tabs. Logs have their own scrollbars, a search field and a severity filter. Search messages, component names, device addresses or operation IDs. **Download logs** exports JSON lines. Device-specific links open the same log view with its filter filled in.

The Devices tab shows received status, temperature provenance, timestamps and hardware flags. **Cube command error** identifies a recorded failed command, not a physical display F-code. Before a requested room write, the app saves the original status and acknowledges recorded errors; recovery failure stops the write. Polling never clears errors. **Poll Cube** requests a read; it does not force fresh radio measurements. The app normally polls every twenty seconds.

| Symptom | Check |
| --- | --- |
| Cannot open the app | Terminal output, process still running, correct port; default is 8080. |
| Cube offline | Address, LAN reachability, another client using its connection; inspect Logs. |
| Cube returns no room or device list | The Cube is reachable but sent an empty `M:` frame. Check or power-cycle it before pairing again. Saved presets remain available; diagnostic snapshots are not an automatic hardware restore. |
| No measured temperature | Some packets omit it. Wait for a temperature report; check valid status and actual error flags. |
| Cube command error | Check the failed command in valve details or Logs → Devices. Inspect Activity if recovery fails. |
| Change not confirmed | Activity detail, radio allowance and later polls. Readback is checked for up to two minutes. |
| History empty/failing | Wait for observations; check the selected range, disk space and `history` logs. |
| Cannot restore configuration | Same Cube, valid file version/rooms, no pending commands, writable data directory. |

Logs retain 1,000 entries in memory and rotate local files at 1 MiB with one previous file. A multi-command write may partially succeed. After restart, attempted commands are marked interrupted rather than blindly replayed.

![Searchable logs](images/logs.jpg)

![Device diagnostics](images/diagnostics.jpg)

## Data and upgrades

Default directories: Linux `~/.config/max-control` (or `$XDG_CONFIG_HOME/max-control`), macOS `~/Library/Application Support/max-control`, Windows `%AppData%\max-control`. Set `--data PATH` to choose another folder.

Stop the app before replacing the executable or copying the complete data directory. Keep that directory to preserve settings, groups, exceptions, logs, command recovery data and history. Configuration download is a smaller, settings-only export; binary history is not included. Pre-write snapshots are diagnostic and are not automatically restored to hardware.

For development, builds, supported platforms and security, see the [README](../README.md), [architecture](ARCHITECTURE.md) and [testing guide](TESTING.md).
