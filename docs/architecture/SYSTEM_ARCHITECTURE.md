# System architecture

```mermaid
flowchart TB
  C[Client: wangerd CLI, any Cosmos client] -->|RPC 26657, REST 1317, gRPC 9090| A
  subgraph node[wangerd process]
    A[API servers] --> M[Mempool]
    M --> E[CometBFT consensus]
    E <-->|ABCI, in process| S[State machine: chain/app]
    S --> DB[(application.db)]
    E --> BDB[(blockstore, state, evidence)]
  end
  E <-->|P2P 26656| P[Other nodes]
```

| Directory | Content |
|---|---|
| `chain/app` | The state machine: modules, order of execution, token identity, genesis, export, upgrades |
| `chain/networks` | Parameters of each network, applied to and checked against a genesis file |
| `chain/cmd/wangerd` | Node and command line |
| `chain/tests/e2e` | Tests with real processes |
| `devnet` | Four-validator network in Docker |

| `chain/x`, `chain/signer` | Own modules `fees`, `identity`, `assets`; protection of the remote signer |
| `sdk` | Go, TypeScript, Python |
| `gateway` | Gateway with indexer; faucet |
| `web/shared`, `explorer`, `wallet` | Pages in English and Persian |
| `deploy` | Roles, proxy, machines, rehearsal of a public testnet |
| `monitoring` | Prometheus, Alertmanager, Grafana |

```mermaid
flowchart LR
  W[Wallet, SDKs] -->|sign on the user's side| G[Gateway + index]
  X[Explorer] --> G
  W -.->|or directly| P[Proxy] --> R[RPC node]
  G --> R --> N[Sentries] --> V[Validators] --- S[Signer]
```

The chain needs none of the other parts. Network and roles: [NETWORK_ARCHITECTURE.md](NETWORK_ARCHITECTURE.md). Security borders: [SECURITY_ARCHITECTURE.md](../security/SECURITY_ARCHITECTURE.md).

## A transaction, step by step

1. The client signs the message, chain id, account number, sequence and fee.
2. The first node checks signature, sequence, balance and its fee floor (`CheckTx`), then gossips the transaction.
3. A proposer puts it in a block. Validators check the block (`ProcessProposal`) and vote.
4. After more than two thirds signed, every node executes the block (`FinalizeBlock`). The fee is charged even if the
   message fails; the message itself has all effects or none.
5. The new state hash is in the header of the **next** block. A node with another state stops following.
6. At the start of the next block the fees go to validators, delegators and the community pool.

## Determinism

State transitions use only the block, the stored state and constants. `golangci-lint` rejects `time.Now`, `math/rand`
and `net/http` in application code. Tests run the same blocks on three instances, and random operations three times per
seed, and compare the state hashes.

## Consensus and faults

| Voting power offline or malicious | Result | Test |
|---|---|---|
| up to 1/3 | blocks go on; the missing node catches up | `TestFaults`, `make devnet-verify` |
| 1/3 or more | no new blocks, no fork; goes on when nodes return | same |
| 1/3 or more **malicious** | safety is no longer guaranteed; double signers are identifiable and slashed | not simulated |

A node with another genesis file but the same chain id accepts block 1, whose header has no state hash yet, and refuses
block 2 (tested).
