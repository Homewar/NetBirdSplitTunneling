# Architecture decisions

| Decision | Reason | Verification |
|---|---|---|
| Support one ABI and one exact x64 package | The driver has no version IOCTL, and the `Initialize` layout changed between releases | Run `driver verify` on the pinned package and a copy with one changed byte |
| Use NetBird's existing tunnel interface | The project needs its addresses and an available Exit Node. A separate TUN would need its own packet transport | Run `detect` and compare GUIDs and addresses against IP Helper |
| Corroborate egress from NetBird and Windows | A connected peer can advertise a default network while Windows selects a different effective route | Remove one `/1` in the route selection test |
| Use a management service and require administrator access for mutations | The service must authorize callers and validate user-supplied paths before applying privileged settings | Test a standard and an elevated token on the test VM |
| End the session when the route plan becomes invalid | A source address from the previous network may no longer belong to the expected interface | Disconnect the adapter or Exit Node mid-session |
| Implement Exclude with child-process inheritance | The driver accepts exact path exclusions and inherits them to descendants. Its ABI has no positive application list | Include and rules with inheritance disabled fail validation |
| Restore ordinary routing after disconnection | A kill switch would require its own tested filters and DNS and IPv6 policies | Disconnect NetBird and measure the resulting egress |
| Verify traffic before implementing the GUI | Acceptance requires independent observations from a control process and an excluded process, including after cleanup | [Phased traffic test](TESTING.md) |

The two proof-of-concept sublayer weights come from the wrapper's integration example. Their interaction with Windows Firewall, NetBird, and other security filters needs qualification on the target machine. If that combination fails, retain the route tables, captures from both adapters, and the WFP error. Use the identified cause to evaluate alternative designs.

