# Validator recovery

**One rule stands above speed: never let two processes sign with one key.** A validator that is offline is jailed and loses
0.01% of its stake. One that signs twice loses 5% and is out for good. When in doubt, stay offline.

All procedures here are tested on a network of four validators, by `TestRecovery`, `TestSignerNetwork` and
`TestValidatorLifecycle`. They have not been done on separate servers.

## The node is down, the server is fine

Start it. It replays its log, catches up and signs again. If it was away for more than half of the signing window, it is
jailed: see [below](#the-validator-is-jailed).

## The data is damaged

Restore a backup, or start with empty data and state sync: [BACKUP_AND_RESTORE.md](BACKUP_AND_RESTORE.md). Keep
`data/priv_validator_state.json` of the damaged node if it can be read.

## The server is lost

You have the consensus key from the offline backup, but not the signing state.

1. **Make sure that the old server can never come back.** Delete the machine or its disk, or block its network. If you
   cannot, do not continue: rotate the key instead.
2. Set up a new node with a new key and let it catch up. It has no voting power and can do no harm.
3. Stop it. Copy the old `priv_validator_key.json` to `config/`, mode 600.
4. Write a signing state in the future, so that no height is signed again that the old server may have signed:

   ```sh
   # height of the network + 10 here; on a public network take more, for example + 100
   echo '{"height": "<height>", "round": 0, "step": 3}' > data/priv_validator_state.json
   ```

5. Start. The validator signs from the next height after that. The test checks that no earlier block has its signature.
6. The network counts the blocks in between as missed. If it is jailed, unjail it.

## The consensus key is stolen or lost

1. Stolen: stop the validator at once.
2. `wangerd init` in an empty directory creates a new key, `wangerd comet show-validator --home <dir>` prints it.
3. With the **operator** key, from another machine:
   `wangerd tx staking rotate-cons-pub-key '<public key>' --from <operator> --fees 5000uwang`
4. Stop the validator, replace key **and** signing state with the new pair, start.

What to know before: the chain burns a fee of 1 WANG. A **jailed validator cannot rotate**, so unjail first. Only one
rotation is possible in each unbonding period. The old key signs until the power has moved, a few blocks later. All of
this is behaviour of SDK v0.55; the test covers the rotation and the fee.

## The validator is jailed

Catch up first: `wangerd status` must show `"catching_up": false`. Then, after the jail time,
`wangerd tx slashing unjail --from <operator> --fees 5000uwang`.

If it is **tombstoned** (double signing), it cannot come back. Find the second signer before anything else, then undelegate
and create a new validator with a new key.

## The remote signer is down

[REMOTE_SIGNER.md](../security/REMOTE_SIGNER.md#when-something-breaks).
