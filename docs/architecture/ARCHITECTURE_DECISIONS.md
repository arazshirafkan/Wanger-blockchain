# Architecture decisions

"Approved" comes from the project brief. "Provisional" is an engineering default that the owner can still change; the
last column says until when that is cheap.

| ADR | Decision | State | Cheap to change until |
|---|---|---|---|
| 0001 | Sovereign layer 1 on Cosmos SDK and CometBFT, in Go | Approved | |
| 0002 | One consensus protocol at all stages | Approved | |
| 0003 | SDK v0.55.2 with CometBFT v0.40.1 | Provisional | any upgrade |
| 0004 | Standard modules only; nothing home-made where the SDK has it | Approved | |
| 0005 | No minting: supply is fixed at genesis | Provisional | public testnet |
| 0006 | Names, address prefix, coin type | Provisional | public testnet |
| 0007 | Fee floor set per node | Replaced by 0014 | |
| 0008 | Optional SDK features are off | Provisional | any upgrade |
| 0009 | No mainnet profile in the code | Approved | |
| 0010 | Bridges not built; EVM: see 0020 | Approved | |
| 0011 | The unmaintained OpenPGP package is replaced by a maintained one | Provisional | any release |
| 0012 | Own signer program made of CometBFT parts | Provisional | public testnet |
| 0013 | Prometheus, Alertmanager and Grafana, local only | Provisional | any time |
| 0014 | The fee floor is a rule of the chain | Provisional | any upgrade |
| 0015 | IBC transfers with quotas, off by default | Provisional | any upgrade |
| 0016 | Own small modules for identity and assets | Provisional | public testnet |
| 0017 | Go code of the messages is generated | Provisional | any time |
| 0018 | One gateway program with SQLite, nginx in front | Provisional | any time |
| 0019 | Machines through SSH and systemd, no cluster | Provisional | any time |
| 0020 | [EVM not built; if wanted, on a separate chain](EVM_DECISION.md) | Provisional | public testnet |
| 0021 | Atomic commits, ordered journals and a careful repair of the database | Provisional | any release |

## 0001 Sovereign layer 1

A CometBFT chain has its own validators and needs no other chain. A block is final once more than two thirds of the
voting power signed it. The cost: with one third of the power offline the chain stops. It prefers stopping to forking.

## 0002 One consensus protocol

"Hybrid" means that the set of operators grows. It is the same software and the same rules with four validators of one
team or a hundred independent ones. Admission is open from the first block: anybody with enough stake can send
`create-validator` (tested). No address of Wanger has a special right in the code.

## 0004 Standard modules

auth, vesting, bank, staking, slashing, distribution, gov, evidence, upgrade, consensus, genutil, feegrant and authz.
Left out: `mint` (0005), `epochs` (nothing needs it), and the deprecated circuit, nft and crisis modules.

## 0005 No minting

The brief forbids arbitrary inflation. The strongest form is not a parameter set to zero, which a vote could change, but
no code that mints it: `x/mint` is not part of the application, and the only account that may mint is limited to IBC vouchers (0015). Supply can
only fall (slashing and burned deposits). Validators earn fees only. If fees cannot pay for security, adding inflation
is a software upgrade that everybody can see and must vote on. A test fails if any account gets the permission.

## 0006 Names

`uwang` with 6 decimals, shown as WANG; addresses start with `wanger`. Both live in `chain/app/params.go`. The BIP-44
coin type is 1, which SLIP-44 allocates to "Testnet (all coins)". It was 118 before, the number of the Cosmos Hub: then the same recovery phrase
gives the same key on a test network and on chains with real money. A mainnet needs a number that is allocated to Wanger; there is none yet
([OWNER_DECISIONS.md](../governance/OWNER_DECISIONS.md)). A test fails when somebody adds a mainnet profile and keeps the 1.

## 0007 Fee floor per node (replaced by 0014)

Each node refuses transactions below `minimum-gas-prices` (default 0.025 uwang per gas). This is the SDK's behaviour and
not a rule of consensus, so a proposer can accept less. Options for later: a check in the ante handler with a governance
parameter, or a fee market module.

## 0008 Optional features off

Parallel execution (Block-STM), optimistic execution, vote extensions and unordered transactions are off. Each adds
consensus or replay risk and none is needed now. `wangerd` refuses to start with `block-executor = "block-stm"` instead
of ignoring it. Replay protection is the account sequence alone.

## 0009 No mainnet profile

