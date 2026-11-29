# MAX Control

A local controller for eQ-3 MAX! Cubes running their original firmware. Go embeds the Svelte interface in a single executable. No installer, Node, Java, Docker or cloud account is needed to run it.

## See it in use

One weekly graph with matching day colours, room-wide control for multiple valves, temperature history, temporary exceptions and accessible diagnostics. Room/control screenshots show the maintainer's real installation; the history preview uses clearly labelled simulator data.

![Weekly schedule editor with overlaid programmes and matching day colours](docs/images/weekly-schedule.png)

![Room overview with temperatures, battery warnings and individual valve details](docs/images/rooms.png)

![Shared room control and separate details for two valves](docs/images/room-valves.png)

![Room temperature history with measured and target overlays (simulator example)](docs/images/temperature-history.png)

[Read the user manual](docs/USER_MANUAL.md) for setup, schedule editing, groups, exceptions, Cube settings and troubleshooting, with further screenshots. See [test coverage and how to run tests](docs/TESTING.md).

## AI disclosure

This project was generated using **OpenAI Codex**, an AI coding agent, under the direction of the maintainer. Codex generated the initial implementation, interface, tests and documentation, and assisted with code review and release preparation.

AI-generated code can contain mistakes. The tests and validation described in this repository do not guarantee correct operation with every Cube or thermostat. Issues and contributions are welcome.

## Run

Download the executable for your operating system and start it. On macOS or Linux, mark it executable first:

```sh
chmod +x max-control-linux-amd64
./max-control-linux-amd64
```

On Windows, run `max-control-windows-amd64.exe`. Open **http://127.0.0.1:8080** in your browser. The terminal prints the address and data directory. Stopping the app leaves the native weekly programmes running on the thermostats.

The app discovers a Cube on the local network. In **Settings**, choose automatic discovery or enter a manual IP/hostname. Automatic mode remembers the physical Cube's serial number, so a changed DHCP address does not select a different Cube. Multiple discovered Cubes require a selection. Discovery generally does not cross subnets or Docker bridge networks.

For an initial manual connection:

```sh
./max-control-linux-amd64 --cube 192.0.2.10:62910
```

Saved connection settings take precedence on later starts. This data directory is bound to one physical Cube; use a separate directory for a different Cube.

## One executable, local data

Configuration, temperature history, command history, logs and backups are stored outside the executable:

| System | Default data directory |
| --- | --- |
| Linux | `$XDG_CONFIG_HOME/max-control`, normally `~/.config/max-control` |
| macOS | `~/Library/Application Support/max-control` |
| Windows | `%AppData%\max-control` |

The app creates the directory. Nothing is installed as a service. Run the executable from any folder; there are no accompanying frontend assets to copy. Use `--data PATH` for a portable folder beside the executable or another location. Back up that directory to retain groups and future exceptions.

```sh
./max-control-linux-amd64 --data ./my-heating-data
./max-control-linux-amd64 --demo
./max-control-linux-amd64 --version
./max-control-linux-amd64 --licenses
```

Demo mode uses a separate `demo` subdirectory by default and never connects to heating hardware. An explicitly supplied `--data` directory is used as-is; do not share one between demo and real hardware.

## Rooms and valves

A room has **one target, heating mode and weekly programme**, even when it contains several radiator valves. All writes use the Cube's native room addressing. Per-valve temperature, opening percentage, battery and error flags remain visible under valve details. Different valve openings are normal; different native programmes or targets are shown as a warning, and applying the room programme synchronises its members.

A wall thermostat supplies the room temperature when available. Otherwise the room summary labels the average of available valve readings. These are cached Cube observations, not proof of fresh radio measurements.

## Weekly editor

- Click a day to edit just that day. Check other day tiles to select several days; the toolbar states exactly which days will change.
- Matching programmes share a colour. Selection uses checkboxes/outlines; it is not a permanent link.
- Click a coloured graph layer to select the days using that programme.
- If selected days differ, choose **Use programme from** and **Replace selected days** before editing them together. This replacement is explicit and undoable.
- To make Wednesday match Monday, select Wednesday, choose Monday as the source, and click **Replace Wed**. Other days remain unchanged.
- **Revert … edits** restores selected days from the last loaded programme. **Undo** restores the preceding whole-week edit.
- Drag graph points, use arrow keys, or enter exact values. Shift changes horizontal keyboard steps from five to thirty minutes.
- Days support up to thirteen periods, five-minute boundaries and 0.5°C steps between 5 and 30°C. Editing the graph never sends commands until you apply it.

Choose destination rooms or a saved room group and apply the week. Check **Activity** for queued, accepted and readback-confirmed results. A multi-command write can partially succeed; inspect the current Cube programme before retrying an uncertain result.

## Temperature history

