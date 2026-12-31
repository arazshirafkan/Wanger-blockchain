# Baseline of the master build

Checked on 2026-12-31, before any change, at commit `a2a1ea1` on `claude/blissful-galileo-461zy2`. The tree was clean and
equal to GitHub. The work goes on in `claude/wanger-blockchain-complete-build`. The repository has no `main` branch.

## Checked again

| Claim of milestone 2 | Check | Result |
|---|---|---|
| Six commits since `f77f569` | `git log` | correct |
| Lint, unit and state machine tests | `make lint test` | pass |
| No reachable vulnerability, no exception | `make vuln` | 0 and 0 |
| Users, faults, validator life cycle | `make test-e2e` | pass |
| Upgrade: early, defective, skipped, abandoned | `make test-upgrade` | pass |
| Remote signer, backup, recovery, rotation | `make test-operations` | pass |
| Random operations, export and import, determinism | `make test-sim` | pass |
| Docker devnet and alerts | CI run 52908646794 on the same commit | pass; not repeated by hand |
| Load numbers | raw files of the earlier session | not measured again; the one-hour run was not repeated |

No claim was wrong. Three things in the report need a careful reading: 11 of 17 alerts were only tested with made-up data,
the upgrade was artificial, and everything ran on one computer.

## Versions

Go 1.26.12, Cosmos SDK v0.55.2, CometBFT v0.40.1. ibc-go v11.3.0 and cosmos/evm v0.8.0 are made for the same two versions.

## What can be reused

The chain with 13 standard modules, network profiles, the four-node devnet, the end-to-end test harness, `wanger-signer`, the
monitoring stack, the load generator, the runbooks and the CI. Nothing had to be rewritten.

## What is missing

Fee rule of the chain, client side of the transaction life cycle, sentries and public RPC, IBC, identity, assets, indexer,
gateway, explorer, wallet, SDKs, genesis tooling, release process, public testnet package.

## Defects and risks found while reading the code

| # | Finding | Handled in |
|---|---|---|
| B1 | A proposer could include transactions below the fee floor | module `fees` |
| B2 | Since SDK v0.54 the consensus parameter `authority` can give an account the powers of governance over the standard modules. Our genesis leaves it empty, but nothing tested that | `TestCheckFindsAHiddenAdministrator` |
| B3 | No test used the community pool, a veto or a hostile proposal | `chain/app/gov_test.go` |
| B4 | CometBFT v0.40.1 loses accepted transactions near a full mempool | [transaction life cycle](../architecture/TRANSACTION_LIFECYCLE.md) |
| B5 | 1000 idle connections block an RPC port | public RPC profile |
| B6 | The upgrade path had never carried a real change | upgrade `v2`, tested from the old binary |

Limits of the work environment: one computer with 4 cores and 15 GiB, no second machine, no hardware module, no downloads
from GitHub releases of other projects.

## Order of work

Protocol first, because everything depends on its messages. Then clients and gateway, explorer and wallet, network
profiles and operations, and the testnet package at the end. [Plan and status](../MASTER_BUILD_STATUS.md).
