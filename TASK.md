# NetBird Split Tunnel for Windows

## 1. Project goal

Build a standalone Windows 10/11 desktop app for managing per-application split tunneling with NetBird VPN. Use the existing NetBird installation and its supported interfaces without requiring changes to the NetBird client, server, or Management API. Users should be able to choose which applications use the VPN and which connect to the internet directly.

## 2. Technology stack

- Go backend.
- Wails desktop framework.
- TypeScript and React frontend.
- Windows 10/11 x64.
- JSON settings.
- Windows API access through `golang.org/x/sys/windows`.
- The existing Mullvad Split Tunnel driver for traffic steering.
- A Go wrapper or a project adapter for the driver's existing API.

Develop a new Windows kernel driver only if the existing driver cannot support the technical requirements.

## 3. Repositories to research

- https://github.com/netbirdio/netbird
- https://github.com/mullvad/win-split-tunnel
- https://github.com/mullvad/mullvadvpn-app
- https://github.com/asciimoth/mullvad-split-tunnel-go
- https://github.com/mullvad/mullvadvpn-app-binaries

Verify how NetBird creates its virtual interface, how to obtain its IP addresses, GUID, LUID, and index, and how NetBird manages routes and implements Exit Nodes. Determine how the Mullvad driver works, what configuration it expects, whether it can operate independently of Mullvad VPN, and which modes it supports. Confirm wrapper and driver version compatibility, signed driver installation on Windows, and licensing restrictions.

Use documented APIs and source code to establish IOCTL layouts and driver capabilities. Record the findings in [docs/RESEARCH.md](docs/RESEARCH.md).

## 4. Initial proof of concept

Validate the integration in a small console application before building the full GUI. The console application must be able to:

1. Detect the NetBird installation.
2. Determine connection status.
3. Find the virtual network interface.
4. Find the physical network interface.
5. Verify that an Exit Node is active.
6. Check driver presence and status.
7. Connect to the driver.
8. Supply the required network parameters.
9. Add a test application to the exclusion list.
10. Apply the configuration.
11. Verify the observed change in traffic routing.
12. Disable split tunneling and restore the original state.

Implement these CLI commands:

- `detect`
- `status`
- `interfaces`
- `driver status`
- `driver install`
- `driver uninstall`
- `add <exe-path>`
- `remove <exe-path>`
- `enable`
- `disable`
- `reset`
- `diagnostics`

Install or remove the driver and change network settings only on an explicit operator command. If the driver proves incompatible with NetBird, identify the specific cause and propose an existing alternative driver or architecture.

## 5. NetBird detection

Implement a dedicated `NetBirdDetectionService` to detect:

- An installed NetBird client, its executable path, and its version.
- Service and VPN connection status.
- An active Exit Node.
- The virtual network interface, its IPv4 and IPv6 addresses, interface index, GUID, LUID, and associated routes.

Combine supported Windows APIs, NetBird CLI data, and local interface information. The interface must remain discoverable when its name differs from `wt0`. Offer manual selection when automatic detection is unavailable. Monitor NetBird changes without repeatedly launching external processes.

## 6. Physical network interfaces

Implement `NetworkInterfaceService` for Windows network adapter discovery. Support Ethernet, Wi-Fi, multiple active interfaces, connectivity changes, adapter disconnects and reconnects, IP address changes, and sleep and resume.

Use the route table, metrics, gateway, and adapter state when selecting a primary interface. Distinguish physical adapters from virtual interfaces. Update split tunnel parameters safely when the network configuration changes.

## 7. Split tunneling modes

### Exclude mode

NetBird Exit Node carries internet traffic by default. Explicitly excluded applications connect directly. For example, Discord and Steam can connect directly while Firefox and Telegram use the VPN. Exclude is the primary MVP mode.

### Include mode

Only applications selected by the user should use NetBird Exit Node. Other applications connect directly. Validate any proposed implementation before using an inverted exclusion list. If the existing driver lacks native support, assess possible implementations and keep the mode unavailable until verified.

Distinguish public internet routing from access to private NetBird networks. Preserve existing NetBird access policies, ACLs, and routes to private resources.

## 8. Application rules

