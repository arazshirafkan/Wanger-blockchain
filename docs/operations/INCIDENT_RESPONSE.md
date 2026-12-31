# Incident response

Each alert in `monitoring/alerts.yml` links to a section here. Faults marked **tested** are produced on purpose by tests.

**Always:** 1. Write down the time and what you see. 2. Save the logs before a restart. 3. Do not change several things at
once. 4. Never start a second copy of a validator "to be quick".

| Level | Example | Reaction |
|---|---|---|
| Critical | Chain stopped, double signing, stolen key, disk almost full | At once, all operators |
| Warning | One validator down, node behind | Same day |
| Info | A node restarted | Look at the cause |

Who is called, by which way and in which time is open: there are no operators yet. It must be agreed before a public testnet.

## The chain has stopped

*Alert: ChainHalted.* CometBFT stops rather than forks when a third or more of the voting power is missing. Balances are
safe; new transactions wait. **Tested** with two of four validators gone.

1. Compare `/status` and `/abci_info` of the nodes. Same height and same hash: only power is missing.
2. Log says `UPGRADE ... NEEDED`: this is a planned upgrade, [UPGRADE_RUNBOOK.md](UPGRADE_RUNBOOK.md).
3. `/dump_consensus_state` shows whose votes are missing. Start those validators. The chain goes on by itself.
4. Nodes run, but do not connect: a peer has moved to another address. Names are looked up only at start, so restart the
   nodes one after the other.
5. Different hashes at the same height, or `wrong Block.Header.AppHash` on many nodes: a consensus bug or different
   versions. **Do not restart, do not delete data.** Stop, keep the data of two nodes with different results, compare
   versions, find the block. A repair needs a new release that more than two thirds agree on.

## A validator misses blocks

*Alerts: ValidatorsMissing, QuorumAtRisk.* At a third of missing power the chain stops, so with four equal validators one
missing is already critical. **Tested.**

Look for the node that is down or behind. If the node is healthy but does not sign: is its remote signer connected, is it
jailed (`wangerd query slashing signing-infos`)? Then [VALIDATOR_RECOVERY.md](VALIDATOR_RECOVERY.md).

## Double signing

*Alert: DoubleSigning.* Evidence is in a block. The validator is slashed by 5% and out for good. **Tested** in the state
machine; the alert is tested with made-up numbers only.

1. Stop **every** process that could use the key: old servers, containers, signers.
2. Find out why there were two. Usual causes: a failover that was too quick, a restored signing state, a cloned machine.
3. Treat it as a stolen key until you know the reason.
4. Two or more validators of different operators at the same time: suspect the software or an attack, tell all operators.

## A node is down

*Alerts: NodeDown, RpcDown, NodeRestarted, RestartLoop.* **Tested.**

Read the last log lines. Out of memory: `dmesg`. `no space left on device`: [see below](#resources-run-out). An invalid
configuration names the field. RestartLoop: stop the automatic restart, or the log with the first error is lost.

If only the RPC fails while the node still signs, its connections are probably used up. **Tested:** idle connections of one
client can block the RPC of a node; consensus goes on. Put a proxy with limits before every public RPC.

## A node is behind

*Alerts: NodeBehind, FewPeers.* Too few peers, a slow disk or CPU, or it is catching up after a restart. If the distance
shrinks, wait. If not, check peers and resources, then restart.

## Blocks are slow

*Alerts: ConsensusSlow, MempoolFilling.* Compare the load with [LOAD_TEST_REPORT.md](LOAD_TEST_REPORT.md). Is one validator
missing? Every block that it should propose costs an extra round. With too much load, raise the `minimum-gas-prices` of
the nodes: that works without a vote, but only for nodes that do it.

Near a full mempool CometBFT drops transactions that it has already accepted. Tell users to check for the transaction in a
block and to send it again if it is missing. That is safe.

## Resources run out

*Alerts: DiskLow, StorageGrowsFast, MemoryHigh, CpuHigh.*

A full disk stops the node; it comes back after it gets more space. **Tested.** Do not delete files in `data/`. Fast relief: old
logs, then `tx_index.db` on a validator that serves no queries (stop the node, set `indexer = "null"`; not tested here).
Pruning settings are in `app.toml`.

Growing memory is normal in the first hour: the state cache of the SDK fills up to `iavl-cache-size` nodes for each store.
Lower it in `app.toml` on a small machine. **Tested** with 10,000: memory stays flat. Numbers:
[LOAD_TEST_REPORT.md](LOAD_TEST_REPORT.md#long-run).

## Monitoring is blind

*Alert: TargetDown.* No data is not good news. Check the exporter, then the network between it and the node.

## A key is stolen

Consensus key: [VALIDATOR_RECOVERY.md](VALIDATOR_RECOVERY.md#the-consensus-key-is-stolen-or-lost). Operator key:
[KEY_MANAGEMENT.md](../security/KEY_MANAGEMENT.md). Secret in the repository: make it worthless first, then clean the history.

## Afterwards

Within a week: what happened, when it was noticed, why, what changes. No names of guilty people. A fault that no test can
produce yet gets a test; one that no alert saw gets an alert.
