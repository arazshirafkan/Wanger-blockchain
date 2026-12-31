# Operations manual

The entry for whoever keeps a node running. Every procedure has its own page; this one says when to open which.

| When | Do | Page |
|---|---|---|
| First day | Set up machines, signer, monitoring, backup | [deployment](../deployment/MULTI_MACHINE_DEPLOYMENT.md), [keys](../security/KEY_MANAGEMENT_OPERATIONS.md), [monitoring](MONITORING.md) |
| An alert comes | Open the section that it names | [incidents](INCIDENT_RESPONSE.md) |
| Server, data or key is lost | | [recovery](VALIDATOR_RECOVERY.md), [backup](BACKUP_AND_RESTORE.md) |
| A vote decided an upgrade | | [upgrade](UPGRADE_RUNBOOK.md) |
| Performance questions | | [load report](LOAD_TEST_REPORT.md) |

## Regular work

| How often | What |
|---|---|
| Daily, a minute | Dashboard "Network overview": no alert, own validator signs |
| Weekly | Open proposals: read the messages, not only the title, and vote. Free disk. Refusals of the signer |
| Monthly | Updates of the system, one machine after the other, signer last. Build and scan images again |
| Quarterly | Open a backup. Stop a sentry on purpose. Send a test alert to the person on call |
| Yearly, and when somebody leaves | Rotate keys and SSH access |

## Runbooks at a glance

| Runbook | Page | Proof |
|---|---|---|
| Network has stopped | [incidents](INCIDENT_RESPONSE.md#the-chain-has-stopped) | tested with two of four validators away |
| Validator fails | [incidents](INCIDENT_RESPONSE.md#a-validator-misses-blocks) | tested |
| Signer | [incidents](INCIDENT_RESPONSE.md#the-signer-does-not-sign) | drill |
| Disk is full | [incidents](INCIDENT_RESPONSE.md#resources-run-out) | `make test-disk` |
| RPC is flooded | [incidents](INCIDENT_RESPONSE.md#somebody-floods-the-rpc) | drill |
| Upgrade | [upgrade](UPGRADE_RUNBOOK.md) | rehearsal |
| Backup, snapshot | [backup](BACKUP_AND_RESTORE.md) | tested |
| Key is stolen | [incidents](INCIDENT_RESPONSE.md#a-key-is-stolen) | rotation tested; the work between people is not |

## Rules

1. Never two signers with one key. When in doubt, stay offline.
2. One change at a time, one machine at a time.
3. A process that runs is not a node that works: look at the height.
4. Never delete data before a copy of it was opened somewhere else.
5. Write down what you did and when, while you do it.

Service levels, shifts and contracts are not defined: there is no public network to operate.
