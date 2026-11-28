# Compatibility research

## Pinned revisions

| Component | Revision | Finding |
|---|---|---|
| NetBird | v0.78.2, `300b6695` | Matches the development host's CLI and daemon. The project takes the subscription protocol from this tag |
| Mullvad win-split-tunnel | 1.3.0.0, `0a0eb97f` | `Initialize` takes two WFP sublayer GUIDs. The public ABI and callout implementation were reviewed |
| mullvad-split-tunnel-go | v0.1.0, `712522bc` | User-mode controller for driver 1.3.0.0. The driver 1.2.5 protocol differs |
| Mullvad VPN app | `a28986ad` | Reference for SCM, exclusive access, and underlay monitoring |
| mullvadvpn-app-binaries | `5b6f46cd` | The three x64 files matched the hashes in `native-driver-lock.json`. They were obtained in a temporary directory for verification |

## NetBird on Windows

The Windows client creates Wintun using `CreateTUNWithRequestedGUID`, configures WireGuard in userspace, gets the LUID from the native TUN, and assigns addresses through IP Helper. The GUID can be overridden at build time. The status CLI reports peer addresses and networks advertised by connected peers. Matching the exact local address to an active Windows interface also works when the interface is renamed. [NetBird Windows device implementation](https://github.com/netbirdio/netbird/blob/300b6695012158bdede367738a0389a25d83cf04/client/iface/device/device_windows.go)

Selecting a remote peer with a default network creates two `/1` routes on Windows. The physical gateway retains the generic `/0` route. NetBird can install IPv6 `/1` routes as a blackhole when the tunnel lacks an IPv6 address. The proof of concept therefore checks peer state, address family, both halves of the prefix space, and the combined interface and route metrics. A more specific route can still win for a particular destination. [NetBird route implementation](https://github.com/netbirdio/netbird/blob/300b6695012158bdede367738a0389a25d83cf04/client/internal/routemanager/systemops/systemops_generic.go) · [Windows IP Helper](https://learn.microsoft.com/en-us/windows/win32/api/netioapi/nf-netioapi-getipforwardtable2)

The service subscribes to `SubscribeStatus` over NetBird's protected local named pipe. The first message provides a snapshot. Subsequent messages report connection, peer, and address changes. The subscription requests full peer status and avoids recurring CLI processes. The development host's first snapshot matched the CLI output. [Daemon protocol](https://github.com/netbirdio/netbird/blob/v0.78.2/client/proto/daemon.proto) · [Windows transport](https://github.com/netbirdio/netbird/blob/v0.78.2/client/internal/daemonaddr/pipe_windows.go)

NetBird configures interface DNS and domain-specific NRPT rules. The Windows DNS Client typically owns system resolver traffic. An application using its own DoH connection generates traffic under its own executable and needs a separate test. [NetBird DNS implementation](https://github.com/netbirdio/netbird/blob/v0.78.2/client/internal/dns/host_windows.go)

## Driver compatibility

The driver exposes one global exclusive device. The controller provides a process-tree snapshot, NT executable paths, and local unicast addresses for the physical and tunnel interfaces. It receives events and tracks the `Started`, `Initialized`, `Ready`, and `Engaged` states. Bind and connect redirection and WFP filtering depend on the IP family, destination, and socket type. Closing the handle leaves kernel policy in place until cleanup. [Pinned driver source](https://github.com/mullvad/win-split-tunnel/tree/0a0eb97f67d1dbcb3d08bda66d3b24f465d95475) · [Controller integration contract](https://github.com/asciimoth/mullvad-split-tunnel-go/blob/v0.1.0/docs/integration.md)

The driver can operate without a Mullvad account or an active Mullvad VPN. Source review showed that the project can supply NetBird's existing TUN and two project-owned WFP sublayers. The resulting route depends on Windows interface selection and the target system's filters. Upstream qualified the x64 controller on Windows Server 2022 and the ARM64 controller on Windows 11. Project testing independently verified HTTPS/IPv4 on a separate Windows PC. [Wrapper validation](https://github.com/asciimoth/mullvad-split-tunnel-go/blob/v0.1.0/VALIDATION.md) · [Mullvad SCM and driver shutdown](https://github.com/mullvad/mullvadvpn-app/blob/a28986ada17e1bd49220cee4e7807748e550e2f2/talpid-core/src/split_tunnel/windows/service.rs) · [Project tests](TESTING.md)

Include requires a direct baseline for arbitrary future processes and positive rules for selected EXEs. The ABI exposes path exclusions. Enumerating every other path leaves a gap for new processes and mishandles inheritance. An independent option would be a local proxy that binds outbound sockets to the tunnel for apps and protocols that support proxying. It would require separate tests under the changed system routing. [Controller API v0.1.0](https://github.com/asciimoth/mullvad-split-tunnel-go/tree/v0.1.0)

## Provenance and licenses

- The NetBird client and `client/proto` use BSD-3-Clause. Server components have separate AGPL terms. This project uses the client protocol. [NetBird license](https://github.com/netbirdio/netbird/blob/v0.78.2/LICENSE)
- Mullvad offers the pinned driver source under GPL-3.0-or-later or MPL-2.0. Redistribution of signed builds requires applicable notices and compliance with the selected license, including access to corresponding source. The operator obtains the package separately. [Driver license](https://github.com/mullvad/win-split-tunnel/tree/0a0eb97f67d1dbcb3d08bda66d3b24f465d95475#license) · [Pinned binary revision](https://github.com/mullvad/mullvadvpn-app-binaries/tree/5b6f46cde692acb77ee74b37b9fd3f1678c45a52/x86_64-pc-windows-msvc/split-tunnel)
- The Go executable links the GPL-3.0-or-later wrapper. External distribution of the combined binary needs compatible terms, notices, license text, and corresponding source. [Wrapper notices](https://github.com/asciimoth/mullvad-split-tunnel-go/blob/v0.1.0/THIRD_PARTY_NOTICES.md)
- The Mullvad app's Rust implementation was used as a reference. Go modules supply MIT-licensed `winipcfg` and `go-winio` and BSD-licensed `x/sys`. Versions are pinned in `go.mod` and hashes are recorded in `go.sum`. [Mullvad app license](https://github.com/mullvad/mullvadvpn-app/blob/a28986ada17e1bd49220cee4e7807748e550e2f2/LICENSE.md) · [winipcfg](https://git.zx2c4.com/wireguard-windows/tree/tunnel/winipcfg) · [go-winio](https://github.com/Microsoft/go-winio/blob/v0.6.4/LICENSE)

