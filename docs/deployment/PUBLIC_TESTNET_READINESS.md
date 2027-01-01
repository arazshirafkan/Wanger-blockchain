# Public testnet: package and readiness

**No public network exists and nothing here starts one.** Assessment: a **candidate that was rehearsed on one computer**. The points under "Before a start" are open, and
most of them need people, not code.

## Package

| # | Item | Where | State |
|---|---|---|---|
| 1 | Architecture | [NETWORK_ARCHITECTURE.md](../architecture/NETWORK_ARCHITECTURE.md) | rehearsed |
| 2 | Requirements for validators | below, [MULTI_MACHINE_DEPLOYMENT.md](MULTI_MACHINE_DEPLOYMENT.md) | written |
| 3 | Sentries | `deploy/configure.sh` | rehearsed |
| 4, 5 | Public and private RPC | `deploy/nginx/rpc.conf`, role `rpc-private` | rehearsed, abuse tested |
| 6 | Genesis | [GENESIS_SPEC.md](../protocol/GENESIS_SPEC.md) | ceremony tested with two operators' keys |
| 7, 8 | Chain id, parameters | below, `chain/networks/networks.go` | proposal |
| 9 | Test tokens | below | proposal |
| 10 | Joining | [VALIDATOR_GUIDE.md](../validators/VALIDATOR_GUIDE.md) | tested |
| 11 | Faucet | below, `gateway/cmd/wanger-faucet` | rehearsed |
| 12, 13 | Explorer, wallet | `explorer`, `wallet/public/networks.json` | rehearsed, English and Persian |
| 14 | SDKs | [SDK_GUIDES.md](../developers/SDK_GUIDES.md) | tested; packages not published |
| 15, 16 | Monitoring, incidents | [MONITORING.md](../operations/MONITORING.md), [INCIDENT_RESPONSE.md](../operations/INCIDENT_RESPONSE.md) | drills passed |
| 17 | Upgrades | [UPGRADE_POLICY.md](../governance/UPGRADE_POLICY.md) | rehearsed |
| 18 | Snapshots | below | rehearsed |
| 19 | Security | [SECURITY_ARCHITECTURE.md](../security/SECURITY_ARCHITECTURE.md), `SECURITY.md` | the owner must switch private reports on |
| 20 | Documentation | [GETTING_STARTED.md](../developers/GETTING_STARTED.md) | written for the local networks |
| 21 | Status of the network | Overview of the explorer; `/readyz`; dashboards for operators | no separate status page |
| 22 | Abuse | Proxy, API keys, fee floor, faucet limits | tested on one computer |
| 23 | Recovery | [VALIDATOR_RECOVERY.md](../operations/VALIDATOR_RECOVERY.md), [BACKUP_AND_RESTORE.md](../operations/BACKUP_AND_RESTORE.md) | tested |

All of it in one checked package: `scripts/release_candidate.sh`, see [RELEASE_PROCESS.md](../releases/RELEASE_PROCESS.md). The audit of 2026-12-31 and
what it could not test: [FINAL_ENGINEERING_AUDIT.md](../audit/FINAL_ENGINEERING_AUDIT.md).

Rehearse all of it: `make test-integration`; on "machines": `make test-hosts`.

## Proposals

**Chain id** `wanger-testnet-1`; every new genesis raises the number. **Parameters**: profile `testnet`, IBC transfers off.

**Test tokens** (without value, may vanish at any time): each founding validator the same amount, 1,000,000 WANG, half of it staked; faucet 10,000,000; reserve for outside
validators 10,000,000 in an account of the governance community pool or of a multisig; nothing for people of the team. With fewer than seven independent operators, none may hold a third.

**Faucet**: a small fixed amount, one payment for each address and time window, limits for each network address and in total, a queue on disk, no secret in the browser. A
public one additionally needs a check against bots, which means a third party or a proof of work: not built, owner's choice.

**Snapshots**: two sentries and the archive make one every 1,000 blocks and keep two. Publish height and hash in at least two independent places.

**Validators**: machines as in the deployment guide, two sentries, signer on its own machine, a person who answers within hours, a contact in the description of the validator, agreement
that the network can be reset. No legal identity is asked for on the chain.

## Before a start

| Open point | Who |
|---|---|
| Licence, names, coin type of a mainnet (test networks use 1): [OWNER_DECISIONS.md](../governance/OWNER_DECISIONS.md) | owner |
| At least four, better seven, operators who are independent of each other | owner |
| A run on real machines in different places for at least two weeks, with a real upgrade in it | operators |
| Servers, domain, TLS certificates, protection against floods of the line | owner; costs money |
| Receiver for alerts and a list of who answers when | operators |
| The throughput halves when more is offered than fits (finding F12): accept it for a testnet, or wait for a repair | owner |
| Acceptance test on those machines: `deploy/hosts/acceptance.py` | operators |
| 24 hours without a stop: 14 h 47 min were reached here, then the cloud stopped the computer ([report](../operations/LOAD_TEST_REPORT.md#the-long-run)) | operators, on a computer that stays on |
| Outside review, at least of `chain/x`, `chain/signer` and the wallet | outside |
| Reports to CometBFT, Cosmos SDK, iavl and goleveldb; whether the old text in the history of git is removed ([UPSTREAM_REPORTS.md](../security/UPSTREAM_REPORTS.md)) | owner approves |
| Legal view on giving out even worthless tokens, and on data that a gateway stores | lawyer |
| Private vulnerability reports and branch protection on GitHub | owner |

Then: ceremony, signed manifest, start at the announced time, faucet last. **Each step needs the written approval of the owner.**
