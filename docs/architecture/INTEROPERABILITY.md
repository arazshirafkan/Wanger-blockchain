# Interoperability

## IBC

ibc-go v11.3.0: token transfers over v1 channels, the light client for CometBFT chains, quotas per channel and token. No other
light client is allowed. Connected so far: two local test networks, nothing outside.

| Scenario | Test | Result |
|---|---|---|
| Transfer, voucher, return | `make test-ibc`, two networks of four validators and a relayer process | pass |
| No delivery: tokens come back after the timeout | same | pass |
| The light client expires because no relayer came for too long; a vote repairs it; the waiting packet arrives | same | pass |
| The same packet delivered twice, receiver switched off, quota reached | `chain/app/ibc_test.go` | pass |

The relayer in the test is cosmos/relayer v2.6.0. It is only a test tool: it is built on older libraries. For a public network choose
between it and Hermes again; Hermes could not be downloaded here and is untested.

### Risks

| Risk | Protection |
|---|---|
| The other chain is dishonest (2/3 of its validators) | It can invent vouchers of its own token and take back what lies in the escrow of its channel, nothing more. Set a quota before opening a channel |
| Nobody relays | Tokens return after the timeout. A client that is not updated for 85% of the unbonding time expires and needs a vote |
| Many vouchers with the same name | A voucher is named by its path. Wallets and explorer must show the path, not only the name |
| Creation of the native token through IBC | The bank refuses it to the transfer module (`TestNobodyCanMintTheNativeToken`) |

On the testnet profile transfers are off. To connect a network: vote to switch transfers on, create client, connection and channel, set
a quota by vote (`MsgAddRateLimit`), then announce the channel.

### Repair an expired client

1. Create a new client for the same chain: `transact clients <new path> --override` in the relayer.
2. Propose `/ibc.core.client.v1.MsgRecoverClient` with the old client as `subject_client_id` and the new one as
   `substitute_client_id`. Keep the new one updated until the vote ends.
3. Relay again. Packets that did not time out are delivered.

## EVM

Not built. [Decision report](EVM_DECISION.md).

## Bridges to other kinds of chains

Not built, and no design may be presented as ready without an audit.

| Kind | Who must be trusted | What goes wrong |
|---|---|---|
| Custodian holds the originals | The custodian, fully | Theft, insolvency, seizure |
| Group of signers | A majority of a small group | Stolen or bought keys. This is how most large bridge thefts happened |
| Optimistic, with a waiting time | One honest watcher, always online | Nobody watches; a chain that is blocked during the waiting time |
| Light client or validity proof on both sides | The two chains and the code | Faults in the proof code; high cost |

Conditions for any bridge: light client or proof instead of signers, a limit per day, a pause that a vote can end but nobody can use
to take money, no upgrade key in one hand, two audits, and a public plan for losses. Until then the way out of the Wanger network is IBC.
