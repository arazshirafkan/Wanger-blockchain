# Getting started

For test networks. There is no public network: you run one on your own computer.

## A network in one command

Needs Go 1.26 (or newer: the right version is downloaded) and, for the web parts, Node.js 22.

```sh
make build
KEEP=1 scripts/with_network.sh sh     # four validators, and a shell with their addresses
```

The shell has `WANGER_CHAIN_ID`, `WANGER_RPC`, `WANGER_GRPC`, `WANGER_REST`, and in `WANGER_HOME` the keys of two rich test users,
`alice` and `bob` (`alice.mnemonic`, `bob.mnemonic`). The network ends with the shell. For one that stays, use `make devnet-up`
(Docker, [LOCAL_DEVNET.md](../deployment/LOCAL_DEVNET.md)).

## Gateway, faucet, explorer, wallet

In that shell:

```sh
npm ci --ignore-scripts && npm run build -w @wanger/sdk
(cd gateway && go build -o ../build/ ./cmd/...)
build/wanger-gateway serve --chain-id $WANGER_CHAIN_ID --rpc $WANGER_RPC --grpc $WANGER_GRPC --rest $WANGER_REST --db /tmp/gateway.db &
build/wanger-faucet --chain-id $WANGER_CHAIN_ID --grpc $WANGER_GRPC --mnemonic-file $WANGER_HOME/bob.mnemonic --db /tmp/faucet.db &
npm run dev -w @wanger/explorer &     # http://localhost:5173
npm run dev -w @wanger/wallet         # http://localhost:5174
```

`wallet/public/networks.json` names the chain id `wanger-local-1`. Change it to yours: a wallet refuses a server of another chain.

## First transaction

```ts
import { Client, Key, msg, newMnemonic } from "@wanger/sdk";
const client = await Client.connect({ chainId: "wanger-integration-1", endpoint: process.env.WANGER_REST });
const key = Key.fromMnemonic(newMnemonic());          // fund key.address with the faucet first
const result = await client.send(key, [msg.send(key.address, receiver, 1_000_000n)]);
```

Next: [SDK_GUIDES.md](SDK_GUIDES.md), [INTEGRATION_GUIDE.md](INTEGRATION_GUIDE.md), [API_REFERENCE.md](API_REFERENCE.md).
