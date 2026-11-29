# Contributing

Keep changes small, readable and focused on local control of original-firmware MAX! hardware. Explain the observed problem, resulting behaviour and validation in pull requests.

Build the frontend before running Go tests because the executable embeds `web/dist`:

```sh
cd web && npm ci && npm run build && npm run check && npm test && npm run format:check
cd .. && go test -race ./... && go vet ./...
```

Run the automated browser suite with `cd web && npm run test:e2e` after installing Playwright browsers. See [testing](docs/TESTING.md) for setup, isolation, coverage and failure diagnostics.

Use `gofmt` for Go and `npm run format` in `web/` for JavaScript, Svelte and CSS. Comments should explain protocol assumptions, units, locking and recovery rules rather than repeat syntax. Add regression tests for behavioural defects and independent packet fixtures for protocol changes.

Test writes against `--demo` or a fake TCP/UDP Cube. Do not test arbitrary protocol bytes on someone's heating system. Include hardware/firmware details when reporting interoperability issues, but redact serials, room names, addresses and raw backups before sharing publicly.

This project uses MIT. Contributions must be compatible with that licence. Protocol facts may be researched in other projects; do not copy source under an incompatible licence.

## AI-generated contributions

The initial project was generated using OpenAI Codex under the direction of the maintainer. AI-assisted contributions are welcome; disclose substantial AI use in your pull request and verify the resulting code, tests and documentation before submitting. Contributors remain responsible for the changes they submit.
