# Security test report

Date: 2026-12-30, first milestone. Run by the development team on one machine. **This is not an independent audit.**

| Test | Command | Result |
|---|---|---|
| Unit and state machine tests | `make test` | pass |
| Race detector | `make test-race` | pass |
| Random operations, export and import, determinism | simulation, 20 blocks of up to 50 operations, all standard seeds | pass, 3 test groups |
| Arbitrary bytes as transactions | `make test-fuzz FUZZTIME=60s` | pass, 10,557 inputs. Short: most random inputs end in the decoder |
| Real processes: use, faults, validator lifecycle | `make test-e2e` | pass, 16 scenarios |
| Docker devnet with network split | `make devnet-verify` | pass, before the update in F2 |
| Static analysis with gosec | `make lint` | 0 issues |
| Known vulnerabilities | `make vuln` | 1 reachable, accepted (F3) |

## Findings

| # | Finding | Severity | State |
|---|---|---|---|
| F1 | A node started with invalid values in `config.toml`, such as a negative consensus timeout. The SDK checks the file only when it creates it | Medium | Fixed in `wangerd start`, with a test |
| F2 | `golang.org/x/net` v0.62.0, required by the SDK, has two reachable denial-of-service weaknesses (GO-2026-7051, GO-2026-7052) | Medium | Fixed: v0.64.0 |
| F3 | `x/crypto/openpgp` is unmaintained (GO-2026-5932). The SDK uses its text armor when a user exports or imports a key | Low | Accepted, reason in `scripts/check_vulnerabilities.py`; no fix exists |
| F4 | CometBFT looks up peer names only at start. After peers change addresses, connections fail, and a chain that has lost its quorum stays stopped until a restart | Medium | Fixed addresses in the devnet; documented for validators |
| F5 | The SDK's default allows one query to use unlimited work | Medium | Default limit of 50,000,000 gas in new nodes |
| F6 | The fee floor is not a rule of consensus | Medium | Open: ADR-0007 |

## Not tested

Malicious validators and peers, load and long runs, upgrades, remote signers, key rotation, public exposure of RPC, and
anything that is not built yet. `docs/audit/SECURITY_GAPS.md` lists what is needed before which stage.
