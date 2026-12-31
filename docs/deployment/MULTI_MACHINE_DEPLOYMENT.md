# Deployment on several machines

**Nothing has been deployed.** The procedure was run on eight containers that behave like machines: own systemd, SSH server, users, address. That proves
programs and steps, not the internet, and not independent operators.

`deploy/hosts/fleet.py` sets up the machines of **one** operator over SSH. An operator never needs access to machines of another one. If you
use it for all validators of a network, you have a network with one operator, on many machines.

## The machines of a validator

| Machine | Role | Open to the internet |
|---|---|---|
| signer | holds the consensus key | nothing |
| validator | proposes and votes; key file unused | nothing |
| two sentries, better with different providers | connect it to the others, hide its address | 26656 |
| optional: seed, `rpc-public`, `rpc-private`, `archive` | [configure.sh](../../deploy/configure.sh) explains them | 26656; RPC only through [the proxy](../../deploy/nginx/rpc.conf) |

A starting point, from the [load test](../operations/LOAD_TEST_REPORT.md) and not from a real network: node 4 cores, 8 GB memory, fast disk with alerts at 20%
free; signer 1 core, 1 GB. Debian 12 or another system with systemd. The machines need a private network between them (provider network or WireGuard).

## Steps

1. Write `machines.csv` like [`example.csv`](../../deploy/hosts/example.csv). Your SSH must know every machine: compare host keys on the console of the provider.
2. Install, and make keys on the machines. Only public parts come back:

   ```sh
   make build                                    # or the files of a verified release
   fleet="deploy/hosts/fleet.py machines.csv --chain-id wanger-testnet-1"
   $fleet install build
   $fleet keys
   ```

3. On your own computer, not on a server, make the operator account and the genesis transaction with the values of step 2:

   ```sh
   wangerd genesis gentx <account> 1000000uwang --chain-id wanger-testnet-1 --moniker <name> --pubkey '<pubkey of the signer>' \
     --node-id <node_id of the validator> --ip 192.0.2.1 --output-document <name>.json
   ```

   `--ip` is an example address on purpose: a validator does not publish its own. To join a running network use
   [`create-validator`](../validators/VALIDATOR_GUIDE.md) instead, when the node has caught up.
4. Check the published genesis ([GENESIS_SPEC.md](../protocol/GENESIS_SPEC.md)), then configure and start:

   ```sh
   $fleet configure genesis.json --seed <id@host:26656> --peer <id@host:26656>
   $fleet start && $fleet status
   ```

5. Firewall, by hand: sentries accept 26656 from everywhere; validator accepts 26656 from its sentries and 26659 from its signer; metrics (26660, 9470) only from your
   monitoring; SSH only from you. **The program does not touch the firewall.**
6. [Monitoring](../operations/MONITORING.md) on another machine, [backup](../operations/BACKUP_AND_RESTORE.md) of the keys of the signer.

`--only name` limits a command. Every command can be repeated. The units restart a crashed program; after ten failures in ten minutes it stays down for you to look.
They run without rights, may write only `/var/lib/wanger`, and systemd rates them 1.6 of 10 (lower is better). One option is missing:
`MemoryDenyWriteExecute` crashes the JSON library of the SDK. Only the test with real systemd showed that.

## Replace a machine

| Machine | Do |
|---|---|
| Sentry | New line in the list; `install`, `keys`, `configure`, `start`; then `configure` for the validator and restart it. Remove the old one last |
| Validator | The same. Its key is in the signer. Then `configure` for signer and sentries, because the new node has a new id |
| Signer | [VALIDATOR_RECOVERY.md](../operations/VALIDATOR_RECOVERY.md). **Never two signers with one key.** The program refuses such a list, but it cannot see a second list |

## Leave a network

`wangerd tx staking unbond` all own stake, wait until the validator is no longer in the active set, stop signer and node, tell your delegators before. Keep the key until the
unbonding time is over: evidence for old heights still counts.

## Tested

| Case | Test |
|---|---|
| Unknown host key refused; set up; key only on the signer; crash; whole machine dies and returns; new machine joins; every command twice | `make test-hosts` |
| Delay of 150 ms in each direction; network split in halves; one validator cut off; false and foreign peers; clocks wrong by an hour | `make test-distance` |
| Full disk under a validator | `make test-disk` |
| Wrong genesis, wrong configuration, two of four gone, validator joins, snapshot start | `make test-e2e` |
| Lost server, new server with the old key, key rotation | `make test-operations` |

What the tests showed: a block takes about 0.4 s longer with 150 ms delay in each direction. In a split into halves both halves stop and none forks. One validator with a wrong clock does not
move the time of the chain. With a full disk the **process stays alive but makes no blocks**, so watch the height and not only the process.
The new systemd nodes use the default pause of 5 s between blocks; all validators of a network should agree on one value.

Not tested: real lines between countries, loss of packets, different clocks on a third of the power, attacks on SSH, IPv6, other Linux systems.
