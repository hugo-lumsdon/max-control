# MAX! Control for eQ-3 / ELV MAX! Cube

A standalone heating controller for eQ-3 / ELV MAX! Cube (MaxCube) systems running their original firmware. Visual weekly schedules and room-temperature history in one executable for Windows, macOS and Linux.

This started as a replacement for the old, unsupported Java-based **MAX! Software**. Integrations with platforms such as Home Assistant exist, but I wanted something simpler: **download one executable, run it, and control the heating in a browser**. No installation, Java, Docker or home-automation server required.

Written in Go with an embedded Svelte interface. Generated using **OpenAI Codex** under the maintainer’s direction. Independent of eQ-3 and ELV; licensed under [MIT](LICENSE).

## What it does

- Room cards or a sortable, resizable table; drag to order rooms and organise them into named floors.
- Named weekly schedules with room checklists, a coloured graph, optional point names and reusable day presets.
- Saved room selections, temporary temperature exceptions and configurable native Boost with estimated countdowns.
- Automatically updating room temperatures with small age indicators; no previous readings restored at startup.
- Measured/target temperature history in compact flat files with a configurable disk cap.
- Cube discovery, timed device pairing, connection/clock settings and searchable logs.
- Persistent polling, automatic healthy-configuration backups, and guided recovery if the Cube loses its device list.

![Weekly programme editor](docs/images/weekly-schedule.jpg)

![Room overview](docs/images/rooms.jpg)

![Measured and target temperature history](docs/images/temperature-history.jpg)

Screenshots show the maintainer’s installation.

## Run

[Download a release](https://github.com/hugo-lumsdon/max-control/releases) for Windows, macOS or Linux. Start the executable and open **http://127.0.0.1:8080**. On Linux/macOS, make it executable first:

```sh
chmod +x max-control-linux-amd64
./max-control-linux-amd64
```

The app discovers your Cube. Choose **Settings → Connection** to enter an address manually. The Cube and thermostats retain their weekly programmes when the app stops; future exceptions and history recording require it to run.

Local configuration and data go in the operating system’s user configuration directory (`~/.config/max-control` on Linux, `~/Library/Application Support/max-control` on macOS, `%AppData%\max-control` on Windows). Override it with `--data ./my-heating-data`.

Useful options: `--cube 192.0.2.10:62910`, `--demo`, `--history-mib 64`, `--version`, `--licenses`. Demo mode uses separate data by default.

**Settings → Configuration** downloads/restores app settings, room groups and presets. For a full data backup, copy the data directory while the app is stopped.

## Build

Builders need Go 1.24+ and Node 22.12+ or 24+ with npm; Node 26 LTS is recommended. Users need neither.

```sh
./build.sh                         # this machine
./build.sh --all --version v0.2.0  # seven standalone executables
```

Windows: `./build.ps1 --all --version v0.2.0`. Outputs and checksums go in `release/`: Windows x64/ARM64, macOS Intel/Apple Silicon, Linux x64/ARM64/ARMv7. Each executable contains the interface, timezone data and licence notices. Tagged versions publish GitHub releases. Docker Compose and a Linux user-service example are optional.

## Guides and limitations

[User manual](docs/USER_MANUAL.md) · [Architecture](docs/ARCHITECTURE.md) · [Tests](docs/TESTING.md) · [History format](docs/HISTORY.md) · [Contributing](CONTRIBUTING.md)

The default listener is local only. Remote access needs an authenticated reverse proxy; see [security](SECURITY.md). Unpairing, hardware DHCP/static writes and advanced calibration are not supported. Cube observations may be cached; they cannot prove fresh radio delivery. See [networking](docs/NETWORKING.md) and [dependency compatibility](docs/DEPENDENCIES.md).

Protocol research: [Bouni/max-cube-protocol](https://github.com/Bouni/max-cube-protocol). No manufacturer software is bundled. The bundled Geist font uses OFL-1.1. Third-party notices are included in the executable via `--licenses`.
