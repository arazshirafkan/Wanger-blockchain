# Genesis

The genesis file fixes the chain id, the consensus parameters, the first accounts and the first validators. Every node
needs the same file; one different byte in the state gives a network of its own.

| Network | Chain id | State |
|---|---|---|
| `local` | `wanger-local-1` | in use (Docker devnet) |
| `integration` | `wanger-integration-1` | in use (automated tests) |
| `testnet` | `wanger-testnet-1` | proposal, not launched |
| mainnet | none | refused by the software |

Parameters are in [`chain/networks/networks.go`](../../chain/networks/networks.go). They are engineering defaults for
tests, not economic decisions. A new genesis for an existing network gets a new number at the end of the chain id,
because a reused id would make old signatures valid again.

## Create one

[`devnet/scripts/init.sh`](../../devnet/scripts/init.sh) runs exactly these steps:

```sh
wangerd init <moniker> --chain-id wanger-local-1      # every operator: keys and an empty genesis
wangerd genesis apply-network local                   # coordinator: parameters
wangerd genesis add-genesis-account <address> <n>uwang
wangerd genesis gentx <key> <n>uwang --chain-id ...   # every operator: signed request to be a validator
wangerd genesis collect-gentxs                        # coordinator
wangerd genesis check-network local                   # everybody, on the final file
```

`check-network` fails when a module state is invalid, a parameter differs from the network, a balance holds another
token than `uwang`, or there is no validator. It prints accounts, supply and number of validators.
