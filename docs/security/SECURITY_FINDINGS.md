# Register of findings

All findings of our own tests and reviews. How each was reproduced, how it could be used and what remains: [FINAL_ENGINEERING_AUDIT.md](../audit/FINAL_ENGINEERING_AUDIT.md). **No outside audit.** Severity is our judgement for a public network. Weaknesses that could be used against others are described only as far as an operator needs it.

| # | Component | Finding | Severity | State | What remains |
|---|---|---|---|---|---|
| F1 | wangerd | Started with invalid `config.toml` values | Medium | fixed, tested | |
| F2 | golang.org/x/net | Two reachable denial-of-service weaknesses | Medium | fixed | |
| F3 | x/crypto/openpgp | Unmaintained code for key files | Low | replaced, tested | Check at each SDK upgrade |
| F4 | CometBFT | Peer names are looked up only at start | Medium | documented | Fixed addresses needed |
| F5 | SDK | Queries without a limit | Medium | limit set | |
| F6 | chain | Fee floor was no rule of the chain | Medium | **fixed**: module `fees`, tested against a hostile proposer | |
| F7 | SDK | A crafted key file crashes the import | Low | checked before, tested | Not reported upstream |
| F8 | CometBFT | The signer keeps a dead connection | Medium | worked around, tested | Not reported upstream |
| F9 | CometBFT | `tcp://` signers prove nothing | High if used | refused by all our tools | |
| F10 | CometBFT | Accepted transactions get lost near a full mempool | Medium | clients check and repeat, tested | Other people's clients may not |
| F11 | CometBFT | Idle connections block an RPC port | Medium | **closed behind our proxy**, tested | Open for whoever publishes the port directly |
| F12 | chain | Half the rate under overload | Medium | open | [Report](../operations/LOAD_TEST_REPORT.md) |
| F13 | wanger-signer | A hostile node could ask for heights far ahead, without limit of rate, and crash it with malformed requests | Medium | fixed: limits, log, `FuzzRequests` | |
| F14 | SDK consensus parameters | A genesis can name a hidden authority with the powers of governance | High | the genesis check refuses it, tested | Governance itself could set one: read proposals |
| F15 | encoding package | Services created a directory in their working directory and crashed on a read-only disk | Low | fixed, tested | |
| F16 | gateway, faucet | Ended when the chain had no block yet | Low | fixed | |
| F17 | nginx setup | Kept old addresses of a restarted node and answered 502 | Medium | fixed, tested | |
| F18 | rehearsal | The RPC node listened on the public side too, past the proxy | High if copied | fixed; `verify.py` tries 62 doors | |
| F19 | monitoring | A jailed validator is no longer "missing", so its alert ended while it was still out | Medium | fixed: two new alerts, seen firing | |
| F20 | images | nginx and its packages had known weaknesses, also in the resolver that we use | High | fixed: 1.30.9 and package upgrades; scan in CI | Images age: build again regularly |
| F21 | go-jose | Known weakness, not reachable from our code | Low | updated to 4.1.6 | |
| F22 | systemd units | `MemoryDenyWriteExecute` crashes the SDK's JSON library | none | option left out, documented | Generated machine code stays possible |
| F23 | all | All validators, reviews and tests come from one team | High | open | Outside operators, outside audit |
| F24 | keys | No hardware module tested | High for mainnet | open | |
| F25 | node with a remote signer | Still writes an unused key file | Low | documented | It is not the key of the validator; do not confuse them |
| F26 | iavl | A node that dies while it commits a large block could never start again. Found when a repeated load test failed once | High: a power cut during a busy time can hit several validators | fixed in `wangerd`, tested after every single write of a commit | Not reported upstream. The same during a real upgrade was tested only through the first block of a chain |
| F27 | iavl | A full disk can end the process with a misleading error about a mutex | Low | documented in the runbook | Not reported upstream |
| F28 | goleveldb | After a loss of power a block could count as complete while part of its data was missing | High | fixed: `chain/storage`, tested with simulated and with 12 virtual power cuts | Not reported upstream |
| F29 | wangerd, our repair | With damaged records about the last block the repair would have removed good state | High | fixed: it checks every store first, removes one block at most, otherwise refuses | |
| F30 | SDKs, gateway | A transaction that stood in a block but was refused before the fee was reported as finally failed, although it could still be executed. "Not found" was taken as proof too early | High: somebody could pay twice | fixed: an end needs a proof, tested in Go, TypeScript, Python and the gateway | Other people's clients may still do it |
| F31 | gateway | The same transaction twice in the chain stopped the indexer for ever | High for the service | fixed: migration of the index, tested | |
| F32 | genesis | Keys that are published in tests could get tokens in a public network | High | fixed: refused when building and checking a public genesis | A key copied by hand from a development network cannot be recognised |
| F33 | names | Coin type 118 belongs to another chain | Medium | changed to 1, the number for test networks | A mainnet needs an own number |
| F34 | SDK, fleet.py | A running node whose program file was renamed, or whose host got a new name, computed another state and stopped. Our own rollback did that | **Critical** for a validator: if a third of the power does it, the chain stops | fixed: fixed name for the settings, tested on running machines | Not reported upstream |
| F35 | fleet.py | `install` replaced the program of all running machines at once, without a way back | Medium | fixed: `upgrade`, `rollback`, one machine at a time | Operators must agree among each other |
| F36 | public documents | This repository described defects of other projects in detail before they were told | Medium | text removed; reports are private | **The history of git still has the old text** |
| F37 | alerts | KeyGuessing and TransactionsLost did not see the first wave after a start | Medium | fixed, tested | |
| F38 | wangerd | With the default cache a node grew without load by about 180 MiB an hour; a small machine runs out of memory after hours | Medium | fixed: smaller default, tested | Nodes that exist keep the old value |
| F39 | compose files | After a restart of the computer a helper container could take the fixed address of a node. The RPC node stayed down; in the worst order all four validators did | High | fixed, tested | Only the local networks in containers; the installation on machines has no such addresses |

## For an outside audit

Ask first for: `chain/app` (order of execution, module accounts, `fees` decorator), `chain/x/identity`, `chain/x/assets`, `chain/signer`, `chain/networks` (genesis), `wallet/src/core.ts`, `deploy/nginx`. The rest is SDK,
CometBFT and ibc-go, with audits of their own that should be checked for our versions. Give the auditors: this register, the [threat model](THREAT_MODEL.md), the
[protocol](../protocol/PROTOCOL_SPECIFICATION.md), a frozen commit, and `make verify`. Expect that they find more.
