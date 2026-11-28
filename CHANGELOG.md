# Changelog

## 2026-11-28 · Windows desktop app

- Added the split tunnel dashboard, application rules, theme and adapter selection, route inspection, and diagnostic export.
- Added EXEs through the Windows file picker, drag and drop, running processes, and App Paths. The desktop app uses the existing JSON profile.
- Added UAC elevation for service controls from the desktop app.
- Grouped the console and windowed Java executables from the same runtime under one rule.
- Verified an application-scoped IPv4 socket workaround for a Java 25 connectivity failure.

## 2026-11-27 · Console proof of concept for Windows x64

- Added NetBird CLI and status stream support, tunnel and physical adapter detection, and separate route evaluation for each IP family.
- Added EXE profiles, file validation, concurrent-write protection, backup recovery, and migration from version 1.
- Added the adapter for Mullvad driver 1.3.0.0, signature and hash checks, explicit install and uninstall commands, local service IPC, and a WFP recovery journal.
- Added TCP and UDP probes, a laboratory UDP observer, and a script to measure two executables before activation, while a rule is active, and after deactivation.
- Verified HTTPS/IPv4 Exclude, child-process inheritance, and restoration of both routes after disabling on a separate Windows PC.
- Preserved Unicode in CLI JSON when Windows PowerShell 5.1 reads it through a pipeline. [Implementation checklist](TASK.md)

