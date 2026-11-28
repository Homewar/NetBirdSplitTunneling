# Testing

## Results on a separate Windows PC

On November 27, 2026, a Windows PC running NetBird 0.78.1 and Mullvad Split Tunnel 1.3.0.0 passed `test-flow.ps1 -Network tcp4`. The script made eight HTTPS requests to the same remote IPv4 address. The results recorded both the socket's source address and the egress address reported by the observer.

| Phase | Observed result |
|---|---|
| Before activation | Both EXEs used the tunnel source address and the Exit Node egress |
| Active rule | The control EXE stayed on the tunnel and Exit Node. The excluded EXE used the Wi-Fi source address and the ISP egress |
| Inheritance | The control EXE used direct egress when launched by the excluded parent. Starting the same executable independently used the Exit Node |
| After deactivation | Both EXEs returned to the Exit Node. The service reported `Active: false` and `RecoveryRequired: false` |

The IPv6 Exit Node was ambiguous and the plan used `block_tunnel` for that family. These measurements covered IPv4. Packet captures and tests for UDP, IPv6, DNS, private resources, and existing connections remain in the test matrix.

## Development host without driver installation

The development host used Windows 10 Pro x64 build 19045, Go 1.27.1, and NetBird CLI and daemon 0.78.2. Results from November 27, 2026 are recorded below.

| Check | Observation |
|---|---|
| `gofmt`, `go build`, `go vet`, `go test`, `go mod verify` | The Go packages were checked. The CLI, SCM service, probe, and UDP observer were built |
| Detection | SCM reported `Running`. The CLI and first `SubscribeStatus` snapshot reported `Connected` with matching addresses. The TUN used index 19 and Ethernet used index 5. Each family had a pair of TUN `/1` routes. The physical interface had an IPv4 default gateway |
| Baseline TCP/IPv4 | `probe.exe` obtained a public IPv4 address from `api64.ipify.org` over HTTPS. The socket source matched NetBird's adapter address. No exclusions were applied |
| Baseline TCP/IPv6 | Requests to `api64.ipify.org` and `ipv6.icanhazip.com` timed out. External IPv6 connectivity remained unverified despite the `/1` routes |
| UDP loopback | The built probe and observer exchanged packets over `127.0.0.1` and `::1`. The observer returned the expected source addresses |
| Package files | `driver verify` accepted all three hashes and the SYS and CAT signatures. SCM showed no installed project driver or standard Mullvad driver at the time |
| IPC | Command decoding and rejection of `reset` on the status pipe were verified over a real local named pipe. The test process created the pipe under its own SID. Testing installed-service ACLs with different tokens remains pending |
| Rules and discovery | Tests cover a PE file with a Cyrillic path, duplicates, a missing EXE, v1 migration, backup recovery, future schema rejection, and concurrent writes. Both `apps` and `processes` returned entries on the host |
| Failure and topology | Synthetic tables cover no connection, no Exit Node, an incomplete `/1` pair, a competing route, manual GUID selection, and TUN recreation. A test controller verifies call order and retention of WFP objects after a failed reset |

Changing one byte in the INF caused package verification to return a nonzero status. Manager tests covered address updates, loss of egress, event handler shutdown, and reset. Cleanup failure reported `RecoveryRequired`. Launching a child probe was also checked with a local UDP observer. The separate-PC HTTPS test above verified policy inheritance.

### Repeat unprivileged checks

```powershell
go test -count=1 ./...
go vet ./...
go mod verify
gofmt -l ./cmd ./internal
.\bin\nbst.exe detect
.\bin\nbst.exe stream-status
.\bin\nbst.exe driver status
.\bin\probe.exe -network tcp4 -endpoint https://api64.ipify.org
```

Standard Go tests avoid the live driver device. Run the following privileged tests explicitly on a dedicated test host. A VM snapshot makes it possible to repeat installation and failure scenarios from the same baseline.

## Verify Exclude

1. Prepare a Windows 10/11 x64 test host with console access and NetBird installed. Take a snapshot when using a VM. Use an HTTPS observer reachable through both egress paths that returns the client's IP address as plain text. A public HTTPS IP echo endpoint is an option if you consent to sending it requests. For UDP, run `udp-observer -listen IP:port` on a separate host with inbound test traffic allowed. The observer must see two distinct egress addresses.
2. With Exit Node disabled, measure the direct public IP for the selected family and protocol. Enable Exit Node through NetBird, repeat the measurement, and record both addresses. If the addresses match, choose an Exit Node or observer that distinguishes the two paths. Confirm baseline connectivity for each family you plan to test.
3. Save `nbst diagnostics` and the current routes. Check one allowed and one denied resource in a private NetBird network. Measure the baseline with the control EXE and the EXE that will be excluded. Install the project service and verified driver following the [driver guide](DRIVER.md).
4. Capture traffic on both TUN and the physical interface, filtering for the observer's address and port. On the physical interface, distinguish direct traffic to the observer from encrypted WireGuard transport to the VPN peer.
5. From elevated PowerShell, pass the addresses measured in step 2 to the script. This example uses HTTPS over IPv4.

