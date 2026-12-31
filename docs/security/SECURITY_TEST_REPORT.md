# Security test report

This page is the record of the second milestone. State of all findings today, including new ones: [SECURITY_FINDINGS.md](SECURITY_FINDINGS.md).

Date: 2026-12-31, second milestone. Run by the development team on one machine, and in CI. **This is not an independent audit.**

| Test | Command | Result |
|---|---|---|
| Unit and state machine tests | `make test` | pass |
| Race detector | `make test-race` | pass |
| Random operations, export and import, determinism | `make test-sim`, 40 blocks of up to 50 operations | pass. The framework skips a seed that gives a network without validators. The 38 fixed seeds, 7601778 among them, all run with this code. The determinism test took random seeds until the release gate and sometimes got one that is skipped, which nobody noticed; now it has three fixed ones. A skip fails the run |
| Arbitrary bytes as transactions | `make test-fuzz FUZZTIME=60s` | pass, 10,557 inputs. Short: most random inputs end in the decoder |
| Arbitrary key files | the same command | pass, 197,007 inputs in 40 s |
| Damaged and hostile key files | `make test` | pass, 16 files and every changed character of a public key |
| Real processes: use, faults, validator lifecycle | `make test-e2e` | pass, 16 scenarios |
| Upgrade: too early, defective, skipped alone, abandoned | `make test-upgrade` | pass, 10 steps |
| Remote signer, backup, lost server, key rotation | `make test-operations` | pass, 19 steps |
| Docker devnet: network split, upgrade by vote | `make devnet-verify`, `make devnet-upgrade` | pass |
| Alerts | `make monitoring-check`, `make monitoring-verify` | pass, 17 rules, 6 of them with real faults |
| Load, faults, limits, one hour | `make test-load`, `make test-soak` | pass, [numbers](../operations/LOAD_TEST_REPORT.md) |
| Static analysis with gosec | `make lint` | 0 issues |
| Known vulnerabilities | `make vuln` | 0 reachable, 0 accepted |

## Findings

| # | Finding | Severity | State |
|---|---|---|---|
| F1 | A node started with invalid values in `config.toml`, such as a negative consensus timeout. The SDK checks the file only when it creates it | Medium | Fixed in `wangerd start`, with a test |
| F2 | `golang.org/x/net` v0.62.0, required by the SDK, has two reachable denial-of-service weaknesses (GO-2026-7051, GO-2026-7052) | Medium | Fixed: v0.64.0 |
| F3 | `x/crypto/openpgp` is unmaintained (GO-2026-5932). The SDK uses its text armor when a user exports or imports a key | Low | Fixed: replaced by a maintained package, [evidence](OPENPGP_REMEDIATION.md) |
| F4 | CometBFT looks up peer names only at start. After peers change addresses, connections fail, and a chain that has lost its quorum stays stopped until a restart | Medium | Fixed addresses in the devnet; documented for validators |
| F5 | The SDK's default allows one query to use unlimited work | Medium | Default limit of 50,000,000 gas in new nodes |
| F6 | The fee floor is not a rule of consensus | Medium | Fixed later: ADR-0014 |
| F7 | A crafted key file crashes `keys import` (SDK v0.55.2). No key is at risk | Low | Fixed in `wangerd`, with a test. Not reported upstream yet |
| F8 | CometBFT v0.40.1: after a crash of the node its remote signer keeps a dead connection for ever and signs nothing | Medium | Worked around in `wanger-signer`, with a test. Not reported upstream yet |
| F9 | CometBFT v0.40: on `tcp://` neither node nor signer can check the other side | High if used | Not used: `wanger-signer` accepts only `noise://` |
| F10 | CometBFT v0.40.1: near a full mempool about 4% of the accepted transactions disappear | Medium | Our clients check and send again; an alert fires earlier |
| F11 | 1000 idle connections of one client block the RPC of a node. Consensus goes on | Medium | Closed behind the proxy of `deploy/`, tested |
| F12 | Under overload the network does half of its best rate | Medium | Open: [report](../operations/LOAD_TEST_REPORT.md). A smaller mempool was measured and does not repair it |

## Not tested

Malicious validators and peers, separate machines, runs of days, upgrades with a real release and independent operators,
hardware security modules, sentry nodes, public exposure of RPC, and anything that is not built yet. `docs/audit/SECURITY_GAPS.md` lists what is needed before which stage.
