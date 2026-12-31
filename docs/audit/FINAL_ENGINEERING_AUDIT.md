# Final engineering audit

An audit by the same party that wrote the software. **It does not replace an independent audit.** Nothing was published, deployed or merged.
Words: PASS (executed and good), PARTIAL, FAIL, NOT TESTED, OWNER DECISION REQUIRED.

This document is being completed. A part that says NOT TESTED was not run on the present code yet.

## State of the repository at the start

Checked with git and the GitHub API, not taken from the earlier report.

| Claim | Found |
|---|---|
| Commit `fcc8f93` is the end of the master build | true, local and remote are the same, the tree was clean |
| 10 commits since `a2a1ea1` | true; 264 files, 206 of them new |
| 15 CI jobs, all green | true for that commit, first attempt |
| Default branch unchanged, no pull request | true |
| Raw data of the measurements is kept | **only partly**: the last load run is there, the raw data of milestone 2 with the one-hour run was never kept |
| One simulation seed is skipped | **not true for this code**: 38 of 38 seeds run, none is skipped. CI now fails if one is |
| EVM is impossible with 6 decimals | **wrong**, corrected in [ADR 0020](../architecture/EVM_DECISION.md) |
| Rollback on several machines works | **it did not**: it could stop a validator (F34) and lose the older version. Repaired and tested |

## Results

| Subject | Class | Evidence and limits |
|---|---|---|
| Crash at every write, full disk, damaged records | PASS | 229 cases, state roots compared, none skipped |
| Loss of power | PASS | 12 cuts of a virtual machine under load, 94 blocks with equal state roots. A real machine: NOT TESTED |
| Final status of every transaction | PARTIAL | good at 100 and 800 per second on an earlier commit; must be repeated on the final one |
| Behaviour under overload | FAIL | throughput halves (F12). Nothing is lost without notice, but the network gets slower |
| Installation, upgrade and rollback over SSH | PASS | seven containers with systemd. Separate machines: NOT TESTED |
| Whole product, user journey, alerts | NOT TESTED | is running on the present code |
| 24 hours | NOT TESTED | |
| Independent operators, hardware keys, outside audit | NOT TESTED | need people and devices |
| Licence, coin type of a mainnet, economy, EVM | OWNER DECISION REQUIRED | [OWNER_DECISIONS.md](../governance/OWNER_DECISIONS.md) |

## Findings

"Permanent repair" says "upstream only" where this repository can protect itself but cannot remove the cause.

