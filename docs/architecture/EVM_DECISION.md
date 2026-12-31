# EVM compatibility: decision report

**Decision: not built. The blocker is the number of decimals of the native token, and changing it is the owner's decision.**
Checked on 2026-12-31.

## Options

| Option | State | Fits our versions |
|---|---|---|
| [cosmos/evm](https://github.com/cosmos/evm) v0.8.0 (successor of Evmos, Apache-2.0) | Maintained. Its README: v0.x while "being audited and tested" | Yes: SDK v0.55.2, CometBFT v0.40.1, ibc-go v11.3.0 |
| evmos/ethermint v0.22.0 | No longer developed | No |
| A separate EVM chain, connected by IBC | Always possible | Yes |

## The blocker

The README of cosmos/evm says "Non-18-decimal configurations are not supported". The code enforces it. A small test program with
v0.8.0 called the function that every such chain calls at its start:

```
6 decimals:  unsupported EVM decimals: 6 (only 18 is supported)
18 decimals: <nil>
```

Wanger has 6 decimals (`uwang`, ADR 0006). Moving to 18 changes every balance, fee, stake and document, and needs a new
genesis or a migration of all state.

## Other costs

- Accounts would need the Ethereum key type and coin type 60. Existing addresses and seed phrases would give other accounts.
- go-ethereum is replaced by a fork, and `tidwall/btree` too. Security fixes then arrive through a third party.
- A second transaction path with its own pool and fee market goes around parts of the fee rule and needs its own audit.
- JSON-RPC is a large public interface; ours already shows that connections alone can block a node.

## If the owner wants it

1. Decide the decimals before the public testnet: afterwards it costs a migration of real accounts.
2. Wait for v1 of cosmos/evm and its published audit.
3. Preferred: a separate Wanger EVM chain with 18 decimals, connected by IBC with quotas. A fault there cannot stop the
   main chain. The upgrade path and IBC that it needs exist and are tested.
4. Tests before any network: contract deployment and calls, gas, events, JSON-RPC limits, wallets, export and import,
   simulation with contracts.

Recommendation: keep 6 decimals and choose the separate chain when there is a real user for contracts.