`wangerd genesis apply-network mainnet` fails on purpose and names the missing approvals.

## 0010 EVM and bridges

IBC: see 0015. EVM: see [EVM_DECISION.md](EVM_DECISION.md), not built. Bridges: not built, see
[INTEROPERABILITY.md](INTEROPERABILITY.md).

## 0011 OpenPGP

The SDK needs a text format for key files and takes it from a package that nobody maintains. A small module with the old
import path passes the work to ProtonMail/go-crypto. Options and evidence:
[OPENPGP_REMEDIATION.md](../security/OPENPGP_REMEDIATION.md).

## 0012 Signer

With CometBFT v0.40 only `noise://` lets node and signer prove their identity, and TMKMS does not speak it. `wanger-signer`
connects existing parts and adds no cryptography. It is meant for test networks. Before mainnet: a hardware module, or a
signer with an outside review. [REMOTE_SIGNER.md](../security/REMOTE_SIGNER.md).

## 0013 Monitoring

CometBFT and the SDK already export Prometheus metrics, so nothing in the node had to be written. The stack is files in
`monitoring/`, needs no account and no paid service, and publishes nothing outside the computer.
[MONITORING.md](../operations/MONITORING.md).

## 0014 Fee floor as a rule of the chain

Replaces 0007. The module `fees` holds one lowest gas price in the state. The check runs when a block is executed, so a
proposer cannot slip in a cheaper transaction. A node may ask for more in its own mempool, never for less. Fees are paid
in the native token only. Governance can change the price between 0 and 1 `uwang`: with a higher floor nobody might be
able to pay for the vote that lowers it. Considered and not taken: a price that moves with demand (EIP-1559 style), which
is an economic decision and makes fees harder to predict.

## 0015 IBC with quotas

ibc-go v11.3.0 is made for exactly our versions. Included: token transfers (v1 channels), the client for CometBFT chains and
the rate-limiting module. Left out, because nothing needs them: interchain accounts, packet forwarding, callbacks, Wasm
clients, IBC v2 applications. The transfer module may mint, but the bank lets it mint only `ibc/...` vouchers, so 0005
still holds. On the public testnet profile, and after the upgrade `v2`, transfers are off until a vote.

## 0016 Identity and assets as own modules

Existing modules (`x/nft` of the SDK, tokenfactory, wasm contracts) either are no longer maintained, create tradable coins or
bring a virtual machine. Two small modules cover the need: [identity](../protocol/IDENTITY.md) and
[assets](../protocol/ASSETS.md). No message has a field for free text about people.

## 0017 Generated code

`chain/proto` is the source of the Wanger messages; `make proto` generates the Go code with pinned tools, and CI checks that
it is current. The SDKs are generated from the same files.

## 0018 Gateway

Gateway, indexer and tracking of submissions are one Go program with one SQLite file: one operator can run it on a small machine, and the file can be built again from any
node. Limits against strangers are the work of nginx, which every operator knows. When one gateway is not enough, run several, each with its own file.

## 0019 Machines

A validator is one process that must never run twice. Clusters that restart programs elsewhere on their own are dangerous for it. So `deploy/hosts` uses plain machines with systemd, set up by a small Python
program over SSH, without Ansible or other new dependencies.

## 0021 The database after a crash

The application database is goleveldb with iavl v1.2.9, both unchanged. `chain/storage` wraps the database, because three things together could leave a node that never starts again
or, after a loss of power, a block that counts as complete without all of its data:

1. **One write per store and block.** iavl splits large changes into parts of 100 kB and later takes the first part for the whole. The wrapper reports a size of 0 until 64 MiB, so each store is written at once or not at all.
2. **Earlier journals first.** When goleveldb begins a new journal it closes the old one without fsync. Before each synced write the wrapper syncs all journals, so the record "block complete" is never older than the block.
3. **A repair that refuses.** At the start `chain/app/repair.go` removes at most one block, the one after the last complete block, and checks the root of every store against the hash that the block recorded. Whatever a crash cannot explain is an error that names the backup procedure; nothing is changed then.

Cost: a file per journal to sync, about once per block, and memory for the largest change of a store. Not taken: a changed copy of iavl or goleveldb, which we would have to maintain. **At each upgrade** of
iavl, store/v2, cosmos-db or goleveldb run `go test ./storage ./app -run 'Crash|Power|Repair|Snapshot|Defect'`. `TestTheDefectIsStillInGoleveldb` fails when upstream has fixed the second point: then the wrapper can go.
