# Security

MAX Control and the original Cube protocol are intended for trusted local networks. The default HTTP listener is loopback. Access from another computer requires explicit configuration and an authenticated reverse proxy; there is no built-in account system.

Browser requests are checked for allowed Host/Origin and JSON content type. These protections do not authenticate other programs on your computer or trusted LAN. Cube serial matching prevents accidental device substitution; it is not cryptographic authentication.

Before publishing diagnostic material, remove room names, serial numbers and network addresses. Never commit the data directory or raw Cube snapshots.

Report suspected security defects privately to the repository maintainers rather than opening a public issue containing exploit details or personal data. A dedicated contact can be added when the GitHub repository is created. Supported releases and disclosure handling will be documented there.
