# Restore connectivity

1. Open the test host or VM console. Save `nbst status`, `nbst diagnostics`, and entries from the `NetBirdSplitTunnel` source in the Application event log. If the issue affects only direct egress for an excluded EXE, retest with a new process and connection.
2. With the management service running, execute `nbst disable` from an elevated console and wait for the response. Run `nbst reset` and check both probe executables. With Exit Node enabled, both should report its egress address again.
3. If the management service is stopped, start `NetBirdSplitTunnel` and run `nbst reset`. If a client loses the response to `enable`, check `status` first. An IPC timeout can occur after the service has accepted the operation.
4. After a management process crash, check `HKLM\SOFTWARE\NetBirdSplitTunnel\Recovery` for GUIDs owned by the session. A foreign owner must release a busy handle. An unknown active state or a `Zombie` driver may require a normal restart. Save diagnostics before restarting. Forcibly unloading an active driver can cause a kernel failure.
5. After restart, check that the demand-start driver is stopped. Start the management service and run `nbst reset`. The service removes recorded sublayers, then clears the journal value after successful cleanup. Retest baseline egress from both EXEs. If recovery fails on a VM, restore its saved snapshot.

NetBird owns Exit Node routes, NRPT, and its ACLs. Project recovery commands operate on project-owned objects. Public internet access after Exit Node disconnect follows normal Windows routing.

If `rules.json` is corrupt, `nbst rules` reads a valid `rules.json.bak` and writes a warning to stderr. The next successful change writes the recovered profile. If both files are corrupt, save them for diagnosis and restore your own backup in the profile directory. `disable` and `reset` work independently of the profile.

