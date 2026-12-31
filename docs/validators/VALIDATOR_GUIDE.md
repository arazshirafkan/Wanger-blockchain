# Validator guide

There is no public network yet. This guide describes the steps that the tests run against the integration network.

A validator for a public network needs more than one machine: [MULTI_MACHINE_DEPLOYMENT.md](../deployment/MULTI_MACHINE_DEPLOYMENT.md). `deploy/configure.sh` writes the
settings for each role. The steps below are the bare minimum, by hand.

## Join a running network

1. `wangerd init <moniker> --chain-id <id>`, then replace `config/genesis.json` with the published file. Check it:
   `wangerd genesis check-network <network>`.
2. Set `p2p.persistent_peers` in `config.toml` and start `wangerd start`. Wait until `wangerd status` shows
   `"catching_up": false`.
3. Create an operator key, get stake, and write `validator.json`:

   ```json
   {
     "pubkey": <output of: wangerd comet show-validator>,
     "amount": "50000000000uwang",
     "moniker": "my-node",
     "commission-rate": "0.05", "commission-max-rate": "0.2", "commission-max-change-rate": "0.01",
     "min-self-delegation": "1"
   }
   ```

4. `wangerd tx staking create-validator validator.json --from <key> --fees 5000uwang`

Nobody has to approve it. The validator is active when it is among the `max_validators` with the most stake.

## Start from a snapshot instead of block 1

In `[statesync]` of `config.toml` set `enable`, two `rpc_servers`, and a recent `trust_height` with its `trust_hash`. Take
the hash from **several independent** sources: it is what protects you from a false history. `trust_period` must be
shorter than the unbonding time. Nodes offer snapshots when `state-sync.snapshot-interval` in `app.toml` is not 0.

## Things that go wrong

| Event | What happens | What to do |
|---|---|---|
| Crash or restart | The node replays its log and catches up | Start it again |
| Offline for more than half of the signing window | Jailed, 0.01% of the stake slashed | Start, catch up, wait for the jail time (at least a minute, 10 on the testnet proposal), then `wangerd tx slashing unjail --from <key>` |
| Same key on two machines | 5% slashed, out for good | See [KEY_MANAGEMENT.md](../security/KEY_MANAGEMENT.md); prevent it |
| Invalid `config.toml` | The node refuses to start and names the field | Fix the field |
| `wrong Block.Header.AppHash` | Your state differs: wrong genesis or software version | Compare both with the other operators; then resync |
| A peer moved to another IP address | `dialed ID mismatch`, no reconnection: peer names are looked up only at start | Give validators fixed addresses; restart the node after a peer moves |

Longer procedures: [recovery](../operations/VALIDATOR_RECOVERY.md), [backup](../operations/BACKUP_AND_RESTORE.md),
[upgrades](../operations/UPGRADE_RUNBOOK.md), [incidents](../operations/INCIDENT_RESPONSE.md),
[monitoring](../operations/MONITORING.md).

A replacement node that was offline for more than half of the signing window is jailed soon after its return. That is correct
behaviour: wait for the jail time and unjail it.

## Security

Every version before the first candidate computes a wrong state when its program file is renamed or replaced in place, or the host gets another name, while it
runs. It then stops at the next block. Repaired since; with an old build stop the node first.

Read [KEY_MANAGEMENT.md](../security/KEY_MANAGEMENT.md) first. Expose only the P2P port (26656). RPC, REST and gRPC of a
validator stay private; `rpc.unsafe` stays off.
