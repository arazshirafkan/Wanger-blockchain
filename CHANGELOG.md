# Changelog

## Unreleased

- First version of the chain: Cosmos SDK v0.55.2, CometBFT v0.40.1, standard modules, no minting.
- `wangerd genesis apply-network` and `check-network`; profiles for local, integration and a testnet proposal.
- `wangerd start` refuses an invalid `config.toml`; the SDK checks only a file that it creates itself.
- Four-validator devnet in Docker, end-to-end tests with real processes, simulation and fuzz tests, CI.
- Upgrades can migrate state and add stores; rehearsals with a second test version, also on the Docker devnet.
- `wanger-signer`: remote signer for test networks with an authenticated connection.
- Monitoring for the devnet: Prometheus, Alertmanager, Grafana, 17 tested alerts. The devnet switches SDK telemetry on.
- Load, fault and soak tests; tests for backup, recovery and key rotation; operation runbooks.
- The simulation needs a third of the memory; before, CI machines could run out of it.
- The unmaintained `x/crypto/openpgp` is replaced; no accepted vulnerability is left.
- **Rules of the chain:** the fee floor is enforced by every node; modules `identity` and `assets`; IBC transfers with quotas. The upgrade `v2` brings them to a chain of the first version.
- Go, TypeScript and Python SDKs; gateway with indexer; faucet; explorer and wallet in English and Persian. Nothing is published.
- `wanger-signer` limits what a node can ask for, keeps an audit log, has metrics and prints its public key.
- `deploy/`: roles for nodes, proxy for a public RPC, setup of machines over SSH with systemd units, rehearsal of a public testnet.
- `wangerd genesis build` and `verify`: same inputs, same file; manifest to sign.
- Ten dashboards, 32 alerts, drills that check that messages arrive.
- Tests for delay, split networks, wrong clocks and a full disk. Releases that anybody can build again; scans of the images.
- A node that dies inside a commit starts again. Before, a crash during a large block could keep it down for ever.
- `wangerd keys import` no longer crashes on a key file whose encrypted part is too short.
- **Operators:** a running node no longer computes another state when its program file is renamed or the host gets a new name. Before, that stopped it.
- **Operators:** after a loss of power the node repairs its database only when the crash explains what it finds, and refuses otherwise.
- **Clients:** the SDKs and the gateway report a payment as failed, expired or replaced only with a proof from the blocks. `wait` sends the same bytes again, never a new payment.
- **Keys:** coin type 1, the number for test networks, instead of 118. An old test phrase now gives another address.
- The index of the gateway accepts a transaction that is in two blocks.
- A public genesis refuses keys that are published in tests.
- `deploy/hosts`: upgrade one machine after the other, rollback, a check, an acceptance test for real machines.
- `scripts/release_candidate.sh` makes and checks the whole package. Nothing is published.
- **Operators:** new nodes have `iavl-cache-size = 100000`. An old node keeps 781250 and grows to gigabytes of memory: change it in `app.toml`.
- The containers of the rehearsal and the devnet come back after a restart of the computer: automatic addresses no longer take those of nodes (`make testnet-restart`).
