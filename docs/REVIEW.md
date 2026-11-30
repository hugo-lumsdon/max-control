# Review notes

The application is a local replacement for the original MAX! Java software. Its key invariants are one control boundary per room, explicit hardware writes and clear delivery diagnostics. See [architecture](ARCHITECTURE.md) for implementation details and [testing](TESTING.md) for validation.

## Changes from this review

- Removed separate room pages and duplicate schedule editors. Combined room cards have quick controls, filtering, warnings and expandable valve details.
- Removed duplicate top-bar navigation. Related screens use body tabs; logs, device tables and activity have bounded scrolling areas.
- Added timed pairing with room assignment, linked-device setup, readback verification and explicit recovery. Tests use a fake Cube and simulator; a new physical-device pairing still needs hardware validation.
- Reset the pairing write deadline after device detection; a delayed fake-Cube response covers detection beyond the initial four-second write timeout.
- Added editable weekly presets. Loading/saving changes only drafts; room application is explicit.
- Replaced the snapshot-only download with settings-only backup/restore in Settings. Imports exclude operations and exceptions, validate Cube identity and roll back planner changes if settings fail.
- Split Cube transport, ingestion, commands and simulator into focused files. Separated HTTP boundary handling and history queries. Added comments for ownership, locking, units and recovery.
- Fixed the schedule upper-packet marker: `0x10`, not `0x08`. The previous value could select a day group and flatten programmes. Short days no longer send an unnecessary upper packet. An independent FHEM fixture covers the marker; the corrected short-programme write was verified on a room with two valves.
- Added regression coverage for presets, restore failures, desktop fit, narrow layouts, filtering and independent log scrolling. Screenshots and the manual match the revised interface.

- Room cards now have a fixed compact size, bottom tabs per valve, aligned target/unit fields, an Auto/Manual toggle and no internal scrolling. Warnings share the temperature row. Set appears only for unsent edits.
- Table mode has inline room controls, optional per-valve details, all reported fields in a column picker, sorting and pointer/keyboard column resizing. Browser preferences and unsent room drafts survive view changes.
- Native Boost duration uses individual valve configuration packets while preserving each valve’s remaining settings. Small countdowns are estimates based on accepted operations; hardware handles expiry. Native encoding and simulator recovery are tested; live duration writes have not been exercised during this review.

- Replaced automatic alphabet groups and the membership table with a named weekly selector and room checklist; day templates stay inside the day editor. Legacy libraries migrate once without changing heating. Named display floors and card ordering are shared with table view and remain browser preferences.

## Latest review

Reviewed native command validation/recovery, API isolation and imports, planner ownership, bounded history and the schedule/room UI. Fixed caller-owned room slices in saved groups/exceptions, import slice ownership, unknown-room keyboard ordering, the import bound for a full library of escaped point labels, and stale naming after deleting a loaded week. Point names stay in preset metadata; native packets and heating equality exclude them. Regression tests cover label scope, restart, copy ownership, undo and wire isolation.

## Remaining boundaries

Cube observations can be cached; acceptance/readback cannot prove fresh radio delivery. Multi-command programme updates can partially succeed. Attempted commands are not replayed blindly after restart. Configuration restore uses atomic individual files with rollback on reported errors, rather than a crash-atomic multi-file transaction.

Hardware DHCP/static writes, unpairing and advanced calibration remain unsupported. Native CI covers Go on Linux/macOS/Windows; browser tests run on Linux. Cross-compilation does not establish execution on every processor or firmware variant.

## Native programme delivery investigation

A live two-valve test distinguished stored Cube configuration from demonstrated device execution. A room-addressed profile updated only the controller's configuration readback. The profile writer now addresses every changed thermostat individually, following FHEM's `ConfigWeekProfile` packet format (flags and group ID zero). A regression checks both destinations and repair of only the stale member.

The controller subsequently executed both boundaries of a temporary five-minute phase without temperature commands during that phase. The other device rejected its individually addressed profile, including an isolated resend of its original profile, and reported low battery plus a device error. Its autonomous execution remains unverified; acceptance or unchanged configuration must not be presented as proof of successful physical delivery. Original programme restoration was checked after each attempt.

Command diagnostics identify the actual packet destination and index when a device's profile is discarded. Native Resume must continue to distinguish a matching Cube readback from proof of fresh radio delivery.

Protocol reference: [FHEM MAX profile writer](https://github.com/fhem/fhem-mirror/blob/master/fhem/FHEM/10_MAX.pm) and [MAXLAN transport defaults](https://github.com/fhem/fhem-mirror/blob/master/fhem/FHEM/00_MAXLAN.pm).

A further delayed check caught the errored member returning to its old 18°C target after an initially matching Resume readback. Resume verification now refuses confirmation while a member reports a device or link error; a low-battery warning alone does not block confirmation. This guarded confirmation, but the generic error bit alone did not establish a physical-device fault. The subsequent investigation below found additional command-error information.

## Recorded command errors

After battery replacement, two thermostats showed normal physical displays while their Cube error flags remained set. Raw L records contained failed-command byte `03`, identified by FHEM as TimeInformation. The recorded error cleared immediately with the documented per-device `r:01,<RF address>` command. An unchanged original profile previously discarded by the Cube was then accepted; targets, modes and complete weekly profiles were checked unchanged. This establishes a missing application recovery step, not proof that every autonomous schedule transition is repaired or why the original time-information command failed.

The app now preserves the failed-command byte and describes a **Cube command error**, separately from battery and radio warnings. Before an explicit room write, it backs up the original readback, journals and acknowledges error-clear commands for affected room members, then sends the requested settings. Polling and unchanged programme checks do not clear errors. A discarded or missing acknowledgement stops the sequence; attempted work is not replayed after restart. Tests cover command decoding/clearing, room scope, write ordering, recovery failure, lost acknowledgements and UI labels.

References: [FHEM L-message handling](https://github.com/fhem/fhem-mirror/blob/master/fhem/FHEM/00_MAXLAN.pm), [RF command identifiers](https://github.com/fhem/fhem-mirror/blob/master/fhem/FHEM/10_MAX.pm), and [documented error-clear sequence](https://github.com/Bouni/max-cube-protocol/blob/master/R-Command.md).

The follow-up review checked dispatch and journal ordering, readback and history semantics, room aggregation and warning displays. It corrected the remaining generic error label in Diagnostics and shared warning categories between cards and table. Added regressions ensure a second-member recovery rejection blocks the settings write, backup failure also blocks error clears, malformed destinations are rejected, and cleared warnings disappear automatically from device diagnostics.
