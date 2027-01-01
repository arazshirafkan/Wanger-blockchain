# Status of the master build

| Word | Means |
|---|---|
| unit | tested inside one program |
| integration | tested with real processes on one computer |
| rehearsed | tested in the rehearsal of a public testnet or on containers that behave like machines, on one computer |

**Never done, for any part:** run on separate computers, run by independent operators, outside audit, approval for production.

| Phase | State | Evidence |
|---|---|---|
| 0 Baseline | done | [MASTER_BUILD_BASELINE.md](audit/MASTER_BUILD_BASELINE.md) |
| 1 Protocol: transaction life cycle, mempool, fee rule, RPC protection, upgrade from the first version | integration | `make test test-upgrade testnet-verify`; [life cycle](architecture/TRANSACTION_LIFECYCLE.md) |
| 2 Network: roles, sentries, several machines, faults | rehearsed | `make testnet-verify test-hosts test-distance test-disk` |
| 3 Signer: limits, log, metrics, interface for hardware | integration; hardware **untested** | `make test-operations`, `FuzzRequests` |
| 4 Monitoring: 10 dashboards, 32 alerts, drills, runbooks | rehearsed; 15 alerts with real faults, the others with made-up data | `make monitoring-check testnet-drill` |
| 5 Genesis, votes, economics | integration; economics is a paper for the owner | `make test-genesis`, `chain/app/gov_test.go`, [options](economics/ECONOMIC_MODEL_OPTIONS.md) |
| 6 IBC between two local networks, repair of an expired client | integration | `make test-ibc` |
| 6 EVM | not built; possible, best on a separate chain | [EVM_DECISION.md](architecture/EVM_DECISION.md) |
| 6 Bridges | not built on purpose | [INTEROPERABILITY.md](architecture/INTEROPERABILITY.md) |
| 7 Gateway, indexer, faucet, SDKs in Go, TypeScript, Python | integration; not published | `make test-gateway test-sdk` |
| 8 Explorer, 9 wallet, English and Persian | rehearsed, in Chromium only | `make test-web`, `deploy/testnet/journey.sh` |
| 10 Identity and assets | unit on the chain, integration in the SDK | `chain/app/identity_test.go`, `assets_test.go` |
| 11 Security | own review and scans; outside audit **open** | [SECURITY_FINDINGS.md](security/SECURITY_FINDINGS.md) |
| 12 CI and releases | runs on every push; nothing is published | `.github/workflows`, [RELEASE_PROCESS.md](releases/RELEASE_PROCESS.md) |
| 13 Public testnet package | rehearsed; no network started | [PUBLIC_TESTNET_READINESS.md](deployment/PUBLIC_TESTNET_READINESS.md) |
| 14 Licence, names | recommendations | [OWNER_DECISIONS.md](governance/OWNER_DECISIONS.md) |
| 15 Integration, 24 steps | rehearsed | `make test-integration`; IBC: `make test-ibc` |

What the audit after the build found and repaired: [FINAL_ENGINEERING_AUDIT.md](audit/FINAL_ENGINEERING_AUDIT.md).

## Blocked here, and why

| Task | Blocker | Prepared |
|---|---|---|
| Real machines in different places | This environment has one computer, and servers cost money | `deploy/hosts`, tested on containers |
| Hardware module | No device | Interface `signer.Key` |
| Loss of packets | The kernel here has no `netem`; delay and cuts go through a proxy of the test instead | `chain/tests/e2e/distance_test.go` |
| EVM contracts | A decision of the owner: whether, and on which chain | [ADR 0020](architecture/EVM_DECISION.md) |
| Delivery of alerts to people | No account may be connected without permission | `monitoring/alertmanager.example.yml` |
| Reports to CometBFT and Cosmos SDK, publishing, licence | Owner's approval | [UPSTREAM_REPORTS.md](security/UPSTREAM_REPORTS.md) |

## Measurements

Load was measured again with the new modules on 2026-12-31, with raw data: [report](operations/LOAD_TEST_REPORT.md). The long run reached 14 hours and 47 minutes of 24 without a lost payment, then the
cloud stopped the computer. **A run of 24 hours was not completed.**
