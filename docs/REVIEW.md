# Code review — 29 November 2026

Scope: protocol codecs, Cube connection/discovery, command queue/recovery, planner persistence, HTTP boundary, Svelte room/schedule/control flows, storage portability, build/distribution, documentation and source-publication hygiene. Findings below were corrected in this checkout unless explicitly listed as remaining work.

## Findings and corrections

| Priority | Finding | Correction / evidence |
| --- | --- | --- |
| High | A connection change could race a TCP operation, mix metadata from different sessions, or send old room commands to another Cube after DHCP address reuse. | TCP sessions and connection changes share `ioMu`. Pending work blocks configuration changes. Discovery and commands retain the physical Cube serial; a mismatching greeting is rejected before ingesting its metadata. Connection/persistence/identity tests cover these boundaries. |
| High | A malformed journal could recover some queued work before encountering a null/invalid operation or unsafe backup filename. | Validate the complete decoded operation list and safe, unique IDs before recovering any work. A regression fixture confirms an invalid journal recovers no commands. Attempted or unidentified legacy writes are never blindly replayed. |
| High | POSIX directory fsync would fail on Windows even after writing a state file. | Shared atomic JSON storage flushes the replacement file, then uses platform-specific directory handling. Cube and planner no longer maintain separate implementations. Replacement/error-preservation tests run locally; native Windows coverage is configured in CI. |
| High | Mode-only room changes could preserve one arbitrary valve's target when room members disagreed. | Preserve only a common valid room target. Otherwise require an explicit target. Two-valve tests exercise agreement and disagreement. All actual control packets retain native room addressing. |
| Medium | Separate valve schedule choices suggested independent programmes inside one room. | Room selection lists each room once. One room target/mode/programme controls its members; individual readings, openings and warnings live in a separate hardware-details component. Native disagreement is disclosed before synchronising. |
| Medium | “Link matching days” mixed equality, selection and a supposed lasting relationship; changed days could not be made equal directly. | Explicit day selection replaces the toggle. Copy-from changes only selected days; revert restores only those days from the last loaded baseline. Mixed programmes cannot be silently overwritten by a graph drag. Browser tests cover splitting, copying back, reverting one day while preserving another, selecting mixed days and applying a two-day edit in the simulator. |
| Medium | Splitting the first day from a group recoloured unchanged programmes. | A layer tracker preserves unchanged programme colours and carries colour state through view navigation. Selection uses a separate checkbox/outline. Equality compares programme values rather than object property ordering. |
| Medium | Queue acceptance could prematurely become the revert baseline. | A submitted room programme becomes the baseline only when its operation is confirmed or simulated. Pending graph editing is disabled, and failed/unverified outcomes remain explicit. |
| Medium | Concurrent UI refreshes could publish responses out of order and planner fetch failures were hidden. | One in-flight refresh and a shared HTTP request helper handle response/error checking. Settings were extracted from the main view into a dedicated component. |
| Medium | Origin checking alone did not address DNS rebinding; JSON content type was accepted by prefix; decoders allowed trailing values. | Local Host allowlisting, explicit reverse-proxy hostnames, exact parsed JSON MIME checking, a single JSON value, unknown-field rejection, payload limits and a content security policy. HTTP regression tests cover foreign origins, rebinding, JSONP and trailing data. These protections are not authentication. |
| Medium | Network frames could grow beyond the buffered response size. | Bounded line reads and an overall read deadline. Malformed or oversized frames fail the read instead of accumulating indefinitely. |
| Low | Working-directory data defaults and demo/shared-state behaviour made portable distribution fragile. | Default to the OS user configuration directory; retain `--data`. Demo uses its own default subdirectory. A native smoke test verified the default directory and isolated demo storage. |
| Low | Old editor helpers, unused graph decoration and repeated/obsolete CSS remained after several redesigns. | Removed predecessor editor handlers, an unused SVG gradient, unused classes and superseded declarations. Go uses `gofmt`; Svelte/JS/CSS use checked Prettier configuration. Comments explain units, control boundaries, locking and recovery invariants. |

Previously reviewed schedule queue interleavings, restart-lost exceptions, stale controls, Auto-resume encoding, late verification and cached-data freshness remain covered by regression tests.

## Distribution / publication

The build script produces five independent executables (Windows x64, macOS x64/ARM64, Linux x64/ARM64), each with embedded GUI, timezone database, version and licence notices. No installer or external runtime files are required. The native Linux binary was started without a frontend source tree and its `--version`, `--licenses` and home-configuration behaviour were checked.

The repository includes the selected MIT licence, embedded third-party notices, contribution/security/architecture/networking documentation, formatting configuration, tests, pinned GitHub Actions, dependency updates and issue/PR templates. Runtime data, logs, backups, binaries and dependencies are ignored. Source archives are assembled from the staged source inventory, not the development directory. No GitHub repository has been published by this task.

## Validation

- Race-enabled Go suite and `go vet`.
- Svelte diagnostics: zero errors and zero warnings.
- Twelve frontend domain tests, production build and formatting checks.
- Fake-Cube command/clock acknowledgement/readback and durable-state regression tests.
- Native Linux standalone executable and default-data-directory smoke tests.
- Cross-compilation for all five distribution targets; checksums generated by the build script.
- `govulncheck` with Go 1.27.4: no known vulnerabilities found.
- npm audit: no known vulnerabilities found.
- Optional Docker build, with a non-root, package-free runtime image.

Cross-compilation is not proof of native macOS or Windows execution. The included CI matrix is prepared for those checks; it has not run remotely before publication.

## Remaining work / limits

1. **Hardware DHCP/static writes remain blocked on protocol evidence.** Automatic/manual app connection is implemented. The native discovery/read protocol is documented, but a verified original-firmware network write format or original application trace was not available. The UI and networking notes state this; there is no misleading Save button for unsupported hardware writes.
2. Broadcast discovery normally stays within one LAN and may be blocked by container networking or firewalls. Manual/routed addresses remain supported; automatic mode retains its last known address as a first attempt.
3. Cube acceptance/readback cannot independently prove every RF delivery or Holiday expiry. Partial/uncertain writes require inspection; no automatic replay policy pretends otherwise.
4. No built-in user accounts, TLS, signing/notarisation, pairing/unpairing, advanced calibration, automatic backup restore or temperature history. These are documented feature limits rather than silently simulated controls.
5. Security reporting contact and actual release support policy need the future GitHub repository/maintainer details. No placeholder personal identity or repository URL was invented.