**History** shows one timeline per room, with measured temperature and the valve's reported target overlaid. Switch between both series or either individually, choose a time range and inspect readings. Cached or unavailable data is labelled rather than presented as fresh measurements.

History is recorded once per minute into compact **16-byte binary records**. Managed history files default to a **16 MiB disk cap**; oldest chunks roll off automatically. Five rooms retain roughly 145 days at that cap. Configure 1–256 MiB with `--history-mib` or `MAX_HISTORY_MIB`. Recording starts when the app runs; it cannot reconstruct past temperatures from the Cube.

See the [history guide](docs/HISTORY.md) for retention, aggregation, data format and backup details.

## Exceptions and clock

Exceptions use native Holiday mode for a temporary room target. The app must be running at a future start time. Once delivered, the thermostat handles expiry without the app. End times use thirty-minute steps. **Resume programme now** ends an override without resending its old temperature.

The header shows the Cube's reported local clock, at minute precision, with its read age. Settings can write UK, Central European or UTC clock/DST rules. An advanced app-only IANA timezone override is separate and does not modify the Cube. No clock changes are made automatically.

**Hardware DHCP/static writes are not implemented.** The original-firmware network write format has not been verified. Automatic/manual app connection settings do not change the Cube's DHCP configuration. Use a router DHCP reservation for a fixed address meanwhile. See [networking notes](docs/NETWORKING.md).

## Logs, backups and restart recovery

Logs are available from the sidebar and header. Filter by device or operation and download them. The last 1,000 entries are shown; local JSON logs rotate at 1 MiB with one previous file. The app normally polls every twenty seconds.

Raw Cube snapshots are saved before writes. Groups/exceptions live in `planner.json`, connection settings in `settings.json`, and command history in `operations.json`. Writes are atomic. Definitely unsent commands can recover after restart; attempted writes become interrupted rather than being blindly replayed. Delayed readback is checked on subsequent polls for up to two minutes. Missed exceptions are not labelled successfully completed.

Exports are for inspection; automatic backup restoration is not implemented.

## Build

Builders need **Go 1.24 or newer** and **Node 22.12+ or Node 24+ with npm** (Node 26 LTS recommended; CI and Docker use Node 26). Use a current supported Go toolchain for distributed releases. End users need neither tool.

```sh
./build.sh                         # current operating system/architecture
./build.sh --all --version v0.1.0  # all seven distribution executables
```

On Windows:

```powershell
.\build.ps1 --all --version v0.1.0
```

The cross-platform equivalent is `go run ./scripts/build.go --all --version v0.1.0`. Outputs and `SHA256SUMS` are written to `release/`:

- Windows x64 and ARM64
- macOS Intel and Apple Silicon
- Linux x64, ARM64 and ARMv7 (including 32-bit Raspberry Pi OS)

Tagged versions (`v*`) also build and publish a GitHub release with executables and checksums. The manual **Build distributions** GitHub Actions workflow produces the same seven files as a downloadable artifact; it does not publish a release automatically.

Each executable embeds the GUI, timezone data, version and licence notices. Builds disable CGO. There are no installers or supporting runtime files. Cross-compiling verifies compilation, not native execution; CI tests Linux, Windows and macOS. Binaries are unsigned.

For development:

```sh
cd web && npm ci && npm run build
cd .. && go run ./cmd/server --demo
```

Run `npm run dev` in `web/` for frontend live reload; it proxies `/api` to the backend on port 8080. Use a demo backend for write tests.

## Optional Docker and service example

Docker is optional. `MAX_CUBE=192.0.2.10:62910 docker compose up --build -d` supplies a manual connection where discovery cannot cross the Docker network. Compose binds the UI to localhost and uses a named data volume.

`max-control.service` is an optional Linux user-service example. It is not installed by the app or build script.

## Security and limits

The default HTTP listener is loopback. There is no account system or TLS. For access beyond this host, use an authenticated reverse proxy and explicitly allow its hostname with `--allowed-host`. Do not expose the app or Cube to the public internet. Close integrations that keep an exclusive Cube connection open.

Supported: original-firmware MAX! room control, native weekly programmes, native Holiday overrides and diagnostics. Pairing/unpairing, hardware DHCP/static writes, advanced valve calibration, automatic backup restoration remain outside this version. Cached Cube readback does not independently prove radio delivery or Holiday expiry.

See [dependency compatibility](docs/DEPENDENCIES.md), [contributing](CONTRIBUTING.md), [architecture](docs/ARCHITECTURE.md), [review](docs/REVIEW.md) and [security](SECURITY.md).

## Licence and acknowledgements

MIT. See [LICENSE](LICENSE). Protocol research credits [Bouni/max-cube-protocol](https://github.com/Bouni/max-cube-protocol) and the independent implementations listed there. No manufacturer software or third-party source is bundled. The executable includes Svelte and Go runtime licence notices via `--licenses`.

This project is independent of eQ-3 and ELV.
