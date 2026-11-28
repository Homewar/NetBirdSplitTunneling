# Driver package and installation

The supported package is Mullvad Split Tunnel 1.3.0.0 for Windows x64 with Go controller v0.1.0. The driver API has no version query. `driver status` reports the version after checking the on-disk file and its SCM path. Windows Code Integrity also applies when the image loads. Use a clean test VM with console access and a pre-installation snapshot for qualification.

Obtain these three files from `x86_64-pc-windows-msvc/split-tunnel` at the same revision. [Pinned package at 5b6f46cd](https://github.com/mullvad/mullvadvpn-app-binaries/tree/5b6f46cde692acb77ee74b37b9fd3f1678c45a52/x86_64-pc-windows-msvc/split-tunnel)

| File | SHA-256 |
|---|---|
| mullvad-split-tunnel.sys | `10cf25bbcfe51fd663a1fec88a98e9b858f3a579589bb2ec496b66e4fdd1b201` |
| mullvad-split-tunnel.inf | `3dd5905e5fb98d61a942a33e8c9a5ba07c3a2de1e4f319e1fec3e54df6591608` |
| mullvad-split-tunnel.cat | `c599926a0327d7ae06b534f4cd039db30392e1897bb9d03e4fec3631744a4e6d` |

On the development host, WinVerifyTrust accepted both the SYS and CAT. `Get-AuthenticodeSignature` identified Mullvad VPN AB and Microsoft Windows Hardware Compatibility Publisher, respectively. The INF was checked against its SHA-256 hash. During installation, PnPUtil validates the package against its catalog under the target OS policy.

```powershell
.\bin\nbst.exe driver verify C:\Lab\SplitDriver
```

To install on the test host, explicitly run these commands in elevated PowerShell.

```powershell
.\scripts\service.ps1 Install
.\bin\nbst.exe driver install C:\Lab\SplitDriver
.\bin\nbst.exe status
```

The driver installer copies the package to a protected staging directory and validates it again. It runs `pnputil /add-driver`, creates `%SystemRoot%\System32\drivers\NBSTSplitDriver.sys`, and registers the demand-start `NBSTSplitDriver` kernel service. The separate `NetBirdSplitTunnel` management service runs from Program Files, waits for commands, and writes to the Application event log. The SCM check rejects an existing Mullvad VPN service or its standard driver registration. Exclusive open and the `Started` check protect an already occupied device. [PnPUtil documentation](https://learn.microsoft.com/en-us/windows-hardware/drivers/devtest/pnputil-command-syntax)

## Startup diagnostics

SCM may record the binary path as `\??\C:\Windows\System32\drivers\NBSTSplitDriver.sys`. The CLI reports the raw value in `SCMImage` and verifies the file at the expected Win32 path. Repeated `driver install` accepts an existing registration after verifying its type, path, hash, and signature.

If startup returns error 183, capture `nbst driver status` and Service Control Manager entries from the System event log. The driver uses a fixed device name. When present, `DeviceTarget` shows the current name mapping. Error 183 alone does not identify its owner. [Driver initialization source](https://github.com/mullvad/win-split-tunnel/blob/0a0eb97f67d1dbcb3d08bda66d3b24f465d95475/src/driverentry.cpp)

With the project driver stopped, an occupied `DeviceTarget` stops `enable` before the SCM startup call. `test-flow.ps1` checks the conflict before taking baseline measurements. Run `scripts/driver-conflicts.ps1` on the affected PC to list loaded drivers that match by service name, image path, or the device name embedded in the SYS. A match identifies a candidate. For example, the development host had `AmneziaVPNSplitTunnel` set to `Auto` and running. Closing the other VPN window does not unload its kernel service. Use a host where the device is free, or disable the competing component through its supported procedure and restart if needed.

## Uninstall

Run `nbst disable`, then `nbst reset`. The current proof of concept uses a normal restart to unload a previously used driver. After restarting, check that the demand-start kernel service is stopped. Start the management service from elevated PowerShell. If a recovery journal remains, `reset` clears its recorded sublayers.

```powershell
Start-Service NetBirdSplitTunnel
.\bin\nbst.exe reset
.\bin\nbst.exe driver status
.\bin\nbst.exe driver uninstall
.\scripts\service.ps1 Uninstall
```

Uninstall removes the project's SCM registration and verified SYS copy. The staging package can remain in the shared Windows Driver Store, including after an installation failure that occurs after staging. Other software may use that package. Restore the pre-installation VM snapshot to restore the original Driver Store. The user profile remains in LocalAppData. [Recovery procedure](RECOVERY.md)

