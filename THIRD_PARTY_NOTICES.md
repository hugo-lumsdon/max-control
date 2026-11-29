# Third-party notices

The embedded frontend contains the MIT-licensed Svelte runtime. The executable also contains the BSD-licensed Go runtime. Full notices are embedded in `internal/appinfo/licenses.txt` and available with `--licenses`, so single-file distribution retains attribution.

Vite, its Svelte plugin, Prettier and frontend compiler dependencies are build-time tools. Their versions and transitive dependencies are recorded in `web/package-lock.json`; their licences remain in their npm packages. They are not needed by users running the executable.

Protocol documentation and independent implementations were consulted as references. No original Java application, manufacturer firmware, third-party assets or other project's implementation is included.
