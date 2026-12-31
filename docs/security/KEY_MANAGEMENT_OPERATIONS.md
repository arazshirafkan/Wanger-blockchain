# Key operations

What to do with each key, step by step. Background: [KEY_MANAGEMENT.md](KEY_MANAGEMENT.md), [REMOTE_SIGNER.md](REMOTE_SIGNER.md). "Tested" means: by a test in this
repository, on one computer, with keys in files. **No hardware module was tested, and no key for a public network exists.**

| Key | Lives on | Backup | Rotation |
|---|---|---|---|
| Consensus key | signer machine only | encrypted, offline, two places | `rotate-cons-pub-key`, 1 WANG |
| Identity of the signer (`signer_identity.json`) | signer | not needed | new one, then the setting of the node |
| Node key | node | not needed | delete it, start, tell the peers |
| Operator account | computer of the operator, or a hardware wallet (untested) | seed phrase on paper, two places | cannot be changed: move the stake |
| Coordinator of the genesis file | offline | yes | announce the new one through the old channel |
| Release key | offline | yes | announce it |
| Faucet account | server; holds only what may be lost | no | new account |

## Create

`wanger-signer init` on the signer machine, or `fleet.py keys` for all. Nobody else ever needs more than `wanger-signer id` and `wanger-signer pubkey`. For a network that
matters: two people present, a new machine, and a written record of time, public key and place of the backups.

## Back up, and prove it

1. Encrypt `priv_validator_key.json` for two people, with a tool that both know, such as `age`. Put copies in two places.
2. Never back up `priv_validator_state.json` in order to restore it: an old one allows double signing.
3. Four times a year, open a backup on an offline machine and compare `wanger-signer pubkey` with the validator. A backup that nobody opened is a hope. **Procedure, not tested by a person here.**

## Rotate the consensus key (tested: `TestRecovery`)

Yearly, when a person with access leaves, or after any doubt: [VALIDATOR_RECOVERY.md](../operations/VALIDATOR_RECOVERY.md). A jailed validator cannot rotate, so do not wait.

## The node was taken over

The key is safe, because it is on the signer. Tested: a hostile node gets no second signature for a height, no height far in the future, no other chain, no round above
10,000, and not more than 50 requests per second; malformed requests do not end the signer. **What a hostile node still can do:** vote for wrong blocks, one for each height, or stay silent.

Stop the node, read `audit.jsonl`, make a new node with a new identity, point the signer to it.

## The signer machine was taken over

Assume that the key is stolen. Stop the signer, rotate the key with the operator account **at once**, build a new signer, look for evidence of double signing. If it is on the chain
already, the validator is out for good: undelegate, make a new one.

## The operator account was taken over

Undelegate at once from a clean computer. The thief can do the same: the unbonding time is a race, and who controls the withdrawal address wins. Tell your delegators.

## Audit log

`audit.jsonl` has one line for each request: time, kind, height, round, result and reason, never a key. Five files of 64 MB, then the oldest is deleted; copy them elsewhere if you must
keep them. If the log cannot be written, the signer does not sign. Metrics: requests, refusals, height, last request. Alerts: SignerDown, SignerIdle, SignerRefuses.

## A hardware module later

`signer.Key` is the interface: public key, and sign these bytes. Everything that protects against double signing stays outside the module, in `signer.Guard`. A driver would be new code with its
own review. Vendors, prices and models were not evaluated.
