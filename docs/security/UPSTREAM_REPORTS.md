# Defects in the software we build on

**None of these has been reported yet.** Sending is a decision of the owner. The technical reports are written, and the owner has them as a private file; they are not in this repository, because the defects are not fixed
upstream and other networks use the same software. This page says only what an operator of Wanger needs. A web search on 2026-12-31 found no public report of the first three; the trackers were not searched one by one.

| # | Project | What an operator notices | Fixed upstream | Our protection |
|---|---|---|---|---|
| U1 | CometBFT v0.40.1 | Near a full mempool a transaction can get a good answer and then disappear | no | SDKs, wallet and gateway look for it and send the same bytes again; two alerts; test |
| U2 | CometBFT v0.40.1 | After a crash of the node its signer may not connect again | no | `wanger-signer` does; test |
| U3 | CometBFT v0.40.1 | One client can use all places of an RPC port | no | Public RPC only behind the proxy of `deploy/`; test |
| U4 | Cosmos SDK v0.55.2 | Importing a damaged key file crashes the command. No key is at risk | no | Checked in `wangerd` first; test |
| U5 | iavl v1.2.9 | A node that dies inside the commit of a large block cannot start again. A full disk can end it with a misleading error about a mutex | no | One write for each store, and a repair at the start; tested for every write of a commit |
| U6 | CometBFT v0.40.1 | A malformed request of the own node ends a signer | no | `wanger-signer` checks requests first; fuzz test |
| U7 | goleveldb (2021-08-19) | After a loss of power a block can count as complete while some of its data is missing | no | `chain/storage` writes in the right order; tested with simulated power cuts |
| U8 | Cosmos SDK v0.55.2 | A running node whose program file is renamed, or whose host gets a new name, computes another state and stops | no | A fixed name for the settings in `chain/app/params.go`; test, and tested on running machines |

Why we do not patch the engines: a fork needs its own reviews and releases for ever. [ADR 0021](../architecture/ARCHITECTURE_DECISIONS.md) says what to check at each upgrade.
