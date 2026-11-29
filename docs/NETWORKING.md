# Networking

There are two separate settings:

1. **App connection:** automatic UDP discovery or a manually entered IP/hostname, persisted in the app's data directory. Implemented. The first physical Cube is pinned by serial. Connection changes are rejected while commands are queued, running or awaiting verification.
2. **Cube network configuration:** the original device's DHCP/static-IP settings. Not implemented until its write format is verified. The interface states this explicitly and does not present an ineffective Save control.

Discovery uses UDP port 23272 and `eQ3Max*\0**********I`, as described in [the protocol reference](https://github.com/Bouni/max-cube-protocol/blob/master/Cube_Discovery.md). Replies identify the serial and source IP. Broadcasts and multicast normally remain on one LAN; use a manual address for routed subnets or isolated containers.

The same reference documents read-only `N`/`c` network queries but not a verified DHCP/static write format. No guessed network-configuration packets are sent. To implement hardware writes, obtain a protocol trace from the original application or another verified primary implementation, add independent golden packets, and test acknowledgement/readback and reconnect recovery against a fake Cube first. A network change can disconnect the controller; delivery must remain visible in Activity and must not be blindly retried.
