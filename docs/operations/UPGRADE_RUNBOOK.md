# Upgrade runbook

Rules and reasons: [UPGRADE_POLICY.md](../governance/UPGRADE_POLICY.md). Marked **tested**: a test in this repository does
exactly this step. Everything else is a recommendation.

Two rehearsals exist. Both build the software twice; the second version (build tag `rehearsal`) adds a store and
writes the token supply into it. It is not a release and refuses other chains than the local ones.

| Command | What it covers |
|---|---|
| `make test-upgrade` | Real processes: too early start, defective release, partial start, one validator that skips, wrong release afterwards, restart, abandoned upgrade. Runs in CI |
| `make devnet-up devnet-upgrade` | The normal way on the Docker devnet: vote, halt, backup, new image, checks, network split. Runs in CI |

## Before the vote

1. Tag both versions. `wangerd version --long` must show the right version and commit on every machine.
2. Rehearse with the real release: an exported state of the network, the same number of validators. *Recommended; there is
   no live network yet.*
3. Choose the height: voting time plus at least a day for operators, at working hours for most of them.
4. Submit the proposal and vote. **Tested.** An example of `plan.json` is in `devnet/scripts/upgrade-rehearsal.sh`.

   ```sh
   wangerd tx gov submit-proposal plan.json --from <key> --gas 300000 --fees 7500uwang
   wangerd tx gov vote <id> yes --from <operator> --fees 5000uwang
   wangerd query upgrade plan          # empty until the vote has passed
   ```

Do not install the release before the height. A node with the new release stops at once with `new stores should be added
using StoreUpgrades`; its data is not harmed, start the old release again. **Tested.** A release that adds no store stops
with `BINARY UPDATED BEFORE TRIGGER` instead (SDK behaviour, not tested here).

## At the height

Each operator, for the own node:

1. Wait for the halt. The log says `UPGRADE "<plan>" NEEDED at height: <height>`. The process stays alive and its RPC still
   answers, with the last height `<height> - 1`. **Do not wait for the process to end.** **Tested.**
2. Compare the state hash with the other operators. It must be the same everywhere: **tested.**

   ```sh
   curl -s http://127.0.0.1:26657/abci_info      # last_block_height, last_block_app_hash
   ```

3. Stop the node and back it up: [BACKUP_AND_RESTORE.md](BACKUP_AND_RESTORE.md). **Tested.**
4. Install the release and start it with the same home directory. The first block runs the migration. **Tested.**
5. The chain goes on when more than two thirds of the power runs the new release. **Tested with three of four.** In the
   rehearsal the first blocks came 2 to 6 seconds after the start; real migrations take longer.
6. Check: `wangerd query upgrade applied <plan>`, total supply, a known balance, the hash at the same height on several
   nodes, signatures of the own validator. **Tested.**

## When it fails

**First rule: nobody acts alone.** Agree on one way with more than two thirds of the power, then all do the same.

| What you see | Cause | What to do |
|---|---|---|
| The new release stops with an error of the migration | The release is defective. Nothing of the failed migration is kept | All wait. Either a fixed release for the same height, or abandon the upgrade. **Both tested** |
| `new stores should be added using StoreUpgrades` before the height | Started too early | Start the old release. **Tested** |
| `upgrade handler is missing for <plan>` | The old release after the upgrade | Install the new release. **Tested** |
| `wrong Block.Header.AppHash` on one node | This node skipped the plan or runs another version | Stop it, `wangerd rollback`, install the right release, start. **Tested** |
| No blocks, no errors | Less than two thirds of the power is back | Call the missing operators |

**Abandon the upgrade.** All validators start the **old** release with `--unsafe-skip-upgrades <height>`. The chain goes on
without the change; the flag can go after that height. **Tested.** One validator that does this alone is cut off from the
others. **Tested.**

**Go back after the upgrade.** Once blocks of the new release exist, there is no safe way back. A new release and a new plan
repair the state. Restoring all backups would delete final blocks: that is a new chain and needs the consent of all.

## Manual work in the rehearsal

Automated: build, vote, waiting, comparison, stop, backup, start, checks. In reality people do these by hand on each
server: judge the proposal, install the file, compare hashes in a call, decide what to do after a failure. The rehearsal
cannot measure how long that takes with independent operators.

Cosmovisor, which swaps the binary by itself, is not used and not tested. It would save waiting, and it would also start a
defective release on all nodes at the same moment.
