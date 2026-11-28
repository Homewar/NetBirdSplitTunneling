# NetBird Split Tunnel for Windows x64

This project manages per-application exclusions by executable path for NetBird Exit Node. A separate Windows PC verified direct HTTPS/IPv4 for an excluded executable, inheritance by its child process, and restoration of the original route after disabling split tunneling. The desktop app and CLI share one profile. [Test results](docs/TESTING.md)

## Quick start

From the project root, run these commands in a standard PowerShell session with Go 1.26 or later.

```powershell
go build -trimpath -o bin/nbst.exe ./cmd/cli
.\bin\nbst.exe detect
.\bin\nbst.exe stream-status
.\bin\nbst.exe interfaces
.\bin\nbst.exe driver status
.\bin\nbst.exe diagnostics | Out-File -Encoding utf8 report.json
```

The `plan.ipv4` and `plan.ipv6` JSON fields show Exit Node confirmation, exclusion availability, driver policy, and any limiting condition for each family. The top-level `exitRouteConfirmed` and `exclusionAvailable` fields are true when the corresponding check passes for at least one family. `session.Active` reports controller state. Use an independent network observer to verify the actual egress path.

## Build

```powershell
go mod verify
go test ./...
go vet ./...
go build -trimpath -o bin/nbst-service.exe ./cmd/service
go build -trimpath -o bin/probe.exe ./cmd/probe
go build -trimpath -o bin/udp-observer.exe ./cmd/udp-observer
```

`scripts/build.ps1` builds the CLI, service, probe, and UDP observer when the local PowerShell policy permits scripts. Go is sufficient for these builds. A test host needs the binaries, NetBird with an active Exit Node, and a separately obtained driver package. [Installation and versions](docs/DRIVER.md)

## Desktop app

The app has Dashboard, Applications, Settings, and Diagnostics sections. In Applications, use Add EXE, drag and drop, or select an item from the process or registered applications list. The app also supports theme selection, manual adapter selection, and diagnostics export. The current desktop UI is Russian.

Build `bin\nbst-desktop.exe` with Go, Node.js, and npm.

```powershell
.\scripts\build-desktop.ps1
```

On a PC where the management service is already installed, run the following once from elevated PowerShell.

```powershell
.\scripts\service.ps1 InstallDesktop
Start-Service NetBirdSplitTunnel
```

Launch `bin\nbst-desktop.exe` as a standard user. Viewing and editing rules requires standard user rights. Enable, disable, and reset prompt for UAC and run the controller from Program Files. The app requires Microsoft Edge WebView2 Runtime. [Driver setup](docs/DRIVER.md)

## Rules and CLI commands

For applications launched by a shared runtime, add the executable that owns the network connection. For Java, adding either `java.exe` or `javaw.exe` covers both executables in the same `bin` directory when the runtime root contains a `release` file. Legacy profiles merge both entries for the same runtime. The merged entry is enabled if either original entry was enabled. Other runtime installations use separate paths and rules.

| Command after `nbst` | Result |
|---|---|
| `detect`, `stream-status` | Snapshots from the NetBird CLI and the local `SubscribeStatus` stream |
| `status`, `interfaces`, `diagnostics` | Service status, selected adapters, and the active route table |
| `apps`, `processes` | Registered App Paths and running processes. Protected processes may have an empty path |
| `add "C:\Apps\Client.exe"`, `remove <path-or-id>` | Add or remove a profile rule |
| `rules`, `rule <ID> off`, `rule <ID> on` | List rules and toggle individual entries |
| `adapters <VPN-GUID-or-auto> <physical-GUID-or-auto>` | Save manual adapter selection or restore automatic selection |
| `driver verify <directory>`, `driver status` | Verify the package and inspect the project's SCM registration |
| `driver install <directory>`, `driver uninstall` | Explicitly install or remove the driver on a test host |
| `enable`, `enable --only <EXE>` | Apply saved rules or a single temporary rule through the service |
| `disable`, `reset` | End the active session or recover project-owned objects recorded in the journal |

Profile changes take effect at the next `enable`. The profile is stored in `%LOCALAPPDATA%\NetBirdSplitTunnel\rules.json`. CLI commands that control an active session require elevation. The service waits for explicit activation. If the VPN drops, standard Windows routing applies. The implemented Exclude mode inherits rules in child processes.

[Traffic tests](docs/TESTING.md) · [Recovery](docs/RECOVERY.md) · [Known limitations](docs/KNOWN_LIMITATIONS.md) · [Implementation checklist](TASK.md)

