# Architecture

The desktop entry point in `cmd/desktop` uses Wails with embedded React and TypeScript assets. Its Go bridge uses the existing profile, NetBird, route table, and status IPC packages. Policy changes use the same control pipe as the CLI. The standard-user process invokes a privileged controller from Program Files through UAC. The controller accepts `enable`, `disable`, and `reset`. For `enable` it reads a size-limited profile snapshot, which the service validates again.

The `cmd/cli` entry point reads Windows state and manages the profile. `cmd/service` opens the driver, validates rules, and owns the active session. `cmd/probe` and `cmd/udp-observer` measure the traffic path from the remote observer's perspective.

| Package | Responsibility |
|---|---|
| `internal/netbird` | SCM executable lookup, CLI JSON snapshots, and `SubscribeStatus` on the protected local pipe |
| `internal/network` | Addresses, LUIDs, GUIDs, hardware flags, active routes, metrics, source address selection, and IP Helper callbacks |
| `internal/config` and `internal/apps` | PE and path validation, rule storage and migration, process discovery, and App Paths |
| `internal/driver` | Package and signature checks, SCM, two WFP sublayers, recovery journal, and driver adapter |
| `internal/service` | Session state, command serialization, subscriptions, cleanup, named pipes, and the Windows service |
| `internal/system` | Read-only SCM queries |

## Session lifecycle

1. The client sends a profile or temporary exclusion. The service validates the profile and paths.
2. The service subscribes to network and NetBird changes, reads a snapshot, and computes separate IPv4 and IPv6 policies.
3. After checking the on-disk package and SCM state, the controller holds an exclusive handle. It records new sublayer GUIDs in HKLM before creating them, adds both sublayers in one WFP transaction, and sends driver calls after commit.
4. The controller calls `Initialize`, `SnapshotProcesses`, `RegisterProcesses`, `SetAddresses`, and `SetExcludedPaths`, then checks for `Engaged`. It supplies local interface addresses and uses gateways for egress discovery.
5. When a valid plan changes, the service temporarily clears the exclusions, sets the new addresses, and restores the list. Loss of egress evidence, a driver error, or loss of the NetBird status stream ends the session. The service rechecks EXE paths and network tables every 45 seconds. Live monitoring uses the status stream.
6. The event handler stops before reset. A successful reset followed by `Started` allows the service to delete its sublayers and clear the journal. The service retains journal entries when cleanup is uncertain. Verify kernel behavior and actual egress with traffic measurements.

## Privileges and storage

The NPFS pipes use the protected namespace `\\.\pipe\ProtectedPrefix\Administrators\NetBirdSplitTunnel.v1`. SYSTEM and elevated administrators can issue state-changing commands. Local interactive users can read status through the separate `.status` pipe. Its ACL blocks remote access and prevents standard users from creating pipe instances. The client matches the server PID with SCM and opens the pipe with anonymous impersonation. The privileged pipe also carries driver installation requests.

Profile v2 stores each rule's ID, display name, path, enabled state, and mode. The v1 migration copies the profile mode into the individual rules. The next successful write saves the previous profile as `.bak`. `LockFileEx` serializes writers. The store flushes a temporary file and replaces the target with `MoveFileEx`. A valid backup can recover a syntactically damaged profile. Unsupported future versions are rejected. The service receives a profile over IPC and keeps the active rules in memory. The GUID journal lives at `HKLM\SOFTWARE\NetBirdSplitTunnel\Recovery`.

SCM stops the service on orderly system shutdown. A sleep notification ends the session, and the operator explicitly enables it again. [Recovery and fault tests](TESTING.md)

