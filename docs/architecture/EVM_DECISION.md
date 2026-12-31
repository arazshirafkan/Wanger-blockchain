# ADR 0020: EVM compatibility

| | |
|---|---|
| State | Provisional: **not built**. The owner decides whether it is wanted at all |
| Checked | 2026-12-31, against the source of cosmos/evm v0.5.0 to v0.8.0 |
| Replaces | The first version of this page, which said that the six decimals of WANG block an EVM. That was too strong |

## Question

Can Wanger run Ethereum contracts, and does its token with 6 decimals (`uwang`) prevent it?

## Facts

| Fact | Source |
|---|---|
| Contracts, wallets and tools of Ethereum expect a gas token with 18 decimals. **Other** tokens (ERC-20) may have any number; 6 is common | EVM practice, ERC-20 `decimals()` |
| cosmos/evm v0.8.0 is the only release for our versions (SDK v0.55.2, CometBFT v0.40.1, ibc-go v11.3.0) | its `go.mod` |
| v0.8.0 refuses a gas token with other than 18 decimals when the chain starts | `x/vm/types/denom_config.go`; a test program: `unsupported EVM decimals: 6 (only 18 is supported)` |
| Up to v0.7.0 there was a module for exactly our case, `x/precisebank`: it keeps 6 decimals in the bank and adds 12 more for the EVM, each fully backed. v0.7.0 moved it to `contrib`, **v0.8.0 removed it** | source of v0.5.0 to v0.8.0, changelog #1178 |
| The releases with that module need SDK v0.53 or v0.54 | their `go.mod` |
| The README of v0.8.0: the code is still "being audited and tested" | README |

So 6 decimals do not make an EVM impossible. They make the maintained release unusable **with WANG as its gas token on the same chain, as it is**.

## Options

| | A. WANG gets 18 decimals | B. Keep `uwang`, maintain our own precisebank | C. Same chain, separate gas token with 18 decimals | D. Separate EVM chain, connected by IBC |
|---|---|---|---|---|
| Works with v0.8.0 | Yes | Only with a changed copy of its keeper and of the removed module | Yes | Yes |
| WANG for users | One token | One token | Two tokens, or a contract that exchanges them | One token; on the other chain a voucher |
| Risk | New genesis; every amount, fee, limit and SDK changes. Amounts need more than 64 bits: SDKs already use big integers, the faucet and the load tools do not | We own code that creates and destroys balances. Needs its own audit, and again after each upgrade | A new economic object: who issues it, at which price? | A fault there cannot stop this chain. The risk is limited to what the IBC quota lets through |
| Reversible | Not after the first real account | Hardly | Hardly | Yes: close the channel |

### A conversion that is safe (options B and D)

1 `uwang` = 10^12 `awang`, the smallest unit that the EVM would see. Rules that any design must prove with invariants:

1. Going up is exact: `awang = uwang * 10^12`. Going down drops nothing in silence: a remainder stays with its owner as `awang`, or the call fails. Never round in favour of somebody.
2. The sum of all `awang` is backed: `sum(awang) = locked uwang * 10^12`, checked in every block of the simulation.
3. Only one module can create `awang`, and only against `uwang` that it locks in the same step.
4. Fees round **up** to whole `uwang`, so that no transaction is cheaper than the floor of the module `fees`.
5. Amounts in contracts and SDKs are integers with 256 bits, never floating point. Interfaces always name the unit.

In option D this is done by the ERC-20 of the voucher: it has 6 decimals like `uwang`, and nothing has to be converted. The gas token of the other chain is a decision of its own.

## Other costs of an EVM on this chain

- Accounts need the Ethereum key type and coin type 60: the same recovery phrase gives other accounts.
- `go-ethereum` and `tidwall/btree` are replaced by forks. Security fixes arrive through a third party.
- A second path for transactions, with its own pool and fee market, goes around parts of the fee rule.
- JSON-RPC is a large public interface.

## Decision

Not in this repository now. If contracts are wanted, **option D**: it keeps the main chain, and what must be audited there, small, needs no change of WANG, and IBC with quotas exists
and is tested. Option A is only reasonable **before** the first public network. Option B is not recommended. Keep 6 decimals.

## Before any network with contracts

A released v1 of cosmos/evm with a published audit; tests for deployment, calls, gas, events, limits of JSON-RPC, export and import, and a simulation with contracts; the five rules above as
invariants; an audit of whatever we add.
