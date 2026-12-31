# Upgrades

Status: `v2`, the first real change (modules `fees`, `identity`, `assets`, IBC), is tested from the program of milestone 1, in CI on every push. No public network has gone through an upgrade.
The steps for operators, and what to do when it fails: [UPGRADE_RUNBOOK.md](../operations/UPGRADE_RUNBOOK.md).

1. The release adds an entry to `Upgrades` in `chain/app/upgrades.go`: plan name and store changes.
2. It is tested on an exported state of the live network.
3. A governance proposal with `MsgSoftwareUpgrade` names the plan and a height.
4. At that height every node stops. Operators install the release and start it; migrations run in the first block.
5. The chain goes on when more than two thirds of the power runs the new release.

Any change that can give another state hash for the same blocks needs this procedure, also a dependency update. A release
without such a change can be installed at any time, one validator after the other.

If an upgrade fails, validators agree on one of: a fixed release for the same height, or `--unsafe-skip-upgrades
<height>` with the old release. Never let part of the network do one and part the other.

A rehearsal with the real release and independent operators is required before a public testnet.
