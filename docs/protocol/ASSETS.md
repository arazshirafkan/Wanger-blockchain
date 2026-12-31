# Assets

The module `assets` registers unique things and who holds them: a certificate, a licence, a ticket, a device. An asset has no amount and
no price, and the chain has no market for it. Securities, investments and payment products need a legal review first.

| Rule | Detail |
|---|---|
| Collection | Created by an issuer. Transfer policy and the right to freeze are fixed at creation and visible to everybody |
| Transfer policy | `open`: the owner decides. `approved`: the issuer approves each receiver once. `none`: stays with its first owner |
| Freezing | Only if the collection was created with it. A frozen asset cannot move or be retired. The issuer can never take it |
| Retiring | By the owner. The id stays used for ever |
| Metadata | A link (`https`, `ipfs`) and the SHA-256 hash of the document. Never put personal data behind the link of a public asset |
| Limits | `max_assets` and closing a collection are final promises of the issuer |

Governance can stop new registrations, forbid freezing for new collections and limit the length of links. It cannot move, freeze or
delete an asset. Transfers go on when registrations are stopped.

Events for indexers: `collection_created`, `collection_updated`, `asset_registered`, `asset_transfer_approved`, `asset_transferred`,
`asset_frozen`, `asset_retired`. Queries: `/wanger/assets/v1/...`, also by owner.

An issuer can register an asset for somebody who did not ask for it. Wallets must show the issuer, and the owner can retire it.

Tests: `chain/app/assets_test.go`, which also compares random messages with a model of who owns what.
