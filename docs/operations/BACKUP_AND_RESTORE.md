# Backup and restore

| What | Where | How often | Why |
|---|---|---|---|
| Consensus key | `config/priv_validator_key.json` | Once, and after a rotation | Without it the validator is offline until it rotates |
| Operator key | keyring, or `wangerd keys export` | Once | Without it stake and settings are lost for good |
| Configuration, genesis, node key | `config/` | After each change | Saves time |
| Chain data | `data/` | Before upgrades; else optional | Other nodes have it too |
| **Signing state** | `data/priv_validator_state.json` | **Never restore an old one** | An old one allows double signing: 5% slashed and out for good |

Encrypt backups of keys and keep them offline ([KEY_MANAGEMENT.md](../security/KEY_MANAGEMENT.md)). A backup that nobody has
restored is not a backup.

## Tested here

`TestRecovery` (`make test-operations`, in CI) does each of these on a network of four validators.

**Cold backup.** The databases are only consistent while the node is stopped. Three other validators keep the chain going.

```sh
systemctl stop wangerd            # or: docker compose stop node0
tar -C /var/lib/wanger/node -czf backup.tar.gz .      # contains the keys: encrypt it
systemctl start wangerd
```

**Restore on the same server.** The old node must not run.

1. Save the present `data/priv_validator_state.json`.
2. Replace the home directory with the backup.
3. Put the saved signing state back over the one of the backup.
4. `chmod 600 config/priv_validator_key.json config/node_key.json`, then start. The node gets the missing blocks from its peers.

If the present signing state is lost, use [VALIDATOR_RECOVERY.md](VALIDATOR_RECOVERY.md#the-server-is-lost).

**Without a backup of the data.** Start with an empty `data/` and sync from block 1, or use a state sync snapshot
([VALIDATOR_GUIDE.md](../validators/VALIDATOR_GUIDE.md)). Both are tested. Times under load are in
[LOAD_TEST_REPORT.md](LOAD_TEST_REPORT.md).

**One wrong block.** `wangerd rollback` undoes the last block on this node, for example after it ran the wrong release.

**Keys.** `wangerd keys export <name>` writes an encrypted file, `wangerd keys import <name> <file>` reads it. Tests cover wrong
passphrases, damaged and hostile files.

## Not tested, recommended

- Snapshots of the file system (LVM, ZFS, cloud disks) while the node runs. They are usually consistent for the databases,
  but nobody has shown it here.
- A restore every quarter on a separate machine without network access to the validators.
- Backup of the genesis file and the release binaries in a second place outside GitHub.