Allow users to add applications through a native EXE picker, the list of running processes, the list of detected installed applications, and drag and drop.

Store a unique ID, display name, full executable path, enabled state, routing mode, and child-process behavior when the driver supports it. Show the executable icon. Normalize Windows paths, reject duplicates, and handle moved or deleted EXEs. Use a persistent identity that survives process restarts and distinguishes executables with the same name.

Account for child processes and update-dependent executable paths in apps such as Discord, Telegram, Steam, and browsers. Require additional checks before accepting rules that could disrupt NetBird, the management service, or essential system components.

## 9. Driver management

Define a `SplitTunnelDriver` interface and a separate `MullvadDriver` implementation. Keep driver access behind that abstraction. Support:

- Availability, version, and signature verification.
- Installation and removal.
- Initialization and status queries.
- Network interface configuration.
- Application list updates.
- Enabling and disabling split tunneling.
- Configuration reset and resource cleanup.

Implement these operations against the actual driver API, and pin compatible driver and wrapper versions. Preserve Secure Boot, driver signature verification, and Windows protections. Leave the current settings intact when Mullvad VPN or another application owns the driver.

## 10. Application architecture

Keep responsibilities in separate modules. The proposed directory layout is:

    NetBirdSplitTunnel/
    ├── cmd/
    │   ├── desktop/
    │   ├── cli/
    │   └── service/
    ├── internal/
    │   ├── domain/
    │   ├── application/
    │   ├── config/
    │   ├── netbird/
    │   ├── network/
    │   ├── processes/
    │   ├── driver/
    │   │   └── mullvad/
    │   ├── splittunnel/
    │   ├── diagnostics/
    │   ├── service/
    │   └── ipc/
    ├── frontend/
    │   └── src/
    │       ├── components/
    │       ├── pages/
    │       ├── hooks/
    │       ├── services/
    │       └── types/
    ├── scripts/
    ├── tests/
    ├── docs/
    ├── README.md
    └── go.mod

The main components are `NetBirdDetectionService`, `NetworkInterfaceService`, `ProcessService`, `ApplicationDiscoveryService`, `DriverService`, `SplitTunnelManager`, `ConfigurationService`, `DiagnosticsService`, and `RecoveryService`.

Inject dependencies through constructors. Keep business logic outside GUI handlers. Isolate Windows-specific code with build tags and platform-specific files. Use mocks for unit tests and use the real driver in production. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the implemented layout.

## 11. Windows service

Run the GUI with ordinary user rights and handle privileged operations in a dedicated Windows service. The service owns driver management, NetBird and adapter monitoring, rule application, recovery, logging, and fault handling.

Use Windows named pipes or another suitable local IPC mechanism. Restrict access with Windows ACLs and verify the caller's rights for privileged operations. Keep the control API local and prevent concurrent instances of the management service.

## 12. Graphical interface

Build a minimal desktop interface with light and dark themes and support for minimizing to the system tray.

### Dashboard

- NetBird, Exit Node, and driver status.
- Current virtual and physical interfaces.
- VPN IP address.
- Number of configured applications.
- Main split tunneling switch.

### Applications

- Include and Exclude mode selection, subject to verified support.
- Application icons, names, and executable paths.
- Controls to add, remove, enable, and disable individual rules.
- Search and a list of running processes.

### Settings

- Start with Windows.
- Automatically apply rules when NetBird connects.
- Network interface selection.
- Behavior on VPN disconnect.
- Logging settings.
- Driver management.
- Interface language selection.

### Diagnostics

- Adapter details and the route table.
- Driver and NetBird status.
- Error history.
- Diagnostic report export.
- Verification of the route a test application actually uses.

## 13. Configuration storage

Store settings in versioned JSON. The original design used the following example:

    {
      "version": 1,
      "enabled": false,
      "mode": "exclude",
      "autoStart": false,
      "autoApply": true,
      "network": {
        "autoDetect": true,
        "vpnInterfaceGuid": null,
        "physicalInterfaceGuid": null
      },
      "applications": [
        {
          "id": "unique-id",
          "name": "Discord",
          "path": "C:\\Applications\\Discord.exe",
          "enabled": true,
          "includeChildren": true
        }
      ]
    }

