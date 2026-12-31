# Remote signer

The consensus key can live in a process, and on a machine, that is not connected to the public network. The node asks it
to sign over an encrypted connection.

`wanger-signer` (`make build`, code in `chain/cmd/wanger-signer`) is small on purpose. It connects parts that exist:
CometBFT's `FilePV` signs and refuses double signing, CometBFT's `SignerServer` speaks the protocol, libp2p Noise encrypts
and authenticates. It contains no cryptography of its own.

It protects itself against a hostile node: at most 50 requests per second, rounds up to 10,000, heights not far ahead of the network (200 plus 4 for each second), malformed requests refused,
every request in `audit.jsonl`, and signatures in progress are finished before it stops. Metrics with `--metrics <private ip>:9470`. The interface `signer.Key` is made so that a hardware module can take the place of
the file; only files were tested.

**Limits.** The key is a file. **No hardware security module has been tested.** The signer and the node ran in separate containers with separate
networks and systems, never on separate computers. The program has had no outside review. It works for test networks only and refuses
unknown chain ids.

## Why not TMKMS or Horcrux

| | Result |
|---|---|
| TMKMS 0.15.0, key in software, `tcp://` | Tried by hand: signs and survives crashes of both sides. But with CometBFT v0.40 the node uses a new identity at every start on `tcp://`, so TMKMS cannot check whom it signs for, and the node accepts any signer. TMKMS warns about it. It does not support `noise://` |
| CometBFT `noise://` | Both sides prove their identity. Only the listed signer is accepted. This is what `wanger-signer` uses |
| Horcrux (key split over several signers) | Looked at only, not tested |

If you use TMKMS, protect the connection in another way, for example with WireGuard. Look at this again with each new
version: a hardware module needs TMKMS or something like it.

## Set up

The node listens, the signer dials. So the signer needs no open port at all.

1. Stop the validator. **Move, do not copy**, `config/priv_validator_key.json` and `data/priv_validator_state.json` into the
   home directory of the signer. The operation is safe only if the node cannot sign any more.
2. On the signer:

   ```sh
   wanger-signer init --home ~/signer                      # prints the id of the signer
   wanger-signer id node_key.json --home ~/signer          # prints the id of the node, from a copy of its node_key.json
   ```

   Better than copying the file: run the second command on the node's machine.
3. On the node, in `config.toml`. The address must be an IP address of a **private** interface, never `0.0.0.0`:

   ```toml
   priv_validator_laddr = "noise://<id of the signer>@10.0.0.2:26659"
   ```

4. Start the signer, then the node:

   ```sh
   wanger-signer start --home ~/signer --chain-id <id> --node noise://<id of the node>@10.0.0.2:26659
   ```

   `--node-id-file` reads the id from a file. As systemd unit and for several machines: [MULTI_MACHINE_DEPLOYMENT.md](../deployment/MULTI_MACHINE_DEPLOYMENT.md).

   The node still writes a new `priv_validator_key.json` of its own at the start and never uses it. It is **not** the key of the validator.

5. Let the firewall pass this port from the signer only. *Recommended; the tests use 127.0.0.1.*

## Tested

`TestSignerNetwork` and `TestSignerRefusesToSignTwice` (`make test-operations`, in CI):

| Case | Result |
|---|---|
| A validator moves its key to the signer | Signs again, no key file is left on the node |
| A signer with another identity connects | The node refuses it |
| The signer is pointed at another node | The signer refuses it |
| The signer is killed and started | Signs again; the other three validators go on |
| The node is killed and started | The signer connects again by itself |
| The node starts without its signer | It does not serve |
| The node asks for a second, different signature for the same height, or for an old height | Refused, also after the signer was killed: the state is on disk before the signature leaves |
| Far heights, high rounds, too many requests, malformed requests, a log that cannot be written | Refused, the signer goes on (`chain/signer`, `FuzzRequests`) |
| Other chain id, unknown network, readable key file, address without authentication, missing signing state, second signer on the same files | Refused |
| Slashing | The validator was never punished |

Refusing a second signature protects against a faulty or stolen **node**. It does not protect against two **signers** with
copies of the same key on different machines. Nothing but discipline does.

## When something breaks

| | |
|---|---|
| Signer down | The validator misses blocks, nothing worse. Start the signer. The node waits and goes on |
| Signer machine lost | [VALIDATOR_RECOVERY.md](../operations/VALIDATOR_RECOVERY.md#the-server-is-lost): the same steps, with `priv_validator_state.json` in the home of the signer |
| `signing state is missing` | Restore the newest one, or write one in the future as described there. Never an old one |
| `another signer uses` | Another process runs on these files. Find it, do not delete the lock |

**Backup.** `priv_validator_key.json` and `signer_identity.json`, encrypted and offline. Not the signing state: an old one is
dangerous.

## Defect found in CometBFT v0.40.1

After the node crashes, CometBFT's own signer code keeps reading from the dead connection for ever, because it gives up a
connection only after a timeout and not after other errors. It also ends silently after a number of failed attempts to
connect. In both cases the process looks healthy and signs nothing. `wanger-signer` works around both, and the tests
cover it. It should be reported upstream; that has not been done.
