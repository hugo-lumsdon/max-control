# Build dependencies and compatibility

End users run a single Go executable with the Svelte GUI embedded. Node, npm, Vite, TypeScript, Playwright and compiler toolchains are needed only to build or test the source. Docker's temporary build stages follow the same model; its final image contains the executable and data directory.

## Current toolchain

| Component | Version line | Purpose |
| --- | --- | --- |
| Node | 26 LTS in CI and Docker | Frontend build/test runtime |
| Vite | 8.4.x | Frontend development server and production bundler |
| Svelte Vite plugin | 7.3.x | Vite 8 integration for Svelte 5 |
| Svelte | 5.x | Embedded browser interface |
| TypeScript | 6.0.x | Compiler API used by the Svelte checker |
| svelte-check | 4.7.x | Svelte diagnostics, with warnings treated as failures |
| Playwright | 1.65.x | Chromium, Firefox and WebKit regression tests |
| Go | Minimum 1.24; supported current release recommended | Backend, asset embedding and cross-compilation |

Exact frontend versions, integrity hashes and platform-specific packages are recorded in `web/package-lock.json`. Use `npm ci` for a reproducible install. The Docker Go builder is pinned to 1.27.4; GitHub Actions selects the supported stable Go toolchain.

For local builders, the supported Node engine range is `^22.12.0 || >=24.0.0`; use a currently supported LTS within that range. Node 26 is the recommended and CI-tested version. Node 20 is no longer part of the project's supported build configuration. These requirements do not apply to users running downloaded executables.

## Coordinated Vite upgrade

Vite and its Svelte plugin must move together. Plugin 7.3.2 requires Vite 8 and Svelte 5.46.4 or newer. Updating either side alone leaves incompatible peers. The compatible versions are installed together without `--force` or `--legacy-peer-deps`.

Vite 8 uses Rolldown/Oxc rather than the previous Rollup/esbuild build pipeline. The current configuration uses no removed custom bundler options. Its default browser build target is the 2026 widely-available baseline (Chrome/Edge 111, Firefox 114, Safari 16.4). This bundler target is not a claim that every application feature has been tested on those historical browsers; use an up-to-date browser. Automated tests use the Playwright-pinned engines.

References: [Vite 8 migration](https://vite.dev/guide/migration), [plugin 7.3.2 package metadata](https://registry.npmjs.org/@sveltejs/vite-plugin-svelte/7.3.2), [Node release status](https://nodejs.org/en/about/previous-releases).

## Why TypeScript 7 is deferred

The latest stable `svelte-check` at this review is **4.7.8**. Its published TypeScript peer range is **`^5.0.0 || ^6.0.0`**. Installing TypeScript 7.0.2 produces an npm dependency-resolution error. Forcing that install would invalidate the checker compatibility boundary, so TypeScript remains on 6.0.3 and its update PR stays open pending upstream support.

Recheck the published [svelte-check package metadata](https://registry.npmjs.org/svelte-check/latest) before retrying. Once a stable checker supports TypeScript 7, update both together and run the complete suite. This is a tooling constraint, not a dependency needed by the shipped executable.

## Validation for dependency updates

1. Resolve declared peer dependencies normally and regenerate the lockfile.
2. Run a clean `npm ci`, formatting, `svelte-check`, JavaScript tests and a production build.
3. Run all 48 browser executions against that built interface, plus Go race tests/vet and dependency audits.
4. Build all seven standalone executable targets.
5. Build and smoke-test Docker when its base images or frontend toolchain change.
6. Review CI on Linux/macOS/Windows and CodeQL results before merging.

See [TESTING.md](TESTING.md) for commands, process isolation and hardware-test limitations. Updates and documentation generated using OpenAI Codex remain subject to maintainer review.
