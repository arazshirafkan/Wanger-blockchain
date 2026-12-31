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
| 0007 | Fee floor set per node | Provisional | public testnet |
| 0008 | Optional SDK features are off | Provisional | any upgrade |
| 0009 | No mainnet profile in the code | Approved | |
| 0010 | EVM and bridges deferred | Approved | |
| 0011 | The unmaintained OpenPGP package is replaced by a maintained one | Provisional | any release |
| 0012 | Own signer program made of CometBFT parts | Provisional | public testnet |
| 0013 | Prometheus, Alertmanager and Grafana, local only | Provisional | any time |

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
no code that mints: `x/mint` is not part of the application and no module account has the minter permission. Supply can
only fall (slashing and burned deposits). Validators earn fees only. If fees cannot pay for security, adding inflation
is a software upgrade that everybody can see and must vote on. A test fails if any account gets the permission.

## 0006 Names

`uwang` with 6 decimals, shown as WANG; addresses start with `wanger`. Both live in `chain/app/params.go`. The BIP-44
coin type is 118, which all Cosmos chains share, so the same seed phrase gives the same key on other chains. Before a
public testnet, register an own number (SLIP-44) and change it: later, wallets would no longer find their accounts.

## 0007 Fee floor per node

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

Deferred. ibc-go v11.3.0 fits the selected versions, so IBC can be added by an upgrade.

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
