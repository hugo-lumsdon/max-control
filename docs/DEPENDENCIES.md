# Build dependencies

End users need only the executable. Node, npm and compilers are build/test tools; Docker’s final image also contains just the executable.

| Tool | Version line |
| --- | --- |
| Go | Minimum 1.24; use a supported current release |
| Node | 26 LTS in CI/Docker; local engine range `^22.12.0 || >=24.0.0` |
| Vite / Svelte plugin | 8.4.x / 7.3.x |
| Svelte | 5.x |
| Geist font | 5.3.x, bundled locally under OFL-1.1 |
| TypeScript / svelte-check | 6.0.x / 4.7.x |
| Playwright | 1.65.x |

Exact versions and integrity hashes are in `web/package-lock.json`. Use `npm ci`.

Vite and its Svelte plugin must be upgraded together. Plugin 7.3.2 requires Vite 8 and Svelte 5.46.4+. TypeScript 7 remains deferred: svelte-check 4.7.8 declares TypeScript 5/6 peers and rejects a normal TypeScript 7 install. Its incompatible update PR was closed; recheck upstream support before retrying.

For updates, resolve peers without forcing installation, then run formatting, Svelte checks, unit/browser tests, Go race tests/vet and dependency audits. Build all seven executable targets; smoke-test Docker when its base images or build pipeline change. See [tests](TESTING.md).

References: [Vite migration](https://vite.dev/guide/migration), [Svelte plugin metadata](https://registry.npmjs.org/@sveltejs/vite-plugin-svelte/7.3.2), [svelte-check metadata](https://registry.npmjs.org/svelte-check/latest), [Node releases](https://nodejs.org/en/about/previous-releases).