```powershell
$direct = Read-Host 'Direct IPv4'
$exit = Read-Host 'Exit Node IPv4'
.\scripts\test-flow.ps1 -Network tcp4 -Endpoint https://api64.ipify.org -DirectIP $direct -ExitIP $exit
```

For UDP, pass the observer address and port with `-Endpoint` and use `udp4` or `udp6` for `-Network`. For HTTPS over IPv6, use an endpoint with an AAAA record, `tcp6`, and the two IPv6 egress addresses. Both egress paths must be reachable and distinguishable for the selected family. To test IPv6 blocking when an IPv6 underlay is absent, run a separate negative test and check traffic on TUN.

| Phase | Control `probe.exe` | Copy at a separate path |
|---|---|---|
| Before `enable` | Exit Node | Exit Node |
| After `enable --only` | Exit Node | Direct |
| After `disable` | Exit Node | Exit Node |

The script opens each connection from a new process, checks the observed IP, and calls `disable` in `finally` after successful activation. The saved user profile remains available at the next activation. Retain timestamps, diagnostic snapshots from before and after, and interface captures. If the service connection fails during `enable`, check `status` and follow the [recovery procedure](RECOVERY.md).

## Additional release tests

| Scenario | Action | Acceptance criterion |
|---|---|---|
| Missing driver or Exit Node | On a clean snapshot, call `enable` first without a package and then without a selected exit | The command fails, creates no active WFP rules, and preserves baseline connectivity |
| Management service ACL | Call `status` and `enable` from standard and elevated local consoles. Try `reset` over the status pipe | Local users can read status. Only the privileged control pipe accepts mutations from an administrator token |
| Network change | During an active session, switch Ethernet to Wi-Fi, change the address, Exit Node, or TUN GUID, and test sleep and resume | Both sources confirm a new plan or the session ends. Measure both EXEs after the change |
| Failure and recovery | On a saved snapshot, terminate the management service, restart it, inspect the journal, and run `reset`. Restart Windows if needed | Foreign sublayers and routes remain intact, baseline egress returns, and repeated reset is safe |
| Child processes | Run the control EXE through the excluded parent using `-child-probe`, then launch it independently | The inherited launch uses `DirectIP`. The independent launch uses `ExitIP` |
| Open TCP and UDP sockets | Keep existing sockets open across `enable` and `disable`, then create new ones | Record interruptions to existing flows and egress for new connections. Reconnection is stable |
| DNS, DoH, and QUIC | Compare a system lookup of a unique name, an application DoH request, and a new HTTP/3 connection to a controlled server | Identify the actual resolver and egress for each transport. Verify IPv4 and IPv6 or record the specific limitation |
| Local and private resources | Check allowed and denied access from both EXEs before, during, and after exclusion. Compare ACLs, NRPT, and routes | The denied resource remains inaccessible. Any change in access to an allowed resource is a release blocker |
| Competing VPN and IPv6 without an underlay | Use a snapshot with a conflicting VPN. In a separate snapshot, keep IPv6 only in the tunnel | The controller rejects an unsafe or ambiguous configuration. For excluded IPv6, verify blocking and check for packets on unintended interfaces |
| Installation and removal | Test clean install, repeated install, invalid signature or hash, removal after restart, and snapshot rollback | Other services remain intact. The project's SYS copy and registration are removed, and the shared Driver Store entry is accounted for |

Record Windows, NetBird, and driver versions, results by address family, and links to saved measurements in [TASK.md](../TASK.md).

## Desktop app

The Windows build was checked with `desktop,production` tags. A browser test with a mocked Wails bridge covered the dashboard, adding an EXE, selecting a process, disabling and removing a rule, and enabling and disabling a session.

On a Windows test PC with the service installed, open the app as a standard user. Add the probe using the native file picker, toggle its rule, then enable Exclude and approve UAC. Compare the dashboard with `nbst status`, verify ordinary egress after disabling, and export a JSON report.