Use appropriate Windows locations for user and service configuration. Write atomically, support backup recovery and migration, and restrict access to privileged service configuration. The [architecture document](docs/ARCHITECTURE.md) describes the current profile format.

## 14. Safety and recovery

Preserve network connectivity during normal operation and recovery. Handle unexpected NetBird disconnects, unavailable or changed Exit Nodes, virtual adapter deletion or recreation, IP address changes, sleep, driver errors, management service crashes, corrupted configuration, missing application files, and VPN conflicts.

Apply changes transactionally where the driver API allows. Restore the last working state when an operation fails. Track ownership of network changes and preserve unrelated Windows Firewall rules, routes, and WFP settings. Provide an emergency command that clears the application's own rules and restores baseline networking.

Implement and document the behavior on VPN disconnect, whether direct connection or traffic blocking. Advertise a kill switch only once it is implemented.

## 15. DNS, IPv4, and IPv6

Research NetBird DNS management on Windows. Verify TCP, UDP, IPv4, IPv6, DNS, DNS over HTTPS, QUIC, local networks, and private NetBird networks.

Account for the Windows DNS Client service when attributing DNS requests. Prevent unnoticed bypass through IPv6. Show explicit limitations for protocols and modes that the chosen driver cannot support.

## 16. Testing

Write unit and integration tests for:

- NetBird detection and the absence of NetBird, the driver, or an Exit Node.
- Adding and removing applications and handling duplicates.
- Service restarts, physical adapter changes, and virtual adapter recreation.
- NetBird disconnection and reconnection.
- Recovery after a driver error.
- TCP and UDP over IPv4 and IPv6.
- Child-process inheritance.
- Existing and newly opened connections.

Create a separate probe that makes network requests, reports the observed public IP address, and verifies the actual traffic path. Use a Windows test VM for tests that change network configuration or install drivers. Treat traffic measurements as the acceptance criterion. Run integration tests that need the driver and administrative rights separately on explicit command.

## 17. Development phases

1. **Research.** Review source code, licenses, compatibility, and driver APIs. Document the technical approach.
2. **Proof of concept.** Discover interfaces and verify traffic steering for one application.
3. **Backend.** Implement services, configuration, rules, network monitoring, and error handling.
4. **Windows service.** Move privileged operations into the service and secure local IPC.
5. **GUI.** Build the Wails interface, application list, settings, and diagnostics.
6. **Stabilization.** Test recovery, DNS, IPv6, and interface changes.
7. **Distribution.** Build the installer, support service and driver installation, and verify removal.

## 18. Development rules

- Implement and verify real split tunneling before relying on the GUI.
- Use verified Windows APIs, split the project into modules, and modify NetBird only if technically necessary.
- Keep dependencies limited and pin their versions.
- Build after each phase and fix discovered errors before continuing.
- Document architectural decisions and comply with third-party licenses.
- Verify distribution terms and signatures before distributing the driver.
- Distinguish implemented behavior from verified behavior.
- Maintain this checklist and mark tasks complete only after implementation and verification.
- Maintain [architecture](docs/ARCHITECTURE.md), [research](docs/RESEARCH.md), [testing](docs/TESTING.md), and [known limitations](docs/KNOWN_LIMITATIONS.md).
- Begin with source research and a technical plan, then implement the smallest working proof of concept. Verify traffic steering before investing in the interface.

## 19. Implementation log

The project began with this specification. The checklist reflects Windows x64 project verification separately from upstream qualification. `[x]` means verified, `[~]` means in progress, `[!]` means blocked or waiting for manual verification, and `[ ]` means pending.

### Research

- [x] Review the five repositories, licenses, local client version, driver ABI, and WFP ownership.
- [x] Match x64 SYS, INF, and CAT SHA-256 hashes against `native-driver-lock.json` and verify the SYS and CAT signatures on Windows.
- [x] Establish that the ABI provides path exclusions and child-process inheritance. Include mode is unavailable.

### Console proof of concept and backend