| # | Severity | Component | How to reproduce | Who can use it | Other protection | Permanent repair | Test that fails if it returns | What remains | Outside review |
|---|---|---|---|---|---|---|---|---|---|
| F1 | Medium | wangerd start | write a negative timeout into config.toml, start | only by the operator's own mistake | none in the SDK | values are checked at every start | e2e TestFaults | none known | no |
| F2 | Medium | golang.org/x/net | `make vuln` with v0.62.0 | from the network, through HTTP/2 | proxy limits | v0.64.0 | `make vuln` in CI | new weaknesses appear | no |
| F3 | Low | x/crypto/openpgp | `make vuln` | a user imports a stranger's file | file size limits | maintained package behind the same import path | TestReadsFilesOfTheOriginalPackage, FuzzKeyFile | look again at each SDK upgrade | yes, small |
| F4 | Medium | CometBFT peers | change the address of a peer that is known by name | follows a move of machines | fixed addresses in all our files | upstream only | none for names | operators who use names | no |
| F5 | Medium | SDK queries | expensive query without a gas limit | anybody who reaches the RPC | proxy | limit of 50,000,000 gas in new nodes | TestANewNodeHasLimits | old config files keep the old value | no |
| F6 | Medium | fee floor | a proposer with changed software puts a free transaction into a block | a validator | mempool rule | module `fees`, checked while executing | TestBlocksEnforceTheFeeFloor | none known | yes |
| F7 | Low | SDK key import | private report U4 | a user imports a stranger's file; no key at risk | checked in wangerd first | upstream only | TestImportOfKeyFiles | other programs built on the SDK | no |
| F8 | Medium | CometBFT signer link | kill the node, start it again | not on purpose | wanger-signer dials again | upstream only | TestSignerNetwork | other signers | yes |
| F9 | High if used | CometBFT tcp:// signer link | connect a foreign node to a signer | whoever is in the private network | refused by our tools | noise:// only | TestSignerNetwork | somebody edits the configuration by hand | yes |
| F10 | Medium | CometBFT mempool | `make test-reliability` | anybody who can fill the mempool and pay the fees | alerts, mempool size | clients recover; upstream not fixed | TestReliability, TestWait (three languages) | programs that do not follow our rules | no |
| F11 | Medium | CometBFT RPC | 1000 idle connections (TestLoadLimits) | anybody who reaches the port directly | proxy | upstream only | `verify.py` (rehearsal) | who publishes the port without the proxy | no |
| F12 | Medium | block production | offer 800 per second | anybody who pays the fees | fee floor, mempool size | **none**: open | TestLoadRates measures it | half the rate during overload | yes |
| F13 | Medium | wanger-signer | private report U6; far heights; flood | a node that was taken over | limits, log | checks before the library | FuzzRequests, TestFlood, TestTheFutureCannotBeUsedUp | a taken-over node can still ask for normal votes | yes |
| F14 | High | genesis | set another authority in the consensus parameters | whoever writes the genesis | manifest signed by several operators | refused by the check | TestCheckFindsAHiddenAdministrator | governance could set one: read proposals | yes |
| F15 | Low | encoding | start a service on a read-only disk | no | none | package without files | TestLeavesNoFiles | none known | no |
| F16 | Low | gateway, faucet | start them before the first block | no | restart by the supervisor | they wait | rehearsal starts so | none known | no |
| F17 | Medium | nginx | restart a node with a new address | no | none | names are looked up again | `verify.py` | none known | no |
| F18 | High if copied | rehearsal | connect to port 26657 of the RPC node from outside | anybody | proxy went around | bound to the inner address | `verify.py`, 62 doors | own changes of the network | no |
| F19 | Medium | alerts | jail a validator | no | explorer shows it | two more alerts | `make testnet-drill` | none known | no |
| F20 | High | container images | `make scan-images` with the old images | from the network, through the proxy | limits | newer base and packages | scan in CI | images age, build again | no |
| F21 | Low | go-jose | `make vuln` | not reachable | not reachable | 4.1.6 | `make vuln` | none known | no |
| F22 | None | systemd units | switch the option on: the node crashes | no | other options, rating 1.6 | the library would have to change | `make test-hosts` | generated machine code stays possible | no |
| F23 | High | people | look at who runs and reviews everything | one person can do everything | none | **none in code**: other operators, outside audit | cannot be tested here | all of it | **yes, required** |
| F24 | High for mainnet | keys | no hardware module at hand | a taken-over signer machine loses its key | own machine, no open port | **none**: needs a device | cannot be tested here | all of it | yes |
| F25 | Low | node with a signer | look into its config directory | confusion only | documented | the software always writes it | `verify.py` compares the keys | none known | no |
| F26 | High | iavl | TestCrashInsideTheCommitOfALargeBlock without the repair | a crash during a large block; hits several nodes in one power cut | state sync, backup | one write for each store, repair at the start | the crash tests, 229 cases | upstream not fixed; look again at each upgrade | yes |
| F27 | Low | iavl | full disk during a commit | no | alert DiskLow | upstream only; documented | TestLoadLimits, `make test-disk` | misleading message | no |
| F28 | High | goleveldb | TestTheDefectIsStillInGoleveldb | a power cut at the wrong moment | backup | chain/storage syncs in the right order | storage tests, `make test-power-loss` | a disk that lies about its cache; other file systems than ext4 | yes |
| F29 | High | our repair of F26 | damage the record of the last block, start | no | backup | it refuses what a crash cannot explain | TestTheRepairRefusesDamage, ten kinds | damage of a kind we did not think of is reported, not repaired | yes |
| F30 | High | SDKs, gateway | a block with a transaction before its predecessor | a proposer, or chance under load (2 of 1,497) | timeout height | an end needs a proof | TestWait, TestARefusedTransactionCanStillBeExecuted, TestReliability | a node that lies to a client | yes |
| F31 | High for the service | gateway index | put one transaction into two blocks | one proposer | index can be built again | migration 3 | TestATransactionTwiceInTheChain | none known | no |
| F32 | High | genesis | give tokens to an address of a published phrase | anybody who knows the phrase | the file is public before the start | refused | TestAPublicNetworkRefusesKnownKeys, `scripts/check_candidate.sh` | keys that were copied from a development network | no |
| F33 | Medium | coin type | open a test phrase in a Cosmos wallet | a careless user | warnings in the wallet | 1 for test networks | networks_test.go, address vectors in three SDKs | mainnet needs its own | no |
| F34 | Critical | SDK settings, fleet.py | rename the program of a running node | needs rights on the machine; our rollback did it | none | settings with a fixed name | TestARunningNodeCanBeRenamed, `make test-hosts` | upstream not fixed; look again at each upgrade | yes |
| F35 | Medium | fleet.py | `install` on running machines | the operator | none | upgrade one by one, automatic return | `make test-hosts` | operators must agree among each other | no |
| F36 | Medium | public repository | read an older version of UPSTREAM_REPORTS.md | whoever attacks other networks with the same software | none is known to be used | text removed, private reports | none | **the history still has it**; deleting it needs a forced push, which only the owner may allow | no |
