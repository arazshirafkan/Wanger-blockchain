# Network architecture

| Role | Talks to | API | Serves |
|---|---|---|---|
| validator | its sentries only, no peer exchange | none | votes |
| signer | dials its validator | none | signatures |
| sentry | everybody, and its validator | none | blocks, snapshots; never tells the id of the validator |
| seed | everybody, briefly | none | addresses |
| rpc-public | sentries and others | behind the proxy | strangers |
| rpc-private | the same | private network | gateway |
| archive | the same | private network | all old states |

[`deploy/configure.sh`](../../deploy/configure.sh) writes each role and refuses settings that contradict it, such as an API on a validator. The same script serves containers and machines.

## Ports

| Port | What | Open for |
|---|---|---|
| 26656 | nodes | everybody, except on a validator: its sentries |
| 26657, 1317, 9090 | RPC, REST, gRPC | the proxy or private services |
| 26659 | signer to node | the signer |
| 26660, 9464, 9470 | metrics | monitoring |

## The rehearsal

`make testnet-up`: four validators in four closed networks, five sentries (two for the first validator), a signer in its own network, seed, RPC node, archive, gateway, faucet, proxy, explorer and wallet. 
`make testnet-verify` looks at it from the outside: 62 doors that must be closed, abuse, a killed sentry, a killed signer, two validators cut off, equal states, and that no node and no API
tells the address of a validator. All on one computer.

## Why the validator is not reachable

A validator with a public address can be flooded, and its missing votes cost it money and the network its safety margin. Sentries can be replaced in minutes. With one sentry its loss
cuts the validator off, so a real one needs two, with different providers.

## Snapshots and history

Sentries make snapshots every 1,000 blocks (50 in the rehearsal). A new node loads one and trusts a block hash that its operator got from several independent places.
Archive nodes keep all states; validators and sentries prune.
