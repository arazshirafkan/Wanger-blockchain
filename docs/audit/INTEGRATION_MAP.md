# Integration map

Only the box "Wanger network" exists today. The rest shows where future parts connect.

```mermaid
flowchart LR
  subgraph chain[Wanger network - exists]
    N[Validators and full nodes<br/>wangerd]
  end
  subgraph offchain[Off-chain - planned]
    GW[Developer gateway] --> N
    IX[Explorer indexer] --> N
    W[Wallet, SDKs] --> N
    W -.-> GW
  end
  subgraph platform[Wanger-platform - exists, separate]
    ID[Wanger ID] --- K[API keys, usage]
  end
  GW --> ID
  GW --> K
```

Rules for every integration:

1. The chain never calls anything outside. If all Wanger services are down, blocks are still produced.
2. Wallets and SDKs can always talk to any node directly; the gateway is a convenience.
3. A Wanger ID account has no power over a blockchain account. Linking needs a signature made with the blockchain key,
   and the link is stored off-chain.
4. Private keys never reach a Wanger server.
