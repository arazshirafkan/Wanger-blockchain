# Production readiness

**Assessment: the chain is integration tested on one machine. It is not a public testnet candidate and not ready for
production.** Every open point below blocks mainnet; "T" marks those that block a public testnet too.

| Requirement | State |
|---|---|
| Protocol specification complete | partly |
| Independent security audit | open |
| Economic review and approved parameters | open |
| Legal assessment | open |
| Independent validators (T) | open: needs outside operators |
| Final names, own coin type (T) | open: ADR-0006 |
| Remote signer tested (T) | done on one computer; open: separate machines, hardware module |
| Sentry setup tested (T) | open |
| Upgrade rehearsed (T) | done on local networks; open: a real release with independent operators |
| Load and long-run tests (T) | done on one computer; open: a network of separate machines, days instead of hours |
| Monitoring, alerts, runbooks (T) | done for the devnet; open: a receiver for alerts, who is on call |
| Signed releases | open |
| Licence (T) | open: owner's decision |
| Snapshot, backup, lost server, key rotation tested | done, on the integration network |
| Crash, loss of quorum, network split tested | done, on the integration network and the devnet |

Mainnet needs explicit human approval. The software has no mainnet parameters and refuses to create them.