- [x] Detect the NetBird service, version, addresses, and peers advertising default routes on Windows 10. Verified using CLI output and `SubscribeStatus`.
- [x] Match GUID, LUID, interface index, and addresses. Select the physical gateway by hardware flag, gateway, and metrics. Check an effective `/0` or two `/1` routes. The development host showed VPN index 19 and Ethernet index 5. Tests cover GUID changes, competing routes, and manual selection.
- [x] Read and write JSON v2, validate EXEs, reject duplicates, remove missing EXEs from profiles, migrate v1, and recover from `.bak`. Concurrent writes were tested.
- [x] Enumerate processes and registered EXEs through Windows App Paths. Both commands were tested on the development host.
- [x] Group `java.exe` and `javaw.exe` from one runtime into one rule and pass both exact paths to the driver. Tests cover separate installations, legacy profiles, and disabling the combined rule.
- [x] Reproduce a Java 25 socket failure with IPv4 Exclude and IPv6 `block_tunnel`. The same runtime established TLS to a fixed IPv4 address with `-Djava.net.preferIPv4Stack=true`. Verify individual applications after restarting them with the setting.
- [x] Evaluate IPv4 and IPv6 independently and report a policy and reason for each. Tests cover ambiguous IPv6 Exit Nodes and IPv6 with IPv4 unconfigured.
- [x] Implement `driver verify`. Verify SHA-256 hashes and WinVerifyTrust signatures on the pinned package.
- [x] Accept SCM's NT prefix for the installed SYS, verify existing registrations, and report startup codes. Accepted and rejected paths were tested.
- [x] Diagnose collisions on the shared driver device name. The test completed after removing the competing VPN client from the test PC and starting the management service.
- [~] Verify creation and startup of the project's SCM driver service on a separate PC. Full removal and clean reinstallation remain in the test matrix.
- [x] Verify the exclusive session, WFP integration, process snapshot, addresses, rule application, and normal reset with a live driver for TCP/IPv4.
- [x] Verify HTTPS/IPv4 Exclude, both egress addresses, inheritance, and recovery after `disable` on a separate Windows PC running NetBird 0.78.1. [Test results](docs/TESTING.md)
- [!] IP Helper notifications, the NetBird status stream, address updates, driver event handling, sleep handling, and reset are implemented. The selection logic passed unit tests. Test Exit Node changes, interface disappearance, and VPN loss with active traffic on a VM.
- [x] Parse IPC commands and reject mutations on the status pipe. Verified over a real local named pipe without installing the service for this test.
- [x] Test manager address updates, session termination after connection loss, subscription cleanup, and `RecoveryRequired` after a cleanup error.
- [~] Run the Windows service under SCM and verify `enable` and `disable` over the control pipe on a test PC. Separate tests for both pipes with different user tokens remain in the matrix.

### Interface, testing, and distribution

- [~] Implement Dashboard, Applications, Settings, and Diagnostics in Wails/React. A browser test with a mocked IPC bridge verified adding EXEs, toggling and removing rules, and enabling and disabling a session. Verify selection and reset with the real IPC and UAC on a separate PC.
- [ ] Add a system tray, native EXE icons, and additional settings. System, light, and dark themes are available. The current UI is Russian.
- [x] Verify the Windows x64 build, `gofmt`, `go vet`, `go test`, `go mod verify`, and detection on the development host.
- [x] Verify baseline public HTTPS/IPv4 and bidirectional UDP loopback over IPv4 and IPv6 using built probes.
- [!] Verify external TCP/IPv6. Two HTTPS endpoints timed out after 12 seconds. Confirm baseline IPv6 connectivity on the VM before applying exclusions.
- [!] Measure UDP, IPv6, DNS, DoH/QUIC, private resources, and open connections with the driver. Direct HTTPS/IPv4 for child processes is verified.
- [!] Verify recovery after driver failure, a service restart, and a VPN conflict. The GUID journal, `reset`, and [recovery procedure](docs/RECOVERY.md) are ready. Use a VM snapshot with console access.
- [x] Document the README, research, architecture, decisions, test matrix, limitations, recovery, driver setup, and changelog.
- [~] Lab scripts build the project and install and remove the service. User installer release, signing, license packaging, and full removal verification depend on kernel and GUI acceptance.
- [ ] Complete user settings for startup, automatic application of rules, logging, and language. Verify the EXE picker, drag and drop, and icons. Verify Windows 11 x64 operation.
