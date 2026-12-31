# Threat model

Scope: the chain, its nodes, and the programs around it. "Tested" names a test in this repository; "upstream" means we rely on the tests of SDK or CometBFT.

**Assets:** correct balances and supply, validator keys, availability of the chain, integrity of releases.
**Trust:** more than two thirds of the voting power is honest. Nothing else is trusted: peers, clients, RPC users.

| Threat | Mitigation | Evidence | What remains |
|---|---|---|---|
| Byzantine validators below 1/3 | CometBFT quorum | upstream; crash faults tested | Malicious behaviour is not simulated here |
| 1/3 or more colluding | Stake can be slashed | | Four validators of one team are one point of failure |
| Double signing | 5% slash, jailed for good | `TestDoubleSigningIsPunished` | Running one key on two machines causes it by accident |
| Offline validators | Jail and 0.01% slash | `TestValidatorLifecycle` | |
| Malicious peers, bad blocks | Hash and signature checks, peers dropped | `TestFaults` | Two sentries and fixed peers make it harder; an eclipse was not simulated |
| Replay in the same chain | Account sequence | `TestReplayIsRejected` | |
| Replay on another chain | Chain id is signed; ids are unique | `TestRejectedTransactions`, networks tests | A reused chain id breaks this |
| Changed transaction | Signature covers the whole body | `TestTamperedTransactionIsRejected` | |
| Unauthorised state change | Only gov can change parameters; module accounts cannot receive or be spent from | `TestRejectedTransactions` | |
| Overflow, negative or zero amounts | Big integers with checks | `TestRejectedTransactions` | |
| Malformed transactions | Decoder limits | `FuzzTransactionBytes` | Short fuzz runs only |
| Supply manipulation | No minter exists (ADR-0005) | `TestNobodyCanMint`, supply checks in unit, e2e and genesis tests | A software upgrade can change it |
| Different states on honest nodes | No clock, randomness or network in state code; optional executors off | `TestReplicasAgree`, simulations | |
| Spam, resource exhaustion | Block gas and size limits, fee floor, query gas limit | `TestMempoolEnforcesTheFeeFloor`, `TestLoadLimits` | Measured on one computer only; the floor is worth something only if the token is |
| Public RPC abuse | Devnet binds to localhost; unsafe RPC off | `TestLoadLimits` shows that idle connections block an RPC | `verify.py` shows that the proxy stops it on one computer; floods of the line remain |
| Snapshot tampering | Restored state must match the hash that validators signed | `TestValidatorLifecycle` | The operator must get the trusted hash from more than one source |
| Wrong or manipulated genesis | `genesis check-network`; state hash differs | networks tests, `TestFaults` | Publish the hash of the genesis file |
| Governance capture | Quorum, veto, deposit | vote tested in `TestUse` | Few holders means a small group decides |
| Failed upgrade | Named handlers, governance plan, [runbook](../operations/UPGRADE_RUNBOOK.md) | `TestUpgradeRehearsal`, `TestUpgradeAbandoned` | Only with a test release and one operator |
| Theft of the consensus key from the node | [Remote signer](REMOTE_SIGNER.md) with authentication on both sides | `TestSignerNetwork`, `TestSignerRefusesToSignTwice` | Whoever controls the signer machine has the key |
| Hostile key file | Maintained parser, size limit, checks ([why](OPENPGP_REMEDIATION.md)) | `chain/tests/keyfiles`, `FuzzKeyFile` | |
| Key theft | Keys only in the node's own directory, ignored by git, not in images | CI secret scan | See [KEY_MANAGEMENT.md](KEY_MANAGEMENT.md) |
| Dependency compromise | `go.sum`, digests, pinned actions, `govulncheck` | CI | Signing needs a key of the owner |
| Hostile node asks the signer | Limits, log, [guard](KEY_MANAGEMENT_OPERATIONS.md) | `chain/signer`, `FuzzRequests` | One wrong vote for each height |
| Another chain cheats over IBC | Escrow for each channel, quotas, off until a vote | `chain/app/ibc_test.go` | Its own vouchers can become worthless |
| People are recognised by their identifiers | No personal data, random status ids | `chain/app/identity_test.go` | Same account, same person: [limits](../protocol/IDENTITY.md#limits-for-privacy) |
| Issuer misuses freezing | Fixed and visible at creation | `chain/app/assets_test.go` | Users must look |
| Stolen database of the gateway | Hashes of API keys only, no keys for signing | gateway tests | Usage of the customers |
| Lying gateway or node | SDK and wallet compute the hash themselves and sign what they show | SDK tests | A single node can still show a false balance |
| Attack on the wallet page | Strict content policy, no foreign scripts, encrypted storage | `web/tests` | Malware, false copies of the page |
| Emptied faucet | Limits by account, address and total | faucet tests | Many addresses |
| Bridges | None exists | | To be modelled before one is built |
