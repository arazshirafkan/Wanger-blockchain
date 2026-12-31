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

## A network of several operators

Nobody has to trust the person who publishes the file: it is made from public inputs, and the same inputs always give the same
bytes. `scripts/test_genesis.sh` runs this procedure with two operators, and starts a network from the result. **Tested.**

1. The coordinator publishes `accounts.csv` with the lines `address,uwang,purpose`, and the start time.
2. Every operator makes the keys on their own machine and sends **only** the file that `wangerd genesis gentx` writes.
3. Everybody who wants to check builds the file:

   ```sh
   wangerd genesis build testnet --accounts accounts.csv --gentxs gentxs/ --time 2027-03-01T12:00:00Z
   ```

   This refuses: another chain id, two allocations for one address, a stake above the balance, a consensus key used twice, a wrong signature,
   changed parameters and a supply that does not fit. It starts the chain in memory and writes `genesis.json.manifest.json`: SHA-256 of the
   file, chain id, time, accounts, supply, validators, software. `trial_hash` is the state after the genesis and one empty block in memory. It differs
   when the software differs; it is **not** the hash of the first real block, which also stores its proposer.
4. The coordinator signs the manifest with a key whose public half is published elsewhere, such as in the repository:

   ```sh
   openssl pkeyutl -sign -rawin -inkey coordinator.pem -in genesis.json.manifest.json -out genesis.json.manifest.json.sig
   ```

5. Every operator checks both before the start:

   ```sh
   openssl pkeyutl -verify -rawin -pubin -inkey coordinator.pub -in genesis.json.manifest.json -sigfile genesis.json.manifest.json.sig
   wangerd genesis verify genesis.json genesis.json.manifest.json
   ```

`build` and `check-network` refuse a public network that gives tokens or power to a key which this repository or a well-known test phrase has published
(`chain/networks/knownkeys.go`). They cannot recognise a key that somebody copied from an own development network: make new keys.

No such key, list or file exists for a public network: that is a decision of the owner.

## Step by step, for a local network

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
