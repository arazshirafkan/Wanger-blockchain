# Defects in the software we build on

**None of these reports has been sent.** Sending them is a decision of the owner. A web search on 2026-12-31 found no public report of the
first three; the issue trackers themselves were not searched one by one. Problems that could hurt other networks go to
the private address in the `SECURITY.md` of the project first, not to a public issue.

| # | Project | Fixed upstream | Our protection |
|---|---|---|---|
| U1 | CometBFT v0.40.1, mempool | no | Clients check and repeat; alerts on the queue; `max_txs` far above the need |
| U2 | CometBFT v0.40.1, signer connection | no | `wanger-signer` closes and dials again; test |
| U3 | CometBFT v0.40.1, RPC connections | no | Public RPC only behind the proxy of `deploy/`; test |
| U4 | Cosmos SDK v0.55.2, key import | no | Checked in `wangerd` before the SDK sees the file; test |
| U5 | iavl v1.2.9 and v1.3.6, commit | no | `wangerd` removes the unfinished block before it loads; test for every point of a commit |
| U6 | CometBFT v0.40.1, remote signer | no | `wanger-signer` checks requests first; fuzz test |

## U1 Accepted transactions are dropped when the mempool fills up

*Where:* `mempool/clist_mempool.go`, `resCbFirstTime`. *Expected:* a transaction that was not stored is reported as refused.
*Actual:* `CheckTx` tests `isFull` before it asks the application. After a good answer `resCbFirstTime` tests it again. If the last place is gone,
it logs at debug level and returns, but the caller still receives the good answer with code 0. *Repeat:* a small
`mempool.size`, many senders at once through `broadcast_tx_sync`, then look for every hash with code 0
(`TestLoadOverload` in this repository does it). *Proposal:* hand the error to the caller of `CheckTx`.

Why we do not patch it: a fork of the consensus engine needs its own reviews and releases for ever. The rules in
[TRANSACTION_LIFECYCLE.md](../architecture/TRANSACTION_LIFECYCLE.md) make the loss harmless: nothing is paid twice, nothing is lost silently.

## U2 The remote signer keeps a dead connection

*Where:* `privval`, connection from signer to node. *Actual:* when the node is killed, the signer side does not notice the end of the
connection and does not dial again, so the validator stays silent until somebody restarts the signer. *Repeat:* kill a node with
SIGKILL while a signer is connected, start it again. Our test: `TestSignerNetwork`.

## U3 Idle connections use up the RPC

*Where:* `rpc/jsonrpc/server/http_server.go`. *Actual:* the number of connections is limited for all clients together
(`max_open_connections`), and an upgraded WebSocket connection has no idle limit, so one client can hold all places. Consensus is not
affected. This is known behaviour of a limit without a share for each client; the documentation should say that a public RPC needs a proxy.

## U4 A crafted key file crashes the import

*Where:* the function that opens an encrypted private key. *Actual:* a file whose data is shorter than expected ends in a crash instead of an
error. It needs a user who imports a stranger's file, and no key is at risk. Test: `chain/cmd/wangerd`.

## U5 A node that dies inside a commit cannot start again

*Where:* iavl, `MutableTree.VersionExists`, used by `SaveVersion`. *Actual:* a version larger than the flush threshold (100,000 bytes for each store) reaches
the disk in several parts. The latest version is taken from the last node on the disk, not from the last root. After a crash between two parts the version counts as existing although its root is
missing, and the commit of the same block ends with `version does not exist`, at every start. A new store fails already while loading. *Repeat:* `TestCrashInsideTheCommitOfALargeBlock` with
`repairInterruptedCommit` taken out: it fails after the second write. *Proposal:* `hasVersion` with the root key in `VersionExists`, and deleting later versions on load.

Beside it, `BatchWithFlusher.Set` and `Delete` unlock a mutex twice when the write in the middle fails: the process ends with `sync: unlock of unlocked mutex` instead of the real error, for
example a full disk. Seen in v1.2.9; the source of v1.3.6 reads the same, not run.

## U6 Malformed requests crash a signer

*Where:* `privval`, the default request handler. *Actual:* a request without its content ends the signer process. Only the node that the signer connects to can send one. Our test: `FuzzRequests`.
