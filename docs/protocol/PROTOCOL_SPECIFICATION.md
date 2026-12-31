# Protocol

What a node of this commit enforces. Parts with their own page are linked, not repeated.

| Layer | Rule |
|---|---|
| Consensus | CometBFT v0.40.1: Tendermint consensus, a block is final with signatures of more than 2/3 of the voting power |
| Application | Cosmos SDK v0.55.2, ABCI in the same process |
| Token | `uwang`, 6 decimals, no minting ([TOKEN_MODEL.md](../economics/TOKEN_MODEL.md)) |
| Addresses | Bech32: `wanger`, `wangervaloper`, `wangervalcons`; coin type 1 (all test networks) |
| Transactions, errors | [TRANSACTION_SPEC.md](TRANSACTION_SPEC.md), [life cycle](../architecture/TRANSACTION_LIFECYCLE.md) |
| Genesis | [GENESIS_SPEC.md](GENESIS_SPEC.md) |
| Modules of our own | `fees` ([FEE_MODEL.md](../economics/FEE_MODEL.md)), `identity` ([IDENTITY.md](IDENTITY.md)), `assets` ([ASSETS.md](ASSETS.md)) |
| Standard modules | auth, vesting, bank, staking, slashing, distribution, gov, evidence, upgrade, consensus, genutil, feegrant, authz, IBC core, transfer, rate limiting |

Messages are defined in [`chain/proto`](../../chain/proto); these files decide, not this page.

## Parameters

The number that counts is the one in [`chain/networks/networks.go`](../../chain/networks/networks.go), and later the one on the chain.

| | local | testnet (proposal) |
|---|---|---|
| Block: bytes, gas | 1 MiB, 40,000,000 | same |
| Validators, at most | 20 | 100 |
| Unbonding time | 2 minutes | 21 days |
| Blocks in the signing window, share to sign | 50, 50% | 10,000, 50% |
| Slash: offline, double signing | 0.01%, 5% | same |
| Lowest gas price | 0.025 uwang | same |
| IBC transfers | on | off until a vote |

## Rules that never change without an upgrade

1. The supply never grows. Vouchers of other chains are the only tokens that appear.
2. A transaction runs at most once: chain id, account number and sequence are signed.
3. A message has all its effects or none; its fee is charged in both cases.
4. Only the governance module has authority over parameters. There is no other privileged account.
5. No code can move the tokens or assets of an account without its signature or a grant that it signed. An issuer can freeze only what was created as freezable.
6. Deactivated identifiers, revocations and retired assets stay so.
7. Same blocks, same state: no clock, random number or network in the state machine.

Tests for these: `chain/app/*_test.go`, simulations with random operations, and the agreement checks of every end-to-end test.

## Versions

State-breaking changes come only through an upgrade by vote ([UPGRADE_POLICY.md](../governance/UPGRADE_POLICY.md)). The first is `v2`: from the chain of milestone 1 to the modules `fees`,
`identity`, `assets` and IBC. It is tested from the old program, on no public network.
