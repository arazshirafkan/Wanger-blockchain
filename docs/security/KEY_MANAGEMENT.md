# Key management

Step by step: [KEY_MANAGEMENT_OPERATIONS.md](KEY_MANAGEMENT_OPERATIONS.md).

| Key | File | If it leaks | If it is lost |
|---|---|---|---|
| Consensus key | `config/priv_validator_key.json` | The thief can double sign: stake is slashed and the validator is out for good | Validator goes offline; rotate the key |
| Operator key | keyring | Stake and rewards can be stolen after unbonding | Commission and settings cannot be changed again |
| Node key | `config/node_key.json` | Somebody can pose as your node to peers | New node id |

Rules for any network that is not a devnet:

1. Never use the `test` keyring. Use `os` or `file`, and keep the operator key off the validator machine.
2. **Never run one consensus key on two machines.** This is the most common cause of slashing. For a move or failover:
   stop the old node, make sure it cannot start again, then copy the key **and** `data/priv_validator_state.json`.
3. Back the consensus key up offline and encrypted. Do not back it up to a machine that could start a node.
4. Hide the validator behind sentry nodes (`pex = false`, the sentries as only persistent peers).

**Remote signer.** `wanger-signer` holds the key in a process of its own, with an authenticated connection to the node. Tested
on one computer, with the key in a file; no hardware module has been tested. [REMOTE_SIGNER.md](REMOTE_SIGNER.md).

**Rotation.** `wangerd tx staking rotate-cons-pub-key` replaces a consensus key. Tested; the chain burns a fee of 1 WANG, and a
jailed validator cannot do it. Steps: [VALIDATOR_RECOVERY.md](../operations/VALIDATOR_RECOVERY.md).

**Backup and restore:** [BACKUP_AND_RESTORE.md](../operations/BACKUP_AND_RESTORE.md).

**Compromised consensus key:** stop the node at once, rotate the key with the operator key, and tell the other
validators. If a double signature is already on chain, the validator is tombstoned: undelegate and create a new one.

**Compromised operator key:** undelegate at once from a clean machine; the thief can do the same, so the unbonding time
is a race. Tell delegators.

Devnet keys are created without a passphrase, stay in Docker volumes and have no value.
